// Command server runs the geofencing API and the real-time alert hub.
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

	"geofence-api/internal/api"
	"geofence-api/internal/config"
	"geofence-api/internal/realtime"
	"geofence-api/internal/store"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	storeOpts := store.Options{AlertOnRestrictedEntry: cfg.AlertOnRestrictedEntry}
	var st store.Store
	if cfg.Store == "memory" {
		slog.Warn("using the in-memory store: data is lost when the server stops")
		st = store.NewMemory(storeOpts)
	} else {
		if st, err = store.NewPostgres(ctx, cfg.DatabaseURL, storeOpts); err != nil {
			return err
		}
	}
	defer st.Close()

	hub := realtime.NewHub(cfg.OriginAllowed)
	hubCtx, stopHub := context.WithCancel(context.Background())
	defer stopHub()
	go hub.Run(hubCtx)

	server := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: api.NewHandler(st, hub, api.Options{
			OriginAllowed:  cfg.OriginAllowed,
			APIKey:         cfg.APIKey,
			RateLimitRPS:   cfg.RateLimitRPS,
			RateLimitBurst: cfg.RateLimitBurst,
			TrustProxy:     cfg.TrustProxy,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		// No WriteTimeout: it would cut long-lived WebSocket connections.
	}

	serverErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "port", cfg.Port, "store", cfg.Store, "auth", cfg.APIKey != "")
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	stopHub() // closes WebSocket clients, which Shutdown does not wait for
	return server.Shutdown(shutdownCtx)
}
