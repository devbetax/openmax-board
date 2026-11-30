package common

import (
	"encoding/binary"
	"encoding/hex"
	"github.com/goccy/go-json"
	"errors"
	"bytes"
	"fmt"
	"log"
	"strings"
	"slices"
	"os"
	
	"github.com/pierrec/lz4/v4"
	"github.com/vmihailenco/msgpack/v5"
	"github.com/tinylib/msgp/msgp"

	"github.com/openmax-board/internal/oneme/models"
)

// MobileProto — бинарный протокол для мобильных клиентов.
type MobileProto struct {
	Logger *log.Logger
}

func NewMobileProto() *MobileProto {
	return &MobileProto{Logger: log.Default()}
}

const (
	// Лимиты (заглушки, как в оригинале)
	MaxPayloadSize      = 1048576 // 1 MB
	MaxDecompressedSize = 1048576 // 1 MB
	HeaderSize          = 10      // 1+1+2+2+4

	// Константы протокола
	CmdOK        = 1
	CmdNOF     	 = 2
	CmdERR     	 = 3
	ProtoVer   	 = 10 
)

// Packet — распакованный пакет.
type Packet struct {
	Ver     uint8
	Cmd     uint8
	Seq     uint16
	Opcode  uint16
	Payload any
}

// Отладка - логирование по опкодам
var numbers = []uint16{/*1,*//*49, 48, 53, 61, 92 */ /*19, *//*128, 140, 142 ,64, 49, 64, 66, 67, 49, 128, 142*/}
var numbersHex = []uint16{/*, 64, 66, 67, 49, 128, 142*/}
var verbose = false

// Вспомогательные методы для совместимости с BaseProcessor
func (p *MobileProto) CmdErr() uint16 { return CmdERR }

// UnpackPacket — аналог unpack_packet.
// Возвращает (*Packet, error). Ошибки типизированы.
func (p *MobileProto) UnpackPacket(data []byte) (*Packet, error) {
	if len(data) < HeaderSize {
		return nil, fmt.Errorf("packet too small: %d bytes", len(data)) //errors.New("packet too small")
	}

	// Заголовок (big-endian)
	ver := data[0]
	cmd := data[1]
	seq := binary.BigEndian.Uint16(data[2:4])
	opcode := binary.BigEndian.Uint16(data[4:6])
	packedLen := binary.BigEndian.Uint32(data[6:10])

	// Флаг сжатия — старший байт
	compFlag := uint8(packedLen >> 24)

	// Длина payload — младшие 3 байта
	payloadLength := packedLen & 0xFFFFFF

	if payloadLength > MaxPayloadSize {
		return nil, fmt.Errorf("payload too large: %d B (limit %d)", payloadLength, MaxPayloadSize)
	}

	if uint32(len(data)) < HeaderSize+payloadLength {
		return nil, fmt.Errorf("incomplete packet: need %d B, got %d", HeaderSize+payloadLength, len(data))
	}

	payloadBytes := data[HeaderSize : HeaderSize+payloadLength]

	var payload any

	if len(payloadBytes) > 0 {
		// Декомпрессия LZ4 при необходимости
		if compFlag != 0 {
			decompressed, err := decompressLZ4(payloadBytes)
			if err != nil {
				return nil, fmt.Errorf("lz4 decompress: %w", err)
			}
			payloadBytes = decompressed
		}
		payload = payloadBytes
	} else {
		return nil, fmt.Errorf("empty payload opcode=%s(%d)", OpcodeName(opcode), opcode)
	}

	if slices.Contains(numbers, opcode) {
		log.Printf("[RECV] %s(%d):", OpcodeName(opcode), opcode)
		DebugMsgPayload(payload.([]byte))
		if slices.Contains(numbersHex, opcode) {
			log.Printf("[RECV] %s(%d) HEX:\n%s", OpcodeName(opcode), opcode, hex.Dump(payloadBytes))
			if verbose {
				log.Printf("[RECV] %s(%d) BYTES(%d): %s", OpcodeName(opcode), opcode, len(payloadBytes), hex.EncodeToString(payloadBytes))
			}
		}
	}
	//p.Logger.Printf("[RECV] opcode=%s(%d) cmd=%d seq=%d ver=%d comp_flag=%d payload_len=%d", OpcodeName(opcode), opcode, cmd, seq, ver, compFlag, payloadLength)
	
	return &Packet{
		Ver:     ver,
		Cmd:     cmd,
		Seq:     seq,
		Opcode:  opcode,
		Payload: payload,
	}, nil
}

