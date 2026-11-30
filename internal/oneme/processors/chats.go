package processors

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	
	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/oneme/models"
)

type ChatsProcessors struct {
	*classes.BaseProcessor
}

func NewChatsProcessors(pool *pgxpool.Pool, a *api.API, tools *common.Tools, procType string) *ChatsProcessors {
	return &ChatsProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// ChatSubscribe — заглушка: просто подтверждение.
func (p *ChatsProcessors) ChatSubscribe(
	ctx context.Context,
	payload any, // <- Сюда теперь будет прилетать готовый *models.ChatSubscribePayloadModel
	seq uint16,
	w classes.PacketWriter,
) error {
	// ToDo - перевести на статику
	// m, ok := payload.(*models.ChatSubscribePayloadModel)
	// if !ok || m == nil { 
	// 	return p.SendError(ctx, w, int64(seq), common.ChatSubscribe, common.ErrInvalidPayload) 
	// }

	var m models.ChatSubscribePayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ChatSubscribe, common.ErrInvalidPayload) }
	
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ChatSubscribe, nil)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

func (p *ChatsProcessors) ChatList(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
	var m models.ChatListPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ChatList, common.ErrInvalidPayload) }

	// ToDo - add filter
	// m.Count  int Количество чатов
	// m.Marker int Timestamp (UNIX, мс). Возвращает чаты, изменённые ранее этого времени
	
	
	// Чаты пользователя (идентификаторы)
	rows, err := p.DBPool.Query(ctx,
		"SELECT chat_id FROM chat_participants WHERE user_id = $1", senderID) // check senderID == user.ID
	if err != nil {
		return err
	}
	var chatIDs []int64
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err != nil {
			rows.Close()
			return err
		}
		chatIDs = append(chatIDs, cid)
	}
	rows.Close()

	// Чаты
	chats, err := p.Tools.GenerateChats(ctx, p.DBPool, chatIDs, senderID, true, "DIALOG")
	if err != nil {
		return err
	}

	payloadResponse := models.ChatListResponse{
		Chats: chats,
	}

	/*
	id  int ID чата
	type  string  DIALOG, CHAT, CHANNEL
	status  string  ACTIVE, ARCHIVED, REMOVED
	owner int ID владельца чата (0 для каналов)
	participants  object  {userId: lastReadTimestamp}
	lastMessage object  Последнее сообщение в чате
	joinTime  int Timestamp вступления                !!! Все поля нужно описать на базе
	created int Timestamp создания чата
	modified  int Timestamp последнего изменения
	lastEventTime int Timestamp последнего события
	*/
	
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ChatList, payloadResponse)
	if err != nil {
		return err
	}
	return w.Send(packet)
}


