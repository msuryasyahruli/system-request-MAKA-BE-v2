package httpapi

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"unicode/utf8"

	"github.com/lib/pq"

	"maka-system-api-v2/internal/warehouse"
)

type result struct {
	NextStatuses []string    `json:"nextStatuses,omitempty"`
	Status       string      `json:"status"`
	Message      string      `json:"message"`
	Data         any         `json:"data,omitempty"`
	Pagination   *pagination `json:"pagination,omitempty"`
	Summary      any         `json:"summary,omitempty"`
}

type problem struct {
	httpCode int
	Status   string              `json:"status"`
	Code     string              `json:"code"`
	Message  string              `json:"message"`
	Fields   map[string][]string `json:"fieldErrors,omitempty"`
}

func (p *problem) Error() string { return p.Message }

func failure(status int, code, message string) *problem {
	return &problem{httpCode: status, Status: "error", Code: code, Message: message}
}

func invalid(field, message string) *problem {
	p := failure(http.StatusUnprocessableEntity, "VALIDATION_ERROR", message)
	p.Fields = map[string][]string{field: {message}}
	return p
}

func jsonResponse(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

func success(w http.ResponseWriter, code int, message string, data any) {
	jsonResponse(w, code, result{Status: "success", Message: message, Data: data})
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		return failure(415, "UNSUPPORTED_MEDIA_TYPE", "Gunakan application/json.")
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if !utf8.Valid(data) || decoder.Decode(dst) != nil || decoder.Decode(new(any)) != io.EOF {
		return failure(400, "INVALID_JSON", "Kolom atau format JSON tidak valid.")
	}
	return nil
}

func respondError(w http.ResponseWriter, err error) {
	var p *problem
	var pg *pq.Error
	var issue *warehouse.Problem
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &p):
	case errors.As(err, &issue):
		if issue.Conflict {
			p = failure(409, "CONFLICT", issue.Message)
		} else {
			p = invalid(issue.Field, issue.Message)
		}
	case errors.Is(err, sql.ErrNoRows):
		p = failure(404, "NOT_FOUND", "Data tidak ditemukan.")
	case errors.As(err, &tooLarge):
		p = failure(413, "PAYLOAD_TOO_LARGE", "Ukuran permintaan melebihi batas.")
	case errors.As(err, &pg) && pg.Code == "23505":
		p = failure(409, "CONFLICT", "Data sudah terdaftar.")
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
		p = failure(504, "TIMEOUT", "Waktu permintaan habis.")
	default:
		// Do not log user data, SQL parameters, credentials or file contents.
		if pg != nil {
			log.Printf("Database error: SQLSTATE %s", pg.Code)
		} else {
			log.Printf("Request failed: %T", err)
		}
		p = failure(503, "SERVICE_UNAVAILABLE", "Layanan belum tersedia. Silakan coba lagi.")
	}
	jsonResponse(w, p.httpCode, p)
}
