package oneme

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"net/http"
	"net"
	"sync"
	"time"
	"fmt"


	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/oneme/processors"
)

// OnemeWSParams — параметры конструктора.
type OnemeWSParams struct {
	Host        string
	Port        int
	TLSConfig   *tls.Config
	DBPool      *pgxpool.Pool
	API         *api.API
	TelegramBot TelegramBotSender
}

// OnemeWS — WebSocket-сервер для веб-клиентов.
type OnemeWS struct {
	Host      string
	Port      int
	TLSConfig *tls.Config
	DBPool    *pgxpool.Pool
	API       *api.API

	Proto      *common.WebProto
	Processors *processors.Processors
	Opcodes    *common.Opcodes

	AuthLimiter *common.RateLimiter

	ReadTimeout time.Duration
	MaxReadSize int

	Logger *log.Logger

	mu       sync.RWMutex
	server   *http.Server
	upgrader websocket.Upgrader
}

func NewOnemeWS(p OnemeWSParams) *OnemeWS {
	ws := &OnemeWS{
		Host:      p.Host,
		Port:      p.Port,
		TLSConfig: p.TLSConfig,
		DBPool:    p.DBPool,
		API:       p.API,

		Proto:      common.NewWebProto(),
		Opcodes:    common.NewOpcodes(),
		Processors: processors.New(p.DBPool, p.API, p.TelegramBot, "web"),
		
		AuthLimiter: common.NewRateLimiter(5, 60),

		ReadTimeout: 45 * time.Second,
		MaxReadSize: 65536,

		Logger: log.Default(),
	}

	// WebSocket upgrader — аналог websockets.serve(...).
	ws.upgrader = websocket.Upgrader{
		ReadBufferSize:  65536,
		WriteBufferSize: 65536,
		CheckOrigin: func(r *http.Request) bool {
			// Если origins заданы — проверяем; иначе разрешаем всё.
			if len(p.API.Origins) == 0 {
				return true
			}
			origin := r.Header.Get("Origin")
			for _, allowed := range p.API.Origins {
				if origin == allowed {
					return true
				}
			}
			return false
		},
	}

	return ws
}

// Start — запуск WS-сервера.
func (s *OnemeWS) Start(ctx context.Context) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleHTTP)

	s.mu.Lock()
	s.server = &http.Server{
		Addr:      fmt.Sprintf("%s:%d", s.Host, s.Port),
		Handler:   mux,
		TLSConfig: s.TLSConfig,
	}
	s.mu.Unlock()

	// Graceful shutdown по ctx.Done()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.server.Shutdown(shutdownCtx)
	}()

	s.Logger.Printf("WebSocket server started on port %d", s.Port)

	var err error
	if s.TLSConfig != nil {
		err = s.server.ListenAndServeTLS("", "") // cert/key в TLSConfig
	} else {
		err = s.server.ListenAndServe()
	}

	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Stop — graceful shutdown.
func (s *OnemeWS) Stop(ctx context.Context) error {
	s.mu.RLock()
	srv := s.server
	s.mu.RUnlock()
	if srv == nil {
		return nil
	}
	return srv.Shutdown(ctx)
}

// handleHTTP — входная точка HTTP (апгрейд в WS).
func (s *OnemeWS) handleHTTP(w http.ResponseWriter, r *http.Request) {
	remoteIP := common.ClientIP(r, s.API.TrustProxy)
	if host, _, err := net.SplitHostPort(remoteIP); err == nil {
		remoteIP = host
	}

	if !s.API.IPFilter.Allowed(remoteIP) {
		//s.Logger.Printf("WS connection from %s REJECTED by IP filter", remoteIP)
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		s.Logger.Printf("upgrade error from %s: %v", r.RemoteAddr, err)
		return
	}
	defer conn.Close()

	s.Logger.Printf("WS connection from %s accepted", remoteIP)

	s.HandleClient(r.Context(), conn, r.RemoteAddr)
}

