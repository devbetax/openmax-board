package processors

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/oneme/models"
)

type ContactsProcessors struct {
	*classes.BaseProcessor
}

func NewContactsProcessors(pool *pgxpool.Pool, a *api.API, tools *common.Tools, procType string) *ContactsProcessors {
	return &ContactsProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// ContactList — список контактов.
func (p *ContactsProcessors) ContactList(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	userID int64,
) error {
	var m models.ContactListPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ContactList, common.ErrInvalidPayload) }
	
	contactList := []map[string]any{}

	if m.Status == "BLOCKED" {
		var rows pgx.Rows
		var err error
		if m.Count != nil && *m.Count > 0 {
			rows, err = p.DBPool.Query(ctx,
				`SELECT contact_id, custom_firstname, custom_lastname
				 FROM contacts WHERE owner_id = $1 AND is_blocked = TRUE LIMIT $2`,
				userID, *m.Count)
		} else {
			rows, err = p.DBPool.Query(ctx,
				`SELECT contact_id, custom_firstname, custom_lastname
				 FROM contacts WHERE owner_id = $1 AND is_blocked = TRUE`,
				userID)
		}
		if err != nil {
			return err
		}
		defer rows.Close()

		var inputs []common.ContactInput
		for rows.Next() {
			var c common.ContactInput
			var first, last *string
			if err := rows.Scan(&c.ID, &first, &last); err != nil {
				return err
			}
			if first != nil {
				c.Firstname = *first
			}
			if last != nil {
				c.Lastname = *last
			}
			c.Blocked = true
			inputs = append(inputs, c)
		}

		contactList, _ = p.Tools.GenerateContacts(ctx, p.DBPool, inputs, p.Config.AvatarBaseURL)
	}

	respPayload := map[string]any{"contacts": contactList}
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ContactList, respPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// ContactUpdate — ADD/REMOVE/BLOCK/UNBLOCK/UPDATE.
func (p *ContactsProcessors) ContactUpdate(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	userID int64,
) error {
	var m models.ContactUpdatePayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ContactUpdate, common.ErrInvalidPayload) }
	
	contactID := m.ContactID
	var firstName, lastName string
	if m.FirstName != nil {
		firstName = *m.FirstName
	}
	if m.LastName != nil {
		lastName = *m.LastName
	}

	switch m.Action {
	case "ADD":
		return p.contactAdd(ctx, seq, w, userID, contactID, firstName, lastName)
	case "REMOVE":
		_, err := p.DBPool.Exec(ctx,
			"DELETE FROM contacts WHERE owner_id = $1 AND contact_id = $2",
			userID, contactID)
		if err != nil {
			return err
		}
		return p.sendOK(ctx, w, seq, common.ContactUpdate, nil)

	case "BLOCK":
		return p.contactBlock(ctx, seq, w, userID, contactID, firstName, lastName, true)
	case "UNBLOCK":
		return p.contactBlock(ctx, seq, w, userID, contactID, firstName, lastName, false)
	case "UPDATE":
		return p.contactUpdateCustom(ctx, seq, w, userID, contactID, firstName, lastName)
	}

	return nil
}

