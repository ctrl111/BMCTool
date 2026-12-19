package ipmi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// Session is an in-memory IPMI connection handle for the local API.
type Session struct {
	ID        string      `json:"id"`
	Host      string      `json:"host"`
	Port      int         `json:"port"`
	Address   string      `json:"address"`
	Username  string      `json:"username"`
	Interface string      `json:"interface"`
	CreatedAt time.Time   `json:"createdAt"`
	Device    *DeviceInfo `json:"device,omitempty"`

	client *Client
}

// Manager keeps active IPMI sessions in process memory.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

// NewManager creates an empty session manager.
func NewManager() *Manager {
	return &Manager{sessions: make(map[string]*Session)}
}

// Open connects and registers a session.
func (m *Manager) Open(ctx context.Context, opt ConnectOptions) (*Session, error) {
	client, err := Connect(ctx, opt)
	if err != nil {
		return nil, err
	}
	id, err := newID()
	if err != nil {
		_ = client.Close(ctx)
		return nil, err
	}
	s := &Session{
		ID:        id,
		Host:      client.Host(),
		Port:      client.Port(),
		Address:   client.Address(),
		Username:  client.Username(),
		Interface: client.Interface(),
		CreatedAt: time.Now().UTC(),
		Device:    client.Device(),
		client:    client,
	}
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()
	return s, nil
}

// Get returns a session by id.
func (m *Manager) Get(id string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.sessions[id]
	if !ok {
		return nil, fmt.Errorf("session not found")
	}
	return s, nil
}

// List returns session metadata (without clients).
func (m *Manager) List() []*Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, &Session{
			ID:        s.ID,
			Host:      s.Host,
			Port:      s.Port,
			Address:   s.Address,
			Username:  s.Username,
			Interface: s.Interface,
			CreatedAt: s.CreatedAt,
			Device:    s.Device,
		})
	}
	return out
}

// Close removes and tears down a session.
func (m *Manager) Close(ctx context.Context, id string) error {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if ok {
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	if !ok {
		return fmt.Errorf("session not found")
	}
	return s.client.Close(ctx)
}

// Client returns the underlying IPMI client.
func (s *Session) Client() *Client {
	return s.client
}

func newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
