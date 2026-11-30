package classes

import (
	"context"
	"log"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/config"

	"github.com/openmax-board/internal/oneme/models"
	
)

// PacketWriter — алиас на common.PacketWriter, для совместимости.
type PacketWriter = common.PacketWriter

// APIProvider — минимальный интерфейс API.
type APIProvider interface {
	GetSessions() *common.Sessions
	GetTools() *common.Tools
	SendEvent(target int64, eventData map[string]any) error
	IsOnline(id int64) bool
	GetStatus(id int64) (int, int64, bool)
}

type BaseProcessor struct {
	Config     *config.ServerConfig
	Static     *common.Static
	Tools      *common.Tools
	Opcodes    *common.Opcodes
	ErrorTypes *common.ErrorTypes

	API    APIProvider
	DBPool *pgxpool.Pool

	Logger *log.Logger
	Type   string
	Proto  common.Proto
}

func NewBaseProcessor(
	pool *pgxpool.Pool,
	api APIProvider,
	tools *common.Tools,
	procType string,
) *BaseProcessor {
	bp := &BaseProcessor{
		Config:     config.Load(),
		Static:     common.NewStatic(),
		Tools:      tools,
		Opcodes:    common.NewOpcodes(),
		ErrorTypes: common.NewErrorTypes(),
		API:        api,
		DBPool:     pool,
		Logger:     log.Default(),
	}

	switch procType {
	case "socket":
		bp.Type = "mobile"
		bp.Proto = common.NewMobileProto()
	case "web":
		bp.Type = "web"
		bp.Proto = common.NewWebProto()
	default:
		bp.Type = procType
	}
	return bp
}

func (bp *BaseProcessor) Event(target int64, eventData map[string]any) error {
	return bp.API.SendEvent(target, eventData)
}

func (bp *BaseProcessor) Send(ctx context.Context, w common.PacketWriter, packet []byte) {
	if err := w.Send(packet); err != nil {
		bp.Logger.Printf("send error: %v", err)
	}
}

func (bp *BaseProcessor) SendError(
	ctx context.Context,
	w common.PacketWriter,
	seq int64,
	opcode uint16,
	errorType string,
) error {
	
	payload, ok := common.ErrorTypesMap[errorType]
	if !ok {
		payload = map[string]any{
			"localizedMessage": "Неизвестная ошибка",
			"error":            "unknown.error",
			"message":          "Unknown error",
			"title":            "Неизвестная ошибка",
		}
	}

	packetPayload := models.BaseError{
		LocalizedMessage: payload["localizedMessage"].(string),
		Error: payload["error"].(string),
		Message: payload["message"].(string),
		Title: payload["title"].(string),
	}
	
	//packetPayload := payload // normal

	bp.Logger.Printf("[ERROR] opcode=%s(%d) seq=%d type=%s", common.OpcodeName(opcode), opcode, seq, errorType)
	packet, err := bp.Proto.PackPacket(common.ProtoVer, common.CmdERR, uint16(seq), opcode, packetPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

