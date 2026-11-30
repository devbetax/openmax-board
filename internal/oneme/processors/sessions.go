package processors

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	//"github.com/openmax-board/internal/oneme/models"

	"github.com/vmihailenco/msgpack/v5" // ToDo - нужна замена
)

type SessionsProcessors struct {
	*classes.BaseProcessor
}

func NewSessionsProcessors(pool *pgxpool.Pool, a *api.API, tools *common.Tools, procType string) *SessionsProcessors {
	return &SessionsProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// SessionsInfo — информация об активных сессиях.
func (p *SessionsProcessors) SessionsInfo(
	ctx context.Context,
	payloadBytes any,
	seq uint16,
	w classes.PacketWriter,
	senderPhone int64,
	hashedToken string,
) error {
	var payload map[string]any
	if err := msgpack.Unmarshal(payloadBytes.([]byte), &payload); err != nil {
		return p.SendError(ctx, w, int64(seq), common.SessionsInfo, common.ErrInvalidPayload)
	}

	rows, err := p.DBPool.Query(ctx,
		"SELECT * FROM tokens WHERE phone = $1", fmt.Sprintf("%d", senderPhone))
	if err != nil {
		return err
	}
	defer rows.Close()

	sessions := []map[string]any{}
	for rows.Next() {
		row, err := rowsToMap(rows)
		if err != nil {
			return err
		}

		sessions = append(sessions, map[string]any{
			"time":     toInt64(row["time"]),
			"client":   fmt.Sprintf("MAX %v", row["device_type"]),
			"info":     row["device_name"],
			"location": row["location"],
			"current":  row["token_hash"] == hashedToken,
		})
	}

	respPayload := map[string]any{"sessions": sessions}
	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.SessionsInfo, respPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

