package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"syncwave/backend/internal/cache"
	"syncwave/backend/internal/config"
	"syncwave/backend/internal/handlers"
	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/realtime"
	"syncwave/backend/internal/storage"
	"syncwave/backend/internal/store"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load(".env", "backend/.env", "../.env")
	if err != nil {
		slog.Error("failed to load configuration", "err", err)
		os.Exit(1)
	}

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		slog.Error("failed to open sqlite database", "path", cfg.DBPath, "err", err)
		os.Exit(1)
	}
	defer st.Close()

	mediaStore, err := storage.NewLocalMediaStore(cfg.UploadDir)
	if err != nil {
		slog.Error("failed to initialize local media store", "dir", cfg.UploadDir, "err", err)
		os.Exit(1)
	}

	ca := cache.New(cfg.CacheMaxEntries, cfg.CacheTTL)
	authMgr := middleware.NewAuthManager(cfg.JWTSecret, cfg.TokenTTL, st)
	hub := realtime.NewHub(st, authMgr, cfg.JWTSecret, cfg.ClientURLs)
	srv := handlers.NewServer(cfg, st, ca, mediaStore, authMgr, hub)

	// Background maintenance worker: purges expired disappearing messages & expired revoked JWTs.
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	go runMaintenanceLoop(bgCtx, st, authMgr)

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		slog.Info("SyncWave Go backend started",
			"port", cfg.Port,
			"db", cfg.DBPath,
			"uploads", cfg.UploadDir,
			"clients", cfg.ClientURLs,
		)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server listen failed", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	slog.Info("shutting down SyncWave Go backend gracefully...")
	bgCancel()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown error", "err", err)
	}
	slog.Info("shutdown complete")
}

func runMaintenanceLoop(ctx context.Context, st *store.Store, authMgr *middleware.AuthManager) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			c, cancel := context.WithTimeout(ctx, 5*time.Second)
			if n, err := st.PurgeExpiredMessages(c); err == nil && n > 0 {
				slog.Info("purged expired disappearing messages", "count", n)
			}
			if n, err := st.PruneExpiredRevokedTokens(c); err == nil && n > 0 {
				slog.Info("pruned expired revoked tokens", "count", n)
			}
			authMgr.PruneMemory()
			cancel()
		}
	}
}
