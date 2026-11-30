package processors

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"time"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/oneme/models"
)

type CallsProcessors struct {
	*classes.BaseProcessor
}

func NewCallsProcessors(pool *pgxpool.Pool, a *api.API, tools *common.Tools, procType string) *CallsProcessors {
	return &CallsProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// OKToken — токен для звонка.
func (p *CallsProcessors) OKToken(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
) error {
	var m models.GetCallTokenPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.OKToken, common.ErrInvalidPayload) }
	
	// Генерируем токен
	buf := make([]byte, 128)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(buf)

	nowMs := time.Now().UnixMilli()
	respPayload := map[string]any{
		"token":             token,
		"token_lifetime_ts": nowMs,
		"token_refresh_ts":  nowMs,
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.OKToken, respPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// VideoChatHistory — история звонков (заглушка).
func (p *CallsProcessors) VideoChatHistory(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
) error {
	var m models.GetCallHistoryPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.VideoChatHistory, common.ErrInvalidPayload) }
	
	respPayload := map[string]any{
		"hasMore":         false,
		"history":         []any{},
		"backwardMarker":  0,
		"forwardMarker":   0,
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.VideoChatHistory, respPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

