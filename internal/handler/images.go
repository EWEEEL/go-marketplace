package handler

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/EWEEEL/go-marketplace/internal/service"
)

const maxBytes = 5 << 20

func readPhoto(w http.ResponseWriter, r *http.Request) ([]byte, string, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+(64<<10))
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, "", service.Bad("Нужно поле file в multipart/form-data")
	}
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "file" {
		return nil, "", service.Bad("Загрузите файл в поле file")
	}
	data, err := io.ReadAll(io.LimitReader(part, maxBytes+1))
	if err != nil {
		return nil, "", service.Bad("Не удалось прочитать файл")
	}
	if len(data) > maxBytes {
		return nil, "", service.Problem{Status: 413, Message: "Файл больше 5 МиБ"}
	}
	if _, err = mr.NextPart(); !errors.Is(err, io.EOF) {
		return nil, "", service.Bad("Загружайте по одному файлу")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, "", service.Problem{Status: 415, Message: "Нужен файл JPEG или PNG"}
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 16000000 {
		return nil, "", service.Bad("Слишком большое разрешение изображения")
	}
	if _, _, err = image.Decode(bytes.NewReader(data)); err != nil {
		return nil, "", service.Bad("Повреждённое изображение")
	}
	return data, "image/" + format, nil
}

func (s *Server) upload(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	if err = s.svc.CheckUpload(r.Context(), uid, id); err != nil {
		return err
	}
	data, mime, err := readPhoto(w, r)
	if err != nil {
		return err
	}
	image, err := s.svc.Upload(r.Context(), uid, id, data, mime)
	if err != nil {
		return err
	}
	return send(w, 201, imageLink(image))
}

func (s *Server) avatar(w http.ResponseWriter, r *http.Request, uid int64) error {
	data, mime, err := readPhoto(w, r)
	if err != nil {
		return err
	}
	id, err := s.svc.Upload(r.Context(), uid, 0, data, mime)
	if err != nil {
		return err
	}
	return send(w, 201, photo{id, service.AvatarURL(id)})
}

func (s *Server) image(w http.ResponseWriter, r *http.Request, _ int64) error {
	id, err := pathID(r, "image")
	if err != nil {
		return err
	}
	data, mime, err := s.svc.Image(r.Context(), id, strings.Contains(r.Pattern, "/avatars/"))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "public, max-age=300")
	if _, err = w.Write(data); err != nil {
		slog.Warn("write image", "error", err)
	}
	return nil
}

func (s *Server) deleteAvatar(w http.ResponseWriter, r *http.Request, uid int64) error {
	if err := s.svc.DeleteAvatar(r.Context(), uid); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}

func (s *Server) deleteImage(w http.ResponseWriter, r *http.Request, uid int64) error {
	id, err := pathID(r, "id")
	if err != nil {
		return err
	}
	image, err := pathID(r, "image")
	if err != nil {
		return err
	}
	if err = s.svc.DeleteImage(r.Context(), uid, id, image); err != nil {
		return err
	}
	w.WriteHeader(204)
	return nil
}
