package common

import (
	"context"
	"fmt"
	"log"
	"time"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PushService — сервис пуш-уведомлений через Firebase.
type PushService struct {
	client  *messaging.Client
	enabled bool
	logger  *log.Logger
}

// NewPushService — аналог __init__.
// Если credentials_path пустой — сервис отключён.
func NewPushService(ctx context.Context, credentialsPath string) (*PushService, error) {
	logger := log.Default()

	if credentialsPath == "" {
		logger.Printf("Firebase disabled: no credentials path")
		return &PushService{enabled: false, logger: logger}, nil
	}

	opt := option.WithCredentialsFile(credentialsPath)
	app, err := firebase.NewApp(ctx, nil, opt)
	if err != nil {
		return nil, fmt.Errorf("firebase init: %w", err)
	}

	client, err := app.Messaging(ctx)
	if err != nil {
		return nil, fmt.Errorf("firebase messaging: %w", err)
	}

	logger.Printf("Firebase initialized")
	return &PushService{
		client:  client,
		enabled: true,
		logger:  logger,
	}, nil
}

// Send — аналог send.
// Отправляет пуш на конкретный токен.
func (s *PushService) Send(ctx context.Context, pushToken string, data map[string]any) (string, error) {
	if !s.enabled {
		return "", nil
	}

	// Все значения приводим к строке (Firebase требует string→string)
	strData := make(map[string]string, len(data))
	for k, v := range data {
		if v == nil {
			continue
		}
		strData[k] = fmt.Sprintf("%v", v)
	}

	message := &messaging.Message{
		Data:  strData,
		Token: pushToken,
		Android: &messaging.AndroidConfig{
			Priority: "high",
		},
	}

	response, err := s.client.Send(ctx, message)
	if err != nil {
		if messaging.IsUnregistered(err) {
			s.logger.Printf("Push token not registered: %s", pushToken)
			return "", nil
		}
		s.logger.Printf("Failed to send push: %v", err)
		return "", err
	}

	s.logger.Printf("Push sent: %s", response)
	return response, nil
}

// SendToUser — аналог send_to_user.
// Отправляет пуши на все устройства пользователя.
func (s *PushService) SendToUser(
	ctx context.Context,
	pool *pgxpool.Pool,
	phone string,
	senderID *int64,
	msgID *int64,
	chatID *string,
	text string,
	isGroup bool,
) error {
	if !s.enabled {
		return nil
	}

	// Получаем имя отправителя
	var userName string
	if senderID != nil {
		var firstname, lastname string
		err := pool.QueryRow(ctx,
			"SELECT firstname, lastname FROM users WHERE id = $1",
			*senderID,
		).Scan(&firstname, &lastname)
		if err == nil {
			userName = fmt.Sprintf("%s %s", firstname, lastname)
			// trim — можно strings.TrimSpace
		}
		// Если ошибка — как в Python, просто оставляем пустое имя
	}

	nowMs := fmt.Sprintf("%d", time.Now().UnixMilli())
	msgType := "Message"
	if isGroup {
		msgType = "ChatMessage"
	}

	data := map[string]any{
		"type":     msgType,
		"msgid":    ptrToStr(msgID, "0"),
		"suid":     ptrToStr(senderID, ""),
		"mc":       ptrToStr(chatID, ""),
		"msg":      text,
		"userName": userName,
		"ttime":    nowMs,
		"ctime":    nowMs,
	}

	// Получаем все push-токены пользователя
	rows, err := pool.Query(ctx,
		"SELECT push_token FROM tokens WHERE phone = $1 AND push_token IS NOT NULL",
		phone,
	)
	if err != nil {
		return fmt.Errorf("query push tokens: %w", err)
	}
	defer rows.Close()

	// Собираем токены
	var tokens []string
	for rows.Next() {
		var token string
		if err := rows.Scan(&token); err != nil {
			continue
		}
		tokens = append(tokens, token)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("rows iteration: %w", err)
	}

	// Отправляем на все токены
	for _, token := range tokens {
		if _, err := s.Send(ctx, token, data); err != nil {
			s.logger.Printf("push to %s failed: %v", token, err)
		}
	}

	return nil
}

// ptrToStr — утилита: указатель на число/строку → строка (или fallback).
func ptrToStr[T any](v *T, fallback string) string {
	if v == nil {
		return fallback
	}
	return fmt.Sprintf("%v", *v)
}

