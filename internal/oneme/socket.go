package oneme

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"sync"
	"time"
	"strings"
	"slices"
	"os"

	"bufio"
	"encoding/binary"
	"encoding/hex"
	"github.com/goccy/go-json"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pierrec/lz4/v4"
	"github.com/vmihailenco/msgpack/v5"
	"github.com/tinylib/msgp/msgp"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/oneme/processors"
	"github.com/openmax-board/internal/oneme/models"

)

// OnemeMobileParams — параметры для конструктора.
// В Python это были kwargs, в Go — структура.
type OnemeMobileParams struct {
	Host        string
	Port        int
	TLSConfig   *tls.Config
	DBPool      *pgxpool.Pool
	API         *api.API              
	TelegramBot api.TelegramBotSender
}

// TelegramBotSender — интерфейс, чтобы не тянуть весь telegrambot сюда.
type TelegramBotSender interface {
	SendCode(ctx context.Context, chatID int64, phone, code string) error
}

// OnemeMobile — TCP-сервер для мобильных клиентов.
type OnemeMobile struct {
	Host        string
	Port        int
	TLSConfig   *tls.Config
	DBPool      *pgxpool.Pool
	API         *api.API

	Proto       *common.MobileProto
	Processors  *processors.Processors
	Opcodes     *common.Opcodes
	AuthLimiter *common.RateLimiter

	ReadTimeout time.Duration
	PingTimeout time.Duration
	HeaderSize int
	MaxPayloadSize uint32
	
	Logger *log.Logger
	LogOpcodes  []uint16
	LogOpcodesHex  []uint16
	LogVerbose  bool

	mu       sync.RWMutex
	listener net.Listener
}

func NewOnemeMobile(p OnemeMobileParams) *OnemeMobile {
	return &OnemeMobile{
		Host:      p.Host,
		Port:      p.Port,
		TLSConfig: p.TLSConfig,
		DBPool:    p.DBPool,
		API:       p.API,

		Proto:      common.NewMobileProto(),
		Opcodes:    common.NewOpcodes(),
		Processors: processors.New(p.DBPool, p.API, p.TelegramBot, "socket"),

		AuthLimiter: common.NewRateLimiter(5, 60),
		ReadTimeout: 		45 * time.Second,
		PingTimeout: 		10 * time.Second,
		HeaderSize: 		10, 				// 1+1+2+2+4
		MaxPayloadSize: 	1048576, 			// 1MB
		
		Logger:      		log.Default(),
		LogOpcodes: 		[]uint16{/*1*/},
		LogOpcodesHex: 		[]uint16{/*1*/},
		LogVerbose: false,

	}
}

// Start — аналог start().
func (s *OnemeMobile) Start(ctx context.Context) error {
	addr := fmt.Sprintf("%s:%d", s.Host, s.Port)

	var (
		listener net.Listener
		err      error
	)

	if s.TLSConfig != nil {
		listener, err = tls.Listen("tcp", addr, s.TLSConfig)
	} else {
		listener, err = net.Listen("tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("listen %s: %w", addr, err)
	}

	s.mu.Lock()
	s.listener = listener
	s.mu.Unlock()

	s.Logger.Printf("TCP server started on port %d", s.Port)

	// Закрываем listener при отмене контекста
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil // graceful shutdown
			}
			s.Logger.Printf("accept error: %v", err)
			continue
		}

		// Проверяем IP
		remoteIP := common.RemoteHost(conn.RemoteAddr())
		if !s.API.IPFilter.Allowed(remoteIP) {
			//s.Logger.Printf("connection from %s REJECTED by IP filter", remoteIP)
			_ = conn.Close()
			continue
		}

		// Пытаемся достать оригинальный net.Conn, если это TLS
		var rawConn net.Conn = conn
		if tlsConn, ok := conn.(*tls.Conn); ok {
			rawConn = tlsConn.NetConn()
		}

		// Теперь проверяем, является ли оно *net.TCPConn
		if tcpConn, ok := rawConn.(*net.TCPConn); ok {
			// Включаем keep-alive (на всякий случай, если был выключен)
			_ = tcpConn.SetKeepAlive(true)
			// Заставляем ОС слать пустые TCP-пакеты каждые 14 секунд простоя.
			// Это меньше 29 секунд, поэтому провайдер/роутер не закроет канал.
			_ = tcpConn.SetKeepAlivePeriod(14 * time.Second)
			//s.Logger.Printf("Working with client %s keep-alive(14)", remoteIP)
		} else {
			//s.Logger.Printf("Working with client %s", remoteIP)
		}
		
		// Каждое подключение — в отдельной горутине
		go s.HandleClient(ctx, conn)
	}
}

