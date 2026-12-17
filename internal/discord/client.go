package discord

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ClientOptions configures a local Discord IPC client.
type ClientOptions struct {
	ClientID string
	PID      int
	OnLog    func(message string)
	// Paths overrides candidate IPC socket paths (primarily for tests).
	Paths []string
}

// Client manages a local Discord IPC connection with handshake, deduplicated updates, and keep-alive.
type Client struct {
	clientID string
	pid      int
	onLog    func(string)
	paths    []string

	mu              sync.Mutex
	conn            net.Conn
	ready           bool
	lastPayloadHash string
}

// NewClient constructs a new Discord IPC client.
func NewClient(opts ClientOptions) *Client {
	pid := opts.PID
	if pid == 0 {
		pid = os.Getpid()
	}
	return &Client{
		clientID: opts.ClientID,
		pid:      pid,
		onLog:    opts.OnLog,
		paths:    opts.Paths,
	}
}

// IPCPaths returns candidate Discord IPC socket or named-pipe paths for the target OS.
func IPCPaths(ctx context.Context, goos string, getenv func(string) string) []string {
	if goos == "windows" {
		paths := make([]string, 0, 10)
		for i := range 10 {
			paths = append(paths, fmt.Sprintf(`\\?\pipe\discord-ipc-%d`, i))
		}
		return paths
	}

	candidates := []string{
		getenv("XDG_RUNTIME_DIR"),
		getenv("TMPDIR"),
	}
	if goos == "darwin" {
		if dir := darwinUserTempDir(ctx); dir != "" {
			candidates = append(candidates, dir)
		}
	}
	candidates = append(candidates, os.TempDir(), getenv("TMP"), getenv("TEMP"), "/tmp")

	seen := make(map[string]struct{}, len(candidates))
	baseDirs := make([]string, 0, len(candidates))
	for _, c := range candidates {
		trimmed := strings.TrimRight(strings.TrimSpace(c), "/")
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		baseDirs = append(baseDirs, trimmed)
	}

	subPaths := []string{
		"",
		"app/com.discordapp.Discord",
		"snap.discord",
		"snap.discord-canary",
		"snap.discord-ptb",
	}

	paths := make([]string, 0, len(baseDirs)*len(subPaths)*10)
	for _, dir := range baseDirs {
		for _, sub := range subPaths {
			for i := range 10 {
				name := fmt.Sprintf("discord-ipc-%d", i)
				if sub != "" {
					paths = append(paths, filepath.Join(dir, sub, name))
				} else {
					paths = append(paths, filepath.Join(dir, name))
				}
			}
		}
	}
	return paths
}

func darwinUserTempDir(ctx context.Context) string {
	cmdCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	out, err := exec.CommandContext(cmdCtx, "getconf", "DARWIN_USER_TEMP_DIR").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// IsConnected reports whether the client holds a ready IPC connection.
func (c *Client) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil && c.ready
}

// Connect scans candidate IPC paths and completes the v1 handshake with the first responsive Discord instance.
func (c *Client) Connect(ctx context.Context) bool {
	if c.IsConnected() {
		return true
	}

	c.Disconnect()

	paths := c.paths
	if len(paths) == 0 {
		paths = IPCPaths(ctx, runtime.GOOS, os.Getenv)
	}

	for _, path := range paths {
		conn, err := dialIPC(ctx, path)
		if err != nil {
			continue
		}

		if err := c.performHandshake(conn); err != nil {
			closeConn(conn)
			continue
		}

		c.mu.Lock()
		c.conn = conn
		c.ready = true
		c.lastPayloadHash = ""
		c.mu.Unlock()

		if c.onLog != nil {
			c.onLog("Connected to Discord IPC at " + path)
		}
		go c.readLoop(conn)
		return true
	}

	return false
}

// SetActivity sends a deduplicated SET_ACTIVITY frame to Discord. Pass nil to clear the status.
func (c *Client) SetActivity(activity *Activity) bool {
	encodedActivity, err := json.Marshal(activity)
	if err != nil {
		return false
	}
	hash := string(encodedActivity)

	c.mu.Lock()
	if c.conn == nil || !c.ready {
		c.mu.Unlock()
		return false
	}
	if hash == c.lastPayloadHash {
		c.mu.Unlock()
		return true
	}

	frame, err := EncodeFrame(OpcodeFrame, map[string]any{
		"cmd": "SET_ACTIVITY",
		"args": map[string]any{
			"pid":      c.pid,
			"activity": activity,
		},
		"nonce": newNonce(),
	})
	if err != nil {
		c.mu.Unlock()
		return false
	}

	conn := c.conn
	if _, err := conn.Write(frame); err != nil {
		c.mu.Unlock()
		c.Disconnect()
		return false
	}
	c.lastPayloadHash = hash
	c.mu.Unlock()
	return true
}

// ClearActivity clears the active Discord Rich Presence card.
func (c *Client) ClearActivity() bool {
	return c.SetActivity(nil)
}

// Disconnect closes the active IPC connection and resets local state.
func (c *Client) Disconnect() {
	c.mu.Lock()
	conn := c.conn
	c.conn = nil
	c.ready = false
	c.lastPayloadHash = ""
	c.mu.Unlock()

	if conn != nil {
		closeConn(conn)
	}
}

func (c *Client) performHandshake(conn net.Conn) error {
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return err
	}

	frame, err := EncodeFrame(OpcodeHandshake, map[string]any{
		"v":         1,
		"client_id": c.clientID,
	})
	if err != nil {
		return err
	}
	if _, err := conn.Write(frame); err != nil {
		return err
	}

	for {
		reply, err := ReadFrame(conn)
		if err != nil {
			return err
		}
		if reply.Opcode == OpcodeClose {
			return errors.New("discord IPC closed during handshake")
		}
		if reply.Opcode == OpcodeFrame && reply.Payload["evt"] == "READY" {
			return conn.SetDeadline(time.Time{})
		}
	}
}

func (c *Client) readLoop(conn net.Conn) {
	for {
		frame, err := ReadFrame(conn)
		if err != nil {
			c.disconnectIfCurrent(conn)
			return
		}
		switch frame.Opcode {
		case OpcodePing:
			pong, encErr := EncodeFrame(OpcodePong, frame.Payload)
			if encErr != nil {
				c.disconnectIfCurrent(conn)
				return
			}
			c.mu.Lock()
			active := c.conn == conn
			if active {
				_, err = conn.Write(pong)
			}
			c.mu.Unlock()
			if !active || err != nil {
				c.disconnectIfCurrent(conn)
				return
			}
		case OpcodeClose:
			c.disconnectIfCurrent(conn)
			return
		case OpcodeHandshake, OpcodeFrame, OpcodePong:
		}
	}
}

func (c *Client) disconnectIfCurrent(conn net.Conn) {
	c.mu.Lock()
	if c.conn == conn {
		c.conn = nil
		c.ready = false
		c.lastPayloadHash = ""
	}
	c.mu.Unlock()
	closeConn(conn)
}

func closeConn(conn net.Conn) {
	if err := conn.Close(); err != nil {
		return
	}
}

func newNonce() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
