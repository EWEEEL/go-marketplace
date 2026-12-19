//go:build integration || testcontainers

package integration

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/config"
	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/EWEEEL/go-marketplace/internal/handler"
	"github.com/EWEEEL/go-marketplace/internal/storage"
	schema "github.com/EWEEEL/go-marketplace/sql"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	"github.com/stretchr/testify/require"
)

type result struct {
	Token    string   `json:"access_token"`
	ID       int64    `json:"id"`
	URL      string   `json:"url"`
	Title    string   `json:"title"`
	Favorite bool     `json:"favorite"`
	Images   []result `json:"images"`
	More     bool     `json:"has_more"`
	Items    []result `json:"items"`
}

type testServices struct {
	databaseURL   string
	minioEndpoint string
	accessKey     string
	secretKey     string
}

func runMarketplace(t *testing.T, services testServices) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, services.databaseURL)
	require.NoError(t, err)
	defer pool.Close()
	require.NoError(t, schema.Migrate(ctx, pool))
	require.NoError(t, schema.Migrate(ctx, pool))
	q := db.New(pool)
	bucket, err := storage.Open(ctx, services.minioEndpoint, services.accessKey, services.secretKey, "test-images", false)
	require.NoError(t, err)
	app := handler.New(pool, bucket, config.Config{JWTKey: []byte(rand.Text() + rand.Text())})
	server := httptest.NewServer(app.Handler(http.NotFoundHandler()))
	defer server.Close()

	var cookie, sendCookie *http.Cookie
	call := func(method, path, token string, body any, expected int) []byte {
		t.Helper()
		var buf bytes.Buffer
		contentType := "application/json"
		switch b := body.(type) {
		case string:
			buf.WriteString(b)
		case []byte:
			writer := multipart.NewWriter(&buf)
			file, err := writer.CreateFormFile("file", "image.png")
			require.NoError(t, err)
			_, err = file.Write(b)
			require.NoError(t, err)
			require.NoError(t, writer.Close())
			contentType = writer.FormDataContentType()
		}
		req, err := http.NewRequestWithContext(ctx, method, server.URL+path, &buf)
		require.NoError(t, err)
		req.Header.Set("Content-Type", contentType)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if sendCookie != nil {
			req.AddCookie(sendCookie)
		}
		resp, err := server.Client().Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		if cookies := resp.Cookies(); len(cookies) > 0 {
			cookie = cookies[0]
		}
		data, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, expected, resp.StatusCode, "%s %s: %s", method, path, data)
		return data
	}
	parse := func(b []byte) result {
		t.Helper()
		var v result
		require.NoError(t, json.Unmarshal(b, &v))
		return v
	}

	const reg = "/api/auth/register"
	const products = "/api/products"
	suffix := rand.Text()
	account := fmt.Sprintf(`{"email":"buyer%s@test.org","password":"safe-password"}`, suffix)
	owner := parse(call("POST", reg, "", account, 201)).Token
	other := parse(call("POST", reg, "", strings.Replace(account, "buyer", "guest", 1), 201)).Token
	call("POST", reg, "", strings.Replace(account, "buyer", "BUYER", 1), 409)
	call("POST", "/api/auth/login", "", strings.Replace(account, "safe", "bad", 1), 401)
	owner = parse(call("POST", "/api/auth/login", "", account, 200)).Token
	require.Positive(t, parse(call("GET", "/api/me", owner, nil, 200)).ID)
	call("GET", "/api/me", "", nil, 401)
	call("GET", "/api/categories", "", nil, 200)
	data := func(title string, price float64, cat int) string {
		return fmt.Sprintf(`{"title":"%s %s","description":"Тест","price":%.2f,"category_id":%d}`, title, suffix, price, cat)
	}
	body := data("Камера 100%_!", 100.25, 1)
	call("POST", products, "", body, 401)
	call("POST", products, owner, data("Камера", -1, 1), 400)
	call("POST", products, owner, data("Камера", 1, 9999), 400)
	first := parse(call("POST", products, owner, body, 201))
	path := fmt.Sprintf("%s/%d", products, first.ID)
	second := parse(call("POST", products, owner, data("КамерА", 200, 1), 201))
	third := parse(call("POST", products, other, data("камера", 110, 2), 201))
	call("POST", products, owner, data("Лампа", 110, 1), 201)
	call("PUT", path, other, body, 403)
	call("DELETE", path, other, nil, 403)
	edit := data("Камера 100%_! новая", 100.25, 1)
	call("PUT", path, owner, edit, 200)
	require.Equal(t, "Камера 100%_! новая "+suffix, parse(call("GET", path, "", nil, 200)).Title)
	search := products + "?q=" + url.QueryEscape("МЕРа") + "&category_id=1&min_price=100.25&max_price=200&limit=1&sort=price_asc"
	page1 := parse(call("GET", search, "", nil, 200))
	require.Len(t, page1.Items, 1)
	require.Equal(t, first.ID, page1.Items[0].ID)
	require.True(t, page1.More)
	page2 := parse(call("GET", search+"&page=2", "", nil, 200))
	require.Len(t, page2.Items, 1)
	require.Equal(t, second.ID, page2.Items[0].ID)
	require.False(t, page2.More)
	require.Empty(t, parse(call("GET", search+"&page=3", "", nil, 200)).Items)
	within := parse(call("GET", products+"?min_price=100.26&max_price=110&category_id=1", "", nil, 200))
	require.Len(t, within.Items, 1)
	require.Contains(t, within.Items[0].Title, "Лампа")
	call("GET", products+"?min_price=200&max_price=10", "", nil, 400)
	require.Len(t, parse(call("GET", products+"?q="+url.QueryEscape("%_!"), "", nil, 200)).Items, 1)
	require.Empty(t, parse(call("GET", products+"?q="+url.QueryEscape("' OR 1=1 --"), "", nil, 200)).Items)
	require.Equal(t, third.ID, parse(call("GET", "/api/me/products", other, nil, 200)).Items[0].ID)
	call("PUT", path+"/favorite", other, nil, 204)
	fav := parse(call("GET", "/api/me/favorites", other, nil, 200))
	require.Len(t, fav.Items, 1)
	require.True(t, fav.Items[0].Favorite)
	require.False(t, parse(call("GET", path, owner, nil, 200)).Favorite)
	call("DELETE", path+"/favorite", other, nil, 204)
	require.Empty(t, parse(call("GET", "/api/me/favorites", other, nil, 200)).Items)

	var photo bytes.Buffer
	require.NoError(t, png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 3, 3))))
	images := path + "/images"
	call("POST", images, other, photo.Bytes(), 403)
	call("POST", images, owner, []byte("fake image"), 415)
	call("POST", images, owner, make([]byte, 5<<20+1), 413)
	a := parse(call("POST", images, owner, photo.Bytes(), 201))
	b := parse(call("POST", images, owner, photo.Bytes(), 201))
	require.Len(t, parse(call("GET", path, "", nil, 200)).Images, 2)
	require.Equal(t, photo.Bytes(), call("GET", a.URL, "", nil, 200))
	checkRemoved := func(id int64, remove func()) {
		t.Helper()
		meta, err := q.GetImage(ctx, id)
		require.NoError(t, err)
		actual, err := bucket.Read(ctx, meta.ObjectKey, meta.SizeBytes)
		require.NoError(t, err)
		require.Equal(t, photo.Bytes(), actual)
		remove()
		_, err = bucket.Read(ctx, meta.ObjectKey, meta.SizeBytes)
		require.Error(t, err)
		require.Equal(t, "NoSuchKey", minio.ToErrorResponse(err).Code)
	}
	del := fmt.Sprintf("%s/%d", images, a.ID)
	call("DELETE", del, other, nil, 403)
	checkRemoved(a.ID, func() { call("DELETE", del, owner, nil, 204) })
	call("GET", a.URL, "", nil, 404)
	require.Len(t, parse(call("GET", path, "", nil, 200)).Images, 1)
	for range 7 {
		call("POST", images, owner, photo.Bytes(), 201)
	}
	call("POST", images, owner, photo.Bytes(), 409)
	require.Len(t, parse(call("GET", path, "", nil, 200)).Images, 8)
	checkRemoved(b.ID, func() { call("DELETE", path, owner, nil, 204) })
	call("GET", b.URL, "", nil, 404)
	call("GET", path, "", nil, 404)
	v1 := "/api/v1"
	uid := parse(call("GET", v1+"/me", owner, nil, 200)).ID
	profile := fmt.Sprintf(`{"username":"LABS %s","city":"Владивосток","bio":"Продаю одежду","telegram":"@labs_user"}`, suffix)
	call("PUT", v1+"/me", owner, profile, 200)
	call("PUT", v1+"/me", other, strings.ToLower(profile), 409)
	call("PUT", v1+"/me", other, `{"username":"a"}`, 400)
	seller := fmt.Sprintf("%s/sellers/%d", v1, uid)
	public := string(call("GET", seller, "", nil, 200))
	require.NotContains(t, public, "email")
	require.NotContains(t, public, "password")
	require.Contains(t, public, "Владивосток")
	require.Contains(t, public, `"telegram":"labs_user"`)
	av := v1 + "/me/avatar"
	avatar := parse(call("POST", av, owner, photo.Bytes(), 201))
	require.Equal(t, photo.Bytes(), call("GET", avatar.URL, "", nil, 200))
	replacement := parse(call("POST", av, owner, photo.Bytes(), 201))
	call("GET", avatar.URL, "", nil, 404)
	require.Contains(t, string(call("GET", seller, "", nil, 200)), replacement.URL)
	call("DELETE", av, owner, nil, 204)
	call("GET", replacement.URL, "", nil, 404)
	item := v1 + "/item"
	jeans := data("Джинсы мужские", 120, 1)
	product := parse(call("POST", item, owner, jeans, 201))
	single := fmt.Sprintf("%s/%d", item, product.ID)
	require.Contains(t, string(call("GET", single, "", nil, 200)), "LABS "+suffix)
	call("PUT", single, owner, jeans, 200)
	call("PUT", single, other, jeans, 403)
	for _, term := range []string{"муж джин", "мужских джинсов", "ДЖИНСЫ Мужские"} {
		results := parse(call("GET", seller+"/products?q="+url.QueryEscape(term), "", nil, 200))
		require.Len(t, results.Items, 1)
		require.Equal(t, product.ID, results.Items[0].ID)
	}
	call("DELETE", single, owner, nil, 204)
	for _, bad := range []string{`{}`, `{"title":"x","price":3,"description":"y","seller":1}`, `{}{}`} {
		call("POST", item, owner, bad, 400)
	}
	require.NotNil(t, cookie)
	require.True(t, cookie.HttpOnly)
	require.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	sendCookie = cookie
	refresh := v1 + "/auth/refresh"
	rotated := parse(call("POST", refresh, "", nil, 200)).Token
	require.NotEqual(t, sendCookie.Value, cookie.Value)
	call("POST", refresh, "", nil, 401)
	sendCookie = cookie
	call("GET", v1+"/me", rotated, nil, 200)
	call("POST", v1+"/auth/logout", rotated, nil, 204)
	call("GET", v1+"/me", rotated, nil, 401)
	call("GET", v1+"/me", owner, nil, 401)
	call("POST", refresh, "", nil, 401)
	call("GET", v1+"/me", other, nil, 200)
	// Expired rows must be rejected even before the periodic purge.
	sendCookie = nil
	last := parse(call("POST", v1+"/auth/login", "", account, 200)).Token
	sendCookie = cookie
	_, err = pool.Exec(ctx, "UPDATE sessions SET expires_at=now()-interval '1 minute' WHERE user_id=$1", uid)
	require.NoError(t, err)
	call("GET", v1+"/me", last, nil, 401)
	call("POST", refresh, "", nil, 401)
	require.NoError(t, q.PurgeSessions(ctx))
	call("GET", v1+"/me", other, nil, 200)
	pending, err := q.PendingObjects(ctx)
	require.NoError(t, err)
	require.Empty(t, pending)
}
