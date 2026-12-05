package terminal

import (
	"io"
	"strings"
	"testing"
)

type fakeConn struct {
	io.Reader
	closed bool
}

func (f *fakeConn) Write(p []byte) (int, error) { return len(p), nil }
func (f *fakeConn) Close() error                { f.closed = true; return nil }

func TestSessionsBelongToTheirUserAndAreCapped(t *testing.T) {
	sessions := NewSessions()
	conn := &fakeConn{Reader: strings.NewReader("")}
	id, err := sessions.Open(&Session{UserID: 1, Conn: conn})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := sessions.Get(id, 2); ok {
		t.Fatal("another user must not reach the session")
	}
	if _, ok := sessions.Get(id, 1); !ok {
		t.Fatal("the owner should reach the session")
	}
	sessions.Close(id)
	if _, ok := sessions.Get(id, 1); ok || !conn.closed {
		t.Fatal("closing should forget the session and close its shell")
	}

	for range MaxSessions {
		if _, err := sessions.Open(&Session{UserID: 1, Conn: &fakeConn{Reader: strings.NewReader("")}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := sessions.Open(&Session{UserID: 1, Conn: &fakeConn{}}); err != ErrTooMany {
		t.Fatalf("expected the cap, got %v", err)
	}
}
