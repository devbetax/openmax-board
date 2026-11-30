package telegrambot

import (
	"context"
	"github.com/goccy/go-json"
	"fmt"
	"log"
	"math/rand"
	"strconv"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/config"
)

// Bot — аналог TelegramBot.
type Bot struct {
	api    *tgbotapi.BotAPI
	cfg    *config.ServerConfig
	dbPool *pgxpool.Pool
	tools  *common.Tools
	static *common.Static

	whitelistIDs     []string
	whitelistEnabled bool
	enabled          bool

	Logger *log.Logger
}

// NewBot — конструктор.
func NewBot(cfg *config.ServerConfig, dbPool *pgxpool.Pool, tools *common.Tools) *Bot {
	b := &Bot{
		cfg:              cfg,
		dbPool:           dbPool,
		tools:            tools,
		static:           common.NewStatic(),
		whitelistIDs:     cfg.TelegramWhitelistIDs,
		whitelistEnabled: cfg.TelegramWhitelistEnabled,
		enabled:          cfg.TelegramBotEnabled,
		Logger:           log.Default(),
	}

	if !cfg.TelegramBotEnabled {
		b.Logger.Printf("Telegram bot disabled")
		return b
	}

	var (
		botAPI *tgbotapi.BotAPI
		err    error
	)

	// Если кастомный endpoint задан — используем его
	if cfg.TelegramBotAPIEndpoint != "" {
		botAPI, err = tgbotapi.NewBotAPIWithAPIEndpoint(
			cfg.TelegramBotToken,
			cfg.TelegramBotAPIEndpoint,
		)
	} else {
		botAPI, err = tgbotapi.NewBotAPI(cfg.TelegramBotToken)
	}

	if err != nil {
		b.Logger.Printf("Telegram bot init error: %v", err)
		b.enabled = false
		return b
	}

	b.api = botAPI
	b.Logger.Printf("Telegram bot authorized as @%s", botAPI.Self.UserName)
	return b
}

// Start — polling-цикл.
func (b *Bot) Start(ctx context.Context) error {
	if !b.enabled || b.api == nil {
		b.Logger.Printf("Telegram bot start skipped (disabled)")
		return nil
	}

	// Long polling: offset = 0 сначала, потом обновляем.
	updateConfig := tgbotapi.NewUpdate(0)
	updateConfig.Timeout = 60

	updates := b.api.GetUpdatesChan(updateConfig)

	for {
		select {
		case <-ctx.Done():
			b.api.StopReceivingUpdates()
			return nil
		case update, ok := <-updates:
			if !ok {
				return nil
			}
			if update.Message == nil {
				continue
			}
			b.handleMessage(ctx, update.Message)
		}
	}
}

// handleMessage — маршрутизация команд.
func (b *Bot) handleMessage(ctx context.Context, msg *tgbotapi.Message) {
	switch msg.Command() {
	case "start":
		b.handleStart(ctx, msg)
	case "register":
		b.handleRegister(ctx, msg)
	}
}

// handleStart — аналог handle_start.
func (b *Bot) handleStart(ctx context.Context, msg *tgbotapi.Message) {
	tgID := strconv.FormatInt(msg.From.ID, 10)

	var phone string
	err := b.dbPool.QueryRow(ctx,
		"SELECT phone FROM users WHERE telegram_id = $1", tgID).Scan(&phone)

	if err == nil {
		// Нашли аккаунт
		text := fmt.Sprintf(b.static.GetBotMessage("welcome_already_registered"), phone)
		b.reply(ctx, msg.Chat.ID, text)
		return
	}
	if err != pgx.ErrNoRows {
		b.Logger.Printf("handle_start query error: %v", err)
		return
	}

	b.reply(ctx, msg.Chat.ID, b.static.GetBotMessage("welcome_new_user"))
}

