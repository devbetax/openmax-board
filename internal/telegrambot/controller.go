package telegrambot

import (
	"context"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/config"
)

// Controller — аналог TelegramBotController.
type Controller struct {
	cfg *config.ServerConfig
	bot *Bot
}

func NewController(bot *Bot) *Controller {
	return &Controller{
		cfg: config.Load(),
		bot: bot,
	}
}

// Event — реализация api.Controller.
// Telegram-бот не рассылает события — заглушка.
func (c *Controller) Event(ctx context.Context, target int64, client *common.ClientConn, eventData map[string]any) error {
	return nil
}

// Launch — запуск бота в фоне.
func (c *Controller) Launch(ctx context.Context, a *api.API) error {
	if c.bot == nil {
		c.bot = NewBot(c.cfg, a.DBPool, a.Tools)
	}

	// Запускаем polling в отдельной горутине, но ждём ctx.Done().
	go func() {
		if err := c.bot.Start(ctx); err != nil {
			// логирование
		}
	}()

	<-ctx.Done()
	return nil
}

// SendCode — реализация TelegramBotSender.
func (c *Controller) SendCode(ctx context.Context, chatID int64, phone, code string) error {
	return c.bot.SendCode(ctx, chatID, phone, code)
}




