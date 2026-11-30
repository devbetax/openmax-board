package api

import (
	"crypto/tls"
	"sync"
	"context"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/common"
)

// Controller — интерфейс контроллеров.
// Реализуется в oneme, tamtam, telegrambot.
type Controller interface {
	Event(ctx context.Context, target int64, client *common.ClientConn, eventData map[string]any) error
	Launch(ctx context.Context, api *API) error
}

// TelegramBotSender — интерфейс для AuthProcessors.
type TelegramBotSender interface {
	SendCode(ctx context.Context, chatID int64, phone, code string) error
}

// API — общий контекст сервера.
type API struct {
	DBPool    *pgxpool.Pool
	TLSConfig *tls.Config

	Sessions *common.Sessions
	IPFilter *common.IPFilter
	TrustProxy bool

	Event       common.EventFunc
	TelegramBot TelegramBotSender
	Tools       *common.Tools
	Origins     []string

	Controllers   map[string]Controller
	ControllersMu sync.RWMutex
}

// Реализация classes.APIProvider:
func (a *API) GetSessions() *common.Sessions { return a.Sessions }
func (a *API) GetTools() *common.Tools       { return a.Tools }
func (a *API) IsOnline(id int64) bool        { return a.Sessions.IsOnline(id) }
func (a *API) GetStatus(id int64) (int, int64, bool) { return a.Sessions.GetStatus(id) }

func (a *API) SendEvent(target int64, eventData map[string]any) error {
	if a.Event == nil {
		return nil
	}
	return a.Event(target, eventData)
}

// GetController — контроллер по имени протокола.
func (a *API) GetController(protocol string) (Controller, bool) {
	a.ControllersMu.RLock()
	defer a.ControllersMu.RUnlock()
	c, ok := a.Controllers[protocol]
	return c, ok
}

// RegisterController — добавить контроллер.
func (a *API) RegisterController(name string, c Controller) {
	a.ControllersMu.Lock()
	defer a.ControllersMu.Unlock()
	if a.Controllers == nil {
		a.Controllers = map[string]Controller{}
	}
	a.Controllers[name] = c
}