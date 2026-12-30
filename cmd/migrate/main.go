package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/url"
	"time"

	"github.com/lib/pq"

	"maka-system-api-v2/internal/config"
	"maka-system-api-v2/internal/database"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	check := flag.Bool("check", false, "test connectivity and schema permissions without applying migrations")
	demo := flag.Bool("demo", false, "include example catalog for a local database")
	flag.Parse()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.DatabaseURL == "" {
		return errors.New("set SUPABASE_DB_URL before running migrations")
	}
	if *demo {
		u, err := url.Parse(cfg.DatabaseURL)
		if err != nil || u.Hostname() != "127.0.0.1" {
			return errors.New("demo data is restricted to local PostgreSQL on 127.0.0.1")
		}
	}
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return diagnostic("connection", err)
	}
	if *check {
		var create, schema, usage bool
		err := db.QueryRowContext(ctx, `SELECT has_database_privilege(current_database(),'CREATE'),
			to_regnamespace('maka') IS NOT NULL,
			coalesce(has_schema_privilege(to_regnamespace('maka'),'CREATE'),false)`).Scan(&create, &schema, &usage)
		if err != nil {
			return diagnostic("permission check", err)
		}
		log.Printf("Connected. CREATE database objects=%t, schema maka exists=%t, CREATE in maka=%t", create, schema, usage)
		return nil
	}
	if err := database.Migrate(ctx, db); err != nil {
		return diagnostic("migration", err)
	}
	if *demo {
		if err := database.SeedDemo(ctx, db); err != nil {
			return errors.New("could not load the local catalog")
		}
	}
	log.Print("Database migrations complete")
	return nil
}

// Raw driver errors may include connection details.
func diagnostic(stage string, err error) error {
	var pg *pq.Error
	var cert *tls.CertificateVerificationError
	var dns *net.DNSError
	var network net.Error
	switch {
	case errors.As(err, &pg):
		return fmt.Errorf("%s failed: PostgreSQL %s (%s)", stage, pg.Code, pg.Code.Name())
	case errors.As(err, &cert):
		return fmt.Errorf("%s failed: TLS verification (%T). Check the Supabase CA and hostname", stage, cert.Err)
	case errors.As(err, &dns):
		return fmt.Errorf("%s failed: DNS lookup failed. Check the pooler hostname", stage)
	case errors.As(err, &network) && network.Timeout():
		return fmt.Errorf("%s failed: network timeout. Check the database port and network access", stage)
	case errors.As(err, &network):
		return fmt.Errorf("%s failed: network connection error (%T)", stage, err)
	default:
		return fmt.Errorf("%s failed (%T)", stage, err)
	}
}
