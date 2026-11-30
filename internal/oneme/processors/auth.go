package processors

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"github.com/goccy/go-json"
	"fmt"
	"math/big"
	"strings"
	"time"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/config"
	"github.com/openmax-board/internal/oneme/models"
	
	"github.com/vmihailenco/msgpack/v5" // ToDo

)

// AuthProcessors — обработчики аутентификации.
type AuthProcessors struct {
	*classes.BaseProcessor
	OnemeConfig models.OnemeConfig
	TelegramBot  TelegramBotSender
}

func NewAuthProcessors(
	pool *pgxpool.Pool,
	a *api.API,
	telegramBot TelegramBotSender,
	tools *common.Tools,
	procType string,
) *AuthProcessors {
	return &AuthProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
		OnemeConfig:  config.NewConfig().OnemeConfig,
		TelegramBot:   telegramBot,
	}
}

// CheckLegacyVersion — версия < 25.8.0?
func (a *AuthProcessors) CheckLegacyVersion(appVersion string) bool {
	parts := strings.Split(appVersion, ".")
	if len(parts) != 3 {
		return false
	}
	// Простой парсинг: "25.8.0" -> (25, 8, 0)
	major := atoiSafe(parts[0])
	minor := atoiSafe(parts[1])
	patch := atoiSafe(parts[2])

	if major != 25 {
		return major < 25
	}
	if minor != 8 {
		return minor < 8
	}
	return patch < 0 // patch < 0 всегда false — но оставим для симметрии
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// sha256Hex — хеш SHA-256 в hex.
func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// randomToken — аналог secrets.token_urlsafe(n).
// Возвращает URL-safe base64-строку длиной ~n*4/3.
func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64URLEncode(b), nil
}

func base64URLEncode(b []byte) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	var sb strings.Builder
	for i := 0; i < len(b); i += 3 {
		var chunk [3]byte
		n := copy(chunk[:], b[i:])
		sb.WriteByte(alphabet[chunk[0]>>2])
		sb.WriteByte(alphabet[(chunk[0]&0x03)<<4|chunk[1]>>4])
		if n > 1 {
			sb.WriteByte(alphabet[(chunk[1]&0x0F)<<2|chunk[2]>>6])
		}
		if n > 2 {
			sb.WriteByte(alphabet[chunk[2]&0x3F])
		}
	}
	return sb.String()
}

// randomCode — 6-значный код: secrets.randbelow(900000) + 100000.
func randomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d", n.Int64()+100000), nil
}

