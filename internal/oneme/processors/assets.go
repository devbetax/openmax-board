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

type AssetsProcessors struct {
	*classes.BaseProcessor
}

func NewAssetsProcessors(
	pool *pgxpool.Pool,
	a *api.API,
	tools *common.Tools,
	procType string,
) *AssetsProcessors {
	return &AssetsProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// AssetsUpdate — заглушка: возвращает пустые стикеры.
func (p *AssetsProcessors) AssetsUpdate(
	ctx context.Context,
	payload any, // <- Сюда теперь будет прилетать готовый *models.AssetsPayloadModel
	seq uint16,
	w classes.PacketWriter,
) error {
	// ToDo 4.
	// m, ok := payload.(*models.AssetsPayloadModel)
	// if !ok || m == nil { 
	//	return p.SendError(ctx, w, int64(seq), common.AssetsUpdate, common.ErrInvalidPayload) 
	// }

	var m models.AssetsPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.AssetsUpdate, common.ErrInvalidPayload) }
	
	/*
	response := map[string]any{
		"sync":              time.Now().UnixMilli(),
		"stickerSetsUpdates": map[string]any{},
		"stickersUpdates":    map[string]any{},
		"stickersOrder": []string{
			"RECENT", "FAVORITE_STICKERS", "FAVORITE_STICKER_SETS",
			"TOP", "NEW", "NEW_STICKER_SETS",
		},
		"sections": []map[string]any{
			{"id": "RECENT", "type": "RECENTS", "recentsList": []any{}},
			{"id": "FAVORITE_STICKERS", "type": "STICKERS", "stickers": []any{}, "marker": nil},
			{"id": "FAVORITE_STICKER_SETS", "type": "STICKER_SETS", "stickerSets": []any{}, "marker": nil},
			{"id": "TOP", "type": "STICKERS", "stickers": []any{}, "marker": nil},
			{"id": "NEW", "type": "STICKERS", "stickers": []any{}, "marker": nil},
			{"id": "NEW_STICKER_SETS", "type": "STICKER_SETS", "stickerSets": []any{}, "marker": nil},
		},
	}
	*/

	response := models.AssetsUpdateResponse{
		Sync:              time.Now().UnixMilli(),
		StickerSetsUpdates: []any{},
		StickersUpdates:    []any{},
		StickersOrder: []string{
			"RECENT", "FAVORITE_STICKERS", "FAVORITE_STICKER_SETS",
			"TOP", "NEW", "NEW_STICKER_SETS",
		},
		Sections: []models.AssetsUpdateSection{
			models.AssetsUpdateSection{ID: "RECENT", Type: "RECENTS", RecentsList: []any{},},
			models.AssetsUpdateSection{ID: "FAVORITE_STICKERS", Type: "STICKERS", Stickers: []any{}, Marker: nil,},
			models.AssetsUpdateSection{ID: "FAVORITE_STICKER_SETS", Type: "STICKER_SETS", StickerSets: []any{}, Marker: nil,},
			models.AssetsUpdateSection{ID: "TOP", Type: "STICKERS", Stickers: []any{}, Marker: nil,},
			models.AssetsUpdateSection{ID: "NEW", Type: "STICKERS", Stickers: []any{}, Marker: nil,},
			models.AssetsUpdateSection{ID: "NEW_STICKER_SETS", Type: "STICKER_SETS", StickerSets: []any{}, Marker: nil,},
		},
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.AssetsUpdate, response)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// AssetsGet — получить стикеры/наборы.
func (p *AssetsProcessors) AssetsGet(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
) error {
	var m models.AssetsGetPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.AssetsGet, common.ErrInvalidPayload) }
	
	var response map[string]any
	if m.Type == "STICKER_SET" {
		response = map[string]any{"stickerSets": []any{}, "marker": nil}
	} else {
		response = map[string]any{"stickers": []any{}, "marker": nil}
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.AssetsGet, response)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// AssetsGetByIDs — получить по ID.
func (p *AssetsProcessors) AssetsGetByIDs(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
) error {
	var m models.AssetsGetByIDsPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.AssetsGetByIDs, common.ErrInvalidPayload) }
	
	var response map[string]any
	if m.Type == "STICKER_SET" {
		response = map[string]any{"stickerSets": []any{}}
	} else {
		response = map[string]any{"stickers": []any{}}
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.AssetsGetByIDs, response)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// AssetsAdd / AssetsRemove / AssetsMove / AssetsListModify — все заглушки.
func (p *AssetsProcessors) AssetsAdd(
	ctx context.Context, 
	payload any, 
	seq uint16, 
	w classes.PacketWriter,
) error {
	var m models.AssetsAddPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.AssetsAdd, common.ErrInvalidPayload) }
	
	packet, _ := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.AssetsAdd, models.EmptyResponse{})
	return w.Send(packet)
}

func (p *AssetsProcessors) AssetsRemove(
	ctx context.Context, 
	payload any, 
	seq uint16, 
	w classes.PacketWriter,
) error {
	var m models.AssetsRemovePayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.AssetsRemove, common.ErrInvalidPayload) }
	
	packet, _ := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.AssetsRemove, models.EmptyResponse{})
	return w.Send(packet)
}

func (p *AssetsProcessors) AssetsMove(
	ctx context.Context, 
	payload any, 
	seq uint16, 
	w classes.PacketWriter,
) error {
	var m models.AssetsMovePayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.AssetsMove, common.ErrInvalidPayload) }
	
	packet, _ := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.AssetsMove, models.EmptyResponse{})
	return w.Send(packet)
}

func (p *AssetsProcessors) AssetsListModify(
	ctx context.Context, 
	payload any, 
	seq uint16, 
	w classes.PacketWriter,
) error {
	var m models.AssetsListModifyPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.AssetsListModify, common.ErrInvalidPayload) }
	
	packet, _ := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.AssetsListModify, models.EmptyResponse{})
	return w.Send(packet)
}

