package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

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

func Observe(next http.Handler, fail func(http.ResponseWriter, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &recorder{ResponseWriter: w}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; frame-ancestors 'none'; base-uri 'none'")
		if strings.HasPrefix(r.URL.Path, "/docs/") {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'")
		}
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
