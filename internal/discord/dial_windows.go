//go:build windows

package discord

import (
	"context"
	"net"
	"time"

	"github.com/Microsoft/go-winio"
)

func dialIPC(ctx context.Context, path string) (net.Conn, error) {
	dialCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return winio.DialPipeContext(dialCtx, path)
}
