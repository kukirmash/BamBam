package config

import (
	"bytes"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

// ------------------------------------------------------------------------------
// Config содержит настройки PostgreSQL, ключи для JWT и паспортных данных, а также пути к файлам TLS.
type Config struct {
	DSN                    string
	BankKey                string
	JWTSecret, PassportKey []byte
	TLSCert, TLSKey        string
}

// ------------------------------------------------------------------------------
// loadEnv ищет .env в рабочем каталоге, а при запуске из cmd/api проверяет и корень проекта.
func loadEnv() error {
	err := godotenv.Load()
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	if filepath.Base(dir) == "api" && filepath.Base(filepath.Dir(dir)) == "cmd" {
		return godotenv.Load(filepath.Join(dir, "..", "..", ".env"))
	}
	return nil
}

// ------------------------------------------------------------------------------
// Load читает настройки окружения, проверяет длину ключей и формирует строку подключения к PostgreSQL.
func Load() (Config, error) {
	if err := loadEnv(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, errors.New("cannot read .env")
	}
	secret, err := hex.DecodeString(os.Getenv("JWT_SECRET"))
	if err != nil || len(secret) != 32 {
		return Config{}, errors.New("JWT_SECRET must be 64 hex characters")
	}
	key, err := hex.DecodeString(os.Getenv("PASSPORT_KEY"))
	if err != nil || len(key) != 32 {
		return Config{}, errors.New("PASSPORT_KEY must be 64 hex characters")
	}
	if bytes.Equal(secret, key) {
		return Config{}, errors.New("JWT_SECRET and PASSPORT_KEY must be different")
	}
	dsn := url.URL{Scheme: "postgres", Host: "127.0.0.1:" + os.Getenv("POSTGRES_PORT"),
		User: url.UserPassword(os.Getenv("POSTGRES_USER"), os.Getenv("POSTGRES_PASSWORD")),
		Path: "/" + os.Getenv("POSTGRES_DB"), RawQuery: "sslmode=disable"}

	return Config{DSN: dsn.String(), BankKey: os.Getenv("BANK_API_KEY"), JWTSecret: secret, PassportKey: key, TLSCert: os.Getenv("TLS_CERT"), TLSKey: os.Getenv("TLS_KEY")}, nil
}