// Stop — graceful shutdown.
func (s *OnemeMobile) Stop() error {
	s.mu.RLock()
	l := s.listener
	s.mu.RUnlock()

	if l != nil {
		return l.Close()
	}
	return nil
}

// Пулим только bufio.Reader (занимает ~4КБ на клиента вместо 65КБ)
var readerPool = sync.Pool{
	New: func() any {
		return bufio.NewReaderSize(nil, 4096)
	},
}

type ClientSession struct {
	DeviceType  string
	DeviceName  string
	AppVersion  string
	UserPhone   *int64
	UserID      *int64
	HashedToken string
}

// HandleClient — обработка одного TCP-подключения.
func (s *OnemeMobile) HandleClient(ctx context.Context, conn net.Conn) {
	defer conn.Close()

	// Инициализируем пустую сессию для ЭТОГО конкретного подключения
	session := &ClientSession{}

	// Хартбит. Создаем контекст для отмены фонового пингера при выходе из функции
	pingCtx, cancelPing := context.WithCancel(ctx)
	defer cancelPing() // Гарантирует закрытие горутины пинга при любом исходе

	// Запускаем фоновый отправщик PING
	go func(ctx context.Context, c net.Conn) {
		ticker := time.NewTicker(s.PingTimeout) // Отправляем каждые 10 секунд
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				// Основная горутина HandleClient завершилась, выходим
				return
			case <-ticker.C:
				// Формируем пакет PING.
				response := models.EmptyResponse{}
				pingPayload, err := s.Proto.PackPacket(common.ProtoVer, 0, 1, common.Ping, response)
				if err != nil {
					s.Logger.Printf("Ошибка создания серверного PING: %v", err)
					return
				}
				
				_, err = c.Write(pingPayload)
				if err != nil {
					s.Logger.Printf("Ошибка отправки серверного PING: %v", err)
					return // Если сокет умер, выходим из горутины пинга
				}
				//s.Logger.Printf("Серверный PING отправлен клиенту")
			}
		}
	}(pingCtx, conn)

	addr := conn.RemoteAddr().String()
	s.Logger.Printf("Working with client %s", addr)

	// Хелпер для отправки — writer обёртка над conn
	writer := &ConnWriter{Conn: conn}

	// Отслеживаем завершение
	clientCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Проверяем отмену контекста
	go func() {
		<-clientCtx.Done()
		_ = conn.Close()
	}()

	// Достаем Reader из пула
	br := readerPool.Get().(*bufio.Reader)
	br.Reset(conn)
	defer func() {
		br.Reset(nil)
		readerPool.Put(br)
	}()

	// Выделяем фиксированный маленький массив под заголовок прямо на стеке (0 аллокаций)
	headerBuf := make([]byte, s.HeaderSize)


	// Возможные ToDo для оптимизации - пока не реализуем - сначала нужно оптимизировать и обработать все процессоры для двух протоколов
	// Todo 1. Инициализируем структуры ДО цикла (0 аллокаций внутри цикла)
	// var (
	//	 chatSubModel models.ChatSubscribePayloadModel
	//	 authModel    models.AuthRequestPayloadModel // когда перепишете с map[string]any
	// )

	for {
		// Продлеваем таймаут еще на 45 секунд перед каждым чтением (для мобильных сетей)
		_ = conn.SetReadDeadline(time.Now().Add(s.ReadTimeout))

		
		// Читаем СТРОГО HeaderSize (10 байт) заголовка
		_, err := io.ReadFull(br, headerBuf)
		if err != nil {
			if errors.Is(err, io.EOF) {
				s.Logger.Printf("client %s disconnected", addr)
				break
			}
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				s.Logger.Printf("timeout for %s", addr)
				break
			}
			s.Logger.Printf("read error from %s: %v", addr, err)
			break
		}

		// Парсим заголовок (ваша логика)
		ver := headerBuf[0]
		cmd := headerBuf[1]
		seq := binary.BigEndian.Uint16(headerBuf[2:4])
		opcode := binary.BigEndian.Uint16(headerBuf[4:6])
		packedLen := binary.BigEndian.Uint32(headerBuf[6:10])

		compFlag := uint8(packedLen >> 24)
		payloadLength := packedLen & 0xFFFFFF

		// Валидация размера
		if payloadLength > s.MaxPayloadSize {
			s.Logger.Printf("payload too large: %d B opcode=%s(%d)", payloadLength, common.OpcodeName(opcode), opcode)
			break
		}

		// Обработка пакетов без полезной нагрузки
		if payloadLength == 0 {
			// Не логируем пустой ответ на серверный PING
			if opcode != 1 {
				s.Logger.Printf("empty packet from %s opcode=%s(%d)", addr, common.OpcodeName(opcode), opcode)
			}
			continue
		}

		// Динамически читаем payload ровно того размера, который указан
		payloadBytes := make([]byte, payloadLength)
		_, err = io.ReadFull(br, payloadBytes)
		if err != nil {
			if errors.Is(err, io.EOF) {
				s.Logger.Printf("client %s disconnected on opcode=%s(%d)", addr, common.OpcodeName(opcode), opcode)
				break
			}
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				s.Logger.Printf("timeout for %s on opcode=%s(%d)", addr, common.OpcodeName(opcode), opcode)
				break
			}
			s.Logger.Printf("read payload error on opcode=%s(%d) from %s: %v", common.OpcodeName(opcode), opcode, addr, err)
			break
		}

		// ToDo 2. Сбрасываем структуры перед обработкой текущего пакета
		// chatSubModel = models.ChatSubscribePayloadModel{}
		// authModel = models.AuthRequestPayloadModel{}

		// Декомпрессия и обработка
		if compFlag != 0 {
			// Получаем данные и функцию release
		    decompressedBytes, release, err := decompressLZ4(payloadBytes)
		    if err != nil {
		        s.Logger.Printf("lz4 decompress error on opcode=%s(%d): %v", common.OpcodeName(opcode), opcode, err)
		        break
		    }

		    // ToDo 3. Вызываем processPacket, передавая указатели на эти структуры
			// success := s.processPacket(ctx, conn, writer, session, ver, cmd, seq, opcode, decompressedBytes, &chatSubModel, &authModel)
		    
		    // Передаем данные в обработку
		    success := s.processPacket(ctx, conn, writer, session, ver, cmd, seq, opcode, decompressedBytes)

			// ВАЖНО: Возвращаем 1 МБ буфер обратно в пул сразу после обработки пакета!
    		release()
    		if !success {
    			goto cleanup
    		} 
		} else {

			// ToDo 3. Вызываем processPacket, передавая указатели на эти структуры
			// success := s.processPacket(ctx, conn, writer, session, ver, cmd, seq, opcode, payloadBytes, &chatSubModel, &authModel)
		    

		    // Если сжатия не было, обрабатываем сырой payloadBytes
		    success := s.processPacket(ctx, conn, writer, session, ver, cmd, seq, opcode, payloadBytes)
		    if !success {
    			goto cleanup
    		}
		}

	}