// ChatInfo — поиск чатов по ID.
func (p *ChatsProcessors) ChatInfo(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
	//chatIds array[int]  ID чатов. [0] как sentinel — получить все чаты
	//chatIds: [0] возвращает все чаты (включая системный чат с id=0)
	//Ответ содержит полные объекты чатов, как GET_CHAT_INFO (61)
	//Вызывается при открытии папки или загрузке полного списка чатов
	//Заменяет множественные вызовы GET_CHAT_INFO

	var m models.ChatInfoPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ChatInfo, common.ErrInvalidPayload) }
	
	chats := []models.ChatResponse{}

	for _, chatIDRaw := range m.ChatIDs {
		chatID := toInt64(chatIDRaw)

		if chatID == 0 {
			// Избранное
			message, messageTime, err := p.Tools.GetLastMessage(ctx, p.DBPool, -senderID, p.Type)
			if err != nil {
				p.Logger.Printf("[CHAT_INFO] query error: %v", err)
				return err
			}
			clientChatID := senderID ^ senderID // 0
			
			chats = append(chats, p.Tools.GenerateChat(
				clientChatID, senderID, "DIALOG",
				map[int64]int64{senderID: 0},
				message, messageTime, 0,
			))
			continue
		}

		var chat struct {
			ID    int64
			Owner int64
			Type  string
		}
		err := p.DBPool.QueryRow(ctx,
			"SELECT id, owner, type FROM chats WHERE id = $1", chatID,
		).Scan(&chat.ID, &chat.Owner, &chat.Type)
		if err == pgx.ErrNoRows {
			p.Logger.Printf("[CHAT_INFO] continue pgx.ErrNoRows: %v", err)
			continue
		}
		if err != nil {
			p.Logger.Printf("[CHAT_INFO] error: %v", err)
			return err
		}

		participantIDs, err := p.Tools.GetChatParticipants(ctx, p.DBPool, chatID)
		if err != nil {
			p.Logger.Printf("[CHAT_INFO] GetChatParticipants error: %v", err)
			return err
		}

		// Проверяем, что sender — участник
		isParticipant := false
		for _, pid := range participantIDs {
			if pid == senderID {
				isParticipant = true
				break
			}
		}
		if !isParticipant {
			continue
		}

		message, messageTime, err := p.Tools.GetLastMessage(ctx, p.DBPool, chatID, p.Type)
		if err != nil {
			p.Logger.Printf("[CHAT_INFO] GetLastMessage error: %v", err)
			return err
		}

		// participants для GenerateChat — map[int64]int64
		participants := map[int64]int64{}
		for _, pid := range participantIDs {
			participants[pid] = 0
		}

		chats = append(chats, p.Tools.GenerateChat(
			chat.ID, chat.Owner, chat.Type, participants,
			message, messageTime, 0,
		))
	}

	//respPayload := map[string]any{"chats": chats}
	payloadResponse := models.ChatListResponse{
		Chats: chats,
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ChatInfo, payloadResponse)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// ChatOnly - информация по отдельному чату по ID.
func (p *ChatsProcessors) ChatOnly(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
	var m models.ChatOnlyPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ChatOnly, common.ErrInvalidPayload) }

	// ToDo test on favourite
	chatID := m.ChatID
	if chatID == 0 {
		chatID = -senderID
	}
	
	// Чаты пользователя (идентификаторы)
	rows, err := p.DBPool.Query(ctx,
		"SELECT chat_id FROM chat_participants WHERE user_id = $1 and chat_id = $2", senderID, chatID) // check senderID == user.ID
	if err != nil {
		return err
	}
	var chatIDs []int64
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err != nil {
			rows.Close()
			return err
		}
		chatIDs = append(chatIDs, cid)
	}
	rows.Close()

	// Чаты
	chats, err := p.Tools.GenerateChats(ctx, p.DBPool, chatIDs, senderID, false, "DIALOG")
	if err != nil {
		return err
	}

	chat := models.ChatResponse{}
	if len(chats) > 0 {
		chat = chats[0]
	}

	payloadResponse := models.ChatOnlyResponse{
		Chat: chat,
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ChatOnly, payloadResponse)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// ChatActivity - инфа о активности по отдельному чату по ID. (влияет на удаление затем MSG)
func (p *ChatsProcessors) ChatActivity(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
	var m models.ChatActivityPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ChatActivity, common.ErrInvalidPayload) }

	// ToDo check parameters
	// m.StartTime
	// m.EndTime

	// ToDo test on favourite
	chatID := m.ChatID
	if chatID == 0 {
		chatID = -senderID
	}
	
	// Чаты пользователя (идентификаторы)
	rows, err := p.DBPool.Query(ctx,
		"SELECT chat_id FROM chat_participants WHERE user_id = $1 and chat_id = $2", senderID, chatID) // check senderID == user.ID
	if err != nil {
		return err
	}
	var chatIDs []int64
	for rows.Next() {
		var cid int64
		if err := rows.Scan(&cid); err != nil {
			rows.Close()
			return err
		}
		chatIDs = append(chatIDs, cid)
	}
	rows.Close()

	// Чаты
	chats, err := p.Tools.GenerateChats(ctx, p.DBPool, chatIDs, senderID, false, "DIALOG")
	if err != nil {
		return err
	}

	chat := models.ChatResponse{}
	if len(chats) > 0 {
		chat = chats[0]
	}

	payloadResponse := models.ChatOnlyResponse{
		Chat: chat,
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ChatActivity, payloadResponse)
	if err != nil {
		return err
	}
	return w.Send(packet)
}





