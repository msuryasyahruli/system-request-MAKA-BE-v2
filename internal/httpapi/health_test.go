package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	NewRouter(nil).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health returned %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}

	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "ok" {
		t.Errorf("status = %q, want ok", body.Status)
	}
}

func TestDatabaseHealth(t *testing.T) {
	for _, tc := range []struct {
		name string
		ping func(context.Context) error
		code int
		body string
	}{
		{"not configured", nil, 503, `{"status":"unavailable"}`},
		{"unreachable", func(context.Context) error { return errors.New("private details") }, 503, `{"status":"unavailable"}`},
		{"connected", func(ctx context.Context) error {
			if _, ok := ctx.Deadline(); !ok {
				return errors.New("missing ping timeout")
			}
			return nil
		}, 200, `{"status":"ok"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/health/db", nil)
			rec := httptest.NewRecorder()
			databaseHealth(tc.ping).ServeHTTP(rec, req)
			if rec.Code != tc.code || rec.Body.String() != tc.body+"\n" {
				t.Fatalf("GET /health/db returned %d %s, want %d %s", rec.Code, rec.Body, tc.code, tc.body)
			}
		})
	}
}
