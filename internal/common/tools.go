package common

import (
	"context"
	"crypto/rand"
	"github.com/goccy/go-json"
	"fmt"
	"log"
	"math/big"
	"net"
	"strings"
	"sync"
	"time"
	"bytes"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oschwald/geoip2-golang"

	"github.com/openmax-board/internal/oneme/models"
)

// Tools — утилиты. GeoIP база открывается один раз.
type Tools struct {
	Logger *log.Logger

	geoOnce   sync.Once
	geoDB     *geoip2.Reader
	geoDBPath string
	geoErr    error
}

func NewTools() *Tools {
	return &Tools{Logger: log.Default()}
}

// Client — «онлайн-клиент» в памяти сервера.
// Раньше это был dict, теперь — структура.
type Client struct {
	Status   int   // 2 = онлайн
	LastSeen int64 // unix time
	// ... добавить поля по мере необходимости
}

// PresenceProvider — интерфейс для получения статуса пользователя.
type PresenceProvider interface {
	GetStatus(userID int64) (status int, lastSeen int64, ok bool)
}

// parseJSONList — безопасный парсинг JSON-строки в слайс.
// Аналог json.loads(row.get("attaches") or "[]") с try/except.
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


// GenerateProfileParams — параметры для GenerateProfile.
// В Python это был длинный список kwargs. В Go — структура с optional-полями.
type GenerateProfileParams struct {
	ID                    *int64
	Phone                 *int64
	AvatarURL             string
	PhotoID               *int64
	UpdateTime            *int64
	FirstName             string
	LastName              string
	Options               []any   
	Description           string
	AccountStatus         *int
	ProfileOptions        []any
	IncludeProfileOptions bool
	Username              string
	CustomFirstname       string
	CustomLastname        string
	Blocked               bool
}

// GenerateProfile — генерация профиля пользователя.
func (t *Tools) GenerateProfile(p GenerateProfileParams) map[string]any {
	names := []map[string]any{
		{
			"name":      p.FirstName,
			"firstName": p.FirstName,
			"lastName":  p.LastName,
			"type":      "ONEME",
		},
	}

	contact := map[string]any{
		"id":               p.ID,
		"updateTime":       p.UpdateTime,
		"phone":            p.Phone,
		"names":            names,
		"options":          p.Options,
		"accountStatus":    p.AccountStatus,
		"location":         "RU",
		"country":          "RU", 
		"registrationTime": time.Now().UnixMilli(),
	}

	if p.AvatarURL != "" {
		contact["photoId"] = p.PhotoID
		contact["baseUrl"] = p.AvatarURL
		contact["baseRawUrl"] = p.AvatarURL
	}
	if p.Description != "" {
		contact["description"] = p.Description
	}
	if p.Username != "" {
		contact["link"] = "https://max.ru/" + p.Username
	}
	if p.CustomFirstname != "" {
		names = append(names, map[string]any{
			"name":      p.CustomFirstname,
			"firstName": p.CustomFirstname,
			"lastName":  p.CustomLastname,
			"type":      "CUSTOM",
		})
		contact["names"] = names
	}
	if p.Blocked {
		contact["status"] = "BLOCKED"
	}

	if p.IncludeProfileOptions {
		profileOpts := p.ProfileOptions
		if profileOpts == nil {
			profileOpts = []any{}   // ← не nil!
		}
		return map[string]any{
			"contact":        contact,
			"profileOptions": profileOpts,
		}
	}
	return contact
}

// GenerateProfileParamsTT — параметры для GenerateProfileTT.
type GenerateProfileParamsTT struct {
	ID              *int64
	Phone           *int64
	AvatarURL       string
	PhotoID         *int64
	UpdateTime      *int64
	FirstName       string
	LastName        string
	Options         []any
	Description     string
	Username        string
	CustomFirstname string
	CustomLastname  string
	Blocked         bool
}

