// These tests only use the API. scripts/local.ps1 -Test supplies a fresh local database.
package httpapi_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"maka-system-api-v2/internal/database"
	"maka-system-api-v2/internal/httpapi"
)

func testServer(t *testing.T) string {
	t.Helper()
	uri := os.Getenv("MAKA_TEST_DATABASE_URL")
	if uri == "" {
		t.Skip("use scripts/local.ps1 -Test with disposable PostgreSQL")
	}
	u, err := url.Parse(uri)
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatal("integration tests require a disposable database on 127.0.0.1")
	}
	db, err := database.Open(uri)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	server := httptest.NewServer(httpapi.NewRouter(db, "http://localhost:5173"))
	t.Cleanup(server.Close)
	return server.URL
}

func call(t *testing.T, method, path, contentType string, body []byte, want int) []byte {
	t.Helper()
	req, err := http.NewRequest(method, path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != want {
		t.Fatalf("%s %s: got %d, want %d. Response: %.500s", method, path, res.StatusCode, want, data)
	}
	return data
}

func decode[T any](t *testing.T, data []byte) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("expected JSON: %v, got %.500s", err, data)
	}
	return value
}

type pagination struct {
	CurrentPage, Limit, TotalPage, TotalData int
}

func TestFrontendOrigins(t *testing.T) {
	path := testServer(t) + "/pickup-request"
	for _, tc := range []struct {
		method, origin string
		code           int
	}{
		{"OPTIONS", "http://localhost:5173", 204},
		{"GET", "http://localhost:5173", 200},
		{"OPTIONS", "https://untrusted.invalid", 403},
		{"POST", "https://untrusted.invalid", 403},
	} {
		req, err := http.NewRequest(tc.method, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", tc.origin)
		if tc.method == "OPTIONS" {
			req.Header.Set("Access-Control-Request-Method", "PUT")
			req.Header.Set("Access-Control-Request-Headers", "content-type")
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		allow := res.Header.Get("Access-Control-Allow-Origin")
		if res.StatusCode != tc.code || (tc.code == 403 && allow != "") || (tc.code != 403 && allow != tc.origin) {
			t.Fatalf("%s from %s: status=%d, allow=%q", tc.method, tc.origin, res.StatusCode, allow)
		}
		if tc.code == 204 && (res.Header.Get("Access-Control-Allow-Methods") == "" || res.Header.Get("Access-Control-Allow-Headers") == "") {
			t.Fatal("missing preflight headers")
		}
	}
}

func TestEmptyRequestSearch(t *testing.T) {
	url := testServer(t) + "/pickup-request?search=never-present&page=1"
	result := decode[struct {
		Status     string
		Data       []json.RawMessage
		Pagination pagination
	}](t, call(t, "GET", url, "", nil, 200))
	if result.Status != "success" || result.Data == nil || len(result.Data) != 0 ||
		result.Pagination != (pagination{CurrentPage: 1, Limit: 10}) {
		t.Fatalf("unexpected empty page: %+v", result)
	}
}
