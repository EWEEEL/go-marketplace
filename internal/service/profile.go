package service

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/jackc/pgx/v5/pgconn"
)

type Seller struct {
	db.SellerRow
	AvatarURL string `json:"avatar_url"`
}

type Account struct {
	Seller
	Email string `json:"email"`
}

type ProfileInput struct {
	Username string `json:"username"`
	City     string `json:"city"`
	Bio      string `json:"bio"`
	Telegram string `json:"telegram"`
}

var contact = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{4,31}$`)

func AvatarURL(id int64) string {
	if id == 0 {
		return ""
	}
	return fmt.Sprintf("/api/v1/avatars/%d", id)
}

func nameError(name string) error {
	if n := utf8.RuneCountInString(name); n < 2 || n > 40 || strings.IndexFunc(name, unicode.IsControl) >= 0 || strings.ContainsAny(name, "@/\\") {
		return Problem{400, "Введите имя от 2 до 40 символов без @ и косых черт.", "username"}
	}
	return nil
}

func conflict(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		if pg.ConstraintName == "users_username_ci" {
			return Problem{409, "Это имя уже занято. Выберите другое.", "username"}
		}
		return Problem{409, "Эта почта уже зарегистрирована. Войдите или укажите другую почту.", "email"}
	}
	return err
}

func (s *Service) Seller(ctx context.Context, id int64) (Seller, error) {
	row, err := s.users.Seller(ctx, id)
	return Seller{row, AvatarURL(row.AvatarID)}, err
}

func (s *Service) Me(ctx context.Context, id int64) (Account, error) {
	u, err := s.users.CurrentUser(ctx, id)
	if err != nil {
		return Account{}, err
	}
	profile, err := s.Seller(ctx, id)
	return Account{profile, u.Email}, err
}

func (s *Service) UpdateProfile(ctx context.Context, uid int64, in ProfileInput) (Account, error) {
	u := db.UpdateProfileParams{ID: uid, Username: strings.TrimSpace(in.Username), City: strings.TrimSpace(in.City), Bio: strings.TrimSpace(in.Bio), Telegram: strings.TrimPrefix(strings.TrimSpace(in.Telegram), "@")}
	if err := nameError(u.Username); err != nil {
		return Account{}, err
	}
	if utf8.RuneCountInString(u.City) > 64 || strings.IndexFunc(u.City, unicode.IsControl) >= 0 {
		return Account{}, Problem{400, "Укажите город длиной до 64 символов.", "city"}
	}
	if utf8.RuneCountInString(u.Bio) > 500 || strings.ContainsRune(u.Bio, 0) {
		return Account{}, Problem{400, "Расскажите о себе в пределах 500 символов.", "bio"}
	}
	if u.Telegram != "" && !contact.MatchString(u.Telegram) {
		return Account{}, Problem{400, "Укажите имя в Telegram, например @labs_user.", "telegram"}
	}
	n, err := s.users.UpdateProfile(ctx, u)
	if err != nil {
		return Account{}, conflict(err)
	}
	if n == 0 {
		return Account{}, Missing
	}
	return s.Me(ctx, uid)
}
