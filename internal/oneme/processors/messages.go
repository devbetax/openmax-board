package processors

import (
	"context"
	"fmt"
	"log"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/oneme/models"

	//"github.com/vmihailenco/msgpack/v5" // ToDo
)

type MessagesProcessors struct {
	*classes.BaseProcessor
}

func NewMessagesProcessors(pool *pgxpool.Pool, a *api.API, tools *common.Tools, procType string) *MessagesProcessors {
	return &MessagesProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// MsgTyping — событие «печатает».
func (p *MessagesProcessors) MsgTyping(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
	var m models.TypingPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.MsgTyping, common.ErrInvalidPayload) }
	
	chatID := int64(m.ChatID)
	typingType := "TYPING"
	if m.Type != nil && *m.Type != "" {
		typingType = *m.Type
	}

	// Ищем чат
	var exists int64
	err := p.DBPool.QueryRow(ctx, "SELECT id FROM chats WHERE id = $1", chatID).Scan(&exists)
	if err == pgx.ErrNoRows {
		return p.SendError(ctx, w, int64(seq), common.MsgTyping, common.ErrChatNotFound)
	}
	if err != nil {
		return err
	}

	// Участники
	participants, err := p.Tools.GetChatParticipants(ctx, p.DBPool, chatID)
	if err != nil {
		return err
	}

	// Проверяем, что отправитель — участник
	isParticipant := false
	for _, pid := range participants {
		if pid == senderID {
			isParticipant = true
			break
		}
	}
	if !isParticipant {
		return p.SendError(ctx, w, int64(seq), common.MsgTyping, common.ErrChatNotAccess)
	}

	// Рассылаем событие
	for _, participant := range participants {
		if participant == senderID {
			continue
		}
		_ = p.Event(participant, map[string]any{
			"eventType": "typing",
			"chatId":    chatID,
			"type":      typingType,
			"userId":    senderID,
			"writer":    w,
		})
	}

	// Ответ
	// packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.MsgTyping, nil)
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.MsgTyping, models.EmptyResponse{})
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// MsgSend — отправка сообщения.
func (p *MessagesProcessors) MsgSend(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
	var m models.SendMessagePayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrInvalidPayload) }

	chatID := m.ChatID // destination Chat
	userID := m.UserID // destination User
	
	msg := m.Message
	var (
		elements []any
		attaches []any
	)

	text := msg.Text
	cid := msg.CID

	if msg.Elements != nil {
		elements = msg.Elements
	} else {
		elements = []any{}
	}
	if msg.Attaches != nil {
		attaches = msg.Attaches
	} else {
		attaches = []any{}
	}

	var participants []int64
	var searchChatID int64
	var chatType string

	if userID == senderID {
	   // Избранное
	   searchChatID = -senderID
	   // Определяем себя как участника для избранного чата
	   participants = []int64{senderID}
	} else {
		
		// Ищем идентификатор чата по создателю или по идентификатору чата
		if chatID > 0 {
			err := p.DBPool.QueryRow(ctx, "SELECT id, type FROM chats WHERE id = $1", chatID).Scan(&searchChatID,&chatType)
			if err == pgx.ErrNoRows {
				return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrChatNotFound)
			}
			if err != nil { return err }
		} else {
			err := p.DBPool.QueryRow(ctx, "SELECT id, type FROM chats WHERE owner = $1 or owner = $2", userID, senderID).Scan(&searchChatID,&chatType)
			if err == pgx.ErrNoRows {
				return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrChatNotFound)
			}
			if err != nil { return err }
		}
		
		// Чат отсутствует
		if searchChatID == 0 {
			return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrChatNotFound)
		}

		members, err := p.Tools.GetChatParticipants(ctx, p.DBPool, searchChatID)
		if err != nil { return err }
		
		// Проверяем что отправитель является участников чата
		isParticipant := false
		for _, pid := range members {
			if pid == senderID {
				isParticipant = true
				break
			}
		}
		if !isParticipant {
			return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrChatNotAccess)
		}

		// Если тип чата - диалог - проверяем что собеседник не забанен
		if chatType == "DIALOG" {
			var contactID int64
			for _, pid := range members {
				if pid != senderID {
					contactID = pid
					break
				}
			}
			
			blocked, err := p.Tools.ContactIsBlocked(ctx, p.DBPool, contactID, senderID)
			if err != nil { return err }

			if blocked {
				return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrContactBlocked)
			}
		}

		// Выбираем участников для уведомлений
		participants = append(participants, members...)

	}

	// Сохраняем сообщение в базе
	messageID, lastMessageID, messageTime, err := p.Tools.InsertMessage(
		ctx, p.DBPool, searchChatID, senderID, text, attaches, elements,
		fmt.Sprintf("%d", cid), "USER")
	if err != nil { return err }

	// Возвращаем избранное как chatId = 0
	if searchChatID < 0 {
		searchChatID = 0
	}

	// Создаем ответ клиенту
	msgWire := models.MsgSendResponse{
		ChatID: searchChatID,
		Message: models.MessageWireSend{
			ID:           messageID, //может быть строкой или числом в зависимости от транспорта.
			Time:         messageTime,
			Text:         text,
			Sender:       senderID,
			Type:         "USER",
			CID:          cid,
			Attaches:  	  attaches,
			ReactionInfo: models.EmptyResponse{},
		},
		Unread: 0, //Количество непрочитанных сообщений в чате
		Mark:   messageTime, //Watermark — timestamp последнего прочитанного сообщения (мс)
	}

	// Отправляем ответ клиенту
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.MsgSend, msgWire)
	if err != nil {
		return err
	}
	err = w.Send(packet)
	if err != nil {
		return err
	}

	// Создаем уведомление
	msgNotify := models.MessageWire{
		ID:           messageID, //может быть строкой или числом в зависимости от транспорта.
		CID:          cid,
		ChatID:		  searchChatID, // experiment may be needed 
		Time:         messageTime,
		Type:         "USER",
		Sender:       senderID,
		Text:         text,
		Attaches:     attaches,
		Elements:	  elements, // только в уведомлениях и редактировании
		ReactionInfo: models.EmptyResponse{},
	}

	// Отправляем событие всем участникам чата, включая себя (хотя это происходит до момента отправки ответа)
	// log.Printf("[NOTIFY] participants: %v", participants)
	for _, participant := range participants {
		//if participant == senderID {
		//	continue
		//}
		_ = p.Event(participant, map[string]any{
			"eventType":     "new_msg",
			"chatId":        searchChatID,
			"message":       msgNotify,
			"prevMessageId": lastMessageID,
			"time":          messageTime,
			"writer":        w,
		})
	}

	return nil
	
}

