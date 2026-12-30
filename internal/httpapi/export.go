package httpapi

import (
	"bytes"
	"encoding/csv"
	"mime"
	"net/http"
	"net/url"
	"strings"
)

var operationColumns = map[string]string{
	"number": "number", "date": "date", "party": "coalesce(supplier, destination)",
	"qty": "quantity", "total": "total", "status": "status",
}

func operationOrder(q url.Values) (pagination, string, error) {
	return listOptions(q, operationColumns, `"createdAt" DESC, number DESC`)
}

func (s *api) exportOperations(w http.ResponseWriter, r *http.Request) error {
	kind := r.PathValue("kind")
	q := r.URL.Query()
	filters, err := operationFilters(kind, q)
	if err != nil {
		return err
	}
	_, sort, err := operationOrder(q)
	if err != nil {
		return err
	}

	var header []string
	var columns string
	switch kind {
	case "orders":
		header = []string{"No. Pesanan", "Tanggal", "Supplier", "Total Item", "Total Harga", "Status"}
		columns = "supplier, quantity, total"
	case "receiving":
		header = []string{"No. Terima", "Tanggal", "Supplier", "Ref. PO", "Total Item", "Status"}
		columns = "supplier, reference, quantity"
	case "shipping":
		header = []string{"No. Kirim", "Tanggal", "Tujuan", "Kurir", "No. Resi", "Status"}
		columns = "destination, courier, tracking"
	}
	query := "SELECT number, to_char(date,'YYYY-MM-DD'), " + columns + ", status FROM (" + listOperationsSQL + ") docs ORDER BY " + sort
	return s.csv(w, r, kind+"-report.csv", header, query, filters...)
}

// Buffer a bounded report before committing response headers. A cancelled
// query or oversized export must not look like a successful partial download.
func (s *api) csv(w http.ResponseWriter, r *http.Request, name string, header []string, query string, args ...any) error {
	rows, err := s.db.QueryContext(r.Context(), query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	var buf bytes.Buffer
	buf.WriteString("\uFEFF")
	writer := csv.NewWriter(&buf)
	writer.UseCRLF = true
	if err := writer.Write(header); err != nil {
		return err
	}
	row := make([]string, len(header))
	dest := make([]any, len(header))
	for i := range row {
		dest[i] = &row[i]
	}
	hasData := false
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		for i, text := range row {
			trimmed := strings.TrimSpace(text)
			if trimmed != "" && strings.ContainsAny(trimmed[:1], "=+-@") {
				row[i] = "'" + text
			}
		}
		if err := writer.Write(row); err != nil {
			return err
		}
		if buf.Len() > 32<<20 {
			return failure(413, "REPORT_TOO_LARGE", "Persempit filter laporan agar berkas tidak melebihi 32 MiB.")
		}
		hasData = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasData {
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	_, _ = buf.WriteTo(w)
	return nil
}
