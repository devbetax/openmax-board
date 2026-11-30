package tamtam

import (
	"context"

	"github.com/openmax-board/internal/api"
	"github.com/openmax-board/internal/common"
	//"github.com/openmax-board/internal/classes"
)

// Пока не перенесен - заглушка

type TTController struct{}

func NewTTController() *TTController { return &TTController{} }


func (c *TTController) Event(ctx context.Context, target int64, client *common.ClientConn, eventData map[string]any) error {
	return nil
}


func (c *TTController) Launch(ctx context.Context, a *api.API) error {
	return nil
}

