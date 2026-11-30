package processors

import (
	"context"
	"time"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/oneme/models"
)

type ComplaintsProcessors struct {
	*classes.BaseProcessor
}

func NewComplaintsProcessors(pool *pgxpool.Pool, a *api.API, tools *common.Tools, procType string) *ComplaintsProcessors {
	return &ComplaintsProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// ComplainReasonsGet — причины жалоб.
func (p *ComplaintsProcessors) ComplainReasonsGet(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
) error {
	var m models.ComplainReasonsGetPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.ComplainReasonsGet, common.ErrInvalidPayload) }
	
	respPayload := map[string]any{
		"complains":    common.ComplainReasons,
		"complainSync": time.Now().Unix(),
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.ComplainReasonsGet, respPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

