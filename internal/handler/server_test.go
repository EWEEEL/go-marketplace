package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/EWEEEL/go-marketplace/internal/config"
	"github.com/EWEEEL/go-marketplace/internal/service"
	"github.com/stretchr/testify/require"
)

func request(s *Server, path, body, token string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	s.Handler(http.NotFoundHandler()).ServeHTTP(w, r)
	return w
}

func TestAuthorization(t *testing.T) {
	s := New(nil, nil, config.Config{})
	require.Equal(t, 401, request(s, "/api/products", "{}", "").Code)
	require.Equal(t, 401, request(s, "/api/products", "{}", "invalid").Code)
	for _, form := range []string{`{"email":"bad","password":"long-enough"}`, `{"email":"a@b.org","password":"short"}`} {
		require.Equal(t, 400, request(s, "/api/auth/register", form, "").Code)
	}
}

func TestRegistrationFieldErrors(t *testing.T) {
	s := New(nil, nil, config.Config{})
	for _, tc := range []struct{ email, password, field, hint string }{
		{"asdasd", "valid-pass", "email", "name@mail.ru"},
		{"a@test.ru", "привет", "password", "8 символов"},
		{"a@test.ru", "        ", "password", "пробелов"},
		{"a@test.ru", strings.Repeat("я", 37), "password", "слишком длинный"},
	} {
		body, err := json.Marshal(service.Credentials{Email: tc.email, Password: tc.password})
		require.NoError(t, err)
		w := request(s, "/api/auth/register", string(body), "")
		require.Equal(t, 400, w.Code)
		var data map[string]string
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &data))
		require.Equal(t, tc.field, data["field"])
		require.Contains(t, data["error"], tc.hint)
		require.NotContains(t, data["error"], "байт")
	}
}