// WSWriter — адаптер *websocket.Conn → common.PacketWriter.
type WSWriter struct {
	Conn *websocket.Conn
	mu   sync.Mutex
}

func (w *WSWriter) Send(packet []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Conn.WriteMessage(websocket.TextMessage, packet)
}

// HandleClient — обработка одного WS-подключения.
func (s *OnemeWS) HandleClient(ctx context.Context, conn *websocket.Conn, remoteAddr string) {
	host, portStr, _ := net.SplitHostPort(remoteAddr)
	port := 0
	fmt.Sscanf(portStr, "%d", &port)

	s.Logger.Printf("Working with WS client %s", remoteAddr)

	var (
		deviceType, deviceName, appVersion string
		userPhone                          *int64
		userID                             *int64
		hashedToken                        string
	)

	writer := &WSWriter{Conn: conn}

	// Set read limit — аналог max_read_size
	conn.SetReadLimit(int64(s.MaxReadSize))

	for {
		// Set read deadline — аналог read_timeout
		_ = conn.SetReadDeadline(time.Now().Add(s.ReadTimeout))

		msgType, message, err := conn.ReadMessage()
		if err != nil {
			if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				s.Logger.Printf("WS client %s closed", remoteAddr)
			} else if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				s.Logger.Printf("WS timeout for %s", remoteAddr)
			} else {
				s.Logger.Printf("WS read error from %s: %v", remoteAddr, err)
			}
			break
		}

		// Проверяем размер
		if len(message) > s.MaxReadSize {
			s.Logger.Printf("WS packet from %s exceeds limit (%d bytes)", remoteAddr, len(message))
			break
		}

		// WebProto ожидает текст — если пришёл binary, обрабатываем как текст
		_ = msgType

		packet, err := s.Proto.UnpackPacket(message)
		if err != nil {
			s.Logger.Printf("invalid WS packet from %s: %v", remoteAddr, err)
			continue
		}

		opcode := packet.Opcode
		seq := packet.Seq
		payload, _ := packet.Payload.(map[string]any)

		s.Logger.Printf("[WS %s] ← %s(%d) seq=%d", remoteAddr, common.OpcodeName(opcode), opcode, seq)

		// Диспетчеризация — идентична socket.go
		switch opcode {
		case common.SessionInit:
			dt, dn, av, err := s.Processors.SessionInit(ctx, payload, seq, writer)
			if err == nil {
				deviceType, deviceName, appVersion = dt, dn, av
			}

		case common.AuthRequest:
			if !s.AuthLimiter.IsAllowed(host) {
				s.Logger.Printf("[WS LIMITER AUTH_REQUEST %s] reject", remoteAddr)
				_ = s.Processors.SendError(ctx, writer, int64(seq), common.AuthRequest, common.ErrRateLimited)
			} else {
				_ = s.Processors.AuthRequest(ctx, payload, seq, writer)
			}

		case common.Auth:
			if !s.AuthLimiter.IsAllowed(host) {
				s.Logger.Printf("[WS LIMITER AUTH %s] reject", remoteAddr)
				_ = s.Processors.SendError(ctx, writer, int64(seq), common.Auth, common.ErrRateLimited)
			} else {
				_ = s.Processors.Auth(ctx, payload, seq, writer, deviceType, deviceName, appVersion, host)
			}

		case common.AuthConfirm:
			if !s.AuthLimiter.IsAllowed(host) {
				s.Logger.Printf("[WS LIMITER AUTH_CONFIRM %s] reject", remoteAddr)
				_ = s.Processors.SendError(ctx, writer, int64(seq), common.AuthConfirm, common.ErrRateLimited)
			} else if payload != nil && payload["tokenType"] == "REGISTER" {
				_ = s.Processors.AuthConfirm(ctx, payload, seq, writer, deviceType, deviceName, appVersion, host)
			} else {
				s.Logger.Printf("[WS AUTH_CONFIRM UNKNOWN TOKEN %s]: %v", remoteAddr, payload)
			}

		case common.Login:
			if !s.AuthLimiter.IsAllowed(host) {
				s.Logger.Printf("[WS LIMITER LOGIN %s] reject", remoteAddr)
				_ = s.Processors.SendError(ctx, writer, int64(seq), common.Login, common.ErrRateLimited)
			} else {
				phone, uid, hToken, err := s.Processors.Login(ctx, payload, seq, writer, appVersion)
				if err == nil && phone != 0 {
					userPhone = &phone
					userID = &uid
					hashedToken = hToken
					s.finishAuth(ctx, conn, host, port, phone, uid)
				}
			}

		case common.Logout:
			_ = s.Processors.Logout(ctx, seq, writer, hashedToken)
			goto cleanup

		case common.Ping:
			var uid int64
			if userID != nil {
				uid = *userID
			}
			_ = s.Processors.Ping(ctx, payload, seq, writer, uid)

		case common.Log:
			_ = s.Processors.Log(ctx, payload, seq, writer)

		case common.AssetsUpdate:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.AssetsUpdate(ctx, payload, seq, writer)
			})
		case common.AssetsGet:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.AssetsGet(ctx, payload, seq, writer)
			})
		case common.AssetsGetByIDs:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.AssetsGetByIDs(ctx, payload, seq, writer)
			})
		case common.AssetsAdd:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.AssetsAdd(ctx, payload, seq, writer)
			})
		case common.AssetsRemove:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.AssetsRemove(ctx, payload, seq, writer)
			})
		case common.AssetsMove:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.AssetsMove(ctx, payload, seq, writer)
			})
		case common.AssetsListModify:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.AssetsListModify(ctx, payload, seq, writer)
			})
		case common.VideoChatHistory:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.VideoChatHistory(ctx, payload, seq, writer)
			})
		case common.MsgSend:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.MsgSend(ctx, payload, seq, writer, deref(userID))
			})
		case common.MsgEdit:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.MsgEdit(ctx, payload, seq, writer, deref(userID))
			})
		case common.MsgDelete:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.MsgDelete(ctx, payload, seq, writer, deref(userID))
			})
		case common.FoldersGet:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.FoldersGet(ctx, payload, seq, writer, *userPhone)
			})
		case common.FoldersUpdate:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.FoldersUpdate(ctx, payload, seq, writer, *userPhone)
			})
		case common.SessionsInfo:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.SessionsInfo(ctx, payload, seq, writer, *userPhone, hashedToken)
			})
		case common.ChatInfo:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ChatInfo(ctx, payload, seq, writer, deref(userID))
			})
		case common.ChatHistory:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ChatHistory(ctx, payload, seq, writer, deref(userID))
			})
		case common.ContactInfoByPhone:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ContactInfoByPhone(ctx, payload, seq, writer, deref(userID))
			})
		case common.OKToken:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.OKToken(ctx, payload, seq, writer)
			})
		case common.MsgTyping:
			_ = authRequired(ctx, userPhone, func() error {
				packet, err := s.Processors.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.MsgTyping, nil)
		    	if err == nil {
			        return writer.Send(packet)
			    }
			    return err
				//return s.Processors.MsgTyping(ctx, payload, seq, writer, deref(userID))
			})
		case common.ContactInfo:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ContactInfo(ctx, payload, seq, writer, deref(userID))
			})
		case common.ContactList:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ContactList(ctx, payload, seq, writer, deref(userID))
			})
		case common.ComplainReasonsGet:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ComplainReasonsGet(ctx, payload, seq, writer)
			})
		case common.Profile:
			_ = s.Processors.Profile(ctx, payload, seq, writer, deref(userID))
		case common.ChatSubscribe:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ChatSubscribe(ctx, payload, seq, writer)
			})
		case common.ChatList:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ChatList(ctx, payload, seq, writer, deref(userID))
			})
		case common.ChatOnly:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ChatOnly(ctx, payload, seq, writer, deref(userID))
			})
		case common.ChatActivity:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ChatActivity(ctx, payload, seq, writer, deref(userID))
			})
		case common.Config:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.UpdateConfig(ctx, payload, seq, writer, *userPhone, hashedToken)
			})
		case common.ContactUpdate:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ContactUpdate(ctx, payload, seq, writer, deref(userID))
			})
		case common.ContactAddByPhone:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ContactAddByPhone(ctx, payload, seq, writer, deref(userID))
			})
		case common.ContactPresence:
			_ = authRequired(ctx, userPhone, func() error {
				return s.Processors.ContactPresence(ctx, payload, seq, writer)
			})
		case common.MsgGetReactions:
		    _ = authRequired(ctx, userPhone, func() error {
		    	// Заглушка — пустой ответ
			    respPayload := map[string]any{}
			    packet, err := s.Processors.Proto.PackPacket(
			        common.WebProtoVer, common.CmdOK, seq, common.MsgGetReactions, respPayload)
			    if err == nil {
			        _ = writer.Send(packet)
			    }
			    return err
		    })
		case common.NotifMessage:
		    // Клиент шлёт подтверждение — игнорируем
		    s.Logger.Printf("[WS %s] NOTIF_MESSAGE from client (ignored)", remoteAddr)
		case common.ChatMark:
		    _ = authRequired(ctx, userPhone, func() error {
		    	payload, _ := packet.Payload.(map[string]any)
			    chatID := int64(toInt64(payload["chatId"]))
			    mark := int64(toInt64(payload["mark"]))
			    uid := int64(0)
			    if userID != nil {
			        uid = *userID
			    }

			    // Ответ отправителю
			    respPayload := map[string]any{
			        "mark":    mark,
			        "unread":  0,
			        "success": true,
			    }
			    pkt, err := s.Processors.Proto.PackPacket(
			        common.WebProtoVer, common.CmdOK, seq, common.ChatMark, respPayload)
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
			_ = authRequired(ctx, userPhone, func() error {
				// Заглушка
			    pk, err := s.Processors.Proto.PackPacket(
			        common.WebProtoVer, common.CmdOK, seq, common.MsgDelivery, nil)
			    if err == nil {
			        _ = writer.Send(pk)
			    }
			    return err
			})
		    
		default:
			s.Logger.Printf("[WS %s] unknown opcode %s(%d)", remoteAddr, common.OpcodeName(opcode), opcode)
			
		}
	}

