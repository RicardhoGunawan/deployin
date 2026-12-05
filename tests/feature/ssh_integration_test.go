//go:build integration

package feature_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/process"
	"golang.org/x/crypto/ssh"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/remote"
	"app/services"
	"app/tests"
)

func TestDockerDeploysToAServerThroughAnSSHTunnel(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	engine := services.From(ctx).Docker
	engine.Network = "paas-test"
	services.From(ctx).Docker = engine

	private, public, err := remote.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	port := startSSHServer(t, public)

	member := client.Create(factories.Membership)
	server := client.Create(factories.Server, func(s *models.Server) {
		s.TeamID = member.TeamID
		s.Host, s.Port, s.PrivateKey = "127.0.0.1", port, crypt.NewEncrypted(private)
	})

	if err := actions.ValidateServer(ctx, &server); err != nil {
		t.Fatal(err)
	}
	if err := model.Refresh(ctx, &server); err != nil {
		t.Fatal(err)
	}
	if server.Status != models.ServerReady || server.HostKey == nil || server.DockerVersion == nil {
		t.Fatalf("expected a ready server with a pinned key, got %+v (error %v)", server, server.Error)
	}

	service := client.Create(factories.Service.For("environment", factories.Environment.For("project", factories.Project.For("team", member.Team))), func(s *models.Service) {
		s.Image, s.ServerID = "nginx:alpine", &server.ID
	})
	cleaned := false
	cleanup := func() {
		if cleaned {
			return
		}
		cleaned = true
		if err := actions.DeleteService(ctx, &service, true); err != nil {
			t.Errorf("cleanup: %v", err)
		}
		_, _ = process.Run(ctx, "docker", "network", "rm", engine.Network)
	}
	defer cleanup()

	deployment := queuedDeployment(t, ctx, service.ID, service.Image)
	client.Attempt(actions.RunDeployment{DeploymentID: deployment.ID}).AssertSucceeded()
	client.AssertDatabaseHas("deployments", db.Values{"id": deployment.ID, "status": "success"})
	if err := model.Refresh(ctx, &service); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("docker", "inspect", "-f", "{{.State.Status}}", *service.ContainerName).Output(); err != nil || string(out) != "running\n" {
		t.Fatalf("expected the container running via the tunnel, got %q (%v)", out, err)
	}

	engineFor, err := actions.EngineFor(ctx, &service)
	if err != nil {
		t.Fatal(err)
	}
	logs, err := engineFor.Logs(ctx, *service.ContainerName, 5)
	if err != nil {
		t.Fatalf("logs through the tunnel: %v", err)
	}
	_, _ = logs.Stop(time.Second)

	cleanup()
	services.From(ctx).Tunnels.Close(server.ID.String())
	server.HostKey = new("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl")
	if err := actions.ValidateServer(ctx, &server); err == nil {
		t.Fatal("expected a changed host key to be refused")
	}
}

// startSSHServer runs a minimal sshd that accepts one key, runs exec requests locally, and forwards unix sockets.
func startSSHServer(t *testing.T, authorized string) int64 {
	t.Helper()
	allowed, _, _, _, err := ssh.ParseAuthorizedKey([]byte(authorized))
	if err != nil {
		t.Fatal(err)
	}
	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	hostSigner, _ := ssh.NewSignerFromKey(hostPriv)

	config := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if string(key.Marshal()) == string(allowed.Marshal()) {
			return nil, nil
		}
		return nil, io.EOF
	}}
	config.AddHostKey(hostSigner)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go serveSSH(conn, config)
		}
	}()

	port, _ := strconv.ParseInt(listener.Addr().(*net.TCPAddr).AddrPort().String()[len("127.0.0.1:"):], 10, 64)

	return port
}

func serveSSH(conn net.Conn, config *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)

	for newChannel := range chans {
		switch newChannel.ChannelType() {
		case "direct-streamlocal@openssh.com":
			var target struct {
				Path     string
				Reserved string
				Port     uint32
			}
			if err := ssh.Unmarshal(newChannel.ExtraData(), &target); err != nil {
				newChannel.Reject(ssh.ConnectionFailed, err.Error())
				continue
			}
			local, err := net.Dial("unix", target.Path)
			if err != nil {
				newChannel.Reject(ssh.ConnectionFailed, err.Error())
				continue
			}
			channel, requests, _ := newChannel.Accept()
			go ssh.DiscardRequests(requests)
			go func() {
				_, _ = io.Copy(local, channel)
				local.(*net.UnixConn).CloseWrite()
			}()
			go func() {
				_, _ = io.Copy(channel, local)
				channel.CloseWrite()
				channel.Close()
				local.Close()
			}()
		case "session":
			channel, requests, _ := newChannel.Accept()
			go func() {
				defer channel.Close()
				for req := range requests {
					if req.Type != "exec" {
						req.Reply(false, nil)
						continue
					}
					command := string(req.Payload[4:])
					req.Reply(true, nil)
					cmd := exec.Command("sh", "-c", command)
					cmd.Stdout, cmd.Stderr = channel, channel.Stderr()
					status := uint32(0)
					if err := cmd.Run(); err != nil {
						status = 1
					}
					payload := make([]byte, 4)
					binary.BigEndian.PutUint32(payload, status)
					channel.SendRequest("exit-status", false, payload)
					return
				}
			}()
		default:
			newChannel.Reject(ssh.UnknownChannelType, "unsupported")
		}
	}
}