cleanup:
	// Удаляем клиента из словаря
	if session.UserPhone != nil && session.UserID != nil {
		s.endSession(ctx, *session.UserID, remoteIP(conn), remotePort(conn))
	}

	s.Logger.Printf("stopped working with client %s", addr)
}


func (s *OnemeMobile) processPacket(
	ctx context.Context, 
	conn net.Conn,
	writer classes.PacketWriter,
	session *ClientSession,
	ver, cmd uint8, 
	seq, opcode uint16, 
	payload []byte,
	// chatSubModel models.ChatSubscribePayloadModel, // may be *models.ChatSubscribePayloadModel
	// authModel    models.AuthRequestPayloadModel, // may be *models.AuthRequestPayloadModel
) (bool) {

	addr := conn.RemoteAddr().String()
	//s.Logger.Printf("[TCP %s] ← %s(%d) seq=%d", addr, common.OpcodeName(opcode), opcode, seq)

	if slices.Contains(s.LogOpcodes, opcode) {
		s.Logger.Printf("[RECV] ver=%d cmd=%d opcode=%s(%d):", ver, cmd, common.OpcodeName(opcode), opcode)
		DebugMsgPayload(payload)
		if slices.Contains(s.LogOpcodesHex, opcode) {
			s.Logger.Printf("[RECV] %s(%d) HEX:\n%s", common.OpcodeName(opcode), opcode, hex.Dump(payload))
			if s.LogVerbose {
				s.Logger.Printf("[RECV] %s(%d) BYTES(%d): %s", common.OpcodeName(opcode), opcode, len(payload), hex.EncodeToString(payload))
			}
		}
	}

	// Диспетчеризация по опкоду
	switch opcode {
	case common.SessionInit:
		dt, dn, av, err := s.Processors.SessionInit(ctx, payload, seq, writer)
		if err == nil {
			session.DeviceType, session.DeviceName, session.AppVersion = dt, dn, av
		}

	case common.AuthRequest:
		if !s.AuthLimiter.IsAllowed(remoteIP(conn)) {
			s.Logger.Printf("[LIMITER AUTH %s]", addr)
			_ = s.Processors.SendError(ctx, writer, int64(seq), common.AuthRequest, common.ErrRateLimited)
		} else {
			_ = s.Processors.AuthRequest(ctx, payload, seq, writer)
		}

	case common.Auth:
		if !s.AuthLimiter.IsAllowed(remoteIP(conn)) {
			_ = s.Processors.SendError(ctx, writer, int64(seq), common.Auth, common.ErrRateLimited)
		} else {
			_ = s.Processors.Auth(ctx, payload, seq, writer, session.DeviceType, session.DeviceName, session.AppVersion, remoteIP(conn))
		}

	case common.AuthConfirm:
		if !s.AuthLimiter.IsAllowed(remoteIP(conn)) {
			_ = s.Processors.SendError(ctx, writer, int64(seq), common.AuthConfirm, common.ErrRateLimited)
		} else {
			_ = s.Processors.AuthConfirm(ctx, payload, seq, writer, session.DeviceType, session.DeviceName, session.AppVersion, remoteIP(conn))
		}

	case common.Login:
		if !s.AuthLimiter.IsAllowed(remoteIP(conn)) {
			_ = s.Processors.SendError(ctx, writer, int64(seq), common.Login, common.ErrRateLimited)
		} else {
			phone, uid, hToken, err := s.Processors.Login(ctx, payload, seq, writer, session.AppVersion)
			if err == nil && phone != 0 {
				session.UserPhone = &phone
				session.UserID = &uid
				session.HashedToken = hToken
				s.finishAuth(ctx, conn, phone, uid)
			} else {
				if err != nil {
					s.Logger.Printf("[TCP %s] Login error: %v", addr, err)
				}
				
			}
		}

	case common.Logout:
		_ = s.Processors.Logout(ctx, seq, writer, session.HashedToken)
		return false
		//goto cleanup

	case common.Ping:
		var uid int64
		if session.UserID != nil {
			uid = *session.UserID
		}
		_ = s.Processors.Ping(ctx, payload, seq, writer, uid)

	case common.Log:
		_ = s.Processors.Log(ctx, payload, seq, writer)

	case common.AssetsUpdate:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.AssetsUpdate(ctx, payload, seq, writer)
		})
	case common.AssetsGet:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.AssetsGet(ctx, payload, seq, writer)
		})
	case common.AssetsGetByIDs:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.AssetsGetByIDs(ctx, payload, seq, writer)
		})
	case common.AssetsAdd:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.AssetsAdd(ctx, payload, seq, writer)
		})
	case common.AssetsRemove:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.AssetsRemove(ctx, payload, seq, writer)
		})
	case common.AssetsMove:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.AssetsMove(ctx, payload, seq, writer)
		})
	case common.AssetsListModify:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.AssetsListModify(ctx, payload, seq, writer)
		})
	case common.VideoChatHistory:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.VideoChatHistory(ctx, payload, seq, writer)
		})
	case common.MsgSend:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.MsgSend(ctx, payload, seq, writer, deref(session.UserID)) 
		})
	case common.MsgEdit:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.MsgEdit(ctx, payload, seq, writer, deref(session.UserID)) 
		})
	case common.MsgDelete:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.MsgDelete(ctx, payload, seq, writer, deref(session.UserID)) 
		})
	case common.FoldersGet:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.FoldersGet(ctx, payload, seq, writer, *session.UserPhone)
		})
	case common.FoldersUpdate:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.FoldersUpdate(ctx, payload, seq, writer, *session.UserPhone)
		})
	case common.SessionsInfo:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.SessionsInfo(ctx, payload, seq, writer, *session.UserPhone, session.HashedToken)
		})
	case common.ChatInfo:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ChatInfo(ctx, payload, seq, writer, deref(session.UserID))
		})
	case common.ChatHistory:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ChatHistory(ctx, payload, seq, writer, deref(session.UserID))
		})
	case common.ContactInfoByPhone:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ContactInfoByPhone(ctx, payload, seq, writer, deref(session.UserID))
		})
	case common.OKToken:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.OKToken(ctx, payload, seq, writer)
		})
	case common.MsgTyping:
		_ = authRequired(ctx, session.UserPhone, func() error {
			packet, err := s.Processors.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.MsgTyping, nil)
	    	if err == nil {
		        return writer.Send(packet)
		    }
		    return err
			//return s.Processors.MsgTyping(ctx, payload, seq, writer, deref(session.UserID))
		})
	case common.ContactInfo:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ContactInfo(ctx, payload, seq, writer, deref(session.UserID))
		})
	case common.ContactList:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ContactList(ctx, payload, seq, writer, deref(session.UserID))
		})
	case common.ComplainReasonsGet:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ComplainReasonsGet(ctx, payload, seq, writer)
		})
	case common.Profile:
		_ = s.Processors.Profile(ctx, payload, seq, writer, deref(session.UserID))
	case common.ChatSubscribe:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ChatSubscribe(ctx, payload, seq, writer)
		})
	case common.ChatList:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ChatList(ctx, payload, seq, writer, deref(session.UserID))
		})
	case common.ChatOnly:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ChatOnly(ctx, payload, seq, writer, deref(session.UserID))
		})
	case common.ChatActivity:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ChatActivity(ctx, payload, seq, writer, deref(session.UserID))
		})
	case common.Config:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.UpdateConfig(ctx, payload, seq, writer, *session.UserPhone, session.HashedToken)
		})
	case common.ContactUpdate:
		_ = authRequired(ctx, session.UserPhone, func() error {
			err := s.Processors.ContactUpdate(ctx, payload, seq, writer, deref(session.UserID))
			if err != nil {
			    s.Logger.Printf("[TCP %s] ContactUpdate error: %v", addr, err)
			}
			return err
		})
	case common.ContactAddByPhone:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ContactAddByPhone(ctx, payload, seq, writer, deref(session.UserID))
		})
	case common.ContactPresence:
		_ = authRequired(ctx, session.UserPhone, func() error {
			return s.Processors.ContactPresence(ctx, payload, seq, writer)
		})
	case common.MsgGetReactions:
		//s.Logger.Printf("[TCP %s] MSG_GET_REACTIONS from client (ignored)", addr)
	    // Заглушка — пустой ответ
	    response := models.EmptyResponse{}
	    packet, _ := s.Processors.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.MsgGetReactions, response)
	    _ = writer.Send(packet)
	case common.NotifMessage:
	    // Клиент шлёт подтверждение — игнорируем
	    s.Logger.Printf("[TCP %s] NOTIF_MESSAGE from client (ignored)", addr)
	case common.ChatMark:
		// !!! ToDo check this and pass to normal mark
	    _ = authRequired(ctx, session.UserPhone, func() error {
	    	//payload, _ := packet.Payload.(map[string]any)
		    var payloadMap map[string]any
			if err := msgpack.Unmarshal(payload, &payloadMap); err != nil {
				//return s.SendError(ctx, w, int64(seq), common.ChatMark, common.ErrInvalidPayload)
				return err
			}

		    chatID := int64(toInt64(payloadMap["chatId"]))
		    mark := int64(toInt64(payloadMap["mark"]))
		    uid := int64(0)
		    if session.UserID != nil {
		        uid = *session.UserID
		    }

		    // Ответ отправителю
		    respPayload := map[string]any{
		        "mark":    mark,
		        "unread":  0,
		        "success": true,
		    }
		    
		    pkt, err := s.Processors.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ChatMark, respPayload)
		    if err == nil {
		        err = writer.Send(pkt)
		    }
		    
		    // Рассылка NOTIF_READ (130) другим участникам чата
		    if chatID != 0 && uid != 0 {
		        participants, err := s.API.Tools.GetChatParticipants(ctx, s.DBPool, chatID)
		        if err == nil {
		            for _, p := range participants {
		                if p == uid {
		                    continue
		                }
		                _ = s.Processors.Event(ctx, p, map[string]any{
		                    "eventType": "read",
		                    "chatId":    chatID,
		                    "userId":    uid,
		                    "mark":      mark,
		                })
		            }
		        }
		    }
		    return err
	    })
	    
	case common.MsgDelivery:
	    _ = authRequired(ctx, session.UserPhone, func() error {
			// Заглушка
		    pk, err := s.Processors.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.MsgDelivery, nil)
		    if err == nil {
		        _ = writer.Send(pk)
		    }
		    return err
		})


	default:
		s.Logger.Printf("[TCP %s] unknown opcode %s(%d)", addr, common.OpcodeName(opcode), opcode)
	}

	return true
}

