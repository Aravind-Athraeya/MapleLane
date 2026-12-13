package db

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/lib/pq" // PostgreSQL driver
)

// Config is resolved from the environment, following Brahmi's BRAHMI_DB_*
// convention with this service's own prefix.
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
}

func ConfigFromEnv() Config {
	return Config{
		Host:     envOr("MAPLELANE_DB_HOST", "localhost"),
		Port:     envOr("MAPLELANE_DB_PORT", "5432"),
		User:     envOr("MAPLELANE_DB_USER", os.Getenv("USER")),
		Password: os.Getenv("MAPLELANE_DB_PASSWORD"),
		Name:     envOr("MAPLELANE_DB_NAME", "maplelane"),
		SSLMode:  envOr("MAPLELANE_DB_SSLMODE", "disable"),
	}
}

// DSN builds the connection string. Password is omitted when empty, which is
// the normal case for a Homebrew Postgres using trust authentication locally.
func (c Config) DSN() string {
	dsn := fmt.Sprintf("host=%s port=%s user=%s dbname=%s sslmode=%s",
		c.Host, c.Port, c.User, c.Name, c.SSLMode)
	if c.Password != "" {
		dsn += " password=" + c.Password
	}
	return dsn
}

// Redacted is the DSN with the password removed, for logs.
func (c Config) Redacted() string {
	return fmt.Sprintf("host=%s port=%s user=%s dbname=%s sslmode=%s",
		c.Host, c.Port, c.User, c.Name, c.SSLMode)
}

// InitDB opens and verifies a connection pool.
func InitDB(cfg Config) (*sql.DB, error) {
	database, err := sql.Open("postgres", cfg.DSN())
	if err != nil {
		return nil, fmt.Errorf("failed to connect to the database: %w", err)
	}

	database.SetMaxOpenConns(25)
	database.SetMaxIdleConns(5)
	database.SetConnMaxLifetime(5 * time.Minute)

	if err := database.Ping(); err != nil {
		database.Close()
		return nil, fmt.Errorf("failed to ping the database (%s): %w", cfg.Redacted(), err)
	}

	log.Printf("db: connected (%s)", cfg.Redacted())
	return database, nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