func (p *MessagesProcessors) MsgEdit(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
    var m models.EditMessagePayloadModel
    isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrInvalidPayload) }
    
	var (
		elements []any
		attaches []any
	)

	chatID := m.ChatID
	
	messageID := int64(0)
	if m.MessageID != nil {
		messageID = toInt64(m.MessageID)
	}
		
	messageText := m.Text

	if chatID < 0 || messageID == 0 || messageText == "" {
		return p.SendError(ctx, w, int64(seq), common.MsgEdit, common.ErrMessageNotFound)
	}

	if m.Attaches != nil {
		attaches = m.Attaches
	} else {
		attaches = []any{}
	}
	if m.Elements != nil {
		elements = m.Elements
	} else {
		elements = []any{}
	}

	log.Printf("[EDIT] MSG_EDIT(message=%d)(chat=%d): %s", messageID, chatID, ShortJSON(m))

	var participants []int64
	var searchChatID int64
	var chatType string

	if chatID == 0 {
	   // Избранное
	   searchChatID = -senderID
	   // Определяем себя как участника для избранного чата
	   participants = []int64{senderID}
	} else {
		
		// Ищем идентификатор чата по создателю или по идентификатору чата
		err := p.DBPool.QueryRow(ctx, "SELECT id, type FROM chats WHERE id = $1", chatID).Scan(&searchChatID,&chatType)
		if err == pgx.ErrNoRows {
			return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrChatNotFound)
		}
		if err != nil { return err }
		
		// Чат отсутствует
		if searchChatID == 0 {
			return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrChatNotFound)
		}

		members, err := p.Tools.GetChatParticipants(ctx, p.DBPool, searchChatID)
		if err != nil { return err }
		
		// Проверяем что отправитель является участников чата
		isParticipant := false
		for _, pid := range members {
			if pid == senderID {
				isParticipant = true
				break
			}
		}
		if !isParticipant {
			return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrChatNotAccess)
		}

		// Если тип чата - диалог - проверяем что собеседник не забанен
		if chatType == "DIALOG" {
			var contactID int64
			for _, pid := range members {
				if pid != senderID {
					contactID = pid
					break
				}
			}
			
			blocked, err := p.Tools.ContactIsBlocked(ctx, p.DBPool, contactID, senderID)
			if err != nil { return err }

			if blocked {
				return p.SendError(ctx, w, int64(seq), common.MsgSend, common.ErrContactBlocked)
			}
		}

		// Выбираем участников для уведомлений
		participants = append(participants, members...)

	}
	
	// Сохраняем отредактированное
	wire, err := p.Tools.UpdateMessage(ctx, p.DBPool, searchChatID, messageID, messageText, attaches, elements)
	if err != nil {
		return err
	}

	if wire == nil {
		return p.SendError(ctx, w, int64(seq), common.MsgEdit, common.ErrMessageNotFound)
	}

	// Возвращаем избранное как chatId = 0
	if searchChatID < 0 {
		searchChatID = 0
	}

	// Создаем ответ
	resultPayload := models.MsgEditResponse{
		Message: wire.(models.MessageWireEdit),
	}

	// Отправляем ответ
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.MsgEdit, resultPayload)
	if err != nil {
		return err
	}
	err = w.Send(packet)
	if err != nil {
		return err
	}

	// Создаем уведомление
	msgNotify := wire.(models.MessageWireEdit)

	// Отправляем уведомление
	for _, participant := range participants {
		//if participant == senderID {
		//	continue
		//}
		_ = p.Event(participant, map[string]any{
			"eventType":     "edit_msg",
			"chatId":        searchChatID,
			"message":       msgNotify,
			"prevMessageId": 0, //lastMessageID,
			"time":          msgNotify.UpdateTime,
			"status":		 msgNotify.Status,
			"writer":        w,
		})
	}

	return nil

}

