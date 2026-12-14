package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/config"
	"github.com/EWEEEL/go-marketplace/internal/middleware"
	"github.com/EWEEEL/go-marketplace/internal/repository"
	"github.com/EWEEEL/go-marketplace/internal/service"
	"github.com/EWEEEL/go-marketplace/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	svc    *service.Service
	pool   *pgxpool.Pool
	bucket *storage.Bucket
	secure bool
}

func New(pool *pgxpool.Pool, bucket *storage.Bucket, cfg config.Config) *Server {
	return &Server{service.New(repository.New(pool), bucket, cfg.JWTKey, cfg.Pepper), pool, bucket, cfg.SecureCookies}
}

func (s *Server) RunCleanup(ctx context.Context) { s.svc.RunCleanup(ctx) }

func (s *Server) Handler(static http.Handler) http.Handler {
	m := http.NewServeMux()
	m.Handle("GET /", static)
	m.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) {
		send(w, 404, map[string]string{"error": "Маршрут не найден"})
	})
	route := func(pattern string, protected bool, fn middleware.Endpoint) {
		m.Handle(pattern, middleware.Auth(s.svc, protected, fn, fail))
	}
	route("GET /healthz", false, s.health)
	for _, prefix := range []string{"/api/v1", "/api"} {
		route("POST "+prefix+"/auth/register", false, s.auth)
		route("POST "+prefix+"/auth/login", false, s.auth)
		route("GET "+prefix+"/me", true, s.me)
		route("GET "+prefix+"/categories", false, s.categories)
		route("GET "+prefix+"/products", false, s.list)
		route("GET "+prefix+"/products/{id}", false, s.product)
		route("POST "+prefix+"/products", true, s.create)
		route("PUT "+prefix+"/products/{id}", true, s.update)
		route("DELETE "+prefix+"/products/{id}", true, s.deleteProduct)
		route("GET "+prefix+"/me/products", true, s.list)
		route("GET "+prefix+"/me/favorites", true, s.list)
		route("PUT "+prefix+"/products/{id}/favorite", true, s.favorite)
		route("DELETE "+prefix+"/products/{id}/favorite", true, s.favorite)
		route("POST "+prefix+"/products/{id}/images", true, s.upload)
		route("DELETE "+prefix+"/products/{id}/images/{image}", true, s.deleteImage)
		route("GET "+prefix+"/images/{image}", false, s.image)

		route("POST "+prefix+"/auth/refresh", false, s.refresh)
		route("POST "+prefix+"/auth/logout", false, s.logout)
		route("PUT "+prefix+"/me", true, s.me)
		route("POST "+prefix+"/me/avatar", true, s.avatar)
		route("DELETE "+prefix+"/me/avatar", true, s.deleteAvatar)
		route("GET "+prefix+"/avatars/{image}", false, s.image)
		route("GET "+prefix+"/sellers/{seller}", false, s.seller)
		route("GET "+prefix+"/sellers/{seller}/products", false, s.list)
	}
	route("GET /api/v1/item", false, s.list)
	route("POST /api/v1/item", true, s.create)
	route("GET /api/v1/item/{id}", false, s.product)
	route("PUT /api/v1/item/{id}", true, s.update)
	route("DELETE /api/v1/item/{id}", true, s.deleteProduct)
	return middleware.Observe(http.NewCrossOriginProtection().Handler(m), fail)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request, _ int64) error {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if s.pool.Ping(ctx) != nil || s.bucket.Ping(ctx) != nil {
		return service.Problem{Status: 503, Message: "Сервис недоступен"}
	}
	return send(w, 200, map[string]string{"status": "ok"})
}

func fail(w http.ResponseWriter, err error) {
	var p service.Problem
	var pg *pgconn.PgError
	var large *http.MaxBytesError
	switch {
	case errors.As(err, &p):
	case errors.Is(err, pgx.ErrNoRows):
		p = service.Missing
	case errors.Is(err, context.DeadlineExceeded):
		p = service.Problem{Status: 504, Message: "Время ожидания истекло"}
	case errors.As(err, &large):
		p = service.Problem{Status: 413, Message: "Слишком большой запрос"}
	case errors.As(err, &pg) && pg.Code == "23503":
		p = service.Problem{Status: 400, Message: "Категория или связанный объект не существует"}
	default:
		slog.Error("request failed", "error", err)
		p = service.Problem{Status: 500, Message: "Ошибка сервера"}
	}
	payload := map[string]string{"error": p.Message}
	if p.Field != "" {
		payload["field"] = p.Field
	}
	send(w, p.Status, payload)
}

func send(w http.ResponseWriter, status int, value any) error {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Warn("write response", "error", err)
	}
	return nil
}

func decode(w http.ResponseWriter, r *http.Request, dst any) error {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		return service.Problem{Status: 415, Message: "Ожидается application/json"}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			return err
		}
		return service.Bad("Проверьте поля и формат JSON")
	}
	if dec.Decode(new(any)) != io.EOF {
		return service.Bad("Ожидается один объект JSON")
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		return 0, service.Bad("Некорректный идентификатор")
	}
	return id, nil
}
