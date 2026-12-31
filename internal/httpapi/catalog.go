package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
)

const maxSafeInteger = 9007199254740991 // maximum exact integer in the TypeScript client

var catalogCode = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,63}$`)

func (s *api) parts(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	if v := q.Get("lowStock"); v != "" && v != "true" && v != "false" {
		return invalid("lowStock", "Gunakan true atau false.")
	}
	var data json.RawMessage
	err := s.db.QueryRowContext(r.Context(), `
		SELECT COALESCE(json_agg(part ORDER BY part.code),'[]') FROM
		(SELECT code, name, category, supplier, price, stock, min_stock AS "minStock", xmin::text AS version FROM maka.parts
		 WHERE (NOT $1 OR stock <= min_stock)
		   AND ($2='' OR strpos(lower(concat_ws(' ',code,name,supplier)), lower($2))>0)) part`,
		q.Get("lowStock") == "true", strings.TrimSpace(q.Get("search"))).Scan(&data)
	if err != nil {
		return err
	}
	success(w, 200, "OK", data)
	return nil
}

type partFields struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Supplier string `json:"supplier"`
	Stock    *int64 `json:"stock"`
}

func (p *partFields) validate() error {
	p.Name = strings.TrimSpace(p.Name)
	p.Category = strings.TrimSpace(p.Category)
	p.Supplier = strings.TrimSpace(p.Supplier)
	if p.Category == "" || !validText(p.Category, 100) {
		return invalid("category", "Isi kategori maksimal 100 karakter.")
	}
	if p.Name == "" || !validText(p.Name, 200) {
		return invalid("name", "Isi nama sparepart maksimal 200 karakter.")
	}
	if p.Supplier == "" || !validText(p.Supplier, 200) {
		return invalid("supplier", "Pilih supplier yang terdaftar.")
	}
	if p.Stock == nil || *p.Stock < 0 || *p.Stock > maxSafeInteger {
		return invalid("stock", "Stok tidak valid.")
	}
	return nil
}

func (s *api) addPart(w http.ResponseWriter, r *http.Request) error {
	var p struct {
		partFields
		Code     string `json:"code"`
		Price    int64  `json:"price"`
		MinStock int    `json:"minStock"`
	}
	p.MinStock = 20
	p.Stock = new(int64)
	p.Category = "Lainnya"
	if err := readJSON(w, r, &p); err != nil {
		return err
	}
	p.Code = strings.ToUpper(strings.TrimSpace(p.Code))
	if !catalogCode.MatchString(p.Code) {
		return invalid("code", "Kode sparepart tidak valid.")
	}
	if err := p.validate(); err != nil {
		return err
	}
	if p.Price < 0 || p.Price > maxSafeInteger {
		return invalid("price", "Harga tidak valid.")
	}
	if p.MinStock < 0 || p.MinStock > 2147483647 {
		return invalid("minStock", "Stok minimum tidak valid.")
	}
	err := s.db.QueryRowContext(r.Context(), `INSERT INTO maka.parts(code,name,supplier,stock,price,min_stock,category)
		SELECT $1,$2,name,$4,$5,$6,$7 FROM maka.suppliers WHERE name=$3 AND status='Aktif' RETURNING code`,
		p.Code, p.Name, p.Supplier, p.Stock, p.Price, p.MinStock, p.Category).Scan(&p.Code)
	if errors.Is(err, sql.ErrNoRows) {
		return invalid("supplier", "Pilih supplier yang aktif.")
	}
	if err != nil {
		return err
	}
	success(w, 201, "Sparepart ditambahkan.", p)
	return nil
}

func (s *api) updatePart(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		partFields
		Version string `json:"version"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	if err := input.validate(); err != nil {
		return err
	}
	if input.Version == "" {
		return invalid("version", "Muat ulang data sparepart.")
	}
	code := r.PathValue("code")
	// The row version changes on receipts and shipments too. Never overwrite newer stock.
	var version string
	err := s.db.QueryRowContext(r.Context(), `
		UPDATE maka.parts SET name=$2, category=$3, supplier=$4, stock=$5
		WHERE code=$1 AND xmin::text=$6
		  AND (supplier=$4 OR EXISTS (SELECT 1 FROM maka.suppliers WHERE name=$4 AND status='Aktif'))
		RETURNING xmin::text`, code, input.Name, input.Category, input.Supplier, input.Stock, input.Version).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		var registered bool
		err = s.db.QueryRowContext(r.Context(), `SELECT supplier=$2 OR EXISTS (SELECT 1 FROM maka.suppliers WHERE name=$2 AND status='Aktif')
			FROM maka.parts WHERE code=$1`, code, input.Supplier).Scan(&registered)
		if err != nil {
			return err
		}
		if !registered {
			return invalid("supplier", "Pilih supplier yang aktif.")
		}
		return failure(409, "STALE_PART", "Data sparepart telah berubah. Muat ulang sebelum menyimpan.")
	}
	if err != nil {
		return err
	}
	success(w, 200, "Sparepart diperbarui.", map[string]string{"code": code, "version": version})
	return nil
}
