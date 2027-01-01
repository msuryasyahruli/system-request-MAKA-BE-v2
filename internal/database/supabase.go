package database

import (
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	_ "embed"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/lib/pq"
)

//go:embed supabase-prod-ca.crt
var supabaseRootCA []byte

// Supabase's pooler may use a CA absent from the host's trust store. Bundle
// that public CA so serverless deployments do not depend on a runtime file.
func configurePoolerTLS(cfg *pq.Config) error {
	if cfg.SSLMode != pq.SSLModeVerifyFull ||
		!strings.HasSuffix(strings.ToLower(cfg.Host), ".pooler.supabase.com") ||
		(cfg.SSLRootCert != "" && cfg.SSLRootCert != "supabase-prod-ca.crt") {
		return nil
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		roots = x509.NewCertPool()
	}
	if !roots.AppendCertsFromPEM(supabaseRootCA) {
		return errors.New("invalid bundled Supabase root certificate")
	}
	key := "maka-supabase-" + cfg.Host
	if err := pq.RegisterTLSConfig(key, &tls.Config{
		RootCAs: roots, ServerName: cfg.Host, MinVersion: tls.VersionTLS12,
	}); err != nil {
		return errors.New("cannot configure Supabase TLS")
	}
	cfg.SSLMode = pq.SSLMode("pqgo-" + key)
	cfg.SSLRootCert = ""
	return nil
}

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
	if err := configurePoolerTLS(&cfg); err != nil {
		return nil, err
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
