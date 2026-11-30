package common

import (
	"bytes"
	"context"
	"crypto/tls"
	"github.com/goccy/go-json"
	"fmt"
	"log"
	"net/http"
	"time"
)

// SendSMSCode — аналог send_sms_code.
// Отправляет запрос на SMS-шлюз и возвращает 6-значный код (или ошибку).
func SendSMSCode(ctx context.Context, gatewayURL, phone string) (string, error) {
	if gatewayURL == "" {
		return "", fmt.Errorf("gateway_url is empty")
	}

	url := gatewayURL + "/sms/send"

	// ВНИМАНИЕ: отключаем проверку сертификата, как в оригинале.
	// Это небезопасно — используем только для self-signed шлюзов.
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // #nosec G402 — намеренно, как в Python-версии
		},
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
	}

	reqBody, err := json.Marshal(map[string]string{"phone_number": phone})
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		log.Printf("SMS gateway connection error: %v", err)
		return "", fmt.Errorf("sms gateway: %w", err)
	}
	defer resp.Body.Close()

	var data struct {
		Success bool   `json:"success"`
		Error   string `json:"error"`
		Code    any    `json:"code"` // может быть числом или строкой
	}
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}

	if !data.Success {
		log.Printf("SMS gateway error: %s", data.Error)
		return "", fmt.Errorf("sms gateway: %s", data.Error)
	}

	if data.Code == nil {
		return "", fmt.Errorf("sms gateway returned no code")
	}

	code := fmt.Sprintf("%v", data.Code)

	// Если шлюз вернул 5-значный код — дублируем последнюю цифру.
	// Пример: 26541 -> 265411
	if len(code) == 5 {
		code = code + string(code[len(code)-1])
		log.Printf("Code extended to 6 digits: %s", code)
	}

	return code, nil
}

