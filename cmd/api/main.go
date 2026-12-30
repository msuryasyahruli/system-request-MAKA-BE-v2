package main

import (
	"context"
	"database/sql"
	"log"
	"net"
	"net/http"
	"time"

	"maka-system-api-v2/internal/config"
	"maka-system-api-v2/internal/database"
	"maka-system-api-v2/internal/httpapi"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	var db *sql.DB
	if cfg.DatabaseURL != "" {
		db, err = database.Open(cfg.DatabaseURL)
		if err != nil {
			return err
		}
		defer db.Close()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err = db.PingContext(ctx)
		cancel()
		if err != nil {
			log.Print("Supabase unavailable: check network, database credentials and TLS settings")
		} else {
			log.Print("Connected to Supabase PostgreSQL")
		}
	} else {
		log.Print("SUPABASE_DB_URL is empty: running without a database")
	}

	server := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, cfg.Port),
		Handler:           httpapi.NewRouter(db, cfg.Origins...),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       45 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("maka-system-api-v2 listening on %s", server.Addr)
	return server.ListenAndServe()
}
