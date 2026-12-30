package database

import (
	"database/sql"
	"errors"
	"net/url"
	"time"

	"github.com/lib/pq"
)

// Open prepares a shared PostgreSQL pool. PingContext checks connectivity.
func Open(uri string) (*sql.DB, error) {
	u, err := url.Parse(uri)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Hostname() == "" || u.User.Username() == "" {
		return nil, errors.New("SUPABASE_DB_URL must be a PostgreSQL URI with a user and host")
	}

	// Parser errors can contain the password. Never return the raw error.
	cfg, err := pq.NewConfig(uri)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL settings in SUPABASE_DB_URL")
	}
	switch cfg.SSLMode {
	case "":
		cfg.SSLMode = pq.SSLModeVerifyFull
	case pq.SSLModeVerifyFull, pq.SSLModeVerifyCA, pq.SSLModeRequire:
	default:
		return nil, errors.New("SUPABASE_DB_URL must require TLS")
	}
	if cfg.ConnectTimeout <= 0 || cfg.ConnectTimeout > 5*time.Second {
		cfg.ConnectTimeout = 5 * time.Second
	}

	connector, err := pq.NewConnectorConfig(cfg)
	if err != nil {
		return nil, errors.New("cannot configure Supabase PostgreSQL connection")
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(5)
	db.SetConnMaxIdleTime(5 * time.Minute)
	db.SetConnMaxLifetime(30 * time.Minute)
	return db, nil
}