// contactAdd — добавление контакта + создание диалога.
func (p *ContactsProcessors) contactAdd(
	ctx context.Context,
	seq uint16,
	w classes.PacketWriter,
	userID, contactID int64,
	firstName, lastName string,
) error {
	tx, err := p.DBPool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Проверяем, что контакт существует
	var user userRow
	
	err = tx.QueryRow(ctx,
		`SELECT id, phone, avatar_id, updatetime, firstname, lastname,
		        options, accountstatus, description, username
		 FROM users WHERE id = $1`, contactID,
	).Scan(&user.ID, &user.Phone, &user.AvatarID, &user.UpdateTime,
		&user.Firstname, &user.Lastname, &user.Options, &user.AccountStatus,
		&user.Description, &user.Username)
	if err == pgx.ErrNoRows {
		return p.SendError(ctx, w, int64(seq), common.ContactUpdate, common.ErrContactNotFound)
	}
	if err != nil {
		return err
	}

	// Проверяем, что контакт не добавлен
	var existing int64
	err = tx.QueryRow(ctx,
		"SELECT 1 FROM contacts WHERE owner_id = $1 AND contact_id = $2",
		userID, contactID).Scan(&existing)
	if err == nil {
		return p.SendError(ctx, w, int64(seq), common.ContactUpdate, common.ErrContactAlreadyAdded)
	}
	if err != pgx.ErrNoRows {
		return err
	}

	// Добавляем контакт
	_, err = tx.Exec(ctx,
		`INSERT INTO contacts (owner_id, contact_id, custom_firstname, custom_lastname, is_blocked)
		 VALUES ($1, $2, $3, $4, FALSE)`,
		userID, contactID, firstName, lastName)
	if err != nil {
		return err
	}

	// Создаём диалог, если нет
	chatID := userID ^ contactID
	var chatExists int64
	err = tx.QueryRow(ctx, "SELECT 1 FROM chats WHERE id = $1", chatID).Scan(&chatExists)
	if err == pgx.ErrNoRows {
		_, err = tx.Exec(ctx,
			"INSERT INTO chats (id, owner, type) VALUES ($1, $2, $3)",
			chatID, userID, "DIALOG")
		if err != nil {
			return err
		}
		for _, uid := range []int64{userID, contactID} {
			_, err = tx.Exec(ctx,
				"INSERT INTO chat_participants (chat_id, user_id) VALUES ($1, $2)",
				chatID, uid)
			if err != nil {
				return err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Собираем профиль
	contact := p.buildContactProfile(user, firstName, lastName)

	packet, _ := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ContactUpdate,
		map[string]any{"contact": contact})
	return w.Send(packet)
}

// contactBlock — блокировка/разблокировка.
func (p *ContactsProcessors) contactBlock(
	ctx context.Context,
	seq uint16,
	w classes.PacketWriter,
	userID, contactID int64,
	firstName, lastName string,
	block bool,
) error {
	// Проверяем, есть ли контакт
	var exists int64
	err := p.DBPool.QueryRow(ctx,
		"SELECT 1 FROM contacts WHERE owner_id = $1 AND contact_id = $2",
		userID, contactID).Scan(&exists)

	if err == nil {
		// Обновляем существующий
		_, err = p.DBPool.Exec(ctx,
			"UPDATE contacts SET is_blocked = $1 WHERE owner_id = $2 AND contact_id = $3",
			block, userID, contactID)
		if err != nil {
			return err
		}
	} else if err == pgx.ErrNoRows {
		if !block {
			// UNBLOCK несуществующего — ошибка
			return p.SendError(ctx, w, int64(seq), common.ContactUpdate, common.ErrContactNotFound)
		}
		// BLOCK: проверяем существование юзера и добавляем
		var uExists int64
		err = p.DBPool.QueryRow(ctx, "SELECT 1 FROM users WHERE id = $1", contactID).Scan(&uExists)
		if err == pgx.ErrNoRows {
			return p.SendError(ctx, w, int64(seq), common.ContactUpdate, common.ErrUserNotFound)
		}
		if err != nil {
			return err
		}
		_, err = p.DBPool.Exec(ctx,
			`INSERT INTO contacts (owner_id, contact_id, custom_firstname, custom_lastname, is_blocked)
			 VALUES ($1, $2, $3, $4, TRUE)`,
			userID, contactID, firstName, lastName)
		if err != nil {
			return err
		}
	} else {
		return err
	}

	return p.sendOK(ctx, w, seq, common.ContactUpdate, nil)
}

// contactUpdateCustom — UPDATE (переименование).
func (p *ContactsProcessors) contactUpdateCustom(
	ctx context.Context,
	seq uint16,
	w classes.PacketWriter,
	userID, contactID int64,
	firstName, lastName string,
) error {
	// Проверяем существование контакта
	var exists int64
	err := p.DBPool.QueryRow(ctx,
		"SELECT 1 FROM contacts WHERE owner_id = $1 AND contact_id = $2",
		userID, contactID).Scan(&exists)
	if err == pgx.ErrNoRows {
		return p.SendError(ctx, w, int64(seq), common.ContactUpdate, common.ErrContactNotFound)
	}
	if err != nil {
		return err
	}

	// Обновляем
	_, err = p.DBPool.Exec(ctx,
		`UPDATE contacts SET custom_firstname = $1, custom_lastname = $2
		 WHERE owner_id = $3 AND contact_id = $4`,
		firstName, lastName, userID, contactID)
	if err != nil {
		return err
	}

	// Получаем пользователя
	var user userRow
	err = p.DBPool.QueryRow(ctx,
		`SELECT id, phone, avatar_id, updatetime, firstname, lastname,
		        options, accountstatus, description, username
		 FROM users WHERE id = $1`, contactID,
	).Scan(&user.ID, &user.Phone, &user.AvatarID, &user.UpdateTime,
		&user.Firstname, &user.Lastname, &user.Options, &user.AccountStatus,
		&user.Description, &user.Username)
	if err != nil {
		return err
	}

	contact := p.buildContactProfile(user, firstName, lastName)
	packet, _ := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ContactUpdate,
		map[string]any{"contact": contact})
	return w.Send(packet)
}

// ContactAddByPhone — добавить по телефону.
func (p *ContactsProcessors) ContactAddByPhone(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	userID int64,
) error {
	var m models.ContactAddByPhonePayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ContactAddByPhone, common.ErrInvalidPayload) }
	
	phone := common.NormalizePhone(m.Phone)
	var lastName string
	if m.LastName != nil {
		lastName = *m.LastName
	}

	tx, err := p.DBPool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Ищем пользователя по phone
	var user userRow
	err = tx.QueryRow(ctx,
		`SELECT id, phone, avatar_id, updatetime, firstname, lastname,
		        options, accountstatus, description, username
		 FROM users WHERE phone = $1`, phone,
	).Scan(&user.ID, &user.Phone, &user.AvatarID, &user.UpdateTime,
		&user.Firstname, &user.Lastname, &user.Options, &user.AccountStatus,
		&user.Description, &user.Username)
	if err == pgx.ErrNoRows {
		return p.SendError(ctx, w, int64(seq), common.ContactAddByPhone, common.ErrContactNotFound)
	}
	if err != nil {
		return err
	}

	contactID := user.ID

	// Проверяем наличие контакта
	var existing int64
	err = tx.QueryRow(ctx,
		"SELECT 1 FROM contacts WHERE owner_id = $1 AND contact_id = $2",
		userID, contactID).Scan(&existing)
	isNew := err == pgx.ErrNoRows
	if err != nil && err != pgx.ErrNoRows {
		return err
	}

	if isNew {
		_, err = tx.Exec(ctx,
			`INSERT INTO contacts (owner_id, contact_id, custom_firstname, custom_lastname)
			 VALUES ($1, $2, $3, $4)`,
			userID, contactID, m.FirstName, lastName)
		if err != nil {
			return err
		}

		// Диалог
		chatID := userID ^ contactID
		var chatExists int64
		err = tx.QueryRow(ctx, "SELECT 1 FROM chats WHERE id = $1", chatID).Scan(&chatExists)
		if err == pgx.ErrNoRows {
			_, err = tx.Exec(ctx,
				"INSERT INTO chats (id, owner, type) VALUES ($1, $2, $3)",
				chatID, userID, "DIALOG")
			if err != nil {
				return err
			}
			for _, uid := range []int64{userID, contactID} {
				_, err = tx.Exec(ctx,
					"INSERT INTO chat_participants (chat_id, user_id) VALUES ($1, $2)",
					chatID, uid)
				if err != nil {
					return err
				}
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	contact := p.buildContactProfile(user, m.FirstName, lastName)
	respPayload := map[string]any{
		"new":     isNew,
		"contact": contact,
	}

	packet, _ := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ContactAddByPhone, respPayload)
	return w.Send(packet)
}

// ContactPresence — статусы контактов.
func (p *ContactsProcessors) ContactPresence(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
) error {
	var m models.ContactPresencePayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ContactPresence, common.ErrInvalidPayload) }
	
	// contactIds — []any, приводим к []int64
	var contactIDs []int64
	for _, v := range m.ContactIDs {
		contactIDs = append(contactIDs, toInt64(v))
	}

	presence, err := p.Tools.CollectPresence(ctx, p.DBPool, contactIDs, p.API.(common.PresenceProvider))
	if err != nil {
		return err
	}

	respPayload := map[string]any{
		"presence": presence,
		"time":     time.Now().UnixMilli(),
	}

	packet, _ := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ContactPresence, respPayload)
	return w.Send(packet)
}

