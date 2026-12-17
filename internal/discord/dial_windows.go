//go:build windows

package discord

import (
	"context"
	"net"
	"os"
	"time"
)

type pipeConn struct {
	*os.File
}

type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }

func (p *pipeConn) LocalAddr() net.Addr  { return pipeAddr(p.Name()) }
func (p *pipeConn) RemoteAddr() net.Addr { return pipeAddr(p.Name()) }

func (p *pipeConn) SetDeadline(t time.Time) error      { return p.File.SetDeadline(t) }
func (p *pipeConn) SetReadDeadline(t time.Time) error  { return p.File.SetReadDeadline(t) }
func (p *pipeConn) SetWriteDeadline(t time.Time) error { return p.File.SetWriteDeadline(t) }

func dialIPC(_ context.Context, path string) (net.Conn, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0) //nolint:gosec // Windows Discord named pipe path
	if err != nil {
		return nil, err
	}
	return &pipeConn{File: f}, nil
}
