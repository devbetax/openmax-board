package processors

import (
	"context"
	"github.com/goccy/go-json"
	"time"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/classes"
	"github.com/openmax-board/internal/common"
	"github.com/openmax-board/internal/oneme/models"
)

type FoldersProcessors struct {
	*classes.BaseProcessor
}

func NewFoldersProcessors(pool *pgxpool.Pool, a *api.API, tools *common.Tools, procType string) *FoldersProcessors {
	return &FoldersProcessors{
		BaseProcessor: classes.NewBaseProcessor(pool, a, tools, procType),
	}
}

// FoldersGet — синхронизация папок.
func (p *FoldersProcessors) FoldersGet(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderPhone int64,
) error {
	var m models.SyncFoldersPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.FoldersGet, common.ErrInvalidPayload) }
	
	phoneStr := fmt.Sprintf("%d", senderPhone)

	rows, err := p.DBPool.Query(ctx,
		`SELECT id, title, filters, "include", options, update_time, source_id
		 FROM user_folders WHERE phone = $1 ORDER BY sort_order`, phoneStr)
	if err != nil {
		return err
	}
	defer rows.Close()

	type folderRow struct {
		ID         string
		Title      string
		Filters    []byte
		Include    []byte
		Options    []byte
		UpdateTime int64
		SourceID   int
	}

	var resultFolders []folderRow
	var folders []map[string]any
	var foldersOrder []string

	for rows.Next() {
		var f folderRow
		if err := rows.Scan(&f.ID, &f.Title, &f.Filters, &f.Include,
			&f.Options, &f.UpdateTime, &f.SourceID); err != nil {
			return err
		}
		resultFolders = append(resultFolders, f)
		foldersOrder = append(foldersOrder, f.ID)

		folders = append(folders, map[string]any{
			"id":         f.ID,
			"title":      f.Title,
			"filters":    parseJSONList(f.Filters),
			"include":    parseJSONList(f.Include),
			"updateTime": f.UpdateTime,
			"options":    parseJSONList(f.Options),
			"sourceId":   f.SourceID,
		})
	}

	respPayload := map[string]any{
		"folderSync":             time.Now().UnixMilli(),
		"folders":                folders,
		"foldersOrder":           foldersOrder,
		"allFilterExcludeFolders": []any{},
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.FoldersGet, respPayload)
	if err != nil {
		return err
	}
	return w.Send(packet)
}

// FoldersUpdate — создание папки.
func (p *FoldersProcessors) FoldersUpdate(
	ctx context.Context,
	payload any,
	seq uint16,
	w classes.PacketWriter,
	senderPhone int64,
) error {
	var m models.CreateFolderPayloadModel
	isOk := false
	if payload != nil {
		if  _, ok := payload.([]byte); ok {
			_, err := m.UnmarshalMsg(payload.([]byte))
	    	if err == nil { isOk = true }
		}
	}
	if !isOk { return p.SendError(ctx, w, int64(seq), common.FoldersUpdate, common.ErrInvalidPayload) }
	
	updateTime := time.Now().UnixMilli()
	phoneStr := fmt.Sprintf("%d", senderPhone)

	tx, err := p.DBPool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Максимальный sort_order
	var maxOrder *int
	err = tx.QueryRow(ctx,
		"SELECT MAX(sort_order) FROM user_folders WHERE phone = $1", phoneStr).Scan(&maxOrder)
	if err != nil {
		return err
	}
	nextOrder := 0
	if maxOrder != nil {
		nextOrder = *maxOrder + 1
	}

	// Вставляем папку
	filtersJSON, _ := json.Marshal(m.Filters)
	includeJSON, _ := json.Marshal(m.Include)
	emptyJSON, _ := json.Marshal([]any{})

	_, err = tx.Exec(ctx,
		`INSERT INTO user_folders
		 (id, phone, title, filters, "include", options, source_id, update_time, sort_order)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		m.ID, phoneStr, m.Title, filtersJSON, includeJSON, emptyJSON, 1, updateTime, nextOrder)
	if err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// Получаем порядок папок
	rows, err := p.DBPool.Query(ctx,
		"SELECT id FROM user_folders WHERE phone = $1 ORDER BY sort_order", phoneStr)
	if err != nil {
		return err
	}
	defer rows.Close()

	var foldersOrder []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		foldersOrder = append(foldersOrder, id)
	}

	respPayload := map[string]any{
		"folder": map[string]any{
			"id":         m.ID,
			"title":      m.Title,
			"include":    m.Include,
			"filters":    m.Filters,
			"updateTime": updateTime,
			"options":    []any{},
			"sourceId":   1,
		},
		"folderSync":   updateTime,
		"foldersOrder": foldersOrder,
	}

	packet, err := p.Proto.PackPacket(common.ProtoVer, common.CmdOK, seq, common.FoldersUpdate, respPayload)
	if err != nil {
		return err
	}
	if err := w.Send(packet); err != nil {
		return err
	}

	// Notif config
	notifPacket, err := p.Proto.PackPacket(common.ProtoVer, 0, 1, common.NotifConfig,
		map[string]any{"config": map[string]any{"hash": "0"}})
	if err != nil {
		return err
	}
	return w.Send(notifPacket)
}

