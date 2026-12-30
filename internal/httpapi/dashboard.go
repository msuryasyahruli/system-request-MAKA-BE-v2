package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
)

var dashboardStatuses = []string{"Dipesan", "Dikirim", "Diterima", "Dibatalkan"}

func (s *api) orderReport(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	start, end, filter := q.Get("start"), q.Get("end"), q.Get("type")
	if !validDate(start) {
		return invalid("start", "Tanggal mulai tidak valid.")
	}
	if !validDate(end) || end < start {
		return invalid("end", "Tanggal akhir harus sama dengan atau setelah tanggal mulai.")
	}
	if filter == "" {
		filter = "all"
	}
	if filter != "all" && !slices.Contains(dashboardStatuses, filter) {
		return invalid("type", "Jenis laporan tidak valid.")
	}
	return s.csv(w, r, "laporan-sparepart-"+start+"-"+end+".csv",
		[]string{"Kode PO", "Tanggal", "Supplier", "Sparepart", "Jumlah", "Satuan", "Status"},
		`SELECT kode,to_char(tanggal,'YYYY-MM-DD'),supplier,sparepart,qty,unit,status
		 FROM maka.order_overview WHERE tanggal BETWEEN $1 AND $2 AND ($3='all' OR status=$3)
		 ORDER BY tanggal,kode`, start, end, filter)
}

func (s *api) dashboard(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	p, order, err := listOptions(q, map[string]string{
		"kode": "kode", "supplier": "supplier", "sparepart": "sparepart", "qty": "qty", "tanggal": "tanggal",
	}, `"createdAt" DESC, kode DESC`)
	if err != nil {
		return err
	}
	status := q.Get("status")
	if status != "" && !slices.Contains(dashboardStatuses, status) {
		return invalid("status", "Status PO tidak valid.")
	}
	res, err := s.page(r.Context(), p, `
		SELECT * FROM maka.order_overview
		WHERE ($1='' OR status=$1) AND ($2='' OR supplier=$2)
		AND ($3='' OR strpos(lower(concat_ws(' ',kode,supplier,sparepart)),lower($3))>0)`,
		order, status, q.Get("party"), strings.TrimSpace(q.Get("search")))
	if err != nil {
		return err
	}
	var summary json.RawMessage
	err = s.db.QueryRowContext(r.Context(), `
		WITH orders AS (SELECT status, supplier FROM maka.order_overview)
		SELECT json_build_object(
			'total',count(*),
			'partners',coalesce(json_agg(DISTINCT supplier ORDER BY supplier),'[]'),
			'counts',coalesce((SELECT json_object_agg(status,n)
				FROM (SELECT status, count(*) AS n FROM orders GROUP BY status) counts),'{}'),
			'lowStock',(SELECT count(*) FROM maka.parts WHERE stock<=min_stock)
		) FROM orders`).Scan(&summary)
	if err != nil {
		return err
	}
	res.Summary = summary
	jsonResponse(w, 200, res)
	return nil
}