func (p *MessagesProcessors) MsgDelete(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
	var m models.DeleteMessagePayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.MsgDelete, common.ErrInvalidPayload) }
	
	chatID := m.ChatID
	
	var ids []int64
	if m.MessageIDS != nil {
		for _, p := range m.MessageIDS {
			ids = append(ids, toInt64(p))
		}
	} else {
		ids = []int64{}
	}

	// Не реагируем, всегда удаляем на базе сообщения от отправителя 
	// forMe := m.ForMe

	var participants []int64
	var searchChatID int64
	var chatType string

	if chatID == 0 {
	   // Избранное
	   searchChatID = -senderID
	   // Определяем себя как участника для избранного чата
	   participants = []int64{senderID}
	} else {
		
		// Ищем идентификатор чата по создателю или по идентификатору чата
		err := p.DBPool.QueryRow(ctx, "SELECT id, type FROM chats WHERE id = $1", chatID).Scan(&searchChatID,&chatType)
		if err == pgx.ErrNoRows {
			return p.SendError(ctx, w, int64(seq), common.MsgDelete, common.ErrChatNotFound)
		}
		if err != nil { return err }
		
		// Чат отсутствует
		if searchChatID == 0 {
			return p.SendError(ctx, w, int64(seq), common.MsgDelete, common.ErrChatNotFound)
		}

		members, err := p.Tools.GetChatParticipants(ctx, p.DBPool, searchChatID)
		if err != nil { return err }
		
		// Проверяем что отправитель является участников чата
		isParticipant := false
		for _, pid := range members {
			if pid == senderID {
				isParticipant = true
				break
			}
		}
		if !isParticipant {
			return p.SendError(ctx, w, int64(seq), common.MsgDelete, common.ErrChatNotAccess)
		}

		// Если тип чата - диалог - проверяем что собеседник не забанен
		if chatType == "DIALOG" {
			var contactID int64
			for _, pid := range members {
				if pid != senderID {
					contactID = pid
					break
				}
			}
			
			blocked, err := p.Tools.ContactIsBlocked(ctx, p.DBPool, contactID, senderID)
			if err != nil { return err }

			if blocked {
				return p.SendError(ctx, w, int64(seq), common.MsgDelete, common.ErrContactBlocked)
			}
		}

		// Выбираем участников для уведомлений
		participants = append(participants, members...)

	}

	// Выполняем удаление
	_, err := p.Tools.DeleteMessage(ctx, p.DBPool, searchChatID, senderID, ids)
	if err != nil {
		return err
	}

	// Возвращаем избранное как chatId = 0
	if searchChatID < 0 {
		searchChatID = 0
	}

	// Создаем ответ
	resultPayload := models.MsgDeleteResponse{
		ChatID: searchChatID,
    	MessageIDS: m.MessageIDS,
	}

	// Отправляем ответ
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.MsgDelete, resultPayload)
	if err != nil {
		return err
	}
	err = w.Send(packet)
	if err != nil {
		return err
	}

	// Отправляем уведомление всем
	for _, participant := range participants {
		//if participant == senderID {
		//	continue
		//}
		_ = p.Event(participant, map[string]any{
			"eventType":     "delete_msg",
			"chatId":        searchChatID,
			"ids":     		 ids,
			"writer":        w,
		})
	}

	return nil

}

// messageIDIfMobile — для mobile ID числом, для web — строкой. 
// потом обработаем для web протокола
func messageIDIfMobile(protoType string, id int64) any {
	if protoType == "mobile" {
		return id
	}
	return fmt.Sprintf("%d", id)
}



