package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/db"
	"github.com/EWEEEL/go-marketplace/internal/repository"
)

const maxPhotos = 8

var galleryFull = Problem{Status: 409, Message: "Можно прикрепить не более 8 фото"}

func (s *Service) CheckUpload(ctx context.Context, uid, product int64) error {
	if err := s.Owned(ctx, uid, product); err != nil {
		return err
	}
	n, err := s.media.CountImages(ctx, product)
	if err == nil && n >= maxPhotos {
		return galleryFull
	}
	return err
}

func (s *Service) Upload(ctx context.Context, uid, product int64, data []byte, mime string) (int64, error) {
	key := fmt.Sprintf("products/%d/%s", product, rand.Text())
	if product == 0 {
		key = fmt.Sprintf("avatars/%d/%s", uid, rand.Text())
	}
	// Track the object even if the app stops between storage and commit.
	if err := s.media.ReserveObject(ctx, key); err != nil {
		return 0, err
	}
	if err := s.bucket.Put(ctx, key, mime, data); err != nil {
		return 0, err
	}
	if product == 0 {
		id, err := s.media.ReplaceAvatar(ctx, db.CreateAvatarParams{UserID: uid, ObjectKey: key, ContentType: mime, SizeBytes: int64(len(data))})
		if err == nil {
			s.cleanup(ctx)
		}
		return id, err
	}
	id, err := s.media.AttachImage(ctx, uid, maxPhotos, db.CreateImageParams{ProductID: product, ObjectKey: key, ContentType: mime, SizeBytes: int64(len(data))})
	if errors.Is(err, repository.ErrOwner) {
		return 0, Forbidden
	}
	if errors.Is(err, repository.ErrGalleryFull) {
		return 0, galleryFull
	}
	return id, err
}

func (s *Service) Image(ctx context.Context, id int64, avatar bool) ([]byte, string, error) {
	var key, mime string
	var size int64
	if avatar {
		a, err := s.media.GetAvatar(ctx, id)
		if err != nil {
			return nil, "", err
		}
		key, mime, size = a.ObjectKey, a.ContentType, a.SizeBytes
	} else {
		i, err := s.media.GetImage(ctx, id)
		if err != nil {
			return nil, "", err
		}
		key, mime, size = i.ObjectKey, i.ContentType, i.SizeBytes
	}
	data, err := s.bucket.Read(ctx, key, size)
	return data, mime, err
}

func (s *Service) DeleteImage(ctx context.Context, uid, id, photo int64) error {
	if err := s.Owned(ctx, uid, id); err != nil {
		return err
	}
	n, err := s.media.DeleteImage(ctx, db.DeleteImageParams{ProductID: id, ImageID: photo, SellerID: uid})
	if err != nil {
		return err
	}
	if n == 0 {
		return Missing
	}
	s.cleanup(ctx)
	return nil
}

func (s *Service) DeleteAvatar(ctx context.Context, uid int64) error {
	if err := s.media.ClearAvatar(ctx, uid); err != nil {
		return err
	}
	s.cleanup(ctx)
	return nil
}

func (s *Service) cleanup(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	keys, err := s.media.PendingObjects(ctx)
	if err != nil {
		slog.Error("list cleanup queue", "error", err)
		return
	}
	for _, key := range keys {
		if ctx.Err() != nil {
			return
		}
		if err = s.bucket.Remove(ctx, key); err != nil {
			slog.Warn("delete object", "key", key, "error", err)
			err = s.media.RetryObject(ctx, key)
		} else {
			_, err = s.media.ClearObject(ctx, key)
		}
		if err != nil {
			slog.Warn("update cleanup queue", "error", err)
		}
	}
}

func (s *Service) RunCleanup(ctx context.Context) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		s.cleanup(ctx)
		if err := s.sessions.PurgeSessions(ctx); err != nil && ctx.Err() == nil {
			slog.Error("purge sessions", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
