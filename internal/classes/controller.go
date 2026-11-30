package classes

import "context"

// ControllerBase — аналог класса ControllerBase.
// В Go это интерфейс, а не класс.
type ControllerBase interface {
	// Event — обработка события от сервера.
	Event(ctx context.Context, target string, client any, eventData map[string]any) error

	// Launch — запуск контроллера.
	Launch(ctx context.Context, api any) error
}

