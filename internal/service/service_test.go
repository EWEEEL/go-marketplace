package service

import (
	"encoding/json"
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

func TestRegisterAndLogin(t *testing.T) {
	repo, sessions := NewMockUsers(t), NewMockSessions(t)
	s := &Service{users: repo, sessions: sessions, key: []byte(strings.Repeat("a", 32))}
	ctx := t.Context()
	c := Credentials{Email: " Demo@Example.org ", Password: "password-123"}
	var hash string
	repo.On("CreateUser", mock.Anything, mock.Anything).Run(func(a mock.Arguments) {
		arg := a.Get(1).(db.CreateUserParams)
		require.Equal(t, "demo@example.org", arg.Email)
		hash = arg.PasswordHash
		require.NoError(t, bcrypt.CompareHashAndPassword([]byte(hash), []byte("password-123")))
	}).Return(db.CreateUserRow{ID: 4, Email: "demo@example.org"}, nil).Once()

	repo.On("CurrentUser", mock.Anything, int64(4)).Return(db.CurrentUserRow{ID: 4, Email: "demo@example.org"}, nil).Twice()
	repo.On("Seller", mock.Anything, int64(4)).Return(db.SellerRow{ID: 4, Username: "Demo"}, nil).Twice()
	sessions.On("StartSession", mock.Anything, mock.Anything).Return(db.StartSessionRow{ID: 21, ExpiresAt: time.Now().Add(24 * time.Hour)}, nil).Twice()
	sessions.On("ActiveSession", mock.Anything, db.ActiveSessionParams{ID: 21, UserID: 4}).Return(true, nil).Once()
	registered, err := s.Register(ctx, c)
	require.NoError(t, err)
	b, err := json.Marshal(registered)
	require.NoError(t, err)
	require.NotContains(t, string(b), registered.Refresh)
	require.NotContains(t, string(b), "password")
	repo.On("FindUser", mock.Anything, "demo@example.org").Return(db.FindUserRow{ID: 4, Email: "demo@example.org", PasswordHash: hash}, nil).Twice()

	session, err := s.Login(ctx, c)
	require.NoError(t, err)
	id, err := s.Authenticate(ctx, session.Token)
	require.NoError(t, err)
	require.Equal(t, Identity{4, 21}, id)
	c.Password = "password-456"
	_, err = s.Login(ctx, c)
	require.ErrorIs(t, err, wrongLogin)
	repo.On("FindUser", mock.Anything, "other@example.org").Return(db.FindUserRow{}, pgx.ErrNoRows).Once()
	c.Email = "other@example.org"
	_, err = s.Login(ctx, c)
	require.ErrorIs(t, err, wrongLogin)
}

func TestAuthorization(t *testing.T) {
	s := &Service{key: []byte(strings.Repeat("k", 32))}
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
		token, err := jwt.NewWithClaims(test.alg, jwt.RegisteredClaims{Subject: "1", ID: "1", Issuer: test.issuer, ExpiresAt: test.expires}).SignedString(s.key)
		require.NoError(t, err)

		_, err = s.Authenticate(t.Context(), token)
		require.ErrorIs(t, err, Unauthorized)
	}
}

func TestOwnershipAndValidation(t *testing.T) {
	products := NewMockProducts(t)
	s := &Service{products: products}
	products.On("ProductOwner", mock.Anything, int64(1)).Return(int64(7), nil).Twice()
	require.ErrorIs(t, s.Update(t.Context(), 2, 1, ProductInput{}), Forbidden)
	require.ErrorIs(t, s.Delete(t.Context(), 2, 1), Forbidden)
	for _, in := range []ProductInput{{}, {Title: " ", Description: "x", Price: "3", CategoryID: 1}, {Title: "x", Description: "y", Price: "0", CategoryID: 1}} {
		_, err := s.Create(t.Context(), 1, in)
		require.Error(t, err)
	}
	for _, in := range []ProfileInput{{Username: " "}, {Username: "name@example.com"}, {Username: "Ivan", Telegram: "http://example.org"}, {Username: "Ivan", Bio: strings.Repeat("a", 501)}} {
		_, err := s.UpdateProfile(t.Context(), 1, in)
		require.Error(t, err)
	}
}

func TestPasswordPepper(t *testing.T) {
	repo := NewMockUsers(t)
	s := &Service{users: repo, pepper: []byte(strings.Repeat("x", 32))}
	c := Credentials{Email: "test@test.example", Password: "long password"}
	var stored string
	repo.On("CreateUser", mock.Anything, mock.Anything).Run(func(a mock.Arguments) {
		stored = a.Get(1).(db.CreateUserParams).PasswordHash
	}).Return(db.CreateUserRow{}, pgx.ErrNoRows).Once()
	_, err := s.Register(t.Context(), c)
	require.ErrorIs(t, err, pgx.ErrNoRows)
	hash, tagged := strings.CutPrefix(stored, pepperTag)
	require.True(t, tagged)
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(hash), s.peppered(c.Password)))
	require.Error(t, bcrypt.CompareHashAndPassword([]byte(hash), []byte(c.Password)))
	s.pepper = []byte(strings.Repeat("z", 32))
	repo.On("FindUser", mock.Anything, c.Email).Return(db.FindUserRow{PasswordHash: stored}, nil).Once()
	_, err = s.Login(t.Context(), c)
	require.ErrorIs(t, err, wrongLogin)
}
