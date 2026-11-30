package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/oneme"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/config"
	//"github.com/openmax-board/internal/tamtam"
	"github.com/openmax-board/internal/telegrambot"
)

func main() {
	cfg := config.Load()

	setLogging(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// === 1. Пул соединений PostgreSQL ===
	pool, err := initDB(ctx, cfg)
	if err != nil {
		log.Fatalf("db init failed: %v", err)
	}
	defer pool.Close()

	// === 2. Общий Tools с GeoIP singleton ===
	// ВАЖНО: создаём ОДИН раз и передаём во все контроллеры/процессоры.
	tools := common.NewTools()
	tools.SetGeoDBPath(cfg.GeoDBPath)
	defer tools.Close()

	// === 3. TLS конфиг ===
	tlsConfig, err := initSSL(cfg)
	if err != nil {
		log.Fatalf("ssl init failed: %v", err)
	}

	// === 4. Firebase push ===
	pushService, err := common.NewPushService(ctx, cfg.FirebaseCredentialsPath)
	if err != nil {
		log.Fatalf("push init failed: %v", err)
	}

	// === 5. Общее состояние ===
	
	// Telegram bot создаётся ДО api, потому что он передаётся в api.
	tgBot := telegrambot.NewBot(cfg, pool, tools)

	// === 6. API контекст (заменяет api = {...} в Python) ===
	a := &api.API{
		DBPool:      pool,
		TLSConfig:   tlsConfig,
		Sessions:    common.NewSessions(),
		IPFilter:    common.NewIPFilter(cfg.AllowedIPs),
		TelegramBot: tgBot,
		Tools:       tools,
		Origins:     cfg.Origins,
		Controllers: map[string]api.Controller{},
	}

	log.Printf("IP filter: %s", a.IPFilter)

	// Event-хендлер (broadcast)
	a.Event = func(target int64, eventData map[string]any) error {
		return apiEvent(ctx, a, pushService, target, eventData)
	}

	// === 7. Контроллеры ===
	a.RegisterController("oneme", oneme.NewOnemeController())
	//a.RegisterController("tamtam", tamtam.NewTTController())
	tgController := telegrambot.NewController(tgBot)
	a.RegisterController("telegrambot", tgController)
	
	// === 8. Graceful shutdown ===
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigCh
		log.Printf("Received signal %v, shutting down...", sig)
		cancel()
	}()

	// === 9. Запуск всех контроллеров ===
	var wg sync.WaitGroup
	errCh := make(chan error, len(a.Controllers))

	for name, ctrl := range a.Controllers {
		wg.Add(1)
		go func(name string, ctrl api.Controller) {
			defer wg.Done()
			if err := ctrl.Launch(ctx, a); err != nil && !errors.Is(err, context.Canceled) {
				log.Printf("controller %s error: %v", name, err)
				errCh <- err
			}
		}(name, ctrl)
	}

	// Ждём либо ошибки, либо завершения
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	select {
	case <-ctx.Done():
		log.Println("Context cancelled")
	case err := <-errCh:
		log.Printf("Fatal controller error: %v", err)
	case <-done:
		log.Println("All controllers stopped")
	}

	log.Println("Server stopped")
}

// apiEvent — аналог api_event().
func apiEvent(
	ctx context.Context,
	a *api.API,
	pushService *common.PushService,
	target int64,
	eventData map[string]any,
) error {
	// Ищем сессию пользователя
	conns := a.Sessions.GetConns(target)

	// Отправляем событие во все протоколы
	for _, client := range conns {
		ctrl, ok := a.GetController(client.Protocol)
		if !ok {
			continue
		}
		if err := ctrl.Event(ctx, target, client, eventData); err != nil {
			log.Printf("event error for %d: %v", target, err)
		}
	}

	// Если нет активных подключений и это новое сообщение — push
	if len(conns) == 0 && eventData["eventType"] == "new_msg" {
		message, _ := eventData["message"].(map[string]any)
		if message == nil {
			return nil
		}

		var senderID *int64
		if v, ok := message["sender"].(int64); ok {
			senderID = &v
		}
		text, _ := message["text"].(string)
		chatID, _ := eventData["chatId"].(string)
		var msgID *int64
		if v, ok := message["id"].(int64); ok {
			msgID = &v
		}

		phoneStr := fmt.Sprintf("%d", target)
		if err := pushService.SendToUser(ctx, a.DBPool, phoneStr, senderID, msgID, &chatID, text, false); err != nil {
			log.Printf("push error: %v", err)
		}
	}

	return nil
}

// controllersByProtocol — возвращает контроллер по имени протокола.
// В Go нет доступа к map из замыкания так, как в Python, поэтому
// делаем функцию с замыканием на controllers.
var (
	globalControllers map[string]api.Controller
	controllersMu     sync.RWMutex
)

func controllersByProtocol(protocol string) (api.Controller, bool) {
	controllersMu.RLock()
	defer controllersMu.RUnlock()
	c, ok := globalControllers[protocol]
	return c, ok
}

// initDB — PostgreSQL pool.
func initDB(ctx context.Context, cfg *config.ServerConfig) (*pgxpool.Pool, error) {
	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		cfg.DBUser, cfg.DBPassword, cfg.DBHost, cfg.DBPort, cfg.DBName, cfg.DBSSLMode,
	)

	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse dsn: %w", err)
	}

	poolCfg.MaxConns = 20
	poolCfg.MinConns = 2
	poolCfg.MaxConnLifetime = time.Hour
	poolCfg.MaxConnIdleTime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return pool, nil
}

func initSSL(cfg *config.ServerConfig) (*tls.Config, error) {
	cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
	}, nil
}

func setLogging(cfg *config.ServerConfig) {
	switch cfg.LogLevel {
	case "debug":
		log.SetFlags(log.LstdFlags | log.Lshortfile)
	default:
		log.SetFlags(log.LstdFlags)
	}
}


