package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Shell is the interactive session a terminal opens: bash when the image has it, sh otherwise.
var Shell = []string{"sh", "-c", "if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi"}

// Session is an interactive exec with a TTY, streamed over a hijacked Docker API connection.
type Session struct {
	io.Reader
	conn   net.Conn
	engine Engine
	id     string
}

func (s *Session) Write(p []byte) (int, error) { return s.conn.Write(p) }
func (s *Session) Close() error                { return s.conn.Close() }

func (s *Session) Resize(ctx context.Context, cols, rows int) error {
	query := url.Values{"w": {strconv.Itoa(cols)}, "h": {strconv.Itoa(rows)}}
	res, err := s.engine.api(ctx, http.MethodPost, "/exec/"+s.id+"/resize?"+query.Encode(), nil)
	if err != nil {
		return err
	}

	return res.Body.Close()
}

// Attach starts a shell in the container through the Engine API, which, unlike the CLI, gives it a TTY
// without the panel needing one.
func (e Engine) Attach(ctx context.Context, container string) (*Session, error) {
	res, err := e.api(ctx, http.MethodPost, "/containers/"+url.PathEscape(container)+"/exec", map[string]any{
		"AttachStdin": true, "AttachStdout": true, "AttachStderr": true, "Tty": true,
		"Cmd": Shell, "Env": []string{"TERM=xterm-256color"},
	})
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var created struct {
		ID string `json:"Id"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil {
		return nil, err
	}

	conn, err := e.dial(ctx)
	if err != nil {
		return nil, err
	}
	body := `{"Detach":false,"Tty":true}`
	fmt.Fprintf(conn, "POST /exec/%s/start HTTP/1.1\r\nHost: docker\r\nContent-Type: application/json\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: %d\r\n\r\n%s",
		created.ID, len(body), body)

	reader := bufio.NewReader(conn)
	start, err := http.ReadResponse(reader, nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if start.StatusCode != http.StatusSwitchingProtocols && start.StatusCode != http.StatusOK {
		conn.Close()
		return nil, fmt.Errorf("docker exec start: %s", start.Status)
	}

	return &Session{Reader: reader, conn: conn, engine: e, id: created.ID}, nil
}

func (e Engine) api(ctx context.Context, method, path string, payload any) (*http.Response, error) {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	client := http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return e.dial(ctx)
	}}}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		defer res.Body.Close()
		var failure struct{ Message string }
		_ = json.NewDecoder(res.Body).Decode(&failure)
		return nil, fmt.Errorf("docker %s %s: %s %s", method, path, res.Status, failure.Message)
	}

	return res, nil
}

// dial connects to the daemon's unix socket: the SSH tunnel's for a remote server, the local one otherwise.
func (e Engine) dial(ctx context.Context) (net.Conn, error) {
	socket := "/var/run/docker.sock"
	if e.Host != "" {
		path, ok := strings.CutPrefix(e.Host, "unix://")
		if !ok {
			return nil, fmt.Errorf("unsupported DOCKER_HOST %q", e.Host)
		}
		socket = path
	}
	var d net.Dialer

	return d.DialContext(ctx, "unix", socket)
}
