package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/EWEEEL/go-marketplace/internal/service"
)

type photo struct {
	ID  int64  `json:"id"`
	URL string `json:"url"`
}

func imageLink(id int64) photo { return photo{id, fmt.Sprintf("/api/v1/images/%d", id)} }

type productView struct {
	ID           int64       `json:"id"`
	Title        string      `json:"title"`
	Description  string      `json:"description"`
	Price        json.Number `json:"price"`
	Seller       int64       `json:"seller"`
	Category     db.Category `json:"category"`
	Images       []photo     `json:"images"`
	Favorite     bool        `json:"favorite"`
	SellerName   string      `json:"seller_name"`
	SellerAvatar string      `json:"seller_avatar"`
	UpdatedAt    time.Time   `json:"updated_at"`
	CreatedAt    time.Time   `json:"created_at"`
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
		Seller: p.SellerID, SellerName: row.SellerName, SellerAvatar: service.AvatarURL(row.AvatarID), UpdatedAt: p.UpdatedAt, Category: db.Category{ID: p.CategoryID, Name: row.CategoryName},
		Images: images, Favorite: row.Favorite, CreatedAt: p.CreatedAt,
	}
}

func (s *Server) categories(w http.ResponseWriter, r *http.Request, _ int64) error {
	c, err := s.svc.Categories(r.Context())
	if err != nil {
		return err
	}
	return send(w, 200, c)
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, uid int64) error {
	var seller int64
	if strings.HasSuffix(r.Pattern, "/me/products") {
		seller = uid
	}
	if r.PathValue("seller") != "" {
		id, err := pathID(r, "seller")
		if err != nil {
			return err
		}
		seller = id
	}
	rows, page, limit, more, err := s.svc.List(r.Context(), r.URL.Query(), uid, seller, strings.HasSuffix(r.Pattern, "/me/favorites"))
	if err != nil {
		return err
	}
	items := make([]productView, 0, len(rows))
	for _, row := range rows {
		items = append(items, view(row))
	}
	return send(w, 200, map[string]any{"items": items, "page": page, "limit": limit, "has_more": more})
}

func (s *Server) one(w http.ResponseWriter, r *http.Request, uid, id int64, status int) error {
	row, err := s.svc.One(r.Context(), uid, id)
	if err != nil {
		return err
	}
	return send(w, status, view(row))
}

func (s *Server) product(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	return s.one(w, r, uid, id, 200)
}

func (s *Server) create(w http.ResponseWriter, r *http.Request, uid int64) error {
	var in service.ProductInput
	if err := decode(w, r, &in); err != nil {
		return err
	}
	id, err := s.svc.Create(r.Context(), uid, in)
	if err != nil {
		return err
	}
	w.Header().Set("Location", fmt.Sprintf("%s/%d", r.URL.Path, id))
	return s.one(w, r, uid, id, 201)
}

func (s *Server) update(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	var in service.ProductInput
	if err := decode(w, r, &in); err != nil {
		return err
	}
	if err = s.svc.Update(r.Context(), uid, id, in); err != nil {
		return err
	}
	return s.one(w, r, uid, id, 200)
}

func (s *Server) deleteProduct(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err = s.svc.Delete(r.Context(), uid, id); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Server) favorite(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err = s.svc.Favorite(r.Context(), uid, id, r.Method == "PUT"); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}
