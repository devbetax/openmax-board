package common

import (
	"github.com/goccy/go-json"
	"log"
	"errors"
)

// WebProto — JSON-протокол для веба.
type WebProto struct {
	Logger *log.Logger
}

func NewWebProto() *WebProto {
	return &WebProto{Logger: log.Default()}
}

const (
	// Заглушка, как в оригинале
	MaxPacketSize = 65536 // 64 KB
)

// WebPacket — структура пакета.
type WebPacket struct {
	Ver     int    `json:"ver"`
	Cmd     int    `json:"cmd"`
	Seq     int    `json:"seq"`
	Opcode  int    `json:"opcode"`
	Payload any    `json:"payload"`
}

// PackPacket — аналог pack_packet.
// Возвращает ([]byte, error).
func (p *WebProto) PackPacket(ver, cmd uint8, seq, opcode uint16, payload any) ([]byte, error) {
	packet := WebPacket{
		Ver:     int(ver),
		Cmd:     int(cmd),
		Seq:     int(seq),
		Opcode:  int(opcode),
		Payload: payload,
	}

	data, err := json.Marshal(packet)
	if err != nil {
		return nil, err
	}

	p.Logger.Printf("[SEND/WS] opcode=%s(%d) cmd=%d seq=%d ver=%d len=%d",
		OpcodeName(opcode), opcode, cmd, seq, ver, len(data))

	if len(data) < 1024 {
		p.Logger.Printf("[SEND/WS] raw: %s", string(data))
	}
	return data, nil

}

// UnpackPacket — аналог unpack_packet.
// Возвращает (*Packet, error). 
func (p *WebProto) UnpackPacket(data []byte) (*Packet, error) {
	if len(data) > MaxPacketSize {
		return nil, errors.New("packet too large")
	}

	var raw struct {
		Ver    uint8  `json:"ver"`
		Cmd    uint8  `json:"cmd"`
		Seq    uint16 `json:"seq"`
		Opcode uint16 `json:"opcode"`
		Payload any   `json:"payload"`
	}
	if err := unmarshalJSON(data, &raw); err != nil {
		return nil, err
	}


	p.Logger.Printf("[RECV/WS] opcode=%s(%d) cmd=%d seq=%d ver=%d",
		OpcodeName(raw.Opcode), raw.Opcode, raw.Cmd, raw.Seq, raw.Ver)

	if len(data) < 1024 {
		p.Logger.Printf("[RECV/WS] raw: %s", string(data))
	}


	return &Packet{
		Ver:     raw.Ver,
		Cmd:     raw.Cmd,
		Seq:     raw.Seq,
		Opcode:  raw.Opcode,
		Payload: raw.Payload,
	}, nil
}

// Константы протокола
const (
	WebCmdOK    = 1
	WebCmdNOF   = 2
	WebCmdERR   = 3
	WebProtoVer = 11
)

// Вспомогательные методы для совместимости с BaseProcessor
func (p *WebProto) CmdErr() uint16 { return CmdERR }