// --- Хелперы ---

// buildContactProfile — собрать contact из user.
func (p *ContactsProcessors) buildContactProfile(user userRow, customFirst, customLast string) map[string]any {
	var photoID *int64
	if user.AvatarID != nil && *user.AvatarID != "" {
		var id int64
		fmt.Sscanf(*user.AvatarID, "%d", &id)
		photoID = &id
	}

	var avatarURL string
	if photoID != nil {
		avatarURL = p.Config.AvatarBaseURL + fmt.Sprintf("%d", *photoID)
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

	var updateTime int64
	if user.UpdateTime != nil {
		fmt.Sscanf(*user.UpdateTime, "%d", &updateTime)
	}

	var username string
	if user.Username != nil {
		username = *user.Username
	}

	return p.Tools.GenerateProfile(common.GenerateProfileParams{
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
		IncludeProfileOptions: false,
		Username:              username,
		CustomFirstname:       customFirst,
		CustomLastname:        customLast,
	})
}

// sendOK — универсальный пустой ответ.
func (p *ContactsProcessors) sendOK(ctx context.Context, w classes.PacketWriter, seq uint16, opcode uint16, payload any) error {
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, opcode, payload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// clientsMap — получить map сессий для CollectPresence.
// В новом дизайне clients хранится в API. Этот метод адаптирует.
func (p *ContactsProcessors) clientsMap() map[int64]*common.Client {
	// ВАЖНО: p.API возвращает *oneme.API, а CollectPresence ждёт map[int64]*common.Client.
	// Это разные типы. Правильное решение — CollectPresence должен принимать
	// *oneme.API или интерфейс с методами IsOnline/GetSession.
	//
	// ВРЕМЕННО: возвращаем nil, CollectPresence в этом случае просто
	// будет работать через БД (все офлайн). Позже отрефакторим Tools.CollectPresence.
	return nil
}