// PackPacket — аналог pack_packet.
func (p *MobileProto) PackPacket(ver, cmd uint8, seq, opcode uint16, payload any) ([]byte, error) {
	
	// Принудительно выставляем или убираем сжатия для определенных opcode
	compressed := true
	
	var payloadBytes []byte

	if _, ok := payload.([]byte); ok {
		payloadBytes = payload.([]byte) // Упаковка msgpack static
	} else {
		bts, err := WriteAnyPayload(opcode, payload)
		if err == nil {
			payloadBytes = bts // Упаковка msgpack dynamic
		} else {
			// Упаковка msgpack standart (fallback)
			p.Logger.Printf("[PACK QUICK ERROR] opcode=%s(%d) %v\n", OpcodeName(opcode), opcode, err)
			
			var bufPayload bytes.Buffer
			encoder := msgpack.NewEncoder(&bufPayload)
			encoder.SetCustomStructTag("msg")

			err := encoder.Encode(&payload)
			if err != nil {
				return nil, fmt.Errorf("msgpack pack: %w", err)
			}
			payloadBytes = bufPayload.Bytes()
		}
	}

	// Попытка LZ4-сжатия
	finalPayload := payloadBytes
	var compFlag uint8
	if !compressed {
		compFlag = 0 // не используем сжатие
	} else {
		compressed := make([]byte, lz4.CompressBlockBound(len(payloadBytes)))
		var compressor lz4.Compressor
		n, err := compressor.CompressBlock(payloadBytes, compressed)
		if err == nil && n > 0 && n < len(payloadBytes) {
			// Сжатие выгодно
			finalPayload = compressed[:n]
			compFlag = 2 // как в оригинале
		}
		// Если err != nil или n == 0 — сжатие не удалось, используем исходные данные
	}

	// Собираем заголовок
	buf := make([]byte, HeaderSize+len(finalPayload))
	buf[0] = ver
	buf[1] = cmd
	binary.BigEndian.PutUint16(buf[2:4], seq)
	binary.BigEndian.PutUint16(buf[4:6], opcode)

	packedLen := (uint32(compFlag) << 24) | (uint32(len(finalPayload)) & 0xFFFFFF)
	binary.BigEndian.PutUint32(buf[6:10], packedLen)

	copy(buf[10:], finalPayload)

	if slices.Contains(numbers, opcode) {
		if  _, ok := payload.([]byte); !ok {
			//log.Printf("[SEND] %s(%d): %s", OpcodeName(opcode), opcode, ShortJSON(payload))
			log.Printf("[SEND JSON] %s(%d):", OpcodeName(opcode), opcode)
			DebugMsgPayload(payloadBytes)
		} else {
			log.Printf("[SEND] %s(%d) HEX:\n%s", OpcodeName(opcode), opcode, hex.Dump(payloadBytes))
			if verbose {
				log.Printf("[SEND] %s(%d) BYTES(%d): %s", len(payloadBytes), hex.EncodeToString(payloadBytes))
			}
		}
	}
	//p.Logger.Printf("[SEND] opcode=%s(%d) cmd=%d seq=%d ver=%d comp_flag=%d payload_len=%d total_len=%d", OpcodeName(opcode), opcode, cmd, seq, ver, compFlag, len(finalPayload), len(buf))
	
	return buf, nil
}

