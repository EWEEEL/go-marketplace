package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestMoney(t *testing.T) {
	for raw, want := range map[string]int64{"0": 0, "0.01": 1, "19.9": 1990, "123": 12300, "999999999.99": maxPrice} {
		got, err := kopecks(raw)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	for _, raw := range []string{"", "-1", "12.345", "1e5", "1,45", "1000000000", "NaN"} {
		_, err := kopecks(raw)
		require.Error(t, err, raw)
	}
}

func TestFilters(t *testing.T) {
	p, page, err := filters(url.Values{"q": {"  100%_! "}, "category_id": {"3"}, "min_price": {"10.25"}, "page": {"3"}, "limit": {"5"}})
	require.NoError(t, err)
	require.Equal(t, []string{"%100\\%\\_!%"}, p.Patterns)
	require.Equal(t, int64(1025), p.MinPrice)
	require.Equal(t, int32(3), p.Category)
	require.Equal(t, 3, page)
	require.Equal(t, int64(10), p.PageOffset)
	require.Equal(t, int32(6), p.PageSize)
	for _, raw := range []string{"limit=0", "page=-1", "limit=51", "min_price=2&max_price=1", "category_id=x", "sort=bad", "max_price=-1"} {
		query, _ := url.ParseQuery(raw)
		_, _, err := filters(query)
		require.Error(t, err, raw)
	}
}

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

func TestRegisterAndLogin(t *testing.T) {
	repo := NewMockUsers(t)
	s := &Server{users: repo, key: []byte(strings.Repeat("a", 32))}
	const form = `{"email":" Demo@Example.org ","password":"password-123"}`
	var hash string
	repo.On("CreateUser", mock.Anything, mock.Anything).Run(func(a mock.Arguments) {
		arg := a.Get(1).(db.CreateUserParams)
		require.Equal(t, "demo@example.org", arg.Email)
		hash = arg.PasswordHash
		require.NoError(t, bcrypt.CompareHashAndPassword([]byte(hash), []byte("password-123")))
	}).Return(db.CreateUserRow{ID: 4, Email: "demo@example.org"}, nil).Once()
	w := request(s, "/api/auth/register", form, "")
	require.Equal(t, 201, w.Code, w.Body.String())
	require.NotContains(t, w.Body.String(), "password")
	repo.On("FindUser", mock.Anything, "demo@example.org").Return(db.FindUserRow{ID: 4, Email: "demo@example.org", PasswordHash: hash}, nil).Twice()
	w = request(s, "/api/auth/login", form, "")
	require.Equal(t, 200, w.Code)
	var payload struct {
		Token string `json:"access_token"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &payload))
	r := httptest.NewRequest("GET", "/api/me", nil)
	r.Header.Set("Authorization", "Bearer "+payload.Token)
	uid, err := s.authenticate(r)
	require.NoError(t, err)
	require.Equal(t, int64(4), uid)
	wrong := request(s, "/api/auth/login", strings.Replace(form, "123", "456", 1), "")
	require.Equal(t, 401, wrong.Code)
	repo.On("FindUser", mock.Anything, "other@example.org").Return(db.FindUserRow{}, pgx.ErrNoRows).Once()
	unknown := request(s, "/api/auth/login", strings.Replace(form, "Demo", "Other", 1), "")
	require.Equal(t, 401, unknown.Code)
	require.Equal(t, wrong.Body.String(), unknown.Body.String())

	for _, bad := range []string{`{}`, `{"title":" ","description":"x","price":3,"category_id":1}`, `{"title":"x","price":3,"description":"y","seller":1}`, `{"title":"x","description":"y","price":0,"category_id":1}`, `{}{}`} {
		require.Equal(t, 400, request(s, "/api/products", bad, payload.Token).Code)
	}
}

func TestAuthorization(t *testing.T) {
	s := &Server{key: []byte(strings.Repeat("k", 32))}
	for _, test := range []struct {
		alg     jwt.SigningMethod
		expires *jwt.NumericDate
		issuer  string
	}{
		{jwt.SigningMethodHS256, nil, issuer},
		{jwt.SigningMethodHS256, jwt.NewNumericDate(time.Now().Add(-time.Hour)), issuer},
		{jwt.SigningMethodHS512, jwt.NewNumericDate(time.Now().Add(time.Hour)), issuer},
		{jwt.SigningMethodHS256, jwt.NewNumericDate(time.Now().Add(time.Hour)), "other"},
	} {
		token, err := jwt.NewWithClaims(test.alg, jwt.RegisteredClaims{Subject: "1", Issuer: test.issuer, ExpiresAt: test.expires}).SignedString(s.key)
		require.NoError(t, err)
		require.Equal(t, 401, request(s, "/api/products", "{}", token).Code)
	}
	require.Equal(t, 401, request(s, "/api/products", "{}", "").Code)
	require.Equal(t, 401, request(s, "/api/products", "{}", "invalid").Code)
	for _, form := range []string{`{"email":"bad","password":"long-enough"}`, `{"email":"a@b.org","password":"short"}`} {
		require.Equal(t, 400, request(s, "/api/auth/register", form, "").Code)
	}
}

func TestRegistrationFieldErrors(t *testing.T) {
	s := &Server{users: NewMockUsers(t)}
	for _, tc := range []struct{ email, password, field, hint string }{
		{"asdasd", "valid-pass", "email", "name@mail.ru"},
		{"a@test.ru", "привет", "password", "8 символов"},
		{"a@test.ru", "        ", "password", "пробелов"},
		{"a@test.ru", strings.Repeat("я", 37), "password", "слишком длинный"},
	} {
		body, err := json.Marshal(credentials{Email: tc.email, Password: tc.password})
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
