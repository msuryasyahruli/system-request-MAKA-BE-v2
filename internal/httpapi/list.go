package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

type pagination struct {
	CurrentPage int `json:"currentPage"`
	Limit       int `json:"limit"`
	TotalPage   int `json:"totalPage"`
	TotalData   int `json:"totalData"`
}

func listOptions(q url.Values, columns map[string]string, defaultSort string) (pagination, string, error) {
	p := pagination{CurrentPage: 1, Limit: 10}
	if q.Has("page") {
		p.CurrentPage, _ = strconv.Atoi(q.Get("page"))
	}
	if q.Has("limit") {
		p.Limit, _ = strconv.Atoi(q.Get("limit"))
	}
	if p.CurrentPage < 1 || p.CurrentPage > 10000000 {
		return p, "", invalid("page", "Nomor halaman tidak valid.")
	}
	if p.Limit < 1 || p.Limit > 100 {
		return p, "", invalid("limit", "Batas halaman harus 1 sampai 100.")
	}
	if len(q.Get("search")) > 250 {
		return p, "", invalid("search", "Kata kunci terlalu panjang.")
	}
	if q.Get("sort") == "" {
		return p, defaultSort, nil
	}
	col, ok := columns[q.Get("sort")]
	if !ok {
		return p, "", invalid("sort", "Kolom pengurutan tidak valid.")
	}
	switch strings.ToLower(q.Get("direction")) {
	case "", "asc":
		return p, col + " ASC, " + defaultSort, nil
	case "desc":
		return p, col + " DESC, " + defaultSort, nil
	default:
		return p, "", invalid("direction", "Arah pengurutan tidak valid.")
	}
}

// The query and ordering only contain fixed SQL from the handlers. User
// filters are bound parameters. Count and rows share one database snapshot.
func (s *api) page(ctx context.Context, p pagination, query, order string, args ...any) (result, error) {
	query = fmt.Sprintf(`WITH matches AS NOT MATERIALIZED (%s)
		SELECT COALESCE(json_agg(page), '[]'), (SELECT count(*) FROM matches)
		FROM (SELECT * FROM matches ORDER BY %s LIMIT %d OFFSET %d) page`,
		query, order, p.Limit, (p.CurrentPage-1)*p.Limit)
	var rows json.RawMessage
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&rows, &p.TotalData); err != nil {
		return result{}, err
	}
	p.TotalPage = (p.TotalData + p.Limit - 1) / p.Limit
	return result{Status: "success", Message: "OK", Data: rows, Pagination: &p}, nil
}
