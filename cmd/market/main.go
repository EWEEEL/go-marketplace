package main

import (
	"context"

	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/config"
	"github.com/EWEEEL/go-marketplace/internal/demo"
	"github.com/EWEEEL/go-marketplace/internal/handler"
	"github.com/EWEEEL/go-marketplace/internal/storage"
	schema "github.com/EWEEEL/go-marketplace/sql"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	setup, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(setup, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = schema.Migrate(setup, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	bucket, err := storage.Open(setup, cfg.Endpoint, cfg.AccessKey, cfg.SecretKey, cfg.Bucket, cfg.TLS)
	if err != nil {
		return fmt.Errorf("bucket: %w", err)
	}
	if cfg.Demo {
		if err = demo.Seed(setup, pool, bucket); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
	}
	cancel()
	market := handler.New(pool, bucket, cfg)
	go market.RunCleanup(ctx)
	httpServer := func(addr string, h http.Handler) *http.Server {
		return &http.Server{
			Addr: addr, Handler: h,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       20 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       60 * time.Second,
			MaxHeaderBytes:    32 << 10,
		}
	}
	app := httpServer(cfg.HTTP, market.Handler(http.FileServer(http.Dir(cfg.Static))))
	metrics := httpServer(cfg.Metrics, promhttp.Handler())
	errs := make(chan error, 2)
	for _, server := range []*http.Server{app, metrics} {
		go func() { errs <- server.ListenAndServe() }()
	}
	slog.Info("listening", "http", app.Addr, "metrics", metrics.Addr)
	select {
	case <-ctx.Done():
	case err = <-errs:
		stop()
	}
	shutdown, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	return errors.Join(err, app.Shutdown(shutdown), metrics.Shutdown(shutdown))
}
