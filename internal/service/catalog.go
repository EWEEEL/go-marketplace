package service

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/EWEEEL/go-marketplace/internal/db"
)

const maxPrice int64 = 99999999999

var decimal = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,2})?$`)

// Parse decimal rubles without rounding through a floating-point representation.

func kopecks(raw string) (int64, error) {
	if !decimal.MatchString(raw) {
		return 0, Bad("Укажите цену до 999999999.99 с точностью до копейки")
	}
	rub, frac, _ := strings.Cut(raw, ".")
	return strconv.ParseInt(rub+(frac + "00")[:2], 10, 64)
}

type ProductInput struct {
	Title       string      `json:"title"`
	Description string      `json:"description"`
	Price       json.Number `json:"price"`
	CategoryID  int32       `json:"category_id"`
}

func input(in ProductInput, uid int64) (db.CreateProductParams, error) {
	var p db.CreateProductParams
	p.Title = strings.TrimSpace(in.Title)
	p.Description = strings.TrimSpace(in.Description)
	p.SellerID = uid
	p.CategoryID = in.CategoryID
	if p.Title == "" || utf8.RuneCountInString(p.Title) > 120 || strings.ContainsRune(p.Title, 0) {
		return p, Bad("Название должно содержать от 1 до 120 символов")
	}
	if p.Description == "" || utf8.RuneCountInString(p.Description) > 4000 || strings.ContainsRune(p.Description, 0) {
		return p, Bad("Описание должно содержать от 1 до 4000 символов")
	}
	if p.CategoryID < 1 {
		return p, Bad("Выберите категорию")
	}
	price, err := kopecks(in.Price.String())
	if err != nil || price < 1 {
		return p, Bad("Цена должна быть от 0.01 до 999999999.99 ₽")
	}
	p.PriceKopecks = price
	return p, nil
}

func integer(v url.Values, key string, def, max int) (int, error) {
	if !v.Has(key) {
		return def, nil
	}
	n, err := strconv.Atoi(v.Get(key))
	if err != nil || n < 1 || n > max {
		return 0, Bad("Проверьте параметр " + key)
	}
	return n, nil
}

func filters(v url.Values) (db.ListProductsParams, int, error) {
	p := db.ListProductsParams{MaxPrice: maxPrice, Ordering: v.Get("sort")}
	switch p.Ordering {
	case "", "relevance", "newest", "oldest", "price_asc", "price_desc":
	default:
		return p, 0, Bad("Неизвестный порядок сортировки")
	}
	term := strings.TrimSpace(v.Get("q"))
	if utf8.RuneCountInString(term) > 120 || !utf8.ValidString(term) || strings.ContainsRune(term, 0) {
		return p, 0, Bad("Проверьте поисковый запрос")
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
		return p, 0, Bad("Минимальная цена выше максимальной")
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

func (s *Service) Categories(ctx context.Context) ([]db.Category, error) {
	return s.products.ListCategories(ctx)
}

func (s *Service) List(ctx context.Context, v url.Values, uid, seller int64, favorites bool) (rows []db.ListProductsRow, page, limit int, more bool, err error) {
	p, page, err := filters(v)
	if err != nil {
		return
	}
	p.Viewer, p.Seller, p.OnlyFavorites = uid, seller, favorites
	rows, err = s.products.ListProducts(ctx, p)
	limit = int(p.PageSize) - 1
	more = len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	return
}

func (s *Service) One(ctx context.Context, uid, id int64) (db.ListProductsRow, error) {
	rows, err := s.products.ListProducts(ctx, db.ListProductsParams{ProductID: id, Viewer: uid, PageSize: 1, MaxPrice: maxPrice})
	if err != nil {
		return db.ListProductsRow{}, err
	}
	if len(rows) == 0 {
		return db.ListProductsRow{}, Missing
	}
	return rows[0], nil
}

func (s *Service) Owned(ctx context.Context, uid, id int64) error {
	owner, err := s.products.ProductOwner(ctx, id)
	if err != nil {
		return err
	}
	if owner != uid {
		return Forbidden
	}
	return nil
}

func (s *Service) Create(ctx context.Context, uid int64, in ProductInput) (int64, error) {
	p, err := input(in, uid)
	if err != nil {
		return 0, err
	}
	return s.products.CreateProduct(ctx, p)
}

func (s *Service) Update(ctx context.Context, uid, id int64, in ProductInput) error {
	if err := s.Owned(ctx, uid, id); err != nil {
		return err
	}
	p, err := input(in, uid)
	if err != nil {
		return err
	}
	n, err := s.products.UpdateProduct(ctx, db.UpdateProductParams{ID: id, SellerID: uid, Title: p.Title, Description: p.Description, CategoryID: p.CategoryID, PriceKopecks: p.PriceKopecks})
	if err == nil && n == 0 {
		return Missing
	}
	return err
}

func (s *Service) Delete(ctx context.Context, uid, id int64) error {
	if err := s.Owned(ctx, uid, id); err != nil {
		return err
	}
	n, err := s.products.DeleteProduct(ctx, db.DeleteProductParams{ID: id, SellerID: uid})
	if err != nil {
		return err
	}
	if n == 0 {
		return Missing
	}
	s.cleanup(ctx)
	return nil
}

func (s *Service) Favorite(ctx context.Context, uid, id int64, add bool) error {
	if _, err := s.products.ProductOwner(ctx, id); err != nil {
		return err
	}
	if add {
		return s.products.AddFavorite(ctx, db.AddFavoriteParams{UserID: uid, ProductID: id})
	}
	return s.products.RemoveFavorite(ctx, db.RemoveFavoriteParams{UserID: uid, ProductID: id})
}
