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

var partCode = regexp.MustCompile(`^[A-Z0-9][A-Z0-9._-]{0,63}$`)

func (s *api) suppliers(w http.ResponseWriter, r *http.Request) error {
	var data json.RawMessage
	err := s.db.QueryRowContext(r.Context(),
		"SELECT COALESCE(json_agg(name ORDER BY name),'[]') FROM maka.suppliers").Scan(&data)
	if err != nil {
		return err
	}
	success(w, 200, "OK", data)
	return nil
}

func (s *api) addSupplier(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		Name string `json:"name"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || !validText(input.Name, 200) {
		return invalid("name", "Isi nama supplier maksimal 200 karakter.")
	}
	if _, err := s.db.ExecContext(r.Context(), "INSERT INTO maka.suppliers(name) VALUES ($1)", input.Name); err != nil {
		return err
	}
	success(w, 201, "Supplier ditambahkan.", input)
	return nil
}

func (s *api) parts(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	if v := q.Get("lowStock"); v != "" && v != "true" && v != "false" {
		return invalid("lowStock", "Gunakan true atau false.")
	}
	var data json.RawMessage
	err := s.db.QueryRowContext(r.Context(), `
		SELECT COALESCE(json_agg(part ORDER BY part.code),'[]') FROM
		(SELECT code, name, supplier, price, stock, min_stock AS "minStock" FROM maka.parts
		 WHERE (NOT $1 OR stock <= min_stock)
		   AND ($2='' OR strpos(lower(concat_ws(' ',code,name,supplier)), lower($2))>0)) part`,
		q.Get("lowStock") == "true", strings.TrimSpace(q.Get("search"))).Scan(&data)
	if err != nil {
		return err
	}
	success(w, 200, "OK", data)
	return nil
}

func (s *api) addPart(w http.ResponseWriter, r *http.Request) error {
	var p struct {
		Code     string `json:"code"`
		Name     string `json:"name"`
		Supplier string `json:"supplier"`
		Stock    int64  `json:"stock"`
		Price    int64  `json:"price"`
		MinStock int    `json:"minStock"`
	}
	p.MinStock = 20
	if err := readJSON(w, r, &p); err != nil {
		return err
	}
	p.Code = strings.ToUpper(strings.TrimSpace(p.Code))
	p.Name = strings.TrimSpace(p.Name)
	p.Supplier = strings.TrimSpace(p.Supplier)
	if !partCode.MatchString(p.Code) {
		return invalid("code", "Kode sparepart tidak valid.")
	}
	if p.Name == "" || !validText(p.Name, 200) {
		return invalid("name", "Isi nama sparepart maksimal 200 karakter.")
	}
	if p.Supplier == "" || !validText(p.Supplier, 200) {
		return invalid("supplier", "Pilih supplier yang terdaftar.")
	}
	if p.Stock < 0 || p.Stock > maxSafeInteger {
		return invalid("stock", "Stok tidak valid.")
	}
	if p.Price < 0 || p.Price > maxSafeInteger {
		return invalid("price", "Harga tidak valid.")
	}
	if p.MinStock < 0 || p.MinStock > 2147483647 {
		return invalid("minStock", "Stok minimum tidak valid.")
	}
	err := s.db.QueryRowContext(r.Context(), `INSERT INTO maka.parts(code,name,supplier,stock,price,min_stock)
		SELECT $1,$2,name,$4,$5,$6 FROM maka.suppliers WHERE name=$3 RETURNING code`,
		p.Code, p.Name, p.Supplier, p.Stock, p.Price, p.MinStock).Scan(&p.Code)
	if errors.Is(err, sql.ErrNoRows) {
		return invalid("supplier", "Supplier belum terdaftar.")
	}
	if err != nil {
		return err
	}
	success(w, 201, "Sparepart ditambahkan.", p)
	return nil
}
