package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
)

func (s *api) suppliers(w http.ResponseWriter, r *http.Request) error {
	// Order and catalog selects only need the active names.
	query := `SELECT COALESCE(json_agg(name ORDER BY name),'[]') FROM maka.suppliers WHERE status='Aktif'`
	switch r.URL.Query().Get("view") {
	case "":
	case "directory":
		query = `SELECT COALESCE(json_agg(s ORDER BY s.code),'[]') FROM
            (SELECT code,name,email,phone,address,status,xmin::text AS version FROM maka.suppliers) s`
	default:
		return invalid("view", "Gunakan directory untuk melihat data lengkap supplier.")
	}
	var data json.RawMessage
	if err := s.db.QueryRowContext(r.Context(), query).Scan(&data); err != nil {
		return err
	}
	success(w, 200, "OK", data)
	return nil
}

var supplierEmail = regexp.MustCompile(`^[^@\s]+@[^@\s.]+(\.[^@\s.]+)+$`)
var supplierPhone = regexp.MustCompile(`^\+?[0-9() .-]+$`)

type supplierFields struct {
	Name    string  `json:"name"`
	Email   string  `json:"email"`
	Phone   string  `json:"phone"`
	Address *string `json:"address"`
}

func (f *supplierFields) validate() error {
	f.Name = strings.TrimSpace(f.Name)
	f.Email = strings.TrimSpace(f.Email)
	f.Phone = strings.TrimSpace(f.Phone)
	if f.Name == "" || !validText(f.Name, 200) {
		return invalid("name", "Isi nama supplier maksimal 200 karakter.")
	}
	if f.Email != "" && (!validText(f.Email, 254) || !supplierEmail.MatchString(f.Email)) {
		return invalid("email", "Alamat email tidak valid.")
	}
	if f.Phone != "" {
		digits := 0
		for _, c := range f.Phone {
			if c >= '0' && c <= '9' {
				digits++
			}
		}
		if len(f.Phone) > 32 || !supplierPhone.MatchString(f.Phone) || digits < 6 || digits > 15 {
			return invalid("phone", "Masukkan nomor telepon dengan 6 sampai 15 digit.")
		}
	}
	if f.Address != nil {
		*f.Address = strings.TrimSpace(*f.Address)
		if !validText(*f.Address, 500) {
			return invalid("address", "Alamat maksimal 500 karakter.")
		}
	}
	return nil
}

func (s *api) addSupplier(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		supplierFields
		Code *string `json:"code"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	if err := input.validate(); err != nil {
		return err
	}

	var row *sql.Row
	if input.Code == nil {
		row = s.db.QueryRowContext(r.Context(), `INSERT INTO maka.suppliers(name,email,phone,address)
            VALUES ($1,$2,$3,coalesce($4,'')) RETURNING code`, input.Name, input.Email, input.Phone, input.Address)
	} else {
		code := strings.ToUpper(strings.TrimSpace(*input.Code))
		if !catalogCode.MatchString(code) || strings.HasPrefix(code, "SUP-AUTO-") {
			return invalid("code", "Kode supplier tidak valid atau menggunakan awalan SUP-AUTO- yang dicadangkan.")
		}
		row = s.db.QueryRowContext(r.Context(), `INSERT INTO maka.suppliers(name,email,phone,address,code)
            VALUES ($1,$2,$3,coalesce($4,''),$5) RETURNING code`, input.Name, input.Email, input.Phone, input.Address, code)
	}
	var code string
	if err := row.Scan(&code); err != nil {
		return err
	}
	success(w, 201, "Supplier ditambahkan.", map[string]string{"code": code, "name": input.Name})
	return nil
}

func (s *api) updateSupplier(w http.ResponseWriter, r *http.Request) error {
	var input struct {
		supplierFields
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	if err := input.validate(); err != nil {
		return err
	}
	if input.Status != "Aktif" && input.Status != "Nonaktif" {
		return invalid("status", "Pilih status supplier.")
	}
	if input.Version == "" {
		return invalid("version", "Muat ulang data supplier.")
	}
	code := r.PathValue("code")
	var version string
	err := s.db.QueryRowContext(r.Context(), `UPDATE maka.suppliers
        SET name=$2,email=$3,phone=$4,address=coalesce($5,address),status=$6
        WHERE code=$1 AND xmin::text=$7 RETURNING xmin::text`,
		code, input.Name, input.Email, input.Phone, input.Address, input.Status, input.Version).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		var exists bool
		if err := s.db.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM maka.suppliers WHERE code=$1)`, code).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return sql.ErrNoRows
		}
		return failure(409, "STALE_SUPPLIER", "Data supplier telah berubah. Muat ulang sebelum menyimpan.")
	}
	if err != nil {
		return err
	}
	success(w, 200, "Supplier diperbarui.", map[string]string{"code": code, "version": version})
	return nil
}