// GenerateProfileTT — генерация профиля для ТамТам.
func (t *Tools) GenerateProfileTT(p GenerateProfileParamsTT) map[string]any {
	var name string
	if p.FirstName != "" && p.LastName != "" {
		name = p.FirstName + " " + p.LastName
	} else {
		name = p.FirstName
	}

	var customName string
	if p.CustomFirstname != "" && p.CustomLastname != "" {
		customName = p.CustomFirstname + " " + p.CustomLastname
	} else if p.CustomFirstname != "" {
		customName = p.CustomFirstname
	}

	contact := map[string]any{
		"id":         p.ID,
		"updateTime": p.UpdateTime,
		"phone":      p.Phone,
		"names": []map[string]any{
			{"name": name, "type": "TT"},
		},
		"options": p.Options,
	}

	if p.AvatarURL != "" {
		contact["photoId"] = p.PhotoID
		contact["baseUrl"] = p.AvatarURL
		contact["baseRawUrl"] = p.AvatarURL
	}
	if p.Description != "" {
		contact["description"] = p.Description
	}
	// ToDo check contact
	//if p.Username != "" {
	//	contact["link"] = "https://tt.me/" + p.Username
	//}
	if p.CustomFirstname != "" {
		contact["names"] = append(
			contact["names"].([]map[string]any),
			map[string]any{"name": customName, "type": "CUSTOM"},
		)
	}
	if p.Blocked {
		contact["status"] = "BLOCKED"
	}

	return contact
}

// GenerateChat — генерация чата.
func (t *Tools) GenerateChat(
	id, owner int64,
	chatType string,
	participants map[int64]int64,
	lastMessage models.MessageWireSend,
	lastEventTime int64,
	prevMessageID any,
) models.ChatResponse {
	
	var lastEvent any
	if lastEventTime > 0 {
		lastEvent = lastEventTime
	} else {
		//lastEvent = nil
		lastEvent = 0
	}

	/*
	return map[string]any{
		"id":                        id,
		"type":                      chatType,
		"status":                    "ACTIVE",
		"owner":                     owner,
		"participants":              participants,
		"lastMessage":               lastMessage,
		"lastEventTime":             lastEvent,
		"lastDelayedUpdateTime":     0,
		"lastFireDelayedErrorTime":  0,
		"created":                   lastEvent, // old 1, // ToDo check this
		"cid":                       id,
		"prevMessageId":             prevMessageID,
		"joinTime":                  lastEvent, // old 1, // ToDo check this
		"modified":                  lastEvent,
	}
	*/

	return models.ChatResponse{
		ID:                        id,
		Type:                      chatType,
		Status:                    "ACTIVE",
		Owner:                     owner,
		Participants:              participants,
		LastMessage:               lastMessage,
		LastEventTime:             toInt64(lastEvent),
		LastDelayedUpdateTime:     0,
		LastFireDelayedErrorTime:  0,
		Created:                   1, // ToDo check this lastEvent
		CID:                       id,
		PrevMessageId:             toInt64(prevMessageID),
		JoinTime:                  1, // ToDo check this lastEvent
		Modified:                  toInt64(lastEvent),
	}
	
}

