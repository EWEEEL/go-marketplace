package service

import (
	"context"

	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/EWEEEL/go-marketplace/internal/repository"
	"github.com/EWEEEL/go-marketplace/internal/storage"
)

type Users interface {
	CreateUser(context.Context, db.CreateUserParams) (db.CreateUserRow, error)
	FindUser(context.Context, string) (db.FindUserRow, error)
	CurrentUser(context.Context, int64) (db.CurrentUserRow, error)
	Seller(context.Context, int64) (db.SellerRow, error)
	UpdateProfile(context.Context, db.UpdateProfileParams) (int64, error)
}

type Sessions interface {
	StartSession(context.Context, db.StartSessionParams) (db.StartSessionRow, error)
	RotateSession(context.Context, db.RotateSessionParams) (db.RotateSessionRow, error)
	ActiveSession(context.Context, db.ActiveSessionParams) (bool, error)
	EndSession(context.Context, []byte) error
	RevokeSession(context.Context, db.RevokeSessionParams) error
	PurgeSessions(context.Context) error
}

type Products interface {
	ProductOwner(context.Context, int64) (int64, error)
	CreateProduct(context.Context, db.CreateProductParams) (int64, error)
	UpdateProduct(context.Context, db.UpdateProductParams) (int64, error)
	DeleteProduct(context.Context, db.DeleteProductParams) (int64, error)
	ListProducts(context.Context, db.ListProductsParams) ([]db.ListProductsRow, error)
	ListCategories(context.Context) ([]db.Category, error)
	AddFavorite(context.Context, db.AddFavoriteParams) error
	RemoveFavorite(context.Context, db.RemoveFavoriteParams) error
}

type Service struct {
	users       Users
	sessions    Sessions
	products    Products
	media       *repository.Postgres
	bucket      *storage.Bucket
	key, pepper []byte
}

func New(repo *repository.Postgres, bucket *storage.Bucket, key, pepper []byte) *Service {
	return &Service{users: repo, sessions: repo, products: repo, media: repo, bucket: bucket, key: key, pepper: pepper}
}

type Problem struct {
	Status  int
	Message string
	Field   string
}

func (p Problem) Error() string { return p.Message }

func Bad(msg string) error { return Problem{Status: 400, Message: msg} }

var (
	Unauthorized = Problem{Status: 401, Message: "Войдите в аккаунт заново"}
	Forbidden    = Problem{Status: 403, Message: "Изменять товар может только продавец"}
	Missing      = Problem{Status: 404, Message: "Объект не найден"}
)
