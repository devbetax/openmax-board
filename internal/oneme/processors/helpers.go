// internal/oneme/processors/helpers.go
package processors

import (
	"github.com/goccy/go-json"
	"strconv"
	"bytes"
	//"fmt"
	//"math"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
)

// newBase — общий конструктор для всех процессоров.
// Возвращает готовый *classes.BaseProcessor.
func newBase(
	pool *pgxpool.Pool,
	a *api.API,
	tools *common.Tools,
	procType string,
) *classes.BaseProcessor {
	return classes.NewBaseProcessor(pool, a, tools, procType)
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
	AccountStatus   int       // ← int, не string
	Description     *string
	ProfileOptions  []byte
	Username        *string
}

// rowsToMap — конвертация pgx.Rows (одна строка) в map.
// ВАЖНО: вызывать ПОСЛЕ rows.Next().
func rowsToMap(rows pgx.Rows) (map[string]any, error) {
	values, err := rows.Values()
	if err != nil {
		return nil, err
	}
	fields := rows.FieldDescriptions()
	m := make(map[string]any, len(fields))
	for i, fd := range fields {
		m[string(fd.Name)] = values[i]
	}
	return m, nil
}

// toBool — привести значение к bool.
func toBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int:
		return x != 0
	case int64:
		return x != 0
	case int32:
		return x != 0
	case string:
		return x == "true" || x == "1" || x == "t"
	default:
		return false
	}
}

func parseJSONList(v any) []any {
	if v == nil {
		return []any{}
	}
	var s string
	switch val := v.(type) {
	case string:
		s = val
	case []byte:
		s = string(val)
	default:
		return []any{}
	}
	if s == "" {
		return []any{}
	}
	var result []any
	if err := unmarshalJSON([]byte(s), &result); err != nil {
		return []any{}
	}
	return result
}

func intPtr(n int) *int {
	return &n
}

func int64Ptr(n int64) *int64 { return &n }
func strPtr(s string) *string { return &s }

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

// unmarshalJSON — как json.Unmarshal, но числа сохраняются
// как int64 (если целые) или float64 (если дробные).
// Это критично для msgpack: клиент MAX различает Integer и Float.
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