// GenerateChats — генерация списка чатов для клиента.
func (t *Tools) GenerateChats(
	ctx context.Context,
	pool *pgxpool.Pool,
	chatIDs []int64,
	senderID int64,
	includeFavourites bool,
	protocolType string,
) ([]models.ChatResponse, error) {
	chats := []models.ChatResponse{} // empty array

	for _, chatID := range chatIDs {
		var row struct {
			ID    int64
			Owner int64
			Type  string
		}
		err := pool.QueryRow(ctx,
			"SELECT id, owner, type FROM chats WHERE id = $1", chatID,
		).Scan(&row.ID, &row.Owner, &row.Type)

		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			fmt.Printf("[TOOLS] GenerateChats query chats error:%v", err)
			return chats, fmt.Errorf("query chat %d: %w", chatID, err)
		}

		if row.Type != "DIALOG" {
			continue
		}

		message, messageTime, err := t.GetLastMessage(ctx, pool, chatID, protocolType)
		if err != nil {
			fmt.Printf("[TOOLS] GenerateChats GetLastMessage error:%v", err)
			return chats, err
		}

		participantIDs, err := t.GetChatParticipants(ctx, pool, chatID)
		if err != nil {
			fmt.Printf("[TOOLS] GenerateChats GetChatParticipants error:%v", err)
			return chats, err
		}

		participants, err := t.GetParticipantLastActivity(ctx, pool, chatID, participantIDs)
		if err != nil {
			fmt.Printf("[TOOLS] GenerateChats GetParticipantLastActivity error:%v", err)
			return chats, err
		}

		prevMessageID, err := t.GetPreviousMessageID(ctx, pool, chatID, protocolType)
		if err != nil {
			fmt.Printf("[TOOLS] GenerateChats GetPreviousMessageID error:%v", err)
			return chats, err
		}

		chats = append(chats, t.GenerateChat(
			row.ID, row.Owner, row.Type, participants,
			message, messageTime, prevMessageID,
		))
	}

	if includeFavourites {
		favouriteChatID := -senderID
		message, messageTime, err := t.GetLastMessage(ctx, pool, favouriteChatID, protocolType)
		if err != nil {
			fmt.Printf("[TOOLS] GenerateChats includeFavourites GetLastMessage error:%v", err)
			return chats, err
		}

		clientChatID := senderID ^ senderID // = 0
		participants, err := t.GetParticipantLastActivity(ctx, pool, favouriteChatID, []int64{senderID})
		if err != nil {
			fmt.Printf("[TOOLS] GenerateChats includeFavourites GetParticipantLastActivity error:%v", err)
			return chats, err
		}

		prevMessageID, err := t.GetPreviousMessageID(ctx, pool, favouriteChatID, protocolType)
		if err != nil {
			fmt.Printf("[TOOLS] GenerateChats includeFavourites GetPreviousMessageID error:%v", err)
			return chats, err
		}

		chats = append(chats, t.GenerateChat(
			clientChatID, senderID, "DIALOG", participants,
			message, messageTime, prevMessageID,
		))
	}

	return chats, nil
}

// ContactInput — входной контакт для GenerateContacts.
type ContactInput struct {
	ID        int64
	Firstname string
	Lastname  string
	Blocked   bool
}

// GenerateContacts — генерация контакт-листа.
func (t *Tools) GenerateContacts(
	ctx context.Context,
	pool *pgxpool.Pool,
	contacts []ContactInput,
	avatarBaseURL string,
) ([]map[string]any, error) {
	result := []map[string]any{}

	for _, c := range contacts {
		var user userRow
		err := pool.QueryRow(ctx,
			`SELECT id, phone, avatar_id, description, updatetime, firstname, lastname,
			        options, accountstatus, username
			 FROM users WHERE id = $1`, c.ID,
		).Scan(&user.ID, &user.Phone, &user.AvatarID, &user.Description, &user.UpdateTime,
			&user.Firstname, &user.Lastname, &user.Options, &user.AccountStatus, &user.Username)

		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}

		var photoID *int64
		if user.AvatarID != nil && *user.AvatarID != "" {
			var id int64
			fmt.Sscanf(*user.AvatarID, "%d", &id)
			photoID = &id
		}

		var avatarURL string
		if photoID != nil {
			avatarURL = avatarBaseURL + fmt.Sprintf("%d", *photoID)
		}

		var description string
		if user.Description != nil {
			description = *user.Description
		}

		var lastName string
		if user.Lastname != nil {
			lastName = *user.Lastname
		}

		//var optionsMap map[string]any
		//_ = unmarshalJSON(user.Options, &optionsMap)

		var optionsMap []any
		if user.Options != nil {
			_ = unmarshalJSON(user.Options, &optionsMap)
		}
		if optionsMap == nil {
			optionsMap = []any{}   // ← пустой массив, не nil
		}

		var updateTime int64
		if user.UpdateTime != nil {
			fmt.Sscanf(*user.UpdateTime, "%d", &updateTime)
		}

		var username string
		if user.Username != nil {
			username = *user.Username
		}

		profile := t.GenerateProfile(GenerateProfileParams{
			ID:                    &user.ID,
			Phone:                 StrToPtrInt64(user.Phone),
			AvatarURL:             avatarURL,
			PhotoID:               photoID,
			UpdateTime:            &updateTime,
			FirstName:             user.Firstname,
			LastName:              lastName,
			Options:               optionsMap,
			Description:           description,
			AccountStatus:         &user.AccountStatus,
			IncludeProfileOptions: false,
			Username:              username,
			CustomFirstname:       c.Firstname,
			CustomLastname:        c.Lastname,
			Blocked:               c.Blocked,
		})

		result = append(result, profile)
	}

	return result, nil
}

