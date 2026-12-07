package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/dewey/paste-my-taste/api"
	"github.com/dewey/paste-my-taste/client/listenbrainz"
	"github.com/dewey/paste-my-taste/config"
	"github.com/dewey/paste-my-taste/store"
)

func main() {
	var cfg config.Config
	if err := env.Parse(&cfg); err != nil {
		panic(err)
	}

	level := slog.LevelInfo
	if strings.ToLower(cfg.Environment) == "prod" {
		level = slog.LevelError
	}
	l := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	lbz := listenbrainz.New(&http.Client{Timeout: 30 * time.Second})

	storageRepo, err := store.NewStoreBackend(cfg)
	if err != nil {
		l.Error("failed to set up storage backend", "err", err, "backend", cfg.StorageBackend)
		os.Exit(1)
	}
	if err := storageRepo.Save("test", "test"); err != nil {
		l.Error("failed to save test key", "err", err, "backend", cfg.StorageBackend)
	}

	h := api.NewHandler(api.NewService(l, cfg, lbz, storageRepo))

	l.Info(fmt.Sprintf("paste-my-taste listening on http://localhost:%d", cfg.Port))
	if err := http.ListenAndServe(fmt.Sprintf(":%d", cfg.Port), h); err != nil {
		l.Error("exiting", "err", err)
		os.Exit(1)
	}
}
