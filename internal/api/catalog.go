package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/EWEEEL/go-marketplace/internal/db"
)

const maxPrice int64 = 99999999999

var decimal = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,2})?$`)

// Parse decimal rubles without rounding through a floating-point representation.
func kopecks(raw string) (int64, error) {
	if !decimal.MatchString(raw) {
		return 0, bad("Укажите цену до 999999999.99 с точностью до копейки")
	}
	rub, frac, _ := strings.Cut(raw, ".")
	return strconv.ParseInt(rub+(frac + "00")[:2], 10, 64)
}

type productInput struct {
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Price       json.Number `json:"price"`
	CategoryID  int32       `json:"category_id"`
}

func input(w http.ResponseWriter, r *http.Request, uid int64) (db.CreateProductParams, error) {
	var in productInput
	var p db.CreateProductParams
	if err := decode(w, r, &in); err != nil {
		return p, err
	}
	p.Title = strings.TrimSpace(in.Title)
	p.Description = strings.TrimSpace(in.Description)
	p.SellerID = uid
	p.CategoryID = in.CategoryID
	if p.Title == "" || utf8.RuneCountInString(p.Title) > 120 || strings.ContainsRune(p.Title, 0) {
		return p, bad("Название должно содержать от 1 до 120 символов")
	}
	if p.Description == "" || utf8.RuneCountInString(p.Description) > 4000 || strings.ContainsRune(p.Description, 0) {
		return p, bad("Описание должно содержать от 1 до 4000 символов")
	}
	if p.CategoryID < 1 {
		return p, bad("Выберите категорию")
	}
	price, err := kopecks(in.Price.String())
	if err != nil || price < 1 {
		return p, bad("Цена должна быть от 0.01 до 999999999.99 ₽")
	}
	p.PriceKopecks = price
	return p, nil
}

type photo struct {
	ID  int64  `json:"id"`
	URL string `json:"url"`
}

func imageLink(id int64) photo { return photo{id, fmt.Sprintf("/api/images/%d", id)} }

type productView struct {
	ID          int64       `json:"id"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Price       json.Number `json:"price"`
	Seller      int64       `json:"seller"`
	Category    db.Category `json:"category"`
	Images      []photo     `json:"images"`
	Favorite    bool        `json:"favorite"`
	CreatedAt   time.Time   `json:"created_at"`
}

func view(row db.ListProductsRow) productView {
	p := row.Product
	images := make([]photo, 0, len(row.ImageIds))
	for _, id := range row.ImageIds {
		images = append(images, imageLink(id))
	}
	return productView{
		ID: p.ID, Title: p.Title, Description: p.Description,
		Price:  json.Number(fmt.Sprintf("%d.%02d", p.PriceKopecks/100, p.PriceKopecks%100)),
		Seller: p.SellerID, Category: db.Category{ID: p.CategoryID, Name: row.CategoryName},
		Images: images, Favorite: row.Favorite, CreatedAt: p.CreatedAt,
	}
}

func (s *Server) categories(w http.ResponseWriter, r *http.Request, _ int64) error {
	c, err := s.q.ListCategories(r.Context())
	if err != nil {
		return err
	}
	return send(w, 200, c)
}

func integer(v url.Values, key string, def, max int) (int, error) {
	if !v.Has(key) {
		return def, nil
	}
	n, err := strconv.Atoi(v.Get(key))
	if err != nil || n < 1 || n > max {
		return 0, bad("Проверьте параметр " + key)
	}
	return n, nil
}