// --- Хелперы ---

func remoteIP(conn net.Conn) string {
	if addr, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		return addr.IP.String()
	}
	return conn.RemoteAddr().String()
}

func remotePort(conn net.Conn) int {
	if addr, ok := conn.RemoteAddr().(*net.TCPAddr); ok {
		return addr.Port
	}
	return 0
}

func deref(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// authRequired — выполнить действие только если session.UserPhone != nil.
func authRequired(ctx context.Context, phone *int64, fn func() error) error {
	if phone == nil {
		return nil
	}
	return fn()
}

// ConnWriter — адаптер net.Conn → classes.PacketWriter.
type ConnWriter struct {
	Conn net.Conn
}

func (w *ConnWriter) Send(packet []byte) error {
	_, err := w.Conn.Write(packet)
	return err
}

// Close — опционально, если нужно закрыть соединение.
func (w *ConnWriter) Close() error {
	return w.Conn.Close()
}

// finishAuth — зарегистрировать сессию в clients.
func (s *OnemeMobile) finishAuth(ctx context.Context, conn net.Conn, phone, id int64) {
	s.API.Sessions.AddConn(id, phone, &common.ClientConn{
		Writer:   &ConnWriter{Conn: conn},
		IP:       remoteIP(conn),
		Port:     remotePort(conn),
		Protocol: "oneme",
	})
	s.broadcastPresence(ctx, id, true)
}

// endSession — удалить соединение, обновить last_seen.
func (s *OnemeMobile) endSession(ctx context.Context, id int64, ip string, port int) {
	last := s.API.Sessions.RemoveConn(id, ip, port)
	if !last {
		return
	}

	now := time.Now().Unix()
	_, _ = s.DBPool.Exec(ctx,
		"UPDATE users SET lastseen = $1 WHERE id = $2",
		fmt.Sprintf("%d", now), id)

	s.broadcastPresence(ctx, id, false)
}

// broadcastPresence — рассылка presence всем, у кого userId в контактах.
func (s *OnemeMobile) broadcastPresence(ctx context.Context, userID int64, online bool) {
	now := time.Now().Unix()
	nowMs := time.Now().UnixMilli()

	var presenceData map[string]any
	if online {
		presenceData = map[string]any{
			"on":     "ON",
			"seen":   now,
			"status": 1,
		}
	} else {
		presenceData = map[string]any{"seen": now}
	}

	rows, err := s.DBPool.Query(ctx,
		"SELECT owner_id FROM contacts WHERE contact_id = $1", userID)
	if err != nil {
		s.Logger.Printf("query contact owners: %v", err)
		return
	}
	defer rows.Close()

	var owners []int64
	for rows.Next() {
		var owner int64
		if err := rows.Scan(&owner); err != nil {
			continue
		}
		owners = append(owners, owner)
	}

	for _, ownerID := range owners {
		if s.API.Sessions.IsOnline(ownerID) {
			_ = s.Processors.Event(ctx, ownerID, map[string]any{
				"eventType": "presence",
				"userId":    userID,
				"presence":  presenceData,
				"time":      nowMs,
			})
		}
	}
}


// Пул для разжатых данных максимального размера (например, 1 МБ)
var decompressPool = sync.Pool{
	New: func() any {
		b := make([]byte, 1024*1024) // 1 MB
		return &b
	},
}

// decompressLZ4 теперь возвращает декомпрессированные байты и функцию для их возврата в пул.
func decompressLZ4(data []byte) (decompressed []byte, release func(), err error) {
	// Берем буфер на 1МБ из пула
	bufPtr := decompressPool.Get().(*[]byte)
	dst := *bufPtr

	// Разжимаем блок
	n, err := lz4.UncompressBlock(data, dst)
	if err != nil {
		decompressPool.Put(bufPtr) // Если ошибка, сразу возвращаем буфер
		return nil, nil, err
	}

	// Формируем функцию возврата памяти в пул
	releaseFunc := func() {
		decompressPool.Put(bufPtr)
	}

	// Возвращаем срез строго до длины n и коллбэк для очистки
	return dst[:n], releaseFunc, nil
}

// PrettyJSON — красивое представление любого значения для логов.
func PrettyJSON(v any) string {
	if v == nil {
		return "<nil>"
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Sprintf("%v (json error: %v)", v, err)
	}
	return string(b)
}

// ShortJSON — то же, но без отступов (для однострочного лога).
func ShortJSON(v any) string {
	if v == nil {
		return "<nil>"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v (json error: %v)", v, err)
	}
	return string(b)
}

func DebugMsgPayload(msgpackBytes []byte) {
	fmt.Printf("\n")
	remainingBytes, err := msgp.UnmarshalAsJSON(os.Stdout, msgpackBytes)
	if err != nil { fmt.Printf("Error debug:%v", err) }
	if len(remainingBytes) > 0 {
		fmt.Printf("\nWarning: %d bytes left unread", len(remainingBytes))
	}
	fmt.Printf("\n")
}

// DebugPayload — для логов.
func DebugPayload(v any) string {
	if v == nil {
		return "<nil>"
	}

	switch x := v.(type) {
	case map[string]any:
		var sb strings.Builder
		sb.WriteString("{")
		first := true
		for k, val := range x {
			if !first {
				sb.WriteString(", ")
			}
			first = false
			sb.WriteString(fmt.Sprintf("%s: %s", k, DebugPayload(val)))
		}
		sb.WriteString("}")
		return sb.String()
	case []any:
		parts := make([]string, len(x))
		for i, val := range x {
			parts[i] = DebugPayload(val)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case []byte:
		return fmt.Sprintf("<bytes:%d> %v", len(x), x)
	case string:
		return fmt.Sprintf("%q", x)
	default:
		return fmt.Sprintf("%v", x)
	}
}




