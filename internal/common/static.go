package common

import (
	"strings"
)


type Static struct{}

func NewStatic() *Static { return &Static{} }

// --- ErrorTypes (строковые коды) ---

type ErrorTypes struct{}

func NewErrorTypes() *ErrorTypes { return &ErrorTypes{} }

const (
	ErrNotImplemented      = "not_implemented"
	ErrInvalidPayload      = "invalid_payload"
	ErrUserNotFound        = "user_not_found"
	ErrCodeExpired         = "code_expired"
	ErrInvalidCode         = "invalid_code"
	ErrInvalidToken        = "invalid_token"
	ErrChatNotFound        = "chat_not_found"
	ErrChatNotAccess       = "chat_not_access"
	ErrRateLimited         = "rate_limited"
	ErrContactNotFound     = "contact_not_found"
	ErrContactAlreadyAdded = "contact_already_added"
	ErrContactBlocked      = "contact_blocked"
	ErrMessageNotFound     = "message_not_found"
)

// --- ChatTypes ---

const (
	ChatTypeDialog = "DIALOG"
)

// --- BotMessageTypes ---

const (
	BotWelcomeAlreadyRegistered = "welcome_already_registered"
	BotWelcomeNewUser           = "welcome_new_user"
	BotRegistrationSuccess      = "registration_success"
	BotAccountAlreadyExists     = "account_already_exists"
	BotIDNotWhitelisted         = "id_not_whitelisted"
	BotInternalError            = "internal_error"
	BotIncomingCode             = "incoming_code"
)

// --- ERROR_TYPES: map[code]payload ---
// Используется в BaseProcessor.SendError.
var ErrorTypesMap = map[string]map[string]any{
	"not_implemented": {
		"localizedMessage": "Не реализовано",
		"error":            "proto.opcode",
		"message":          "Not implemented",
		"title":            "Не реализовано",
	},
	"invalid_payload": {
		"localizedMessage": "Ошибка валидации",
		"error":            "proto.payload",
		"message":          "Invalid payload",
		"title":            "Ошибка валидации",
	},
	"user_not_found": {
		"localizedMessage": "Не нашли этот номер, проверьте цифры",
		"error":            "error.phone.wrong",
		"message":          "User not found",
		"title":            "Не нашли этот номер, проверьте цифры",
	},
	"code_expired": {
		"localizedMessage": "Этот код устарел, запросите новый",
		"error":            "error.code.expired",
		"message":          "Code expired",
		"title":            "Этот код устарел, запросите новый",
	},
	"invalid_code": {
		"localizedMessage": "Неверный код",
		"error":            "error.code.wrong",
		"message":          "Invalid code",
		"title":            "Неверный код",
	},
	"invalid_token": {
		"localizedMessage": "Ошибка входа. Пожалуйста, авторизируйтесь снова",
		"error":            "login.token",
		"message":          "Invalid token",
		"title":            "Ошибка входа. Пожалуйста, авторизируйтесь снова",
	},
	"chat_not_found": {
		"localizedMessage": "Чат не найден",
		"error":            "chat.not.found",
		"message":          "Chat not found",
		"title":            "Чат не найден",
	},
	"chat_not_access": {
		"localizedMessage": "Нет доступа к чату",
		"error":            "chat.not.access",
		"message":          "Chat not access",
		"title":            "Нет доступа к чату",
	},
	"rate_limited": {
		"localizedMessage": "Слишком много попыток. Повторите позже",
		"error":            "error.rate_limited",
		"message":          "Too many attempts. Please try again later",
		"title":            "Слишком много попыток",
	},
	"contact_not_found": {
		"localizedMessage": "Контакт не найден",
		"error":            "contact.not.found",
		"message":          "Contact not found",
		"title":            "Контакт не найден",
	},
	"contact_already_added": {
		"localizedMessage": "Контакт уже добавлен",
		"error":            "contact.already.added",
		"message":          "Contact already added",
		"title":            "Контакт уже добавлен",
	},
	"contact_blocked": {
		"localizedMessage": "Вы не можете написать этому пользователю",
		"error":            "contact.blocked",
		"message":          "Contact is blocked",
		"title":            "Вы не можете написать этому пользователю",
	},
	"message_not_found": {
		"localizedMessage": "Сообщение не найдено",
		"error":            "message.not.found",
		"message":          "Message not found",
		"title":            "Сообщение не найдено",
	},
}

