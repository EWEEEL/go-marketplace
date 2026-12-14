package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/EWEEEL/go-marketplace/internal/db"
)

const maxBytes = 5 << 20
const maxPhotos = 8

var galleryFull = problem{409, "Можно прикрепить не более 8 фото"}

func readPhoto(w http.ResponseWriter, r *http.Request) ([]byte, string, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(64<<10))
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, "", bad("Нужно поле file в multipart/form-data")
	}
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "file" {
		return nil, "", bad("Загрузите файл в поле file")
	}
	data, err := io.ReadAll(io.LimitReader(part, maxBytes+1))
	if err != nil {
		return nil, "", bad("Не удалось прочитать файл")
	}
	if len(data) > maxBytes {
		return nil, "", problem{413, "Файл больше 5 МиБ"}
	}
	if _, err = mr.NextPart(); !errors.Is(err, io.EOF) {
		return nil, "", bad("Загружайте по одному файлу")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, "", problem{415, "Нужен файл JPEG или PNG"}
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 16000000 {
		return nil, "", bad("Слишком большое разрешение изображения")
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return nil, "", bad("Повреждённое изображение")
	}
	return data, "image/" + format, nil
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request, uid int64) error {
	product, err := s.owned(r, uid)
	if err != nil {
		return err
	}
	ctx := r.Context()
	// Reject an already full gallery before decoding or storing another image.
	count, err := s.q.CountImages(ctx, product)
	if err != nil {
		return err
	}
	if count >= maxPhotos {
		return galleryFull
	}
	data, mime, err := readPhoto(w, r)
	if err != nil {
		return err
	}

	key := fmt.Sprintf("products/%d/%s", product, rand.Text())
	// A crash before metadata commits must not leave the upload untracked.
	if err = s.q.ReserveObject(ctx, key); err != nil {
		return err
	}
	if err = s.bucket.Put(ctx, key, mime, data); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	// Serialize concurrent writers only after the external operation.
	owner, err := q.LockProduct(ctx, product)
	if err != nil {
		return err
	}
	if owner != uid {
		return forbidden
	}
	n, err := q.CountImages(ctx, product)
	if err != nil {
		return err
	}
	if n >= maxPhotos {
		return galleryFull
	}
	id, err := q.CreateImage(ctx, db.CreateImageParams{ProductID: product, ObjectKey: key, ContentType: mime, SizeBytes: int64(len(data))})
	if err != nil {
		return err
	}
	cleared, err := q.ClearObject(ctx, key)
	if err != nil {
		return err
	}
	if cleared != 1 {
		return errors.New("upload reservation is missing")
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return send(w, 201, imageLink(id))
}

func (s *Server) image(w http.ResponseWriter, r *http.Request, _ int64) error {
	id, err := pathID(r, "image")
	if err != nil {
		return err
	}
	meta, err := s.q.GetImage(r.Context(), id)
	if err != nil {
		return err
	}
	data, err := s.bucket.Read(r.Context(), meta.ObjectKey, meta.SizeBytes)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", meta.ContentType)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "public, max-age=300")
	if _, err = w.Write(data); err != nil {
		slog.Warn("write image", "error", err)
	}
	return nil
}

func (s *Server) deleteImage(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := s.owned(r, uid)
	if err != nil {
		return err
	}
	photo, err := pathID(r, "image")
	if err != nil {
		return err
	}
	n, err := s.q.DeleteImage(r.Context(), db.DeleteImageParams{ProductID: id, ImageID: photo, SellerID: uid})
	if err != nil {
		return err
	}
	if n == 0 {
		return missing
	}
	s.cleanup(r.Context())
	w.WriteHeader(204)
	return nil
}

func (s *Server) cleanup(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	keys, err := s.q.PendingObjects(ctx)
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
			err = s.q.RetryObject(ctx, key)
		} else {
			_, err = s.q.ClearObject(ctx, key)
		}
		if err != nil {
			slog.Warn("update cleanup queue", "error", err)
		}
	}
}

func (s *Server) RunCleanup(ctx context.Context) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		s.cleanup(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