// SendBanners — отправка баннеров клиенту.
func (a *AuthProcessors) SendBanners(
	ctx context.Context, 
	w classes.PacketWriter,
) error {
	banners := []map[string]any{}

	rows, err := a.DBPool.Query(ctx, "SELECT * FROM banners WHERE enabled = TRUE")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		row, err := rowsToMap(rows)
		if err != nil {
			return err
		}

		banner := map[string]any{
			"description":     row["description"],
			"title":           row["title"],
			"priority":        row["priority"],
			"type":            row["type"],
			"hideCloseButton": toBool(row["hide_close_button"]),
			"rerun":           row["rerun"],
			"url":             row["url"],
			"animojiId":       row["animoji_id"],
			"repeat":          row["repeat"],
			"hideOnClick":     toBool(row["hide_on_click"]),
			"id":              row["id"],
			"isTitleAnimated": toBool(row["is_title_animated"]),
		}
		banners = append(banners, banner)
	}

	payload := map[string]any{
		"showTime":   86400000,
		"updateTime": time.Now().UnixMilli(),
		"banners":    banners,
	}
	
	packet, err := a.Proto.PackPacket(10, 0, 0, common.NotifBanners, payload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// AuthRequest — обработчик запроса кода.
func (a *AuthProcessors) AuthRequest(
	ctx context.Context,
	payloadBytes any,
	seq uint16,
	w classes.PacketWriter,
) error {
	var payload map[string]any
	if err := msgpack.Unmarshal(payloadBytes.([]byte), &payload); err != nil {
		return a.SendError(ctx, w, int64(seq), common.AuthRequest, common.ErrInvalidPayload)
	}
	
	//a.Logger.Printf("[AUTH_REQUEST] start, seq=%d", seq)

	// Валидация (упрощённая, без pydantic)
	phoneRaw, ok := payload["phone"].(string)
	if !ok || phoneRaw == "" {
		a.SendError(ctx, w, int64(seq), common.AuthRequest, common.ErrInvalidPayload)
		return nil
	}

	// Нормализация phone: убираем "+", " ", "-"
	phone := common.NormalizePhone(phoneRaw)

	//a.Logger.Printf("[AUTH_REQUEST] phone=%s", phone)

	// Генерируем токен
	token, err := randomToken(102)
	if err != nil {
		return err
	}
	tokenHash := sha256Hex(token)

	//a.Logger.Printf("[AUTH_REQUEST] token generated")

	expires := time.Now().Unix() + 300

	// Ищем пользователя
	var userID *int64
	var telegramID *string
	err = a.DBPool.QueryRow(ctx,
		"SELECT id, telegram_id FROM users WHERE phone = $1", phone,
	).Scan(&userID, &telegramID)

	userExists := false
	if err == nil {
		userExists = true
	} else if err != pgx.ErrNoRows {
		return err
	}

	//a.Logger.Printf("[AUTH_REQUEST] user_exists=%v", userExists)

	// Получаем код
	var code string
	localFallbackCode := false

	//a.Logger.Printf("[AUTH_REQUEST] sms_gateway=%q", a.Config.SMSGatewayURL)

	if a.Config.SMSGatewayURL != "" {
		code, err = common.SendSMSCode(ctx, a.Config.SMSGatewayURL, phone)
		if err != nil || code == "" {
			code, _ = randomCode()
			localFallbackCode = true
		}
	} else {
		code, _ = randomCode()
		localFallbackCode = true
	}

	//a.Logger.Printf("[AUTH_REQUEST] code=%s fallback=%v", code, localFallbackCode)

	codeHash := sha256Hex(code)

	// Сохраняем токен
	if userExists {
		_, err = a.DBPool.Exec(ctx,
			`INSERT INTO auth_tokens (phone, token_hash, code_hash, expires)
			 VALUES ($1, $2, $3, $4)`,
			phone, tokenHash, codeHash, expires)
		if err != nil {
			return err
		}

		if localFallbackCode && a.TelegramBot != nil && telegramID != nil {
			var chatID int64
			fmt.Sscanf(*telegramID, "%d", &chatID)
			a.TelegramBot.SendCode(ctx, chatID, phone, code)
		}
	} else {
		_, err = a.DBPool.Exec(ctx,
			`INSERT INTO auth_tokens (phone, token_hash, code_hash, expires, state)
			 VALUES ($1, $2, $3, $4, $5)`,
			phone, tokenHash, codeHash, expires, "register")
		if err != nil {
			return err
		}
	}

	//a.Logger.Printf("[AUTH_REQUEST] auth_token inserted")

	// Формируем ответ
	respPayload := map[string]any{
		"token":              token,
		"codeLength":         6,
		"requestMaxDuration": 60000,
		"requestCountLeft":   10,
		"altActionDuration":  60000,
	}

	packet, err := a.Proto.PackPacket(
		common.ProtoVer, common.CmdOK, seq, common.AuthRequest, respPayload)
	if err != nil {
		return err
	}

	//a.Logger.Printf("[AUTH_REQUEST] packet packed, len=%d", len(packet))

	if err := w.Send(packet); err != nil {
		a.Logger.Printf("[AUTH_REQUEST] send error: %v", err)
		return err
	}
	//a.Logger.Printf("[AUTH_REQUEST] sent OK")
	
	return nil
}


// Auth — обработчик проверки кода.
func (a *AuthProcessors) Auth(
	ctx context.Context,
	payloadBytes any,
	seq uint16,
	w classes.PacketWriter,
	deviceType, deviceName, appVersion, ip string,
) error {
	var payload map[string]any
	if err := msgpack.Unmarshal(payloadBytes.([]byte), &payload); err != nil {
		return a.SendError(ctx, w, int64(seq), common.Auth, common.ErrInvalidPayload)
	}

	code, _ := payload["verifyCode"].(string)
	token, _ := payload["token"].(string)

	if code == "" || token == "" {
		a.SendError(ctx, w, int64(seq), common.Auth, common.ErrInvalidPayload)
		return nil
	}

	hashedCode := sha256Hex(code)
	hashedToken := sha256Hex(token)

	// Генерируем login-токен
	login, err := randomToken(128)
	if err != nil {
		return err
	}
	hashedLogin := sha256Hex(login)

	// Ищем токен
	var storedPhone, storedCodeHash, storedState string
	err = a.DBPool.QueryRow(ctx,
		`SELECT phone, code_hash, COALESCE(state, '') FROM auth_tokens
		 WHERE token_hash = $1 AND expires > $2`,
		hashedToken, time.Now().Unix(),
	).Scan(&storedPhone, &storedCodeHash, &storedState)

	if err == pgx.ErrNoRows {
		a.SendError(ctx, w, int64(seq), common.Auth, common.ErrCodeExpired)
		return nil
	}
	if err != nil {
		return err
	}

	if storedCodeHash != hashedCode {
		a.SendError(ctx, w, int64(seq), common.Auth, common.ErrInvalidCode)
		return nil
	}

	// Новый пользователь — переводим в state='verified'
	if storedState == "register" {
		_, err = a.DBPool.Exec(ctx,
			`UPDATE auth_tokens SET state = $1 WHERE token_hash = $2`,
			"verified", hashedToken)
		if err != nil {
			return err
		}

		packet, _ := a.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.Auth,
			map[string]any{
				"tokenAttrs":    map[string]any{"REGISTER": map[string]any{"token": token}},
				"presetAvatars": []any{},
			})
		return w.Send(packet)
	}

	// Ищем аккаунт
	var account userRow

	err = a.DBPool.QueryRow(ctx,
		`SELECT id, phone, avatar_id, description, updatetime, firstname, lastname,
		        options, accountstatus, profileoptions, username
		 FROM users WHERE phone = $1`, storedPhone,
	).Scan(&account.ID, &account.Phone, &account.AvatarID, &account.Description,
		&account.UpdateTime, &account.Firstname, &account.Lastname, &account.Options,
		&account.AccountStatus, &account.ProfileOptions, &account.Username)
	if err != nil {
		return err
	}

	// Удаляем токен
	_, _ = a.DBPool.Exec(ctx, "DELETE FROM auth_tokens WHERE token_hash = $1", hashedToken)

	// Создаём сессию
	geo := a.Tools.GetGeo(ip)
	_, err = a.DBPool.Exec(ctx,
		`INSERT INTO tokens (phone, token_hash, device_type, device_name, location, time)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		storedPhone, hashedLogin, deviceType, deviceName, geo, time.Now().UnixMilli())
	if err != nil {
		return err
	}

	// Собираем профиль
	profile := a.buildAccountProfile(account, appVersion)

	// Ответ
	respPayload := map[string]any{
		"tokenAttrs": map[string]any{"LOGIN": map[string]any{"token": login}},
		"profile":    profile,
	}

	packet, _ := a.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.Auth, respPayload)
	return w.Send(packet)
}


// AuthConfirm — подтверждение регистрации нового пользователя.
func (a *AuthProcessors) AuthConfirm(
	ctx context.Context,
	payloadBytes any,
	seq uint16,
	w classes.PacketWriter,
	deviceType, deviceName, appVersion, ip string,
) error {
	var payload map[string]any
	if err := msgpack.Unmarshal(payloadBytes.([]byte), &payload); err != nil {
		return a.SendError(ctx, w, int64(seq), common.Auth, common.ErrInvalidPayload)
	}

	if payload["tokenType"] != "REGISTER" {
		return a.SendError(ctx, w, int64(seq), common.Auth, common.ErrInvalidPayload)
	}

	token, _ := payload["token"].(string)
	firstName, _ := payload["firstName"].(string)
	lastName, _ := payload["lastName"].(string)
	firstName = strings.TrimSpace(firstName)
	lastName = strings.TrimSpace(lastName)

	if token == "" || firstName == "" {
		a.SendError(ctx, w, int64(seq), common.AuthConfirm, common.ErrInvalidPayload)
		return nil
	}

	hashedToken := sha256Hex(token)
	login, _ := randomToken(128)
	hashedLogin := sha256Hex(login)

	tx, err := a.DBPool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Ищем токен в state='verified'
	var phone string
	err = tx.QueryRow(ctx,
		`SELECT phone FROM auth_tokens
		 WHERE token_hash = $1 AND expires > $2 AND state = $3`,
		hashedToken, time.Now().Unix(), "verified").Scan(&phone)
	if err == pgx.ErrNoRows {
		a.SendError(ctx, w, int64(seq), common.AuthConfirm, common.ErrCodeExpired)
		return nil
	}
	if err != nil {
		return err
	}

	// Проверяем что пользователя ещё нет
	var exists int64
	err = tx.QueryRow(ctx, "SELECT id FROM users WHERE phone = $1", phone).Scan(&exists)
	if err == nil {
		a.SendError(ctx, w, int64(seq), common.AuthConfirm, common.ErrInvalidPayload)
		return nil
	}
	if err != pgx.ErrNoRows {
		return err
	}

	nowMs := time.Now().UnixMilli()
	nowS := time.Now().Unix()

	userID, err := a.Tools.GenerateUserID(ctx, a.DBPool)
	if err != nil {
		return err
	}

	// Создаём пользователя
	profileOpts, _ := json.Marshal([]any{})
	options, _ := json.Marshal([]string{"TT", "ONEME"})

	_, err = tx.Exec(ctx,
		`INSERT INTO users
		 (id, phone, telegram_id, firstname, lastname, username,
		  profileoptions, options, accountstatus, updatetime, lastseen)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		userID, phone, nil, firstName, lastName, nil,
		profileOpts, options, 0, fmt.Sprintf("%d", nowMs), fmt.Sprintf("%d", nowS))
	if err != nil {
		return err
	}

	// user_data
	userConfig, _ := json.Marshal(common.DefaultUserSettings)
	emptyConfig := map[string]string{}
	chatConfig, _ := json.Marshal(emptyConfig)
	_, err = tx.Exec(ctx,
		`INSERT INTO user_data (phone, user_config, chat_config) VALUES ($1, $2, $3)`,
		phone, userConfig, chatConfig)
	if err != nil {
		return err
	}

	// Дефолтная папка
	_, err = tx.Exec(ctx,
		`INSERT INTO user_folders (id, phone, title, sort_order)
		 VALUES ('all.chat.folder', $1, 'Все', 0)`, phone)
	if err != nil {
		return err
	}

	// Удаляем токен
	_, err = tx.Exec(ctx, "DELETE FROM auth_tokens WHERE token_hash = $1", hashedToken)
	if err != nil {
		return err
	}

	// Создаём сессию
	if deviceType == "" {
		deviceType = "ANDROID"
	}
	if deviceName == "" {
		deviceName = "Unknown"
	}
	geo := a.Tools.GetGeo(ip)
	_, err = tx.Exec(ctx,
		`INSERT INTO tokens (phone, token_hash, device_type, device_name, location, time)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		phone, hashedLogin, deviceType, deviceName, geo, nowMs)
	if err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Генерируем профиль
	includeProfileOptions := !a.CheckLegacyVersion(appVersion)
	phoneInt, _ := strconv.ParseInt(phone, 10, 64)
	profile := a.Tools.GenerateProfile(common.GenerateProfileParams{
		ID:                    &userID,
		Phone:                 &phoneInt,
		UpdateTime:            &nowMs,
		FirstName:             firstName,
		LastName:              lastName,
		Options:               []any{"tt","oneme"},
		AccountStatus:         intPtr(0),
		IncludeProfileOptions: includeProfileOptions,
	})

	respPayload := map[string]any{
		"userToken": "0",
		"profile":   profile,
		"tokenType": "LOGIN",
		"token":     login,
	}

	packet, _ := a.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.AuthConfirm, respPayload)
	return w.Send(packet)
}

// Login — авторизация клиента.
func (a *AuthProcessors) Login(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	appVersion string,
) (phone int64, userID int64, tokenHash string, err error) {
	/*
	{
		"bannersSync":1790497016071,
		"chatCacheFingerprint":
		"...",
		"draftsSync":1790497016069,
		"callsSync":1790452254331,
		"exp":{
			"chatsCountGroups":"DTI="
		},
		"token":"...",
		"presenceSync":1790358399000,
		"configHash":"0",
		"contactsSync":1790358102804,
		"chatsSync":1790452254331,
		"interactive":true,
		"lastLogin":1790497016069
	}
	*/

	/*
	var payload map[string]any
	if err := msgpack.Unmarshal(payloadBytes.([]byte), &payload); err != nil {
		a.SendError(ctx, w, int64(seq), common.Login, common.ErrInvalidPayload)
		return 0, 0, "", nil
	}
	*/
	
	// Берем только неоюходимы поля - в разных версиях клиента список полей пополняется
	var m models.LoginPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { 
		a.SendError(ctx, w, int64(seq), common.Login, common.ErrInvalidPayload)
		return 0, 0, "", nil
	}

	//token, _ := payload["token"].(string)
	token := m.Token
	if token == "" {
		a.SendError(ctx, w, int64(seq), common.Login, common.ErrInvalidPayload)
		return 0, 0, "", nil
	}

	hashedToken := sha256Hex(token)

	// Ищем токен
	var phoneStr string
	err = a.DBPool.QueryRow(ctx,
		"SELECT phone FROM tokens WHERE token_hash = $1", hashedToken).Scan(&phoneStr)
	if err == pgx.ErrNoRows {
		a.SendError(ctx, w, int64(seq), common.Login, common.ErrInvalidToken)
		return 0, 0, "", nil
	}
	if err != nil {
		return 0, 0, "", err
	}

	// Аккаунт
	var user userRow

	err = a.DBPool.QueryRow(ctx,
		`SELECT id, phone, avatar_id, description, updatetime, firstname, lastname,
		        options, accountstatus, profileoptions, username
		 FROM users WHERE phone = $1`, phoneStr,
	).Scan(&user.ID, &user.Phone, &user.AvatarID, &user.Description, &user.UpdateTime,
		&user.Firstname, &user.Lastname, &user.Options, &user.AccountStatus,
		&user.ProfileOptions, &user.Username)
	if err != nil {
		return 0, 0, "", err
	}

	// user_data
	var userConfig []byte
	err = a.DBPool.QueryRow(ctx,
		"SELECT user_config FROM user_data WHERE phone = $1", phoneStr).Scan(&userConfig)
	if err != nil {
		return 0, 0, "", err
	}

	// Чаты пользователя
	rows, err := a.DBPool.Query(ctx,
		"SELECT chat_id FROM chat_participants WHERE user_id = $1", user.ID)
	if err != nil {
		return 0, 0, "", err
	}
	var chatIDs []int64
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err != nil {
			rows.Close()
			return 0, 0, "", err
		}
		chatIDs = append(chatIDs, cid)
	}
	rows.Close()

	// Обновляем user_config
	updatedConfig, err := a.Tools.UpdateUserConfig(ctx, a.DBPool, phoneStr, userConfig,
		common.DefaultUserSettings)
	if err != nil {
		return 0, 0, "", err
	}

	// Профиль
	profile := a.buildAccountProfile(user, appVersion)

	// Чаты
	chats, err := a.Tools.GenerateChats(ctx, a.DBPool, chatIDs, user.ID, true, a.Type)
	if err != nil {
		return 0, 0, "", err
	}

	// Контакты
	contacts, err := a.Tools.CollectUserContacts(ctx, a.DBPool, user.ID, a.Config.AvatarBaseURL)
	if err != nil {
		return 0, 0, "", err
	}

	// Presence
	contactIDs := make([]int64, 0, len(contacts))
	for _, c := range contacts {
		if id, ok := c["id"].(int64); ok {
			contactIDs = append(contactIDs, id)
		}
	}
	presence, err := a.Tools.CollectPresence(ctx, a.DBPool, contactIDs, a.API.GetSessions())
	if err != nil {
		return 0, 0, "", err
	}

	// Формируем payload через динамические структуры
	/*
	respPayload := map[string]any{
		"profile":      profile,
		"chats":        chats,
		"chatMarker":   0,
		"messages":     map[string]any{},
		"contacts":     contacts,
		"presence":     presence,
		"config": map[string]any{
			"hash":   "0",
			"server": a.OnemeConfig,
			"user":   updatedConfig,
		},
		"token":            token,
		"videoChatHistory": false,
		"time":             time.Now().UnixMilli(),
	}
	*/

	// Формируем payload через статические структуры - очень быстро и занимает меньше памяти
	respPayload := models.LoginResponse{
		Profile:      profile,
		Chats:        chats,
		ChatMarker:   0,
		//Messages:     //map[string]any{},
		Contacts:     contacts,
		Presence:     presence,
		Config: models.ConfigResponse{
			Hash:   "0",
			Server: a.OnemeConfig,
			User:   updatedConfig,
		},
		Token:            token,
		VideoChatHistory: false,
		Time:             time.Now().UnixMilli(),
	}
	
	packet, _ := a.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.Login, respPayload)
	if err := w.Send(packet); err != nil {
		return 0, 0, "", err
	}
	
	// Баннеры
	_ = a.SendBanners(ctx, w)

	phoneInt, _ := strconv.ParseInt(phoneStr, 10, 64)
	return phoneInt, user.ID, hashedToken, nil
}

// buildAccountProfile — собрать профиль из userRow.
func (a *AuthProcessors) buildAccountProfile(user userRow, appVersion string) map[string]any {
	includeProfileOptions := !a.CheckLegacyVersion(appVersion)

	var photoID *int64
	if user.AvatarID != nil && *user.AvatarID != "" {
		var id int64
		fmt.Sscanf(*user.AvatarID, "%d", &id)
		photoID = &id
	}

	var avatarURL string
	if photoID != nil {
		avatarURL = a.Config.AvatarBaseURL + fmt.Sprintf("%d", *photoID)
	}

	var description string
	if user.Description != nil {
		description = *user.Description
	}

	var lastName string
	if user.Lastname != nil {
		lastName = *user.Lastname
	}

	var options []any
	if user.Options != nil {
		_ = unmarshalJSON(user.Options, &options)
	}
	if options == nil {
		options = []any{}   // ← пустой массив, не nil
	}

	var profileOptions []any
	if user.ProfileOptions != nil {
		_ = unmarshalJSON(user.ProfileOptions, &profileOptions)
	}
	if profileOptions == nil {
		profileOptions = []any{}
	}

	var updateTime int64
	if user.UpdateTime != nil {
		fmt.Sscanf(*user.UpdateTime, "%d", &updateTime)
	}

	var username string
	if user.Username != nil {
		username = *user.Username
	}

	return a.Tools.GenerateProfile(common.GenerateProfileParams{
		ID:                    &user.ID,
		Phone:                 common.PhoneToInt64(user.Phone),
		AvatarURL:             avatarURL,
		PhotoID:               photoID,
		UpdateTime:            &updateTime,
		FirstName:             user.Firstname,
		LastName:              lastName,
		Options:               options,
		Description:           description,
		AccountStatus:         &user.AccountStatus,
		ProfileOptions:        profileOptions,
		IncludeProfileOptions: includeProfileOptions,
		Username:              username,
	})
}

// Logout — завершение сессии.
func (a *AuthProcessors) Logout(
	ctx context.Context,
	seq uint16,
	w classes.PacketWriter,
	hashedToken string,
) error {
	_, err := a.DBPool.Exec(ctx,
		"DELETE FROM tokens WHERE token_hash = $1", hashedToken)
	if err != nil {
		return err
	}

	packet, _ := a.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.Logout, nil)
	return w.Send(packet)

}


