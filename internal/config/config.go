package config

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"

	_ "embed"
	"github.com/goccy/go-json"
	"bytes"
	"sync"

	"github.com/openmax-board/internal/oneme/models"
)

//go:embed oneme_config.json
var onemeConfigJSON []byte

// Config — общая структура для разных процессоров
type Config struct {
	OnemeConfig models.OnemeConfig
}

var (
	configOnce     sync.Once
	configInstance *Config
)

// NewConfig — singleton: парсит JSON один раз.
func NewConfig() *Config {
	configOnce.Do(func() {
		//var data map[string]any
		var onemeConfig models.OnemeConfig
		// ToDo load without unmarshalJSON with copy from json
		// if err := unmarshalJSON(onemeConfigJSON, &onemeConfig); err != nil { //use standart
		if err := json.Unmarshal(onemeConfigJSON, &onemeConfig); err != nil { //use tiny
			log.Fatalf("failed to parse oneme_config.json: %v", err)
		}
		configInstance = &Config{OnemeConfig: onemeConfig}
	})
	return configInstance
}

// -----------------------------

// ServerConfig — внутренний клас для настроек .env
type ServerConfig struct {
	// Адрес сервера
	Host string

	// Мобильные порты
	OnemeTCPPort  int
	TamtamTCPPort int

	// WebSocket шлюзы
	OnemeWSPort  int
	TamtamWSPort int

	// Уровень логирования
	LogLevel string

	// База данных
	DBType     string
	DBHost     string
	DBPort     int
	DBUser     string
	DBPassword string
	DBName     string
	DBFile     string
	DBSSLMode  string // добавили для PostgreSQL

	// SSL
	CertFile string
	KeyFile  string

	// Avatar
	AvatarBaseURL string

	// Telegram bot
	TelegramBotToken          string
	TelegramBotEnabled        bool
	TelegramWhitelistIDs      []string
	TelegramWhitelistEnabled  bool
	TelegramBotAPIEndpoint string  // новый

	// Origins
	Origins []string

	// SMS gateway
	SMSGatewayURL string

	// Firebase
	FirebaseCredentialsPath string

	// Geo DB
	GeoDBPath string

	// IP-фильтр: пустой список = разрешены все
	AllowedIPs []string
	TrustProxy bool
}

// Load — аналог ServerConfig() в Python.
// Читает .env и переменные окружения.
func Load() *ServerConfig {
	// Загружаем .env, игнорируем ошибку если файла нет
	if err := godotenv.Load(); err != nil {
		log.Printf("no .env file found, using environment variables")
	}

	return &ServerConfig{
		Host: getEnv("host", "0.0.0.0"),

		OnemeTCPPort:  getEnvInt("oneme_tcp_port", 443),
		TamtamTCPPort: getEnvInt("tamtam_tcp_port", 4433),

		OnemeWSPort:  getEnvInt("oneme_ws_port", 81),
		TamtamWSPort: getEnvInt("tamtam_ws_port", 82),

		LogLevel: getEnv("log_level", "debug"),

		DBType:     getEnv("db_type", "postgres"),
		DBHost:     getEnv("db_host", "127.0.0.1"),
		DBPort:     getEnvInt("db_port", 5432),
		DBUser:     getEnv("db_user", "openmax"),
		DBPassword: getEnv("db_password", "openmax"),
		DBName:     getEnv("db_name", "openmax"),
		DBFile:     getEnv("db_file", "openmax.db"),
		DBSSLMode:  getEnv("db_sslmode", "disable"),

		CertFile: getEnv("certfile", "cert.pem"),
		KeyFile:  getEnv("keyfile", "key.pem"),

		AvatarBaseURL: getEnv("avatar_base_url", "http://127.0.0.1/avatar/"),

		TelegramBotToken:         getEnv("telegram_bot_token", "123456789:ABCDEFGHIJKLMNOPQRSTUVWXYZ"),
		TelegramBotEnabled:       getEnvBool("telegram_bot_enabled", false),
		TelegramWhitelistIDs:     getEnvList("telegram_whitelist_ids"),
		TelegramWhitelistEnabled: getEnvBool("telegram_whitelist_enabled", false),
		TelegramBotAPIEndpoint:   getEnv("telegram_bot_api_endpoint", ""),


		Origins: getEnvList("origins"),

		SMSGatewayURL: getEnv("sms_gateway_url", ""),

		FirebaseCredentialsPath: getEnv("firebase_credentials_path", ""),

		GeoDBPath: getEnv("geo_db_path", ""),

		AllowedIPs: getEnvList("allowed_ips"),
		TrustProxy: getEnvBool("trust_proxy", false),
	}
}

// --- Вспомогательные функции ---

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		// Аналог bool(int(...)) в Python
		if n, err := strconv.Atoi(v); err == nil {
			return n != 0
		}
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}

func getEnvList(key string) []string {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			result = append(result, s)
		}
	}
	return result
}

// unmarshalJSON — как json.Unmarshal, но числа сохраняются
// как int64 (если целые) или float64 (если дробные).
// Это критично для msgpack: клиент MAX различает Integer и Float.
// Todo: Сейчас эту функцию стараемся полностью убрать из проекта и заменить vmihailenco/msgpack на tinylib/msgp для оптимизации - уменьшения использования памяти и контроля возможных ошибок десериализации. 
func unmarshalJSON(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	var raw any
	if err := dec.Decode(&raw); err != nil {
		return err
	}

	normalized := normalizeNumbers(raw)

	switch target := v.(type) {
	case *map[string]any:
		if m, ok := normalized.(map[string]any); ok {
			*target = m
		}
		return nil
	case *[]any:
		if arr, ok := normalized.([]any); ok {
			*target = arr
		}
		return nil
	default:
		// Для структур и прочего — обычный json.Unmarshal.
		return json.Unmarshal(data, v)
	}
}

func normalizeNumbers(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			x[k] = normalizeNumbers(val)
		}
		return x
	case []any:
		for i, val := range x {
			x[i] = normalizeNumbers(val)
		}
		return x
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	default:
		return v
	}
}

