package api

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

type Users interface {
	CreateUser(context.Context, db.CreateUserParams) (db.CreateUserRow, error)
	FindUser(context.Context, string) (db.FindUserRow, error)
	CurrentUser(context.Context, int64) (db.CurrentUserRow, error)
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func registrationError(w http.ResponseWriter, status int, field, message string) error {
	return send(w, status, map[string]string{"field": field, "error": message})
}

func (s *Server) register(w http.ResponseWriter, r *http.Request, _ int64) error {
	var c credentials
	if err := decode(w, r, &c); err != nil {
		return err
	}
	c.Email = strings.ToLower(strings.TrimSpace(c.Email))
	addr, err := mail.ParseAddress(c.Email)
	_, domain, _ := strings.Cut(c.Email, "@")
	if err != nil || addr.Address != c.Email || len(c.Email) > 254 || !strings.Contains(domain, ".") {
		return registrationError(w, 400, "email", "Проверьте адрес почты. Пример — name@mail.ru.")
	}
	switch {
	case strings.TrimSpace(c.Password) == "":
		return registrationError(w, 400, "password", "Введите пароль. Одних пробелов недостаточно.")
	case utf8.RuneCountInString(c.Password) < 8:
		return registrationError(w, 400, "password", "Используйте минимум 8 символов.")
	case len(c.Password) > 72: // bcrypt's input limit is measured in UTF-8 bytes.
		return registrationError(w, 400, "password", "Пароль слишком длинный. Попробуйте сократить его.")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	user, err := s.users.CreateUser(r.Context(), db.CreateUserParams{Email: c.Email, Username: "Продавец " + rand.Text()[:8], PasswordHash: string(hash)})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return registrationError(w, 409, "email", "Эта почта уже зарегистрирована. Войдите или укажите другую почту.")
	}
	if err != nil {
		return err
	}
	return s.session(w, 201, user.ID, user.Email)
}

var wrongLogin = problem{401, "Неверный email или пароль"}

func (s *Server) login(w http.ResponseWriter, r *http.Request, _ int64) error {
	var c credentials
	if err := decode(w, r, &c); err != nil {
		return err
	}
	if c.Password == "" || len(c.Password) > 72 {
		return wrongLogin
	}
	u, err := s.users.FindUser(r.Context(), strings.ToLower(strings.TrimSpace(c.Email)))
	if errors.Is(err, pgx.ErrNoRows) {
		// Keep the expensive bcrypt step for unknown addresses as well.
		bcrypt.CompareHashAndPassword([]byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"), []byte(c.Password))
		return wrongLogin
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(c.Password)) != nil {
		return wrongLogin
	}
	return s.session(w, 200, u.ID, u.Email)
}

const issuer = "go-marketplace"

func (s *Server) session(w http.ResponseWriter, status int, id int64, email string) error {
	now := time.Now()
	claims := jwt.RegisteredClaims{Issuer: issuer, Subject: strconv.FormatInt(id, 10), IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(2 * time.Hour))}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.key)
	if err != nil {
		return err
	}
	return send(w, status, map[string]any{"access_token": token, "user": db.CurrentUserRow{ID: id, Email: email}, "expires_at": claims.ExpiresAt})
}

func (s *Server) authenticate(r *http.Request) (int64, error) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return 0, unauthorized
	}
	claims := new(jwt.RegisteredClaims)
	t, err := jwt.ParseWithClaims(parts[1], claims, func(*jwt.Token) (any, error) { return s.key, nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer(issuer))
	if err != nil || !t.Valid {
		return 0, unauthorized
	}
	uid, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || uid <= 0 {
		return 0, unauthorized
	}
	return uid, nil
}

func (s *Server) me(w http.ResponseWriter, r *http.Request, uid int64) error {
	u, err := s.users.CurrentUser(r.Context(), uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return unauthorized
	}
	if err != nil {
		return err
	}
	return send(w, 200, u)
}
