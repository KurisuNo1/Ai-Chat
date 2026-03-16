package config

import (
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

type Config struct {
	Addr        string
	UploadDir   string
	BaseFileURL string
	DBDriver    string
	DBDSN       string
}

func Load() Config {
	_ = godotenv.Load()

	uploadDir := getenv("UPLOAD_DIR", "uploads")

	return Config{
		Addr:        getenv("SERVER_ADDR", ":8080"),
		UploadDir:   uploadDir,
		BaseFileURL: getenv("BASE_FILE_URL", "/uploads"),
		DBDriver:    getenv("DB_DRIVER", "postgres"),
		DBDSN:       getenv("DB_DSN", "postgres://aichat_user:123456@localhost:5432/aichat?sslmode=disable"),
	}
}

func (c Config) EnsureUploadDir() error {
	return os.MkdirAll(filepath.Clean(c.UploadDir), 0o755)
}

func getenv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
