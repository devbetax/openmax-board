package processors

import (
	"context"
	"github.com/goccy/go-json"
	"fmt"
	"time"
	//"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/oneme/models"

	"github.com/vmihailenco/msgpack/v5" // ToDo need quick
)

type MainProcessors struct {
	*classes.BaseProcessor
}

func NewMainProcessors(pool *pgxpool.Pool, a *api.API, tools *common.Tools, procType string) *MainProcessors {
	return &MainProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// SessionInit — приветствие. Возвращает (deviceType, deviceName, appVersion).
func (p *MainProcessors) SessionInit(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
) (deviceType, deviceName, appVersion string, err error) {
	var m models.HelloPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk {
		p.SendError(ctx, w, int64(seq), common.SessionInit, common.ErrInvalidPayload)
		return "", "", "", err
	}
	
	deviceType = m.UserAgent.DeviceType
	deviceName = m.UserAgent.DeviceName
	appVersion = m.UserAgent.AppVersion

	/*
	respPayload := map[string]any{
		"callsSeed":                   time.Now().UnixMilli(),
		"location":                    "RU",
		"app-update-type":             0,
		"reg-country-code":            common.RegCountryCodesList,
		"phone-auto-complete-enabled": false,
		"qr-auth-enabled":             false,
		"lang":                        true,
	}
	*/
	respPayload := models.SessionResponse{
		CallsSeed: 					time.Now().UnixMilli(),
		Location: 					"RU",
		AppUpdateType: 				0,
		RegCountryCodesList: 		common.RegCountryCodesList,
		PhoneAutoCompleteEnabled: 	false,
		QrCodeEnabled: 				false,
		Lang: 						true,

	}
	
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.SessionInit, respPayload)
	if err != nil { return "", "", "", err }
	if err := w.Send(packet); err != nil {
		return "", "", "", err
	}
	return deviceType, deviceName, appVersion, nil
}

// Ping — пинг.
func (p *MainProcessors) Ping(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	userID int64,
) error {
	var m models.PingPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.Ping, common.ErrInvalidPayload) }
	
	// Обновляем статус, если пользователь авторизован
	if userID != 0 && m.Interactive != nil {
		now := time.Now().Unix()

		status := 0
		if *m.Interactive {
			status = 2
		}
		p.API.GetSessions().UpdateStatus(userID, status, now)

		// Обновляем lastseen в БД
		_, _ = p.DBPool.Exec(ctx,
			"UPDATE users SET lastseen = $1 WHERE id = $2",
			fmt.Sprintf("%d", now), userID)

		// Рассылаем presence
		nowMs := time.Now().UnixMilli()
		var presenceData map[string]any
		if *m.Interactive {
			presenceData = map[string]any{
				"on":     "ON",
				"seen":   now,
				"status": 1,
			}
		} else {
			presenceData = map[string]any{"seen": now}
		}

		// Находим владельцев контактов
		rows, err := p.DBPool.Query(ctx,
			"SELECT owner_id FROM contacts WHERE contact_id = $1", userID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var ownerID int64
				if err := rows.Scan(&ownerID); err != nil {
					continue
				}

				if p.API.GetSessions().IsOnline(ownerID) {
					_ = p.Event(ownerID, map[string]any{
						"eventType": "presence",
						"userId":    userID,
						"presence":  presenceData,
						"time":      nowMs,
					})
				}
			}
		}
	}

	response := models.EmptyResponse{}
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.Ping, response)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// Log — телеметрия (заглушка).
func (p *MainProcessors) Log(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
) error {
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.Log, nil)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// Profile — получить профиль (или обновить).
func (p *MainProcessors) Profile(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	userID int64,
) error {
	var m models.UpdateProfilePayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.Profile, common.ErrInvalidPayload) }
	
	var user userRow

	err := p.DBPool.QueryRow(ctx,
		`SELECT id, phone, avatar_id, description, updatetime, firstname, lastname,
		        options, accountstatus, profileoptions, username
		 FROM users WHERE id = $1`, userID,
	).Scan(&user.ID, &user.Phone, &user.AvatarID, &user.Description, &user.UpdateTime,
		&user.Firstname, &user.Lastname, &user.Options, &user.AccountStatus,
		&user.ProfileOptions, &user.Username)
	if err == pgx.ErrNoRows {
		return p.SendError(ctx, w, int64(seq), common.Profile, common.ErrUserNotFound)
	}
	if err != nil {
		return err
	}

	// Собираем профиль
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

	profile := p.Tools.GenerateProfile(common.GenerateProfileParams{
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
		IncludeProfileOptions: true,
		Username:              username,
	})

	respPayload := map[string]any{"profile": profile}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.Profile, respPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// UpdateConfig — обновление настроек/пуш-токена.
func (p *MainProcessors) UpdateConfig(
	ctx context.Context,
	payloadBytes any,
	seq uint16,
	w classes.PacketWriter,
	userPhone int64,
	hashedToken string,
) error {
	var payload map[string]any
	if err := msgpack.Unmarshal(payloadBytes.([]byte), &payload); err != nil {
		return p.SendError(ctx, w, int64(seq), common.Config, common.ErrInvalidPayload)
	}

	var resultPayload any

	// Вариант 1: обновление push_token
	if pushToken, ok := payload["pushToken"].(string); ok && pushToken != "" {
		_, err := p.DBPool.Exec(ctx,
			`UPDATE tokens SET push_token = $1 WHERE phone = $2 AND token_hash = $3`,
			pushToken, fmt.Sprintf("%d", userPhone), hashedToken)
		if err != nil {
			return err
		}
	} else if settings, ok := payload["settings"].(map[string]any); ok {
		// Вариант 2: обновление настроек
		if userSettings, ok := settings["user"].(map[string]any); ok {
			var currentConfig []byte
			err := p.DBPool.QueryRow(ctx,
				"SELECT user_config FROM user_data WHERE phone = $1",
				fmt.Sprintf("%d", userPhone)).Scan(&currentConfig)
			if err == nil {
				var current map[string]any
				_ = unmarshalJSON(currentConfig, &current)

				for k, v := range userSettings {
					if _, exists := current[k]; exists {
						current[k] = v
					}
				}

				updatedJSON, _ := json.Marshal(current)
				_, err = p.DBPool.Exec(ctx,
					"UPDATE user_data SET user_config = $1 WHERE phone = $2",
					updatedJSON, fmt.Sprintf("%d", userPhone))
				if err != nil {
					return err
				}

				resultPayload = map[string]any{
					"user": current,
					"hash": "0",
				}
			}
		}
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.Config, resultPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}


