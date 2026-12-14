package config

import (
	"crypto/rand"
	"errors"
	"log/slog"
	"os"
)

type Config struct {
	DatabaseURL, Endpoint, AccessKey, SecretKey, Bucket string
	HTTP, Metrics, Static                               string
	TLS, SecureCookies, Demo                            bool
	JWTKey, Pepper                                      []byte
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"), Endpoint: os.Getenv("MINIO_ENDPOINT"),
		AccessKey: os.Getenv("MINIO_ACCESS_KEY"), SecretKey: os.Getenv("MINIO_SECRET_KEY"), Bucket: env("MINIO_BUCKET", "products"),
		TLS: os.Getenv("MINIO_TLS") == "true", SecureCookies: os.Getenv("COOKIE_SECURE") == "true", Demo: os.Getenv("SEED_DEMO") == "true",
		JWTKey: []byte(os.Getenv("JWT_SECRET")), Pepper: []byte(os.Getenv("PASSWORD_PEPPER")),
		HTTP: env("HTTP_ADDR", ":8080"), Metrics: env("METRICS_ADDR", ":9091"), Static: env("STATIC_DIR", "web/dist"),
	}
	if len(c.JWTKey) == 0 {
		c.JWTKey = make([]byte, 32)
		rand.Read(c.JWTKey)
		slog.Warn("temporary JWT key, access tokens will need a refresh after restart")
	}
	if len(c.JWTKey) < 32 {
		return c, errors.New("JWT_SECRET needs at least 32 bytes")
	}
	if len(c.Pepper) > 0 && len(c.Pepper) < 32 {
		return c, errors.New("PASSWORD_PEPPER needs at least 32 bytes")
	}
	return c, nil
}