cleanup:
	if userPhone != nil && userID != nil {
		s.endSession(ctx, *userID, host, port)
	}

	s.Logger.Printf("stopped working with WS client %s", remoteAddr)
}

func (s *OnemeWS) finishAuth(ctx context.Context, conn *websocket.Conn, host string, port int, phone, id int64) {
	s.API.Sessions.AddConn(id, phone, &common.ClientConn{
		Writer:   &WSWriter{Conn: conn},
		IP:       host,
		Port:     port,
		Protocol: "oneme",
		Type:     "web",
	})
	s.broadcastPresence(ctx, id, true)
}

func (s *OnemeWS) endSession(ctx context.Context, id int64, host string, port int) {
	last := s.API.Sessions.RemoveConn(id, host, port)
	if !last {
		return
	}

	now := time.Now().Unix()
	_, _ = s.DBPool.Exec(ctx,
		"UPDATE users SET lastseen = $1 WHERE id = $2",
		fmt.Sprintf("%d", now), id)

	s.broadcastPresence(ctx, id, false)
}

func (s *OnemeWS) broadcastPresence(ctx context.Context, userID int64, online bool) {
	now := time.Now().Unix()
	nowMs := time.Now().UnixMilli()

	var presenceData map[string]any
	if online {
		presenceData = map[string]any{"on": "ON", "seen": now, "status": 1}
	} else {
		presenceData = map[string]any{"seen": now}
	}

	rows, err := s.DBPool.Query(ctx,
		"SELECT owner_id FROM contacts WHERE contact_id = $1", userID)
	if err != nil {
		return
	}
	defer rows.Close()

	for rows.Next() {
		var ownerID int64
		if err := rows.Scan(&ownerID); err != nil {
			continue
		}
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