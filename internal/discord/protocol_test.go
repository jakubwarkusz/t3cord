package discord_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jakubwarkusz/t3cord/internal/discord"
)

func TestEncodeAndReadFrame(t *testing.T) {
	t.Parallel()

	raw, err := discord.EncodeFrame(discord.OpcodeHandshake, map[string]any{
		"v":         1,
		"client_id": "123456789",
	})
	if err != nil {
		t.Fatalf("EncodeFrame() error = %v", err)
	}

	frame, err := discord.ReadFrame(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("ReadFrame() error = %v", err)
	}
	if frame.Opcode != discord.OpcodeHandshake {
		t.Fatalf("Opcode = %d, want %d", frame.Opcode, discord.OpcodeHandshake)
	}
	if frame.Payload["client_id"] != "123456789" {
		t.Fatalf("client_id = %v, want 123456789", frame.Payload["client_id"])
	}
}

func TestReadFrameRejectsUnknownOpcode(t *testing.T) {
	t.Parallel()

	body := []byte(`{}`)
	buf := make([]byte, 8+len(body))
	binary.LittleEndian.PutUint32(buf[0:4], 99)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(body)))
	copy(buf[8:], body)

	if _, err := discord.ReadFrame(bytes.NewReader(buf)); err == nil {
		t.Fatalf("ReadFrame() error = nil, want error for unknown opcode")
	}
}

func TestIPCPathsByPlatform(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	winPaths := discord.IPCPaths(ctx, "windows", func(string) string { return "" })
	if len(winPaths) != 10 || winPaths[0] != `\\?\pipe\discord-ipc-0` {
		t.Fatalf("windows paths = %v", winPaths)
	}

	linuxPaths := discord.IPCPaths(ctx, "linux", func(k string) string {
		if k == "XDG_RUNTIME_DIR" {
			return "/run/user/1000/"
		}
		return ""
	})
	if len(linuxPaths) == 0 || linuxPaths[0] != "/run/user/1000/discord-ipc-0" {
		t.Fatalf("linux paths[0] = %q", linuxPaths[0])
	}
}

func TestClientHandshakeActivityAndPingPong(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("unix socket test skipped on windows")
	}

	// macOS limits Unix socket paths to 104 bytes; use a short temp dir under /tmp.
	sockDir, err := os.MkdirTemp("/tmp", "t3c-")
	if err != nil {
		t.Fatalf("MkdirTemp() error = %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	socketPath := filepath.Join(sockDir, "ipc-0")
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "unix", socketPath)
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	receivedCmd := make(chan string, 1)
	receivedPong := make(chan bool, 1)

	go func() {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		hs, hsErr := discord.ReadFrame(conn)
		if hsErr != nil || hs.Opcode != discord.OpcodeHandshake {
			return
		}
		ready, _ := discord.EncodeFrame(discord.OpcodeFrame, map[string]any{"evt": "READY"})
		_, _ = conn.Write(ready)

		ping, _ := discord.EncodeFrame(discord.OpcodePing, map[string]any{"nonce": "p1"})
		_, _ = conn.Write(ping)

		for range 2 {
			f, readErr := discord.ReadFrame(conn)
			if readErr != nil {
				return
			}
			switch f.Opcode {
			case discord.OpcodePong:
				receivedPong <- true
			case discord.OpcodeFrame:
				if cmd, ok := f.Payload["cmd"].(string); ok {
					receivedCmd <- cmd
				}
			case discord.OpcodeHandshake, discord.OpcodeClose, discord.OpcodePing:
				// Not expected from client.
			}
		}
	}()

	client := discord.NewClient(discord.ClientOptions{
		ClientID: "1579948406640738489",
		Paths:    []string{socketPath},
	})
	defer client.Disconnect()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if !client.Connect(ctx) {
		t.Fatalf("Connect() = false, want true")
	}
	if !client.IsConnected() {
		t.Fatalf("IsConnected() = false, want true")
	}

	ok := client.SetActivity(&discord.Activity{
		Details: "Working on t3cord",
		State:   "Agent running",
	})
	if !ok {
		t.Fatalf("SetActivity() = false, want true")
	}

	// Duplicate call should be deduplicated and still succeed.
	if !client.SetActivity(&discord.Activity{
		Details: "Working on t3cord",
		State:   "Agent running",
	}) {
		t.Fatalf("duplicate SetActivity() = false")
	}

	select {
	case cmd := <-receivedCmd:
		if !strings.EqualFold(cmd, "SET_ACTIVITY") {
			t.Fatalf("cmd = %q, want SET_ACTIVITY", cmd)
		}
	case <-ctx.Done():
		t.Fatalf("timed out waiting for SET_ACTIVITY")
	}

	select {
	case <-receivedPong:
	case <-ctx.Done():
		t.Fatalf("timed out waiting for PONG")
	}
}
