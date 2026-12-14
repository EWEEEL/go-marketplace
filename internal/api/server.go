package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/EWEEEL/go-marketplace/internal/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type Server struct {
	pool   *pgxpool.Pool
	q      *db.Queries
	users  Users
	bucket *storage.Bucket
	key    []byte
}

func New(pool *pgxpool.Pool, bucket *storage.Bucket, key []byte) *Server {
	queries := db.New(pool)
	return &Server{pool: pool, q: queries, users: queries, bucket: bucket, key: key}
}

type endpoint func(http.ResponseWriter, *http.Request, int64) error

func (s *Server) Handler(static http.Handler) http.Handler {
	m := http.NewServeMux()
	m.Handle("GET /", static)
	m.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) {
		send(w, 404, map[string]string{"error": "Маршрут не найден"})
	})
	route := func(pattern string, protected bool, fn endpoint) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			defer cancel()
			r = r.WithContext(ctx)
			var uid int64
			var err error
			if protected || r.Header.Get("Authorization") != "" {
				uid, err = s.authenticate(r)
			}
			if err == nil {
				err = fn(w, r, uid)
			}
			if err != nil {
				fail(w, err)
			}
		})
	}
	route("GET /healthz", false, s.health)
	route("POST /api/auth/register", false, s.register)
	route("POST /api/auth/login", false, s.login)
	route("GET /api/me", true, s.me)
	route("GET /api/categories", false, s.categories)
	route("GET /api/products", false, s.list)
	route("GET /api/products/{id}", false, s.product)
	route("POST /api/products", true, s.create)
	route("PUT /api/products/{id}", true, s.update)
	route("DELETE /api/products/{id}", true, s.deleteProduct)
	route("GET /api/me/products", true, s.list)
	route("GET /api/me/favorites", true, s.list)
	route("PUT /api/products/{id}/favorite", true, s.favorite)
	route("DELETE /api/products/{id}/favorite", true, s.favorite)
	route("POST /api/products/{id}/images", true, s.upload)
	route("DELETE /api/products/{id}/images/{image}", true, s.deleteImage)
	route("GET /api/images/{image}", false, s.image)
	return observe(m)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request, _ int64) error {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if s.pool.Ping(ctx) != nil || s.bucket.Ping(ctx) != nil {
		return problem{503, "Сервис недоступен"}
	}
	return send(w, 200, map[string]string{"status": "ok"})
}

type problem struct {
	status  int
	message string
}

func (p problem) Error() string { return p.message }
func bad(msg string) error      { return problem{400, msg} }

var (
	unauthorized = problem{401, "Войдите в аккаунт заново"}
	forbidden    = problem{403, "Изменять товар может только продавец"}
	missing      = problem{404, "Объект не найден"}
)

func fail(w http.ResponseWriter, err error) {
	var p problem
	var pg *pgconn.PgError
	var large *http.MaxBytesError
	switch {
	case errors.As(err, &p):
	case errors.Is(err, pgx.ErrNoRows):
		p = missing
	case errors.Is(err, context.DeadlineExceeded):
		p = problem{504, "Время ожидания истекло"}
	case errors.As(err, &large):
		p = problem{413, "Слишком большой запрос"}
	case errors.As(err, &pg) && pg.Code == "23503":
		p = problem{400, "Категория или связанный объект не существует"}
	default:
		slog.Error("request failed", "error", err)
		p = problem{500, "Ошибка сервера"}
	}
	send(w, p.status, map[string]string{"error": p.message})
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
		return problem{415, "Ожидается application/json"}
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			return err
		}
		return bad("Проверьте поля и формат JSON")
	}
	if dec.Decode(new(any)) != io.EOF {
		return bad("Ожидается один объект JSON")
	}
	return nil
}

func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		return 0, bad("Некорректный идентификатор")
	}
	return id, nil
}

var requests = promauto.NewCounterVec(prometheus.CounterOpts{Name: "market_http_requests_total", Help: "Completed HTTP requests."}, []string{"route", "status"})
var latency = promauto.NewHistogramVec(prometheus.HistogramOpts{Name: "market_http_duration_seconds", Help: "HTTP request duration."}, []string{"route"})

type recorder struct {
	http.ResponseWriter
	status int
}

func (w *recorder) WriteHeader(n int) {
	if w.status == 0 {
		w.status = n
		w.ResponseWriter.WriteHeader(n)
	}
}
func (w *recorder) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.ResponseWriter.Write(data)
}
func observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &recorder{ResponseWriter: w}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'")
		defer func() {
			if v := recover(); v != nil {
				fail(rw, fmt.Errorf("panic: %v", v))
			}
			elapsed := time.Since(start)
			requests.WithLabelValues(r.Pattern, strconv.Itoa(rw.status)).Inc()
			latency.WithLabelValues(r.Pattern).Observe(elapsed.Seconds())
			if r.Pattern != "GET /healthz" || rw.status != 200 {
				slog.Info("http", "route", r.Pattern, "status", rw.status, "duration_ms", elapsed.Milliseconds())
			}
		}()
		next.ServeHTTP(rw, r)
	})
}