// Быстрая сериализации элементов
// для заглушек используем payload=[]byte{0x80}
// Для стандартной сериализации пропускаем opcode == 0,xxx
func WriteAnyPayload(opcode uint16, payload any) ([]byte, error) {
	var buf bytes.Buffer
	writer := msgp.NewWriter(&buf)
	var err error
	if opcode == 0/* || opcode == 19*/ {
		err = errors.New(fmt.Sprintf("use slow serialization(%d): %T", opcode, payload))
	} else if  _, ok := payload.([]byte); ok {
		err = WriteRawDynamic(writer, payload.([]byte)) 
	} else {
		err = WriteAny(writer, payload)
	}
	writer.Flush() // Обязательно сбрасываем буфер
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Универсальная функция быстрой записи элемента в поток
func WriteAny(w *msgp.Writer, val any) error {
	switch v := val.(type) {

	// SUPER FAST: Подготовленные структуры
	case models.EmptyResponse:
		return WriteRawDynamic(w, []byte{0x80})

	case models.ChatOnlyPayloadModel:
		return v.EncodeMsg(w) 
	case models.ChatActivityPayloadModel:
		return v.EncodeMsg(w) 
	case models.ChatListPayloadModel:
		return v.EncodeMsg(w) 
	case models.AssetsUpdateResponse:
		return v.EncodeMsg(w) 
	case models.AssetsUpdateSection:
		return v.EncodeMsg(w) 
	case models.ChatResponse:
		return v.EncodeMsg(w) 
	case models.ChatOnlyResponse:
		return v.EncodeMsg(w) 
	case models.ChatListResponse:
		return v.EncodeMsg(w) 
	case models.LoginResponse:
		return v.EncodeMsg(w) 
	case models.ConfigResponse:
		return v.EncodeMsg(w) 
	case models.UserAgentModel:
		return v.EncodeMsg(w) 
	case models.HelloPayloadModel:
		return v.EncodeMsg(w)
	case models.RequestCodePayloadModel:
		return v.EncodeMsg(w)
	case models.VerifyCodePayloadModel:
		return v.EncodeMsg(w)
	case models.LoginPayloadModel:
		return v.EncodeMsg(w)
	case models.PingPayloadModel:
		return v.EncodeMsg(w)
	case models.AssetsPayloadModel:
		return v.EncodeMsg(w)
	case models.AssetsGetPayloadModel:
		return v.EncodeMsg(w)
	case models.AssetsGetByIDsPayloadModel:
		return v.EncodeMsg(w)
	case models.AssetsAddPayloadModel:
		return v.EncodeMsg(w)
	case models.AssetsRemovePayloadModel:
		return v.EncodeMsg(w)
	case models.AssetsMovePayloadModel:
		return v.EncodeMsg(w)
	case models.AssetsListModifyPayloadModel:
		return v.EncodeMsg(w)
	case models.GetCallHistoryPayloadModel:
		return v.EncodeMsg(w)
	case models.MessageModel:
		return v.EncodeMsg(w)
	case models.SendMessageMessagePayloadModel:
		return v.EncodeMsg(w)
	case models.SendMessagePayloadModel:
		return v.EncodeMsg(w)
	case models.EditMessagePayloadModel:
		return v.EncodeMsg(w)
	case models.DeleteMessagePayloadModel:
		return v.EncodeMsg(w)
	case models.SyncFoldersPayloadModel:
		return v.EncodeMsg(w)
	case models.CreateFolderPayloadModel:
		return v.EncodeMsg(w)
	case models.ChatInfoPayloadModel:
		return v.EncodeMsg(w)
	case models.SearchByPhonePayloadModel:
		return v.EncodeMsg(w)
	case models.GetCallTokenPayloadModel:
		return v.EncodeMsg(w)
	case models.TypingPayloadModel:
		return v.EncodeMsg(w)
	case models.SearchUsersPayloadModel:
		return v.EncodeMsg(w)
	case models.ComplainReasonsGetPayloadModel:
		return v.EncodeMsg(w)
	case models.UpdateProfilePayloadModel:
		return v.EncodeMsg(w)
	case models.AuthConfirmRegisterPayloadModel:
		return v.EncodeMsg(w)
	case models.ChatHistoryPayloadModel:
		return v.EncodeMsg(w)
	case models.ChatSubscribePayloadModel:
		return v.EncodeMsg(w)
	case models.ContactListPayloadModel:
		return v.EncodeMsg(w)
	case models.ContactPresencePayloadModel:
		return v.EncodeMsg(w)
	case models.ContactAddByPhonePayloadModel:
		return v.EncodeMsg(w)
	case models.ContactUpdatePayloadModel:
		return v.EncodeMsg(w)
	case models.NotifBannersPayloadModel:
		return v.EncodeMsg(w)
	case models.MessageWire:
		return v.EncodeMsg(w)
	case models.MessageWireSend:
		return v.EncodeMsg(w)
	case models.MessageWireEdit:
		return v.EncodeMsg(w)
	case models.MsgSendResponse:
		return v.EncodeMsg(w)
	case models.MsgEditResponse:
		return v.EncodeMsg(w)
	case models.MsgDeleteResponse:
		return v.EncodeMsg(w)
	case models.ChatHistoryResponse:
		return v.EncodeMsg(w)
	case models.NotifMessageEvent:
		return v.EncodeMsg(w)
	case models.NotifMessageEditEvent:
		return v.EncodeMsg(w)
	case models.NotifMessageDeleteEvent:
		return v.EncodeMsg(w)
	case models.NotifMessageDeleteEventWeb:
		return v.EncodeMsg(w)
	case models.NotifTypingEvent:
		return v.EncodeMsg(w)
	case models.NotifProfileEvent:
		return v.EncodeMsg(w)
	case models.NotifPresenceEvent:
		return v.EncodeMsg(w)
	case models.NotifMarkEvent:
		return v.EncodeMsg(w)
	case models.SessionResponse:
		return v.EncodeMsg(w)
	case models.BaseError:
		return v.EncodeMsg(w)
	case models.OnemeConfig:
		return v.EncodeMsg(w)
	
	// QUICK: Если структура сгенерирована через msgp
	case msgp.Encodable:
		return v.EncodeMsg(w)

	// SLOW: ДИНАМИЧЕСКИЙ ПУТЬ
	case []any:
		if err := w.WriteArrayHeader(uint32(len(v))); err != nil {
			return err
		}
		for _, item := range v {
			if err := WriteAny(w, item); err != nil {
				return err
			}
		}
		return nil

	// SLOW: ДИНАМИЧЕСКИЙ ПУТЬ
	case map[string]any:
		if err := w.WriteMapHeader(uint32(len(v))); err != nil {
			return err
		}
		if len(v) == 0 {
			return WriteRawDynamic(w, []byte{0x80})
		}
		for k, item := range v {
			if err := w.WriteString(k); err != nil {
				return err
			}
			if err := WriteAny(w, item); err != nil {
				return err
			}
		}
		return nil

	// SLOW: Карта с нетипизированными ключами map[interface{}]interface{}
	// Именно она чаще всего вызывает ошибку "map keys must be strings"
	case map[any]any:
		if err := w.WriteMapHeader(uint32(len(v))); err != nil {
			return err
		}
		if len(v) == 0 {
			return WriteRawDynamic(w, []byte{0x80})
		}
		for k, item := range v {
			// Принудительно превращаем любой ключ в строку
			strKey := fmt.Sprint(k) 
			if err := w.WriteString(strKey); err != nil {
				return err
			}
			if err := WriteAny(w, item); err != nil {
				return err
			}
		}
		return nil

	// NORMAL: Базовые типы данных
	case string:
		return w.WriteString(v)
	case int:
		return w.WriteInt(v)
	case int32:
		return w.WriteInt32(v)
	case int64:
		return w.WriteInt64(v)
	case float32:
		return w.WriteFloat32(v)
		//return w.WriteInt64(v) // CHECK THIS
	case float64:
		return w.WriteFloat64(v)
		//return w.WriteInt64(v) // CHECK THIS
	case bool:
		return w.WriteBool(v)

	// FAST: Массив строк
	case []string:
		if err := w.WriteArrayHeader(uint32(len(v))); err != nil {
			return err
		}
		for _, item := range v {
			if err := w.WriteString(item); err != nil {
				return err
			}
		}
		return nil

	// FAST: Карта строк (часто встречается в динамических данных)
	case map[string]string:
		if err := w.WriteMapHeader(uint32(len(v))); err != nil {
			return err
		}
		for k, item := range v {
			if err := w.WriteString(k); err != nil {
				return err
			}
			if err := w.WriteString(item); err != nil {
				return err
			}
		}
		return nil

	default:
		// Если тип совсем неизвестен, msgp умеет сериализовать через reflection
		return w.WriteIntf(v)
		// Или сразу возвращаем ошибку
		//return errors.New(fmt.Sprintf("unsupported type: %T", val))
	}
}

// decompressLZ4 — обёртка над lz4 block decompress.
func decompressLZ4(data []byte) ([]byte, error) {
	dst := make([]byte, MaxDecompressedSize)
	n, err := lz4.UncompressBlock(data, dst)
	if err != nil {
		return nil, err
	}
	return dst[:n], nil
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

func WriteRawDynamic(w *msgp.Writer, rawBytes []byte) error {
	// Кастуем в msgp.Raw. Этот тип умеет сам правильно писать себя в msgp.Writer
	raw := msgp.Raw(rawBytes)
	
	// Записывает байты напрямую. На стороне получателя это прочитается 
	// не как массив байтов (bin), а как полноценный внутренний MessagePack-объект
	return raw.EncodeMsg(w) 
}