// handleRegister — аналог handle_register.
func (b *Bot) handleRegister(ctx context.Context, msg *tgbotapi.Message) {
	tgID := strconv.FormatInt(msg.From.ID, 10)

	// Проверка whitelist
	if b.whitelistEnabled {
		found := false
		for _, id := range b.whitelistIDs {
			if id == tgID {
				found = true
				break
			}
		}
		if !found {
			b.reply(ctx, msg.Chat.ID, b.static.GetBotMessage("id_not_whitelisted"))
			return
		}
	}

	// Проверка существования
	var existsID int64
	err := b.dbPool.QueryRow(ctx,
		"SELECT id FROM users WHERE telegram_id = $1", tgID).Scan(&existsID)
	if err == nil {
		b.reply(ctx, msg.Chat.ID, b.static.GetBotMessage("account_already_exists"))
		return
	}
	if err != pgx.ErrNoRows {
		b.Logger.Printf("handle_register check error: %v", err)
		b.reply(ctx, msg.Chat.ID, b.static.GetBotMessage("internal_error"))
		return
	}

	// Готовим данные
	newPhone := fmt.Sprintf("7900%d", 1000000+rand.Intn(9000000))
	nowMs := strconv.FormatInt(time.Now().UnixMilli(), 10)
	nowS := strconv.FormatInt(time.Now().Unix(), 10)

	firstName := truncate(msg.From.FirstName, 59)
	lastName := truncate(msg.From.LastName, 59)
	username := msg.From.UserName
	if username == "" {
		username = fmt.Sprintf("user%d", time.Now().UnixMilli())
	}
	username = truncate(username, 60)

	// Транзакция — регистрация должна быть атомарной
	tx, err := b.dbPool.Begin(ctx)
	if err != nil {
		b.Logger.Printf("begin tx: %v", err)
		b.reply(ctx, msg.Chat.ID, b.static.GetBotMessage("internal_error"))
		return
	}
	defer tx.Rollback(ctx)

	userID, err := b.tools.GenerateUserID(ctx, b.dbPool)
	if err != nil {
		b.Logger.Printf("generate user id: %v", err)
		b.reply(ctx, msg.Chat.ID, b.static.GetBotMessage("internal_error"))
		return
	}

	// INSERT users
	profileOpts, _ := json.Marshal([]any{})
	options, _ := json.Marshal([]string{"TT", "ONEME"})

	_, err = tx.Exec(ctx,
		`INSERT INTO users
		 (id, phone, telegram_id, firstname, lastname, username,
		  profileoptions, options, accountstatus, updatetime, lastseen)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		userID, newPhone, tgID, firstName, lastName, username,
		profileOpts, options, 0, nowMs, nowS)
	if err != nil {
		b.Logger.Printf("insert user: %v", err)
		b.reply(ctx, msg.Chat.ID, b.static.GetBotMessage("internal_error"))
		return
	}

	// INSERT user_data
	userConfig, _ := json.Marshal(common.DefaultUserSettings)
	chatConfig, _ := json.Marshal(map[string]any{})

	_, err = tx.Exec(ctx,
		`INSERT INTO user_data (phone, user_config, chat_config) VALUES ($1, $2, $3)`,
		newPhone, userConfig, chatConfig)
	if err != nil {
		b.Logger.Printf("insert user_data: %v", err)
		b.reply(ctx, msg.Chat.ID, b.static.GetBotMessage("internal_error"))
		return
	}

	// INSERT user_folders (дефолтная папка)
	_, err = tx.Exec(ctx,
		`INSERT INTO user_folders (id, phone, title, sort_order)
		 VALUES ('all.chat.folder', $1, 'Все', 0)`,
		newPhone)
	if err != nil {
		b.Logger.Printf("insert user_folders: %v", err)
		b.reply(ctx, msg.Chat.ID, b.static.GetBotMessage("internal_error"))
		return
	}

	if err := tx.Commit(ctx); err != nil {
		b.Logger.Printf("commit tx: %v", err)
		b.reply(ctx, msg.Chat.ID, b.static.GetBotMessage("internal_error"))
		return
	}

	text := fmt.Sprintf(b.static.GetBotMessage("registration_success"), newPhone)
	b.reply(ctx, msg.Chat.ID, text)
	b.Logger.Printf("Telegram user registered: tg_id=%s phone=%s id=%d", tgID, newPhone, userID)
}

// SendCode — отправка кода авторизации.
func (b *Bot) SendCode(ctx context.Context, chatID int64, phone, code string) error {
	if !b.enabled || b.api == nil {
		return nil
	}

	text := fmt.Sprintf(b.static.GetBotMessage("incoming_code"), phone, code)

	msg := tgbotapi.NewMessage(chatID, text)
	_, err := b.api.Send(msg)
	if err != nil {
		b.Logger.Printf("send auth code error: %v", err)
		return err
	}
	return nil
}

// reply — отправить текст в чат.
func (b *Bot) reply(ctx context.Context, chatID int64, text string) {
	if !b.enabled || b.api == nil {
		return
	}
	msg := tgbotapi.NewMessage(chatID, text)
	if _, err := b.api.Send(msg); err != nil {
		b.Logger.Printf("telegram send error: %v", err)
	}
}

// truncate — обрезать строку до n рун.
func truncate(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

