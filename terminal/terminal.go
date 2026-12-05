// Package terminal keeps the open web terminal sessions of this panel process.
package terminal

import (
	"crypto/rand"
	"errors"
	"io"
	"sync"
	"time"

	"uuid"

	"app/docker"
)

const (
	MaxSessions = 20
	IdleTimeout = 15 * time.Minute
)

var ErrTooMany = errors.New("too many open terminals; close one first")

// Conn is the shell's side of a session, a docker.Session in production.
type Conn interface {
	io.ReadWriteCloser
}

type Session struct {
	UserID    int64
	ServiceID uuid.UUID
	Conn      Conn
	Resize    func(cols, rows int) error

	mu         sync.Mutex
	lastActive time.Time
}

func (s *Session) Touch() {
	s.mu.Lock()
	s.lastActive = time.Now()
	s.mu.Unlock()
}

func (s *Session) idle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return time.Since(s.lastActive) > IdleTimeout
}

// Sessions lives in one panel process: a terminal opened on one app instance can't be used from another.
// shortcut: in-memory, single app instance only (as the bundled compose stack runs); move to sticky routing if the panel scales out.
type Sessions struct {
	mu   sync.Mutex
	open map[string]*Session
}

func NewSessions() *Sessions {
	return &Sessions{open: map[string]*Session{}}
}

func (s *Sessions) Open(session *Session) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for id, existing := range s.open {
		if existing.idle() {
			existing.Conn.Close()
			delete(s.open, id)
		}
	}
	if len(s.open) >= MaxSessions {
		return "", ErrTooMany
	}

	id := rand.Text()
	session.Touch()
	s.open[id] = session

	return id, nil
}

// Get returns the session only to the user who opened it.
func (s *Sessions) Get(id string, userID int64) (*Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.open[id]
	if !ok || session.UserID != userID {
		return nil, false
	}

	return session, true
}

func (s *Sessions) Close(id string) {
	s.mu.Lock()
	session, ok := s.open[id]
	delete(s.open, id)
	s.mu.Unlock()
	if ok {
		session.Conn.Close()
	}
}

var _ Conn = (*docker.Session)(nil)
