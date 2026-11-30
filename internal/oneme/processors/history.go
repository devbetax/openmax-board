package processors

import (
	"context"
	"sort"
	"fmt"
	//"log"
	"github.com/goccy/go-json"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/oneme/models"
)

type HistoryProcessors struct {
	*classes.BaseProcessor
}

func NewHistoryProcessors(pool *pgxpool.Pool, a *api.API, tools *common.Tools, procType string) *HistoryProcessors {
	return &HistoryProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// ChatHistory — история чата.
func (p *HistoryProcessors) ChatHistory(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderID int64,
) error {
	var m models.ChatHistoryPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ChatHistory, common.ErrInvalidPayload) }
	
	chatID      := m.ChatID
	forward     := m.Forward
	backward    := m.Backward
	fromTime    := m.From
	getMessages := m.GetMessages
	getChat     := m.GetChat

	// Избранное: chatId == (senderId ^ senderId) == 0
	isFavourite := chatID == 0
	if isFavourite {
		chatID = -senderID
	}
	
	//p.Logger.Printf("[CHAT_HISTORY] chatID=%d isFavourite=%v payload=%s", chatID, isFavourite, ShortJSON(m))

	messages := []models.MessageWire{}

	// Проверяем чат
	if !isFavourite {
		var exists int64
		err := p.DBPool.QueryRow(ctx,
			"SELECT id FROM chats WHERE id = $1", chatID).Scan(&exists)
		if err == pgx.ErrNoRows {
			p.Logger.Printf("[CHAT_HISTORY] no rows chat %d %v", chatID, err)
			return p.SendError(ctx, w, int64(seq), common.ChatHistory, common.ErrChatNotFound)
		}
		if err != nil {
			return err
		}

		participants, err := p.Tools.GetChatParticipants(ctx, p.DBPool, chatID)
		if err != nil {
			p.Logger.Printf("[CHAT_HISTORY] check participants error=%v", err)
			return err
		}

		isParticipant := false
		for _, pid := range participants {
			if pid == senderID {
				isParticipant = true
				break
			}
		}

		if !isParticipant {
			return p.SendError(ctx, w, int64(seq), common.ChatHistory, common.ErrChatNotAccess)
		}
	}

	// Загружаем сообщения
	if getMessages {
		if backward > 0 {
			var ( 
				query string
			  	args []any
			)
			if fromTime > 0 {
				// ORDER BY time ASC 
			    query = `SELECT * FROM messages WHERE chat_id = $1 AND time < $2 order by time LIMIT $3`
			    args = []any{chatID, fromTime, backward}
			} else {
			    // без фильтра по времени
			    query = `SELECT * FROM messages WHERE chat_id = $1 order by time LIMIT $2`
			    args = []any{chatID, backward}
			}
			rows, err := p.DBPool.Query(ctx, query, args...)
			if err != nil {
				p.Logger.Printf("[CHAT_HISTORY] BACKWARD error: %v", err)
				return err
			}
			msgs, err := p.collectMessages(rows, chatID, isFavourite)
			rows.Close()
			if err != nil {
				p.Logger.Printf("[CHAT_HISTORY] BACKWARD collect error: %v", err)
				return err
			}
			messages = append(messages, msgs...)
			//p.Logger.Printf("[CHAT_HISTORY] BACKWARD collected=%d query=%s args=%v", len(msgs), query, args)
			//p.Logger.Printf("[CHAT_HISTORY] BACKWARD result:%v", ShortJSON(messages))
		}
		if forward > 0 {
			var ( 
				query string
			  	args []any
			)
			if fromTime > 0 {
			    query = `SELECT * FROM messages WHERE chat_id = $1 AND time > $2 order by time LIMIT $3`
			    args = []any{chatID, fromTime, forward}
			} else {
			    // без фильтра по времени
			    query = `SELECT * FROM messages WHERE chat_id = $1 order by time LIMIT $2`
			    args = []any{chatID, forward}
			}
			rows, err := p.DBPool.Query(ctx, query, args...)
			if err != nil {
				p.Logger.Printf("[CHAT_HISTORY] FORWARD error: %v", err)
				return err
			}
			msgs, err := p.collectMessages(rows, chatID, isFavourite)
			rows.Close()
			if err != nil {
				p.Logger.Printf("[CHAT_HISTORY] FORWARD collect error: %v", err)
				return err
			}
			messages = append(messages, msgs...)
			//p.Logger.Printf("[CHAT_HISTORY] FORWARD collected=%d query=%s args=%v", len(msgs), query, args)
			//p.Logger.Printf("[CHAT_HISTORY] FORWARD result:%v", ShortJSON(messages))
		}
	}

	// Сортируем по времени // возможно нужна обратная сортировка для backward // пока нормально работает прямая
	//if fromTime == 0 || forward > 0 {
		sort.Slice(messages, func(i, j int) bool {
		    return messages[i].Time < messages[j].Time 
		})
	//}

	//if fromTime != 0 && backward > 0 {
	//	sort.Slice(messages, func(i, j int) bool {
	//	    return messages[i].Time > messages[j].Time 
	//	})
	//}
	
	/*
	sort.SliceStable(messages, func(i, j int) bool {
		return messages[i].Time < messages[j].Time
	})
	*/
	
	responsePayload := models.ChatHistoryResponse{
		Messages: messages,
		Chat:     nil,
	}
	if getChat {
		responsePayload.Chat = map[string]any{}
	}

	//log.Printf("[SEND] CHAT_HISTORY[%d]: %s", len(responsePayload.Messages), ShortJSON(responsePayload.Messages[:0]))
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ChatHistory, responsePayload)
	if err != nil {
		return err
	}
	return w.Send(packet)

}

func (p *HistoryProcessors) collectMessages(rows pgx.Rows, chatID int64, isFavourite bool) ([]models.MessageWire, error) {
	result := make([]models.MessageWire, 0)
	for rows.Next() {
		row, err := rowsToMap(rows)
		if err != nil {
			return nil, err
		}
		
		attaches := parseJSONList(row["attaches"])
		elements := parseJSONList(row["elements"])

		chat := chatID
		if isFavourite {
			chat = 0
		}
		
		msg := models.MessageWire{
			ID:           toInt64(row["id"]),
			CID:          toInt64(row["cid"]),
			ChatID:       chat,
			Time:         toInt64(row["time"]),
			Type:         strOrDefault(row["type"], "USER"),
			Sender:       toInt64(row["sender"]),
			Text:         strOrDefault(row["text"], ""),
			Attaches:  	  attaches,
			Elements:     elements,
			ReactionInfo: models.EmptyResponse{},
		}
		result = append(result, msg)

		//result = append(result, p.Tools.BuildMessageDict(row, p.Type))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration: %w", err)
	}
	return result, nil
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


func boolOrDefault(v any, def bool) bool {
	if v == nil {
		return def
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return def
}

// ShortJSON — то же, но без отступов (для однострочного лога).
func ShortJSON(v any) string {
	if v == nil {
		return "<nil>"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v (json error: %v)", v, err)
	}
	return string(b)
}