// CollectUserContacts — собрать все контакты пользователя.
func (t *Tools) CollectUserContacts(
	ctx context.Context,
	pool *pgxpool.Pool,
	ownerID int64,
	avatarBaseURL string,
) ([]map[string]any, error) {
	rows, err := pool.Query(ctx,
		`SELECT contact_id, custom_firstname, custom_lastname, is_blocked
		 FROM contacts WHERE owner_id = $1 AND is_blocked = FALSE`, ownerID)
	if err != nil {
		if err == pgx.ErrNoRows {
			fmt.Printf("[TOOLS] CollectUserContacts - no contacts -return nil")
			return nil, nil
		} else {
			fmt.Printf("[TOOLS] CollectUserContacts owner:%d error:%v", ownerID, err)
			return nil, err
		}
	}
	defer rows.Close()

	var contacts []ContactInput
	for rows.Next() {
		var c ContactInput
		var firstname, lastname *string
		if err := rows.Scan(&c.ID, &firstname, &lastname, &c.Blocked); err != nil {
			return nil, err
		}
		if firstname != nil {
			c.Firstname = *firstname
		}
		if lastname != nil {
			c.Lastname = *lastname
		}
		contacts = append(contacts, c)
	}

	return t.GenerateContacts(ctx, pool, contacts, avatarBaseURL)
}

// InsertMessage — добавить сообщение в БД.
// Возвращает (message_id, previous_message_id, message_time).
func (t *Tools) InsertMessage(
	ctx context.Context,
	pool *pgxpool.Pool,
	chatID, senderID int64,
	text string,
	attaches, elements []any,
	cid, msgType string,
) (int64, int64, int64, error) {
	
	var prevMessageID int64
	err := pool.QueryRow(ctx,
		`SELECT id FROM messages WHERE chat_id = $1 ORDER BY time DESC LIMIT 1`,
		chatID).Scan(&prevMessageID)
	if err != nil {
		prevMessageID = 0
	}

	if attaches == nil {
		attaches = []any{}
	}
	if elements == nil {
		elements = []any{}
	}

	messageTime := time.Now().UnixMilli()

	randPart, _ := rand.Int(rand.Reader, big.NewInt(900))
	messageID := time.Now().UnixMicro()*1000 + 100 + randPart.Int64()

	attachesJSON, _ := json.Marshal(attaches)
	elementsJSON, _ := json.Marshal(elements)

	const insertMsg = `
	INSERT INTO messages (id, chat_id, sender, "time", text, attaches, cid, elements, type)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	ON CONFLICT (chat_id, cid) DO UPDATE SET cid = messages.cid
	RETURNING id, "time"
	`
	var savedID, savedTime int64
	err = pool.QueryRow(ctx, insertMsg,
		messageID, chatID, senderID, messageTime, text,
		attachesJSON, cid, elementsJSON, msgType,
	).Scan(&savedID, &savedTime)
	
	if err != nil {
		t.Logger.Printf("[TOOLS] InsertMessage error: %v", err)
		return 0, 0, 0, err
	}

	//t.Logger.Printf("[TOOLS] InsertMessage chat=%d cid=%s savedID=%d savedTime=%d prev=%d",
	//	chatID, cid, savedID, savedTime, prevMessageID)

	return savedID, prevMessageID, savedTime, nil
}