func filters(v url.Values) (db.ListProductsParams, int, error) {
	p := db.ListProductsParams{MaxPrice: maxPrice, Ordering: v.Get("sort")}
	switch p.Ordering {
	case "", "relevance", "newest", "oldest", "price_asc", "price_desc":
	default:
		return p, 0, bad("Неизвестный порядок сортировки")
	}
	term := strings.TrimSpace(v.Get("q"))
	if utf8.RuneCountInString(term) > 120 || !utf8.ValidString(term) || strings.ContainsRune(term, 0) {
		return p, 0, bad("Проверьте поисковый запрос")
	}
	if term != "" {
		p.Term = term
		if p.Ordering == "" {
			p.Ordering = "relevance"
		}
		esc := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")
		for _, word := range strings.Fields(term) {
			pattern := "%" + esc.Replace(word) + "%"
			// Keep one explicit ILIKE predicate for the trigram index.
			if len(pattern) > len(p.Needle) {
				p.Needle = pattern
			}
			p.Patterns = append(p.Patterns, pattern)
		}
	}
	cat, err := integer(v, "category_id", 0, 2147483647)
	if err != nil {
		return p, 0, err
	}
	p.Category = int32(cat)
	if v.Has("min_price") {
		p.MinPrice, err = kopecks(v.Get("min_price"))
		if err != nil {
			return p, 0, err
		}
	}
	if v.Has("max_price") {
		p.MaxPrice, err = kopecks(v.Get("max_price"))
		if err != nil {
			return p, 0, err
		}
	}
	if p.MaxPrice < p.MinPrice {
		return p, 0, bad("Минимальная цена выше максимальной")
	}
	page, err := integer(v, "page", 1, 1000000)
	if err != nil {
		return p, 0, err
	}
	size, err := integer(v, "limit", 12, 50)
	if err != nil {
		return p, 0, err
	}
	p.PageOffset = int64(page-1) * int64(size)
	p.PageSize = int32(size + 1)
	return p, page, nil
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, uid int64) error {
	p, page, err := filters(r.URL.Query())
	if err != nil {
		return err
	}
	p.Viewer = uid
	if r.Pattern == "GET /api/me/products" {
		p.Seller = uid
	}
	p.OnlyFavorites = r.Pattern == "GET /api/me/favorites"
	rows, err := s.q.ListProducts(r.Context(), p)
	if err != nil {
		return err
	}
	limit := int(p.PageSize) - 1
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	items := make([]productView, 0, len(rows))
	for _, row := range rows {
		items = append(items, view(row))
	}
	return send(w, 200, map[string]any{"items": items, "page": page, "limit": limit, "has_more": more})
}

func (s *Server) one(w http.ResponseWriter, ctx context.Context, uid, id int64, status int) error {
	rows, err := s.q.ListProducts(ctx, db.ListProductsParams{ProductID: id, Viewer: uid, PageSize: 1, MaxPrice: maxPrice})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return missing
	}
	return send(w, status, view(rows[0]))
}

func (s *Server) product(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return s.one(w, r.Context(), uid, id, 200)
}

func (s *Server) create(w http.ResponseWriter, r *http.Request, uid int64) error {
	p, err := input(w, r, uid)
	if err != nil {
		return err
	}
	id, err := s.q.CreateProduct(r.Context(), p)
	if err != nil {
		return err
	}
	w.Header().Set("Location", fmt.Sprintf("/api/products/%d", id))
	return s.one(w, r.Context(), uid, id, 201)
}

func (s *Server) owned(r *http.Request, uid int64) (int64, error) {
	id, err := pathID(r, "id")
	if err != nil {
		return 0, err
	}
	owner, err := s.q.ProductOwner(r.Context(), id)
	if err != nil {
		return 0, err
	}
	if owner != uid {
		return 0, forbidden
	}
	return id, nil
}

func (s *Server) update(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := s.owned(r, uid)
	if err != nil {
		return err
	}
	p, err := input(w, r, uid)
	if err != nil {
		return err
	}
	count, err := s.q.UpdateProduct(r.Context(), db.UpdateProductParams{
		ID: id, SellerID: uid, Title: p.Title, Description: p.Description, CategoryID: p.CategoryID, PriceKopecks: p.PriceKopecks})
	if err != nil {
		return err
	}
	if count == 0 {
		return missing
	}
	return s.one(w, r.Context(), uid, id, 200)
}

func (s *Server) deleteProduct(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := s.owned(r, uid)
	if err != nil {
		return err
	}
	n, err := s.q.DeleteProduct(r.Context(), db.DeleteProductParams{ID: id, SellerID: uid})
	if err != nil {
		return err
	}
	if n == 0 {
		return missing
	}
	s.cleanup(r.Context())
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) favorite(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if _, err = s.q.ProductOwner(r.Context(), id); err != nil {
		return err
	}
	if r.Method == "PUT" {
		err = s.q.AddFavorite(r.Context(), db.AddFavoriteParams{UserID: uid, ProductID: id})
	} else {
		err = s.q.RemoveFavorite(r.Context(), db.RemoveFavoriteParams{UserID: uid, ProductID: id})
	}
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
