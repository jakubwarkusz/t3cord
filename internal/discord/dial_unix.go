//go:build !windows

package discord

import (
	"context"
	"net"
	"time"
)

func dialIPC(ctx context.Context, path string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: time.Second}
	return dialer.DialContext(ctx, "unix", path)
}
