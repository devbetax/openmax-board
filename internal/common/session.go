package common

import "sync"

// PacketWriter — интерфейс отправки (переносим сюда из classes,
// чтобы не было циклической зависимости common ↔ classes).
type PacketWriter interface {
	Send(packet []byte) error
}

// ClientConn — одно подключение (TCP или WS).
type ClientConn struct {
	Writer   PacketWriter
	IP       string
	Port     int
	Protocol string // "oneme" | "tamtam" | "telegrambot"
	Type     string // "web" | "mobile"
}

// UserSession — сессия пользователя (может быть несколько подключений).
type UserSession struct {
	Phone    int64
	ID       int64
	Status   int   // 0=offline, 2=online
	LastSeen int64
	Clients  []*ClientConn
}

// Sessions — потокобезопасное хранилище сессий.
// Заменяет Python dict clients = {} + GIL.
type Sessions struct {
	mu sync.RWMutex
	m  map[int64]*UserSession
}

func NewSessions() *Sessions {
	return &Sessions{m: make(map[int64]*UserSession)}
}

// Get — получить сессию.
func (s *Sessions) Get(id int64) (*UserSession, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.m[id]
	return u, ok
}

// GetStatus — для PresenceProvider.
// Возвращает (status, lastSeen, ok).
func (s *Sessions) GetStatus(id int64) (int, int64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.m[id]
	if !ok {
		return 0, 0, false
	}
	return u.Status, u.LastSeen, true
}

// IsOnline — есть ли у пользователя подключения.
func (s *Sessions) IsOnline(id int64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.m[id]
	return ok && len(u.Clients) > 0
}

// AddConn — добавить подключение.
func (s *Sessions) AddConn(id, phone int64, conn *ClientConn) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.m[id]
	if !ok {
		u = &UserSession{
			Phone:   phone,
			ID:      id,
			Status:  2,
			Clients: []*ClientConn{},
		}
		s.m[id] = u
	}
	u.Clients = append(u.Clients, conn)
}

// RemoveConn — удалить подключение.
// Возвращает true, если это было последнее подключение пользователя.
func (s *Sessions) RemoveConn(id int64, ip string, port int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.m[id]
	if !ok {
		return false
	}

	filtered := u.Clients[:0]
	for _, c := range u.Clients {
		if c.IP != ip || c.Port != port {
			filtered = append(filtered, c)
		}
	}
	u.Clients = filtered

	if len(u.Clients) == 0 {
		u.Status = 0
		return true
	}
	return false
}

// UpdateStatus — обновить статус.
func (s *Sessions) UpdateStatus(id int64, status int, lastSeen int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, ok := s.m[id]
	if !ok {
		return false
	}
	u.Status = status
	u.LastSeen = lastSeen
	return true
}

// GetConns — получить копию списка подключений (безопасно для итерации).
func (s *Sessions) GetConns(id int64) []*ClientConn {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.m[id]
	if !ok {
		return nil
	}
	out := make([]*ClientConn, len(u.Clients))
	copy(out, u.Clients)
	return out
}

// SetLastSeen — установить lastSeen.
func (s *Sessions) SetLastSeen(id int64, lastSeen int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u, ok := s.m[id]; ok {
		u.LastSeen = lastSeen
	}
}