package processors

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
)

// TelegramBotSender — интерфейс, чтобы не тянуть пакет telegrambot.
// Определяем здесь, реализуем в telegrambot.
type TelegramBotSender interface {
	SendCode(ctx context.Context, chatID int64, phone, code string) error
}

// Processors — агрегатор всех процессоров.
// В Python это было множественное наследование.
// В Go используем embedding (композицию).
type Processors struct {
	*AssetsProcessors
	*AuthProcessors
	*CallsProcessors
	*ChatsProcessors
	*ComplaintsProcessors
	*ContactsProcessors
	*FoldersProcessors
	*HistoryProcessors
	*MainProcessors
	*MessagesProcessors
	*SearchProcessors
	*SessionsProcessors

	Proto common.Proto

	API *api.API
}

// New — конструктор.
func New(
	pool *pgxpool.Pool,
	a *api.API,
	telegramBot TelegramBotSender,
	procType string,
) *Processors {
	tools := a.Tools

	var proto common.Proto
	switch procType {
	case "socket":
		proto = common.NewMobileProto()
	case "web":
		proto = common.NewWebProto()
	default:
		proto = common.NewMobileProto()
	}

	return &Processors{
		AssetsProcessors:     NewAssetsProcessors(pool, a, tools, procType),
		AuthProcessors:       NewAuthProcessors(pool, a, telegramBot, tools, procType),
		CallsProcessors:      NewCallsProcessors(pool, a, tools, procType),
		ChatsProcessors:      NewChatsProcessors(pool, a, tools, procType),
		ComplaintsProcessors: NewComplaintsProcessors(pool, a, tools, procType),
		ContactsProcessors:   NewContactsProcessors(pool, a, tools, procType),
		FoldersProcessors:    NewFoldersProcessors(pool, a, tools, procType),
		HistoryProcessors:    NewHistoryProcessors(pool, a, tools, procType),
		MainProcessors:       NewMainProcessors(pool, a, tools, procType),
		MessagesProcessors:   NewMessagesProcessors(pool, a, tools, procType),
		SearchProcessors:     NewSearchProcessors(pool, a, tools, procType),
		SessionsProcessors:   NewSessionsProcessors(pool, a, tools, procType),

		Proto: proto,
		API: a,
	}
}

// Обертка
func (p *Processors) SendError(
	ctx context.Context,
	w classes.PacketWriter,
	seq int64,
	opcode uint16,
	errorType string,
) error {
	// SendError берем из MainProcessors
	return p.MainProcessors.SendError(ctx, w, seq, opcode, errorType)
}

// Обертка
func (p *Processors) Event(ctx context.Context, target int64, eventData map[string]any) error {
	return p.MainProcessors.Event(target, eventData)
}

// Обертка
func (p *Processors) Send(ctx context.Context, w classes.PacketWriter, packet []byte) {
	p.MainProcessors.Send(ctx, w, packet)
}





