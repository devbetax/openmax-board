package oneme

import (
	"context"
	"sync"
	"errors"
	"net/http"
	"fmt"
	"strconv"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/config"
	"github.com/openmax-board/internal/oneme/models"
)

// OnemeController — аналог OnemeController.
type OnemeController struct {
	Config   *config.ServerConfig
	ProtoTCP *common.MobileProto
	ProtoWeb *common.WebProto
	Opcodes  *common.Opcodes
}

func NewOnemeController() *OnemeController {
	return &OnemeController{
		Config:   config.Load(),
		ProtoTCP: common.NewMobileProto(),
		ProtoWeb: common.NewWebProto(),
		Opcodes:  common.NewOpcodes(),
	}
}

// Event — рассылка события конкретному клиенту.
// client — данные клиента (writer, type, ...).
// eventData — само событие.
func (c *OnemeController) Event(
	ctx context.Context,
	target int64,
	client *common.ClientConn,
	eventData map[string]any,
) error {
	eventType, _ := eventData["eventType"].(string)
	writer := client.Writer
	isWeb := client.Type == "web"

	var proto common.Proto
	if isWeb {
		proto = c.ProtoWeb
	} else {
		proto = c.ProtoTCP
	}

	var version uint8
	if isWeb {
		version = 11
	} else {
		version = 10
	}

	// Отправляем событие самому себе также (девайсов может быть много).
	if writer == eventData["writer"] {
		fmt.Printf("[EVENT TO SELF] %s", eventType)
		//return nil
	}
	
	var (
		packet []byte
		err    error
	)

	switch eventType {
	case "new_msg":
		msg, _ := eventData["message"].(models.MessageWire)
		payload := models.NotifMessageEvent{
			ChatID:        toInt64(eventData["chatId"]),
			Message:       msg,
			PrevMessageID: toInt64(eventData["prevMessageId"]),
			TTL:           false,
			Unread:        0,
			Mark:          toInt64(eventData["time"]),
		}
		packet, err = proto.PackPacket(version, 0, 1, common.NotifMessage, payload)
	
	case "edit_msg":
		msg, _ := eventData["message"].(models.MessageWireEdit)
		payload := models.NotifMessageEditEvent{
			ChatID:        toInt64(eventData["chatId"]),
			Message:       msg,
			TTL:           false,
			Unread:        0,
			Mark:          toInt64(eventData["time"]),
		}
		packet, err = proto.PackPacket(version, 0, 1, common.NotifMessage, payload)

	case "delete_msg":
		var payload any
		if isWeb {
			// ToDo make string from ids
			var idsDeleted []string 
			for _, p := range eventData["ids"].([]int64) {
				idsDeleted = append(idsDeleted, string(p))
			}
			payload = models.NotifMessageDeleteEventWeb{
				ChatID:        toInt64(eventData["chatId"]),
				MessageIDS:    idsDeleted,
			}
		} else {
			payload = models.NotifMessageDeleteEvent{
				ChatID:        toInt64(eventData["chatId"]),
				MessageIDS:    eventData["ids"].([]int64),
			}
		}
		packet, err = proto.PackPacket(version, 0, 1, common.NotifMsgDelete, payload)

	case "typing":
		payload := models.NotifTypingEvent{
			ChatID: toInt64(eventData["chatId"]),
			UserID: toInt64(eventData["userId"]),
			Type:   toStr(eventData["type"]),
		}
		packet, err = proto.PackPacket(version, 0, 1, common.NotifTyping, payload)

	case "profile_updated":
		profile, _ := eventData["profile"].(map[string]any)
		payload := models.NotifProfileEvent{Profile: profile}
		packet, err = proto.PackPacket(version, 0, 1, common.NotifProfile, payload)

	case "presence":
		presence, _ := eventData["presence"].(map[string]any)
		payload := models.NotifPresenceEvent{
			UserID:   toInt64(eventData["userId"]),
			Presence: presence,
			Time:     toInt64(eventData["time"]),
		}
		packet, err = proto.PackPacket(version, 0, 1, common.NotifPresence, payload)

	case "read":
		payload := models.NotifMarkEvent{
			SetAsUnread: false,
			ChatID:      toInt64(eventData["chatId"]),
			UserID:      toInt64(eventData["userId"]),
			Mark:        toInt64(eventData["mark"]),
		}
		packet, err = proto.PackPacket(version, 0, 1, common.NotifMark, payload)

	default:
		return nil
	}

	if err != nil {
		return err
	}
	return writer.Send(packet)
}

// Launch — запуск TCP и WebSocket серверов.
func (c *OnemeController) Launch(ctx context.Context, a *api.API) error {
	var wg sync.WaitGroup
	wg.Add(2)

	errCh := make(chan error, 2)

	// TCP сервер для мобильных
	go func() {
		defer wg.Done()
		mobile := NewOnemeMobile(OnemeMobileParams{
			Host:        c.Config.Host,
			Port:        c.Config.OnemeTCPPort,
			TLSConfig:   a.TLSConfig,
			DBPool:      a.DBPool,
			API:         a,
			TelegramBot: a.TelegramBot,
		})
		if err := mobile.Start(ctx); err != nil && !errors.Is(err, context.Canceled) {
			errCh <- err
		}
	}()

	// WebSocket для веба (также используется для ботов) - сейчас работает некорректно, идет донастройка processors
	go func() {
		defer wg.Done()
		ws := NewOnemeWS(OnemeWSParams{
			Host:        c.Config.Host,
			Port:        c.Config.OnemeWSPort,
			TLSConfig:   a.TLSConfig,
			DBPool:      a.DBPool,
			API:         a,
			TelegramBot: a.TelegramBot,
		})
		if err := ws.Start(ctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	// Ждём завершения обоих или первой ошибки
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errCh:
		return err
	case <-done:
		return nil
	}
}

func toInt64(val any) int64 {
    if val == nil {
		return 0//, false
	}

	switch v := val.(type) {
	// Signed integers
	case int:
		return int64(v)//, true
	case int64:
		return v//, true
	case int32:
		return int64(v)//, true
	case int16:
		return int64(v)//, true
	case int8:
		return int64(v)//, true

	// Unsigned integers
	case uint:
		return int64(v)//, true
	case uint64:
		return int64(v)//, true
	case uint32:
		return int64(v)//, true
	case uint16:
		return int64(v)//, true
	case uint8:
		return int64(v)//, true

	// Floating point numbers (truncated to integer)
	case float64:
		return int64(v)//, true
	case float32:
		return int64(v)//, true

	// Strings (parsed as base 10)
	case string:
		if i, err := strconv.ParseInt(v, 10, 64); err == nil {
			return i//, true
		}
		// Optional: parse float string like "123.45"
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return int64(f)//, true
		}
		return 0//, false // err

	// Boolean mapping
	case bool:
		if v {
			return 1//, true
		}
		return 0//, true

	default:
		return 0//, false //err
	}
}


func toStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