// --- BOT_MESSAGES ---

var BotMessages = map[string]string{
	"welcome_already_registered": `
👋 С возвращением в OpenMAX!
Ваш номер, если забыли: %s
`,
	"welcome_new_user": `
👋 Добро пожаловать на этот инстанс OpenMAX!
У вас ещё нет аккаунта. Используйте /register для создания.
`,
	"registration_success": `
✅ Регистрация завершена!
Ваш новый номер: %s
Все коды для авторизации будут приходить сюда.
`,
	"account_already_exists": `
❌ У вас уже есть аккаунт.
`,
	"id_not_whitelisted": `
❌ Ваш ID не находится в белом списке.
`,
	"internal_error": `
❌ Ошибка при регистрации аккаунта.
`,
	"incoming_code": `Новая попытка входа в OpenMAX с вашим номером %s
Код: %s
❗️ Никому не сообщайте его, иначе можете потерять свой аккаунт!
`,
}

// ComplainReasons — причины жалоб.

// Стандартные наборы причин (теперь []any, внутри элементы map[string]any)
var standardReasons = []any{
	map[string]any{"reasonTitle": "Мошенничество", "reasonId": 8},
	map[string]any{"reasonTitle": "Спам", "reasonId": 9},
	map[string]any{"reasonTitle": "Порнографический контент", "reasonId": 23},
	map[string]any{"reasonTitle": "Насилие", "reasonId": 18},
	map[string]any{"reasonTitle": "Оскорбления", "reasonId": 11},
	map[string]any{"reasonTitle": "Экстремизм", "reasonId": 20},
	map[string]any{"reasonTitle": "Запрещенные товары", "reasonId": 21},
	map[string]any{"reasonTitle": "Мне не нравится", "reasonId": 22},
	map[string]any{"reasonTitle": "Другое", "reasonId": 7},
}

// Без "Мне не нравится"
var shortReasons = []any{
	map[string]any{"reasonTitle": "Мошенничество", "reasonId": 8},
	map[string]any{"reasonTitle": "Спам", "reasonId": 9},
	map[string]any{"reasonTitle": "Порнографический контент", "reasonId": 23},
	map[string]any{"reasonTitle": "Насилие", "reasonId": 18},
	map[string]any{"reasonTitle": "Оскорбления", "reasonId": 11},
	map[string]any{"reasonTitle": "Экстремизм", "reasonId": 20},
	map[string]any{"reasonTitle": "Запрещенные товары", "reasonId": 21},
	map[string]any{"reasonTitle": "Другое", "reasonId": 7},
}

// Для typeId=8
var type8Reasons = []any{
	map[string]any{"reasonTitle": "Спам", "reasonId": 9},
	map[string]any{"reasonTitle": "Шантаж", "reasonId": 10},
	map[string]any{"reasonTitle": "Оскорбления", "reasonId": 11},
	map[string]any{"reasonTitle": "Другое", "reasonId": 7},
}

// Итоговый массив []any, заменяющий структуру ComplainReasons
var ComplainReasons = []any{
	map[string]any{"typeId": 5, "reasons": standardReasons},
	map[string]any{"typeId": 4, "reasons": shortReasons},
	map[string]any{"typeId": 3, "reasons": shortReasons},
	map[string]any{"typeId": 7, "reasons": shortReasons},
	map[string]any{"typeId": 8, "reasons": type8Reasons},
	map[string]any{"typeId": 2, "reasons": standardReasons},
	map[string]any{"typeId": 6, "reasons": shortReasons},
	map[string]any{"typeId": 1, "reasons": shortReasons},
}

