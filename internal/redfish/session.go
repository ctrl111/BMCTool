package redfish

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// Session is an in-memory Redfish connection handle for the local API.
type Session struct {
	ID        string    `json:"id"`
	BaseURL   string    `json:"baseUrl"`
	Username  string    `json:"username"`
	Auth      AuthMode  `json:"auth"`
	Insecure  bool      `json:"insecureSkipVerify"`
	CreatedAt time.Time `json:"createdAt"`
	Root      *RootInfo `json:"root,omitempty"`

	client *Client
}

// Manager keeps active Redfish sessions in process memory.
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
	client, root, err := Connect(ctx, opt)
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
		BaseURL:   client.BaseURL(),
		Username:  opt.Username,
		Auth:      client.Auth(), // may differ from opt after Basic→Session fallback
		Insecure:  opt.InsecureSkipVerify,
		CreatedAt: time.Now().UTC(),
		Root:      root,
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
			BaseURL:   s.BaseURL,
			Username:  s.Username,
			Auth:      s.Auth,
			Insecure:  s.Insecure,
			CreatedAt: s.CreatedAt,
			Root:      s.Root,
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

// Client returns the underlying Redfish client for a session.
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
