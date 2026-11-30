package processors

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/oneme/models"
)

type SearchProcessors struct {
	*classes.BaseProcessor
}

func NewSearchProcessors(pool *pgxpool.Pool, a *api.API, tools *common.Tools, procType string) *SearchProcessors {
	return &SearchProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// ContactInfo — поиск пользователей по ID.
func (p *SearchProcessors) ContactInfo(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
	var m models.SearchUsersPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ContactInfo, common.ErrInvalidPayload) }
	
	var users []map[string]any

	for _, cidRaw := range m.ContactIDs {
		contactID := toInt64(cidRaw)

		var user userRow
		err := p.DBPool.QueryRow(ctx,
			`SELECT id, phone, avatar_id, updatetime, firstname, lastname,
			        options, accountstatus, description, profileoptions, username
			 FROM users WHERE id = $1`, contactID,
		).Scan(&user.ID, &user.Phone, &user.AvatarID, &user.UpdateTime,
			&user.Firstname, &user.Lastname, &user.Options, &user.AccountStatus,
			&user.Description, &user.ProfileOptions, &user.Username)
		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}

		// Ищем контакт для кастомных имён
		var customFirst, customLast *string
		var blocked bool
		err = p.DBPool.QueryRow(ctx,
			`SELECT custom_firstname, custom_lastname, is_blocked
			 FROM contacts WHERE owner_id = $1 AND contact_id = $2`,
			senderID, contactID,
		).Scan(&customFirst, &customLast, &blocked)
		if err != nil && err != pgx.ErrNoRows {
			return err
		}

		var cf, cl string
		if customFirst != nil {
			cf = *customFirst
		}
		if customLast != nil {
			cl = *customLast
		}

		users = append(users, p.buildSearchProfile(user, cf, cl, blocked, false))
	}

	respPayload := map[string]any{"contacts": users}
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ContactInfo, respPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// ContactInfoByPhone — поиск по телефону + создание диалога.
func (p *SearchProcessors) ContactInfoByPhone(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
	var m models.SearchByPhonePayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ContactInfoByPhone, common.ErrInvalidPayload) }
	
	phone := common.NormalizePhone(m.Phone)

	tx, err := p.DBPool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var user userRow
	err = tx.QueryRow(ctx,
		`SELECT id, phone, avatar_id, updatetime, firstname, lastname,
		        options, accountstatus, description, profileoptions, username
		 FROM users WHERE phone = $1`, phone,
	).Scan(&user.ID, &user.Phone, &user.AvatarID, &user.UpdateTime,
		&user.Firstname, &user.Lastname, &user.Options, &user.AccountStatus,
		&user.Description, &user.ProfileOptions, &user.Username)
	if err == pgx.ErrNoRows {
		return p.SendError(ctx, w, int64(seq), common.ContactInfoByPhone, common.ErrUserNotFound)
	}
	if err != nil {
		return err
	}

	// Создаём диалог, если нет
	chatID := senderID ^ user.ID
	var chatExists int64
	err = tx.QueryRow(ctx, "SELECT 1 FROM chats WHERE id = $1", chatID).Scan(&chatExists)
	if err == pgx.ErrNoRows {
		_, err = tx.Exec(ctx,
			"INSERT INTO chats (id, owner, type) VALUES ($1, $2, $3)",
			chatID, senderID, "DIALOG")
		if err != nil {
			return err
		}
		for _, uid := range []int64{senderID, user.ID} {
			_, err = tx.Exec(ctx,
				"INSERT INTO chat_participants (chat_id, user_id) VALUES ($1, $2)",
				chatID, uid)
			if err != nil {
				return err
			}
		}
	} else if err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Ищем контакт
	var customFirst, customLast *string
	var blocked bool
	err = p.DBPool.QueryRow(ctx,
		`SELECT custom_firstname, custom_lastname, is_blocked
		 FROM contacts WHERE owner_id = $1 AND contact_id = $2`,
		senderID, user.ID,
	).Scan(&customFirst, &customLast, &blocked)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}

	var cf, cl string
	if customFirst != nil {
		cf = *customFirst
	}
	if customLast != nil {
		cl = *customLast
	}

	profile := p.buildSearchProfile(user, cf, cl, blocked, false)

	respPayload := map[string]any{"contact": profile}
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ContactInfoByPhone, respPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}



// --- Хелперы ---

// buildSearchProfile — профиль для search (с profileOptions для web-версии).
func (p *SearchProcessors) buildSearchProfile(
	user userRow,
	customFirst, customLast string,
	blocked bool,
	includeProfileOptions bool,
) map[string]any {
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

	var profileOptions []any
	if user.ProfileOptions != nil {
		_ = unmarshalJSON(user.ProfileOptions, &profileOptions)
	}
	if profileOptions == nil {
		profileOptions = []any{}   // ← пустой массив, не nil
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
		ProfileOptions:        profileOptions,
		IncludeProfileOptions: includeProfileOptions,
		Username:              username,
		CustomFirstname:       customFirst,
		CustomLastname:        customLast,
		Blocked:               blocked,
	})
}

