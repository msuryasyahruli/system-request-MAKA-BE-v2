package httpapi

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"time"
)

type api struct {
	db *sql.DB
}

func NewRouter(db *sql.DB, origins ...string) http.Handler {
	s := &api{db: db}
	var pingDB func(context.Context) error
	if db != nil {
		pingDB = db.PingContext
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", health)
	mux.HandleFunc("GET /health/db", databaseHealth(pingDB))
	mux.HandleFunc("GET /pickup-request", s.endpoint(s.listRequests))
	mux.HandleFunc("POST /pickup-request", s.endpoint(s.createRequest))
	mux.HandleFunc("GET /pickup-request/{id}", s.endpoint(s.requestDetail))
	mux.HandleFunc("PUT /pickup-request/{id}", s.endpoint(s.updateRequest))
	mux.HandleFunc("DELETE /pickup-request/{id}", s.endpoint(s.deleteRequest))
	mux.HandleFunc("GET /pickup-request/{id}/documents/{document}", s.endpoint(s.downloadDocument))
	mux.HandleFunc("GET /warehouse/suppliers", s.endpoint(s.suppliers))
	mux.HandleFunc("POST /warehouse/suppliers", s.endpoint(s.addSupplier))
	mux.HandleFunc("PUT /warehouse/suppliers/{code}", s.endpoint(s.updateSupplier))
	mux.HandleFunc("GET /warehouse/parts", s.endpoint(s.parts))
	mux.HandleFunc("POST /warehouse/parts", s.endpoint(s.addPart))
	mux.HandleFunc("PUT /warehouse/parts/{code}", s.endpoint(s.updatePart))
	mux.HandleFunc("GET /warehouse/receivable-orders", s.endpoint(s.receivableOrders))
	mux.HandleFunc("GET /warehouse/dashboard", s.endpoint(s.dashboard))
	mux.HandleFunc("GET /warehouse/report", s.endpoint(s.orderReport))
	mux.HandleFunc("GET /warehouse/{kind}", s.endpoint(s.listOperations))
	mux.HandleFunc("GET /warehouse/{kind}/export", s.endpoint(s.exportOperations))
	mux.HandleFunc("GET /warehouse/{kind}/{number}", s.endpoint(s.operationDetail))
	mux.HandleFunc("POST /warehouse/{kind}", s.endpoint(s.createOperation))
	mux.HandleFunc("PATCH /warehouse/{kind}/{number}/status", s.endpoint(s.operationStatus))
	return allowOrigins(mux, origins)
}

func allowOrigins(next http.Handler, origins []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if origin := r.Header.Get("Origin"); origin != "" {
			if !slices.Contains(origins, origin) {
				respondError(w, failure(403, "ORIGIN_DENIED", "Origin tidak diizinkan."))
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			if r.Method == http.MethodOptions {
				w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept")
				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *api) endpoint(handle func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if s.db == nil {
			respondError(w, failure(503, "DATABASE_UNAVAILABLE", "Database belum dikonfigurasi."))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if err := handle(w, r.WithContext(ctx)); err != nil {
			respondError(w, err)
		}
	}
}