// --- USER_SETTINGS ---
// Настройки по умолчанию для нового пользователя.
// В Python dict с разными типами значений; в Go — map[string]any.
var DefaultUserSettings = map[string]any{
	"CHATS_PUSH_NOTIFICATION":    "ON",
	"PUSH_DETAILS":               true,
	"PUSH_SOUND":                 "DEFAULT",
	"INACTIVE_TTL":               "6M",
	"CHATS_QUICK_REPLY":          false,
	"SHOW_READ_MARK":             true,
	"AUDIO_TRANSCRIPTION_ENABLED": true,
	"CHATS_LED":                  65535,
	"SEARCH_BY_PHONE":            "ALL",
	"INCOMING_CALL":              "ALL",
	"DOUBLE_TAP_REACTION_DISABLED": false,
	"SAFE_MODE_NO_PIN":           false,
	"CHATS_PUSH_SOUND":           "DEFAULT",
	"DOUBLE_TAP_REACTION_VALUE":  nil,
	"FAMILY_PROTECTION":          "OFF",
	"LED":                        65535,
	"HIDDEN":                     false,
	"VIBR":                       true,
	"CHATS_INVITE":               "ALL",
	"PUSH_NEW_CONTACTS":          false,
	"UNSAFE_FILES":               true,
	"DONT_DISTURB_UNTIL":         0,
	"CHATS_VIBR":                 true,
	"CONTENT_LEVEL_ACCESS":       false,
	"STICKERS_SUGGEST":           "ON",
	"SAFE_MODE":                  false,
	"M_CALL_PUSH_NOTIFICATION":   "ON",
	"QUICK_REPLY":                false,
}

// --- REG_COUNTRY_CODES ---
// В Python это list; в Go для поиска удобнее map.
// Если нужен именно порядок — оставляем слайс; если только проверка — map.
var RegCountryCodesList = []string{
	"AD", "AE", "AF", "AG", "AI", "AL", "AM", "AO", "AQ", "AR", "AS", "AT",
	"AU", "AW", "AX", "AZ", "BA", "BB", "BD", "BE", "BF", "BG", "BH", "BI",
	"BJ", "BL", "BM", "BN", "BO", "BR", "BS", "BT", "BW", "BY", "BZ", "CA",
	"CC", "CD", "CF", "CG", "CH", "CI", "CK", "CL", "CM", "CN", "CO", "CR",
	"CU", "CV", "CW", "CX", "CY", "CZ", "DE", "DJ", "DK", "DM", "DO", "DZ",
	"EC", "EE", "EG", "ER", "ES", "ET", "FI", "FJ", "FK", "FM", "FO", "FR",
	"GA", "GB", "GD", "GE", "GF", "GG", "GH", "GI", "GL", "GM", "GN", "GP",
	"GQ", "GR", "GT", "GU", "GW", "GY", "HK", "HN", "HR", "HT", "HU", "ID",
	"IE", "IL", "IM", "IS", "IN", "IO", "IQ", "IR", "IT", "JE", "JM", "JO",
	"JP", "KE", "KG", "KH", "KI", "KM", "KN", "KP", "KR", "KW", "KY", "KZ",
	"LA", "LB", "LC", "LI", "LK", "LR", "LS", "LT", "LU", "LV", "LY", "MA",
	"MC", "MD", "ME", "MF", "MG", "MH", "MK", "ML", "MM", "MN", "MO", "MP",
	"MQ", "MR", "MS", "MT", "MU", "MV", "MW", "MX", "MY", "MZ", "NA", "NC",
	"NE", "NF", "NG", "NI", "NL", "NO", "NP", "NR", "NU", "NZ", "OM", "PA",
	"PE", "PF", "PG", "PH", "PK", "PL", "PM", "PN", "PR", "PS", "PT", "PW",
	"PY", "QA", "RE", "RO", "RS", "RU", "RW", "SA", "SB", "SC", "SD", "SE",
	"SG", "SH", "SI", "SK", "SL", "SM", "SN", "SO", "SR", "SS", "ST", "SV",
	"SX", "SY", "SZ", "TC", "TD", "TG", "TH", "TJ", "TK", "TL", "TM", "TN",
	"TO", "TR", "TT", "TV", "TW", "TZ", "UA", "UG", "US", "UY", "UZ", "VA",
	"VC", "VE", "VG", "VI", "VN", "VU", "WF", "WS", "XK", "YE", "YT", "ZA",
	"ZM", "ZW",
}

// RegCountryCodesSet — для быстрой проверки O(1): есть ли код в списке.
var RegCountryCodesSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(RegCountryCodesList))
	for _, c := range RegCountryCodesList {
		m[c] = struct{}{}
	}
	return m
}()

// IsCountryAllowed — удобная функция проверки.
func IsCountryAllowed(code string) bool {
	_, ok := RegCountryCodesSet[code]
	return ok
}

// GetBotMessage — получить сообщение бота.
func (s *Static) GetBotMessage(msgType string) string {
	if msg, ok := BotMessages[msgType]; ok {
		return strings.TrimSpace(msg)
	}
	return ""
}