// UpdateMessage — отредактировать сообщение в БД.
// Возвращает (message).
func (t *Tools) UpdateMessage(
	ctx context.Context,
	pool *pgxpool.Pool,
	chatID, messageID int64,
	text string,
	attaches, elements []any,
) (any, error) {
	
	if attaches == nil {
		attaches = []any{}
	}
	if elements == nil {
		elements = []any{}
	}

	attachesJSON, _ := json.Marshal(attaches)
	elementsJSON, _ := json.Marshal(elements)

	var rowsAffected int64

	result, err := pool.Exec(ctx, "UPDATE messages set text = $1, attaches = $2, elements = $3 where chat_id = $4 and id = $5", 
		text, attachesJSON, elementsJSON, chatID, messageID)
	if err != nil {
		t.Logger.Printf("[TOOLS] UpdateMessage error: %v", err)
		return nil, err
	}

	rowsAffected = result.RowsAffected()

	t.Logger.Printf("[TOOLS] UpdateMessage chat=%d  updatedID=%d rowsAffected=%d", chatID, messageID, rowsAffected)

	if rowsAffected == 0 {
		t.Logger.Printf("[TOOLS] UpdateMessage error: MESSAGE NOT FOUND: %d", messageID)
		t.Logger.Printf("\nselect from messages where chat_id = %d and id = %d", chatID, messageID)
		return nil, err
	}

	wire, err := t.GetMessageByID(ctx, pool, messageID)
	if err != nil {
		t.Logger.Printf("[TOOLS] UpdateMessage error: %v", err)
		return nil, err
	}

	if wire == nil {
		t.Logger.Printf("[TOOLS] UpdateMessage error: message not found for select")
		return nil, err
	}

	messageTime := time.Now().UnixMilli()

	wireUpdated := models.MessageWireEdit{
		ID:           normalizeNumbers(wire.(models.MessageWire).ID), //строка ???.
		CID:          wire.(models.MessageWire).CID,
		Time:         wire.(models.MessageWire).Time,
		Type:         "USER",
		Sender:       wire.(models.MessageWire).Sender,
		Text:         wire.(models.MessageWire).Text,
		Attaches:     wire.(models.MessageWire).Attaches,
		Elements:	  wire.(models.MessageWire).Elements, // только в уведомлениях и редактировании
		ReactionInfo: wire.(models.MessageWire).ReactionInfo,
		UpdateTime:   messageTime,
		Status:		  "EDITED",
	}

	return wireUpdated, nil
}

// DeleteMessage — удалить сообщения в БД.
// Возвращает (rowsAffected)
func (t *Tools) DeleteMessage(
	ctx context.Context,
	pool *pgxpool.Pool,
	chatID int64, 
	senderID int64,
	messageIDS []int64,
) (int64, error) {
	
	var affected int64

	result, err := pool.Exec(ctx, "DELETE FROM messages WHERE chat_id = $1 and sender = $2 and id = ANY($3)", 
		chatID, senderID, messageIDS)
	if err != nil {
		t.Logger.Printf("[TOOLS] DeleteMessage error: %v", err)
		return 0, err
	}
	affected = result.RowsAffected()

	//t.Logger.Printf("[TOOLS] DeleteMessage chat=%d affected=%v", chatID, affected)

	return affected, nil
}

