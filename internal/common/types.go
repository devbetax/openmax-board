package common

// EventFunc — тип функции рассылки событий.
// Аналог api_event в Python.
type EventFunc func(target int64, eventData map[string]any) error