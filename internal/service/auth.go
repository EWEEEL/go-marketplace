package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

type Credentials struct {
	Email    string  `json:"email"`
	Password string  `json:"password"`
	Username *string `json:"username,omitempty"`
}

type Identity struct{ UserID, SessionID int64 }

type Session struct {
	Token     string    `json:"access_token"`
	ExpiresAt int64     `json:"expires_at"`
	User      Account   `json:"user"`
	Refresh   string    `json:"-"`
	Deadline  time.Time `json:"-"`
}

const issuer = "go-marketplace"

const pepperTag = "hmac384:"

var wrongLogin = Problem{Status: 401, Message: "Неверный email или пароль"}

func (s *Service) peppered(password string) []byte {
	mac := hmac.New(sha512.New384, s.pepper)
	mac.Write([]byte(password))
	return []byte(base64.RawStdEncoding.EncodeToString(mac.Sum(nil)))
}

func (s *Service) Register(ctx context.Context, c Credentials) (Session, error) {
	c.Email = strings.ToLower(strings.TrimSpace(c.Email))
	addr, err := mail.ParseAddress(c.Email)
	_, domain, _ := strings.Cut(c.Email, "@")
	if err != nil || addr.Address != c.Email || len(c.Email) > 254 || !strings.Contains(domain, ".") {
		return Session{}, Problem{400, "Проверьте адрес почты. Пример — name@mail.ru.", "email"}
	}
	switch {
	case strings.TrimSpace(c.Password) == "":
		return Session{}, Problem{400, "Введите пароль. Одних пробелов недостаточно.", "password"}
	case utf8.RuneCountInString(c.Password) < 8:
		return Session{}, Problem{400, "Используйте минимум 8 символов.", "password"}
	case len(c.Password) > 72: // bcrypt's input limit is measured in UTF-8 bytes.
		return Session{}, Problem{400, "Пароль слишком длинный. Попробуйте сократить его.", "password"}
	}

	// Older clients sent just an email and password.
	name := "Продавец " + rand.Text()[:8]
	if c.Username != nil {
		name = strings.TrimSpace(*c.Username)
	}
	if err := nameError(name); err != nil {
		return Session{}, err
	}
	password, prefix := []byte(c.Password), ""
	if len(s.pepper) > 0 {
		password, prefix = s.peppered(c.Password), pepperTag
	}
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	if err != nil {
		return Session{}, err
	}
	user, err := s.users.CreateUser(ctx, db.CreateUserParams{Email: c.Email, Username: name, PasswordHash: prefix + string(hash)})
	if err != nil {
		return Session{}, conflict(err)
	}
	return s.start(ctx, user.ID)
}

func (s *Service) Login(ctx context.Context, c Credentials) (Session, error) {
	if c.Password == "" || len(c.Password) > 72 {
		return Session{}, wrongLogin
	}
	u, err := s.users.FindUser(ctx, strings.ToLower(strings.TrimSpace(c.Email)))
	if errors.Is(err, pgx.ErrNoRows) {
		bcrypt.CompareHashAndPassword([]byte("$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy"), []byte(c.Password))
		return Session{}, wrongLogin
	}
	if err != nil {
		return Session{}, err
	}
	password := []byte(c.Password)
	hash, tagged := strings.CutPrefix(u.PasswordHash, pepperTag)
	if tagged {
		if len(s.pepper) == 0 {
			return Session{}, wrongLogin
		}
		password = s.peppered(c.Password)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), password) != nil {
		return Session{}, wrongLogin
	}
	return s.start(ctx, u.ID)
}

func digest(raw string) []byte { sum := sha256.Sum256([]byte(raw)); return sum[:] }

func (s *Service) start(ctx context.Context, uid int64) (Session, error) {
	raw := rand.Text() + rand.Text()
	row, err := s.sessions.StartSession(ctx, db.StartSessionParams{UserID: uid, TokenHash: digest(raw)})
	if err != nil {
		return Session{}, err
	}
	return s.issue(ctx, Identity{uid, row.ID}, raw, row.ExpiresAt)
}

func (s *Service) Refresh(ctx context.Context, old string) (Session, error) {
	if old == "" {
		return Session{}, Unauthorized
	}
	raw := rand.Text() + rand.Text()
	row, err := s.sessions.RotateSession(ctx, db.RotateSessionParams{NewHash: digest(raw), OldHash: digest(old)})
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, Unauthorized
	}
	if err != nil {
		return Session{}, err
	}
	return s.issue(ctx, Identity{row.UserID, row.ID}, raw, row.ExpiresAt)
}

func (s *Service) issue(ctx context.Context, id Identity, raw string, deadline time.Time) (Session, error) {
	user, err := s.Me(ctx, id.UserID)
	if err != nil {
		return Session{}, err
	}
	now := time.Now()
	exp := now.Add(15 * time.Minute)
	if deadline.Before(exp) {
		exp = deadline
	}
	claims := jwt.RegisteredClaims{Issuer: issuer, Subject: strconv.FormatInt(id.UserID, 10), ID: strconv.FormatInt(id.SessionID, 10), IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(exp)}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.key)
	return Session{token, exp.Unix(), user, raw, deadline}, err
}

func (s *Service) Authenticate(ctx context.Context, token string) (Identity, error) {
	claims := new(jwt.RegisteredClaims)
	t, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return s.key, nil }, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer(issuer))
	if err != nil || !t.Valid {
		return Identity{}, Unauthorized
	}
	uid, e1 := strconv.ParseInt(claims.Subject, 10, 64)
	sid, e2 := strconv.ParseInt(claims.ID, 10, 64)
	if e1 != nil || e2 != nil || uid < 1 || sid < 1 {
		return Identity{}, Unauthorized
	}
	ok, err := s.sessions.ActiveSession(ctx, db.ActiveSessionParams{ID: sid, UserID: uid})
	if err != nil {
		return Identity{}, err
	}
	if !ok {
		return Identity{}, Unauthorized
	}
	return Identity{uid, sid}, nil
}

func (s *Service) Logout(ctx context.Context, id Identity, raw string) error {
	if id.SessionID > 0 {
		if err := s.sessions.RevokeSession(ctx, db.RevokeSessionParams{ID: id.SessionID, UserID: id.UserID}); err != nil {
			return err
		}
	}
	if raw != "" {
		return s.sessions.EndSession(ctx, digest(raw))
	}
	return nil
}
