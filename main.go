package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/sincerefly/capybara/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	context.AfterFunc(ctx, stop) // a second signal kills the process

	if err := cli.Execute(ctx); err != nil {
		slog.Error("capybara failed", "err", err)
		os.Exit(1)
	}
}