// GetLastMessage — получить последнее сообщение в чате.
func (t *Tools) GetLastMessage(
	ctx context.Context,
	pool *pgxpool.Pool,
	chatID int64,
	protocolType string,
) (models.MessageWireSend, int64, error) {
	rows, err := pool.Query(ctx,
		"SELECT * FROM messages WHERE chat_id = $1 ORDER BY time DESC LIMIT 1", chatID)
	if err != nil {
		if err == pgx.ErrNoRows {
			return models.MessageWireSend{}, 0, nil
		}
		return models.MessageWireSend{}, 0, err
	}
	defer rows.Close()

	if !rows.Next() {
		return models.MessageWireSend{}, 0, nil
	}

	row, err := rows.Values()
	if err != nil {
		return models.MessageWireSend{}, 0, err
	}

	fieldDescs := rows.FieldDescriptions()
	rowMap := make(map[string]any, len(fieldDescs))
	for i, fd := range fieldDescs {
		rowMap[string(fd.Name)] = row[i]
	}

	attaches := parseJSONList(rowMap["attaches"])
	//elements := parseJSONList(rowMap["elements"])
	
	msg := models.MessageWireSend{
		ID:           toInt64(rowMap["id"]),
		CID:          toInt64(rowMap["cid"]),
		//ChatID:       chatID,
		Time:         toInt64(rowMap["time"]),
		Type:         strOrDefault(rowMap["type"], "USER"),
		Sender:       toInt64(rowMap["sender"]),
		Text:         strOrDefault(rowMap["text"], ""),
		Attaches:     attaches,
		//Elements:     elements,
		ReactionInfo: models.EmptyResponse{},
	}

	return msg, int64(msg.Time), nil
}

// GetLastMessage — получить последнее сообщение в чате.
func (t *Tools) GetMessageByID(
	ctx context.Context,
	pool *pgxpool.Pool,
	messageID int64,
) (any, error) {
	rows, err := pool.Query(ctx,
		"SELECT * FROM messages WHERE id = $1 ORDER BY time DESC LIMIT 1", messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if !rows.Next() {
		return nil, nil
	}

	row, err := rows.Values()
	if err != nil {
		return nil, err
	}

	fieldDescs := rows.FieldDescriptions()
	rowMap := make(map[string]any, len(fieldDescs))
	for i, fd := range fieldDescs {
		rowMap[string(fd.Name)] = row[i]
	}

	attaches := parseJSONList(rowMap["attaches"])
	elements := parseJSONList(rowMap["elements"])
	
	msg := models.MessageWire{
		ID:           toInt64(rowMap["id"]),
		CID:          toInt64(rowMap["cid"]),
		ChatID:       toInt64(rowMap["chat_id"]),
		Time:         toInt64(rowMap["time"]),
		Type:         strOrDefault(rowMap["type"], "USER"),
		Sender:       toInt64(rowMap["sender"]),
		Text:         strOrDefault(rowMap["text"], ""),
		Attaches:  	  attaches,
		Elements:     elements,
		ReactionInfo: models.EmptyResponse{},
	}

	return msg, nil
}

// GetPreviousMessageID — ID предыдущего сообщения.
func (t *Tools) GetPreviousMessageID(
	ctx context.Context,
	pool *pgxpool.Pool,
	chatID int64,
	protocolType string,
) (any, error) {
	var id int64
	err := pool.QueryRow(ctx,
		`SELECT id FROM messages WHERE chat_id = $1 ORDER BY time DESC LIMIT 1 OFFSET 1`,
		//`SELECT id FROM messages WHERE chat_id = $1 ORDER BY time DESC LIMIT 1`,
		chatID).Scan(&id)
	if err != nil {
		if err == pgx.ErrNoRows {
			return 0, nil
		} else {
			fmt.Printf("[TOOLS] GetPreviousMessageID error:%v", err)
			return 0, err
		}
	}

	if protocolType == "mobile" {
		return id, nil
	}
	return fmt.Sprintf("%d", id), nil
}

// GetParticipantLastActivity — {participant_id: last_activity_time}.
func (t *Tools) GetParticipantLastActivity(
	ctx context.Context,
	pool *pgxpool.Pool,
	chatID int64,
	participantIDs []int64,
) (map[int64]int64, error) {
	if len(participantIDs) == 0 {
		return map[int64]int64{}, nil
	}

	// $1 = chatID, $2..$N = participantIDs
	placeholders := make([]string, len(participantIDs))
	args := make([]any, 0, len(participantIDs)+1)
	args = append(args, chatID)
	for i, pid := range participantIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+2)
		args = append(args, pid)
	}

	query := fmt.Sprintf(`
		SELECT sender, MAX(time) as last_time
		FROM messages
		WHERE chat_id = $1 AND sender IN (%s)
		GROUP BY sender
	`, strings.Join(placeholders, ","))

	rows, err := pool.Query(ctx, query, args...)
	if err != nil {
		if err == pgx.ErrNoRows {
			fmt.Printf("[TOOLS] GetParticipantLastActivity - no participants - return nil, nil")
			return map[int64]int64{}, nil
		} else {
			fmt.Printf("[TOOLS] GetParticipantLastActivity error:%v", err)
			return nil, err
		}
	}
	defer rows.Close()

	// Инициализация нулями
	result := make(map[int64]int64, len(participantIDs))
	//now := time.Now().UnixMilli()
	for _, pid := range participantIDs {
		result[pid] = 0 // now
	}

	for rows.Next() {
		var sender int64
		var lastTime *int64
		if err := rows.Scan(&sender, &lastTime); err != nil {
			return nil, err
		}
		if lastTime != nil {
			result[sender] = *lastTime
		}
	}

	return result, nil
}

