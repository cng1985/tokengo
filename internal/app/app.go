package app

import (
	"fmt"
	"log/slog"
	"os"
	"time"

	"go.uber.org/fx"

	"github.com/cng1985/tokengo/internal/modules/gateway"
	"github.com/cng1985/tokengo/internal/platform/config"
)

var Version = "dev"
var Commit = "unknown"
var Built = "local"

func Run() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("tokengo", Version, Commit, Built)
		return
	}
	args := os.Args[1:]
	reset := len(args) > 0 && args[0] == "--reset-admin"
	if reset {
		args = args[1:]
	}
	c, e := config.Load(args)
	if e != nil {
		slog.Error("configuration failed", "error", e)
		os.Exit(1)
	}
	if reset {
		if err := gateway.ResetAdmin(c); err != nil {
			slog.Error("administrator reset failed", "error", err)
			os.Exit(1)
		}
		return
	}
	var level slog.Level
	_ = level.UnmarshalText([]byte(c.Logging.Level))
	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler = slog.NewJSONHandler(os.Stderr, opts)
	if c.Logging.Format == "text" {
		handler = slog.NewTextHandler(os.Stderr, opts)
	}
	slog.SetDefault(slog.New(handler).With("version", Version, "commit", Commit))
	fx.New(fx.Supply(c), fx.StopTimeout(c.Server.Shutdown+5*time.Second), Module).Run()
}
