// Command t3cord runs the Discord Rich Presence daemon and CLI for T3 Code.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/jakubwarkusz/t3cord/internal/cli"
)

var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := cli.Run(ctx, os.Args[1:], version)
	stop()
	os.Exit(code)
}
