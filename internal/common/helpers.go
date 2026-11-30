package common

import (
	"strconv"
	"strings"
)

func toInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(x)
		return n
	case []byte:
		n, _ := strconv.Atoi(string(x))
		return n
	default:
		return 0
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

// boolOrDefault — bool с дефолтом.
func boolOrDefault(v any, def bool) bool {
	if v == nil {
		return def
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return def
}

func strOrDefault(v any, def string) string {
	if v == nil {
		return def
	}
	s, ok := v.(string)
	if !ok || s == "" {
		return def
	}
	return s
}

// PhoneToInt64 — конвертация phone из БД в int64.
// В БД phone хранится без "+" (только цифры).
func PhoneToInt64(s string) *int64 {
	if s == "" {
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

// OR

// StrToPtrInt64 — универсальный парсер phone → int64.
// Обрабатывает "+79991234567", "79991234567", "8 (999) 123-45-67".
func StrToPtrInt64(s string) *int64 {
	if s == "" {
		return nil
	}

	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)

	if digits == "" {
		return nil
	}

	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

// NormalizePhone — возвращает только цифры (без "+").
// Используй, если нужно сравнивать phone в SQL.
func NormalizePhone(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// userRow — общий тип для сканирования users.
type userRow struct {
	ID              int64
	Phone           string
	AvatarID        *string
	UpdateTime      *string
	Firstname       string
	Lastname        *string
	Options         []byte
	AccountStatus   int       
	Description     *string
	ProfileOptions  []byte
	Username        *string
}




