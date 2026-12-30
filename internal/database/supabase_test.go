package database_test

import (
	"strings"
	"testing"

	"maka-system-api-v2/internal/database"
)

func TestOpenSessionPooler(t *testing.T) {
	db, err := database.Open("postgresql://postgres.project:p%40ss@pooler.example.com:5432/postgres")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if db.Stats().MaxOpenConnections <= 0 {
		t.Fatal("expected a bounded connection pool")
	}
}

func TestOpenRejectsInvalidSettings(t *testing.T) {
	const uri = "postgresql://postgres.project:secret@pooler.example.com/postgres"
	for name, value := range map[string]string{
		"API URL":      "https://project.supabase.co",
		"missing user": "postgresql://pooler.example.com/postgres",
		"invalid URI":  "postgresql://user:secret%xx@host/postgres",
		"bad timeout":  uri + "?connect_timeout=invalid",
		"no TLS":       uri + "?sslmode=disable",
		"TLS fallback": uri + "?sslmode=prefer",
	} {
		t.Run(name, func(t *testing.T) {
			db, err := database.Open(value)
			if err == nil {
				db.Close()
				t.Fatal("expected a configuration error")
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatal("configuration error exposed a password")
			}
		})
	}
}
