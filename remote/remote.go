// Package remote reaches other servers over SSH: it runs fixed commands and tunnels their Docker socket to a local one.
package remote

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

const dockerSocket = "/var/run/docker.sock"

type Target struct {
	Host       string
	Port       int64
	User       string
	PrivateKey string // OpenSSH PEM
	HostKey    string // authorized_keys format; empty only on the first connection
}

// GenerateKey makes an ed25519 key pair: the private key as PEM, the public key in authorized_keys format.
func GenerateKey() (private, public string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, "deployin")
	if err != nil {
		return "", "", err
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", "", err
	}

	return string(pem.EncodeToMemory(block)), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " deployin", nil
}

// Dial connects, trusting the host key on first use and requiring the same key afterwards. It returns the key it saw.
func Dial(ctx context.Context, t Target) (*ssh.Client, string, error) {
	signer, err := ssh.ParsePrivateKey([]byte(t.PrivateKey))
	if err != nil {
		return nil, "", fmt.Errorf("reading the private key: %w", err)
	}

	var seen string
	callback := func(_ string, _ net.Addr, key ssh.PublicKey) error {
		seen = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
		if t.HostKey != "" && seen != t.HostKey {
			return errors.New("the server's host key changed; if you reinstalled it, reset its host key")
		}

		return nil
	}

	addr := net.JoinHostPort(t.Host, strconv.FormatInt(t.Port, 10))
	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, "", err
	}

	config := &ssh.ClientConfig{User: t.User, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: callback, Timeout: 10 * time.Second}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, config)
	if err != nil {
		conn.Close()

		return nil, seen, err
	}

	return ssh.NewClient(c, chans, reqs), seen, nil
}

// Run executes a fixed command and returns its standard output; callers never pass user input here.
func Run(client *ssh.Client, command string) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()

	var stdout, stderr bytes.Buffer
	session.Stdout, session.Stderr = &stdout, &stderr
	if err := session.Run(command); err != nil {
		return stdout.String(), fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return stdout.String(), nil
}

// Tunnels keeps one SSH connection per server, each forwarding a local unix socket to the server's Docker socket.
type Tunnels struct {
	mu   sync.Mutex
	open map[string]*tunnel
}

type tunnel struct {
	client   *ssh.Client
	listener net.Listener
	socket   string
}

func NewTunnels() *Tunnels { return &Tunnels{open: map[string]*tunnel{}} }

// Socket returns the local socket for the server, opening the tunnel if none is alive.
func (ts *Tunnels) Socket(ctx context.Context, id string, t Target) (string, error) {
	tun, err := ts.get(ctx, id, t)
	if err != nil {
		return "", err
	}

	return tun.socket, nil
}

// Run executes a fixed command on the server over its tunnel's connection.
func (ts *Tunnels) Run(ctx context.Context, id string, t Target, command string) (string, error) {
	tun, err := ts.get(ctx, id, t)
	if err != nil {
		return "", err
	}

	return Run(tun.client, command)
}

func (ts *Tunnels) get(ctx context.Context, id string, t Target) (*tunnel, error) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	if tun, ok := ts.open[id]; ok {
		if _, _, err := tun.client.SendRequest("keepalive@openssh.com", true, nil); err == nil {
			return tun, nil
		}
		tun.close()
		delete(ts.open, id)
	}

	client, _, err := Dial(ctx, t)
	if err != nil {
		return nil, err
	}

	// Unix socket paths are short (104 bytes on macOS), so the name only takes the end of the ID.
	socket := filepath.Join(os.TempDir(), "paas-ssh-"+id[max(0, len(id)-12):]+".sock")
	_ = os.Remove(socket)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		client.Close()

		return nil, err
	}
	if err := os.Chmod(socket, 0o600); err != nil {
		listener.Close()
		client.Close()

		return nil, err
	}

	tun := &tunnel{client: client, listener: listener, socket: socket}
	ts.open[id] = tun
	go tun.serve()
	go func() {
		_ = client.Wait()
		ts.mu.Lock()
		if ts.open[id] == tun {
			delete(ts.open, id)
		}
		ts.mu.Unlock()
		tun.close()
	}()

	return tun, nil
}

// Close drops a server's tunnel, such as when the server is deleted or its key changes.
func (ts *Tunnels) Close(id string) {
	ts.mu.Lock()
	defer ts.mu.Unlock()

	if tun, ok := ts.open[id]; ok {
		tun.close()
		delete(ts.open, id)
	}
}

func (t *tunnel) serve() {
	for {
		local, err := t.listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer local.Close()
			remote, err := t.client.Dial("unix", dockerSocket)
			if err != nil {
				return
			}
			defer remote.Close()

			// Docker half-closes hijacked streams (exec, cp) once it has sent its input, then still reads the answer.
			go func() {
				_, _ = io.Copy(remote, local)
				if half, ok := remote.(interface{ CloseWrite() error }); ok {
					_ = half.CloseWrite()
				}
			}()
			_, _ = io.Copy(local, remote)
		}()
	}
}

func (t *tunnel) close() {
	t.listener.Close()
	t.client.Close()
	_ = os.Remove(t.socket)
}
