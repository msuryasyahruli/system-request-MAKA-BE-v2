package httpapi

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"maka-system-api-v2/internal/warehouse"
)

var statuses = map[string][]string{
	"shipping":  {"Siap Kirim", "Perjalanan", "Terkirim", "Tertunda"},
	"orders":    {"Menunggu", "Diproses", "Selesai", "Dibatalkan"},
	"receiving": {"Menunggu", "Dicek", "Diterima", "Tidak Sesuai"},
}

func (s *api) receivableOrders(w http.ResponseWriter, r *http.Request) error {
	var data json.RawMessage
	err := s.db.QueryRowContext(r.Context(), `
		SELECT COALESCE(json_agg(o ORDER BY o.number DESC),'[]')
		FROM (
			SELECT d.number, d.supplier, d.warehouse,
			       json_agg(json_build_object('partCode', i.part_code, 'quantity', i.qty)
			                ORDER BY i.first_line) AS items
			FROM maka.documents d JOIN (
				SELECT number, part_code, sum(quantity) AS qty, min(position) AS first_line
				FROM maka.document_items GROUP BY number, part_code
			) i ON i.number = d.number
			WHERE d.kind='orders' AND d.status IN ('Menunggu','Diproses')
			GROUP BY d.number
		) o`).Scan(&data)
	if err != nil {
		return err
	}
	success(w, 200, "OK", data)
	return nil
}

func (s *api) createOperation(w http.ResponseWriter, r *http.Request) error {
	kind := r.PathValue("kind")
	if _, ok := statuses[kind]; !ok {
		return sql.ErrNoRows
	}
	var values warehouse.Values
	if err := readJSON(w, r, &values); err != nil {
		return err
	}
	data, err := warehouse.Create(r.Context(), s.db, kind, values)
	if err != nil {
		return err
	}
	success(w, 201, "Dokumen disimpan.", data)
	return nil
}

func (s *api) operationDetail(w http.ResponseWriter, r *http.Request) error {
	var data json.RawMessage
	var status string
	kind := r.PathValue("kind")
	err := s.db.QueryRowContext(r.Context(),
		"SELECT row_to_json(d),status FROM maka.warehouse_detail d WHERE kind=$1 AND number=$2",
		kind, r.PathValue("number")).Scan(&data, &status)
	if err != nil {
		return err
	}
	jsonResponse(w, 200, result{Status: "success", Message: "OK", Data: data, NextStatuses: warehouse.NextStatuses(kind, status)})
	return nil
}

func (s *api) operationStatus(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Status string `json:"status"`
	}
	if err := readJSON(w, r, &body); err != nil {
		return err
	}
	if err := warehouse.UpdateStatus(r.Context(), s.db, r.PathValue("kind"), r.PathValue("number"), body.Status); err != nil {
		return err
	}
	success(w, 200, "Status diperbarui.", nil)
	return nil
}

const listOperationsSQL = `
	SELECT * FROM maka.warehouse_list
	WHERE kind=$1 AND ($2='' OR status=$2)
	AND ($3='' OR coalesce(supplier, destination)=$3)
	AND ($4='' OR strpos(lower(concat_ws(' ', number, supplier, destination, reference, tracking)), lower($4))>0)`

func operationFilters(kind string, q url.Values) ([]any, error) {
	allowed, ok := statuses[kind]
	if !ok {
		return nil, sql.ErrNoRows
	}
	status := q.Get("status")
	if status != "" && !slices.Contains(allowed, status) {
		return nil, invalid("status", "Status dokumen tidak valid.")
	}
	return []any{kind, status, q.Get("party"), strings.TrimSpace(q.Get("search"))}, nil
}

func (s *api) listOperations(w http.ResponseWriter, r *http.Request) error {
	kind := r.PathValue("kind")
	q := r.URL.Query()
	filters, err := operationFilters(kind, q)
	if err != nil {
		return err
	}
	p, order, err := operationOrder(q)
	if err != nil {
		return err
	}
	res, err := s.page(r.Context(), p, listOperationsSQL, order, filters...)
	if err != nil {
		return err
	}
	var summary json.RawMessage
	err = s.db.QueryRowContext(r.Context(), `
		WITH docs AS (SELECT status, coalesce(supplier,destination) AS partner, document_date
		             FROM maka.documents WHERE kind=$1)
		SELECT json_build_object(
			'total',count(*),
			'partners',coalesce(json_agg(DISTINCT partner ORDER BY partner),'[]'),
			'counts',coalesce((SELECT json_object_agg(status,n)
				FROM (SELECT status, count(*) AS n FROM docs GROUP BY status) counts),'{}'),
			'receivedToday',count(*) FILTER (WHERE status='Diterima'
				AND document_date=(now() AT TIME ZONE 'Asia/Jakarta')::date)
		) FROM docs`, kind).Scan(&summary)
	if err != nil {
		return err
	}
	res.Summary = summary
	jsonResponse(w, 200, res)
	return nil
}
