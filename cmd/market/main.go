package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/api"
	"github.com/EWEEEL/go-marketplace/internal/demo"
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

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	key := []byte(os.Getenv("JWT_SECRET"))
	if len(key) == 0 {
		key = make([]byte, 32)
		rand.Read(key)
		slog.Warn("temporary JWT key, sessions expire on restart")
	}
	if len(key) < 32 {
		return errors.New("JWT_SECRET needs at least 32 bytes")
	}
	setup, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(setup, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = schema.Migrate(setup, pool); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	bucket, err := storage.Open(setup, os.Getenv("MINIO_ENDPOINT"),
		os.Getenv("MINIO_ACCESS_KEY"), os.Getenv("MINIO_SECRET_KEY"),
		env("MINIO_BUCKET", "products"), os.Getenv("MINIO_TLS") == "true")
	if err != nil {
		return fmt.Errorf("bucket: %w", err)
	}
	if os.Getenv("SEED_DEMO") == "true" {
		if err = demo.Seed(setup, pool, bucket); err != nil {
			return fmt.Errorf("demo: %w", err)
		}
	}
	cancel()
	market := api.New(pool, bucket, key)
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
	app := httpServer(env("HTTP_ADDR", ":8080"), market.Handler(http.FileServer(http.Dir(env("STATIC_DIR", "web/dist")))))
	metrics := httpServer(env("METRICS_ADDR", ":9091"), promhttp.Handler())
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
