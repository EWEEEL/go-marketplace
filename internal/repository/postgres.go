// Package repository combines sqlc queries into atomic PostgreSQL operations.
package repository

import (
	"context"
	"errors"

	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Postgres struct {
	*db.Queries
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Postgres { return &Postgres{Queries: db.New(pool), pool: pool} }

var ErrGalleryFull = errors.New("gallery is full")

var ErrOwner = errors.New("seller mismatch")

func (p *Postgres) finalize(ctx context.Context, key string, insert func(*db.Queries) (int64, error)) (int64, error) {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	q := p.Queries.WithTx(tx)
	id, err := insert(q)
	if err != nil {
		return 0, err
	}
	n, err := q.ClearObject(ctx, key)
	if err != nil {
		return 0, err
	}
	if n != 1 {
		return 0, errors.New("upload reservation is missing")
	}
	return id, tx.Commit(ctx)
}

func (p *Postgres) AttachImage(ctx context.Context, uid, limit int64, photo db.CreateImageParams) (int64, error) {
	return p.finalize(ctx, photo.ObjectKey, func(q *db.Queries) (int64, error) {
		owner, err := q.LockProduct(ctx, photo.ProductID)
		if err != nil {
			return 0, err
		}
		if owner != uid {
			return 0, ErrOwner
		}
		count, err := q.CountImages(ctx, photo.ProductID)
		if err != nil {
			return 0, err
		}
		if count >= limit {
			return 0, ErrGalleryFull
		}
		return q.CreateImage(ctx, photo)
	})
}

func (p *Postgres) ReplaceAvatar(ctx context.Context, avatar db.CreateAvatarParams) (int64, error) {
	return p.finalize(ctx, avatar.ObjectKey, func(q *db.Queries) (int64, error) {
		if _, err := q.LockUser(ctx, avatar.UserID); err != nil {
			return 0, err
		}
		if err := q.ClearAvatar(ctx, avatar.UserID); err != nil {
			return 0, err
		}
		return q.CreateAvatar(ctx, avatar)
	})
}
