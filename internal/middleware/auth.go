package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/service"
)

type identityKey struct{}

func User(ctx context.Context) service.Identity {
	id, _ := ctx.Value(identityKey{}).(service.Identity)
	return id
}

type Endpoint func(http.ResponseWriter, *http.Request, int64) error

func Auth(s *service.Service, required bool, next Endpoint, fail func(http.ResponseWriter, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		parts := strings.Fields(r.Header.Get("Authorization"))
		var id service.Identity
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			var err error
			id, err = s.Authenticate(ctx, parts[1])
			if err != nil && (required || r.Method == http.MethodGet || !errors.Is(err, service.Unauthorized)) {
				fail(w, err)
				return
			}
		}
		if required && id.UserID == 0 {
			fail(w, service.Unauthorized)
			return
		}
		if err := next(w, r.WithContext(context.WithValue(ctx, identityKey{}, id)), id.UserID); err != nil {
			fail(w, err)
		}
	})
}