// GetChatParticipants — ID участников чата.
func (t *Tools) GetChatParticipants(
	ctx context.Context,
	pool *pgxpool.Pool,
	chatID int64,
) ([]int64, error) {
	
	ids := []int64{}
	
	rows, err := pool.Query(ctx,
		"SELECT user_id FROM chat_participants WHERE chat_id = $1", chatID)
	if err != nil {
		if err == pgx.ErrNoRows {
			fmt.Printf("[TOOLS] GetChatParticipants - no participants - return nil, nil")
			return ids, nil
		} else {
			fmt.Printf("[TOOLS] GetChatParticipants error:%v", err)
			return ids, err
		}
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return ids, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// AuthRequired — выполнить действие только если есть телефон.
func (t *Tools) AuthRequired(userPhone string, fn func() error) error {
	if userPhone != "" {
		return fn()
	}
	return nil
}

// UpdateUserConfig — обновить user_config из БД при изменении.
func (t *Tools) UpdateUserConfig(
	ctx context.Context,
	pool *pgxpool.Pool,
	phone string,
	userSettingsJSON []byte,
	defaultSettings map[string]any,
) (map[string]any, error) {
	var userConfig map[string]any
	if err := unmarshalJSON(userSettingsJSON, &userConfig); err != nil {
		userConfig = map[string]any{}
	}

	// merge: default + user (user перезаписывает default)
	updated := make(map[string]any, len(defaultSettings)+len(userConfig))
	for k, v := range defaultSettings {
		updated[k] = v
	}
	for k, v := range userConfig {
		updated[k] = v
	}

	// Сравниваем через JSON
	a, _ := json.Marshal(updated)
	b, _ := json.Marshal(userConfig)
	if string(a) != string(b) {
		newJSON, _ := json.Marshal(updated)
		_, err := pool.Exec(ctx,
			"UPDATE user_data SET user_config = $1 WHERE phone = $2",
			newJSON, phone)
		if err != nil {
			fmt.Printf("[TOOLS] UpdateUserConfig error:%v", err)
			return nil, err
		}
	}

	return updated, nil
}

// CollectPresence — собрать статусы пользователей.
func (t *Tools) CollectPresence(
	ctx context.Context,
	pool *pgxpool.Pool,
	contactIDs []int64,
	provider PresenceProvider,
) (map[string]map[string]any, error) {
	now := time.Now().Unix()
	presence := map[string]map[string]any{}
	var dbLookupIDs []int64

	for _, cid := range contactIDs {
		status, lastSeen, ok := provider.GetStatus(cid)

		if ok && status == 2 {
			presence[fmt.Sprintf("%d", cid)] = map[string]any{
				"seen":   now,
				"status": 2,
			}
		} else if ok && lastSeen > 0 {
			presence[fmt.Sprintf("%d", cid)] = map[string]any{
				"seen": lastSeen,
			}
		} else {
			dbLookupIDs = append(dbLookupIDs, cid)
		}
	}

	for _, cid := range dbLookupIDs {
		var lastseen string
		err := pool.QueryRow(ctx,
			"SELECT lastseen FROM users WHERE id = $1", cid).Scan(&lastseen)
		if err == nil && lastseen != "" {
			presence[fmt.Sprintf("%d", cid)] = map[string]any{"seen": toInt64(lastseen)}
		}
		if err != nil && err != pgx.ErrNoRows {
			fmt.Printf("[TOOLS] CollectPresence error:%v", err)
		}
	}

	return presence, nil
}

// GenerateUserID — сгенерировать уникальный ID.
func (t *Tools) GenerateUserID(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	for {
		n, err := rand.Int(rand.Reader, big.NewInt(2_147_383_647))
		if err != nil {
			return 0, err
		}
		userID := n.Int64() + 100_000

		var exists int64
		err = pool.QueryRow(ctx,
			"SELECT id FROM users WHERE id = $1", userID).Scan(&exists)
		if err == pgx.ErrNoRows {
			return userID, nil
		}
		if err != nil {
			fmt.Printf("[TOOLS] GenerateUserID error:%v", err)
			return 0, err
		}
	}
}

// ContactIsBlocked — проверить, заблокирован ли контакт.
func (t *Tools) ContactIsBlocked(
	ctx context.Context,
	pool *pgxpool.Pool,
	ownerID, contactID int64,
) (bool, error) {
	var exists int
	err := pool.QueryRow(ctx,
		`SELECT 1 FROM contacts
		 WHERE owner_id = $1 AND contact_id = $2 AND is_blocked = TRUE`,
		ownerID, contactID).Scan(&exists)

	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// SetGeoDBPath — вызывается один раз при старте сервера.
func (t *Tools) SetGeoDBPath(path string) {
	t.geoDBPath = path
}

// initGeoDB — ленивая инициализация GeoIP.
// Вызывается при первом GetGeo. Если путь пустой — база не открывается.
func (t *Tools) initGeoDB() {
	if t.geoDBPath == "" {
		t.geoErr = fmt.Errorf("geo_db_path is empty")
		return
	}
	db, err := geoip2.Open(t.geoDBPath)
	if err != nil {
		t.geoErr = err
		t.Logger.Printf("failed to open GeoIP DB at %s: %v", t.geoDBPath, err)
		return
	}
	t.geoDB = db
	t.Logger.Printf("GeoIP DB loaded from %s", t.geoDBPath)
}

// GetGeo — страна по IP.
// Безопасно для конкурентных вызовов.
func (t *Tools) GetGeo(ip string) string {
	t.geoOnce.Do(t.initGeoDB)

	if t.geoErr != nil || t.geoDB == nil {
		return "Localhost Federation"
	}

	parsedIP := net.ParseIP(ip)
	if parsedIP == nil {
		return "Localhost Federation"
	}

	record, err := t.geoDB.Country(parsedIP)
	if err != nil || record == nil {
		return "Localhost Federation"
	}

	// Ищем русское название, потом английское, потом fallback
	name := record.Country.Names["ru"]
	if name == "" {
		name = record.Country.Names["en"]
	}
	if name == "" {
		return "Localhost Federation"
	}
	return name
}

// Close — вызывается при graceful shutdown.
func (t *Tools) Close() {
	if t.geoDB != nil {
		_ = t.geoDB.Close()
	}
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



