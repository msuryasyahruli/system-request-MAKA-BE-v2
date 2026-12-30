package httpapi

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxFileBytes   = 10 << 20
	maxUploadBytes = 25 << 20
	maxFiles       = 10
)

var (
	uuidPattern        = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	decimalPattern     = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
	dimensionSeparator = regexp.MustCompile(`\s*[xX×*]\s*`)
)

type requestForm struct {
	kind, po, name, dimensions, weight, cbm                  string
	quantity                                                 int64
	pickup, destination, date, supplier, requester, shipping string
}

func validDate(v string) bool {
	date, err := time.Parse(time.DateOnly, v)
	return err == nil && date.Year() > 0
}

func validText(v string, max int) bool {
	return utf8.ValidString(v) && !strings.ContainsRune(v, 0) && utf8.RuneCountInString(v) <= max
}

func parseRequest(form *multipart.Form) (requestForm, error) {
	var v requestForm
	fields := url.Values(form.Value)
	for name, values := range form.Value {
		if len(values) != 1 || !validText(values[0], 1000) {
			return v, invalid(name, "Isi kolom sekali dengan maksimal 1000 karakter.")
		}
	}
	for key, dest := range map[string]*string{
		"po_number": &v.po, "part_name": &v.name, "dimensi_part": &v.dimensions,
		"weight": &v.weight, "total_cbm": &v.cbm, "pickup_address": &v.pickup,
		"destination_address": &v.destination, "pickup_date": &v.date,
		"supplier_name": &v.supplier, "requester_name": &v.requester, "shipping_options": &v.shipping,
	} {
		*dest = strings.TrimSpace(fields.Get(key))
		if *dest == "" {
			return v, invalid(key, "Kolom ini wajib diisi.")
		}
	}
	v.kind = "Pickup"
	if fields.Has("request_type") {
		v.kind = fields.Get("request_type")
	}
	if v.kind != "Pickup" && v.kind != "Delivery" {
		return v, invalid("request_type", "Pilih Pickup atau Delivery.")
	}
	if v.shipping != "Air" && v.shipping != "Ocean" {
		return v, invalid("shipping_options", "Pilih Air atau Ocean.")
	}
	if !validDate(v.date) {
		return v, invalid("pickup_date", "Tanggal tidak valid.")
	}
	q := fields.Get("quantity")
	quantity, err := strconv.ParseInt(q, 10, 32)
	if err != nil || quantity < 1 || strconv.FormatInt(quantity, 10) != q {
		return v, invalid("quantity", "Masukkan jumlah bulat minimal 1.")
	}
	v.quantity = quantity
	for key, number := range map[string]*string{"weight": &v.weight, "total_cbm": &v.cbm} {
		*number = strings.ReplaceAll(*number, ",", ".")
		if len(*number) > 32 || !decimalPattern.MatchString(*number) {
			return v, invalid(key, "Masukkan angka desimal yang valid.")
		}
	}
	v.dimensions = dimensionSeparator.ReplaceAllString(strings.ReplaceAll(v.dimensions, ",", "."), "x")
	parts := strings.Split(v.dimensions, "x")
	if len(parts) != 3 || !decimalPattern.MatchString(parts[0]) || !decimalPattern.MatchString(parts[1]) || !decimalPattern.MatchString(parts[2]) {
		return v, invalid("dimensi_part", "Gunakan format 40 x 30 x 20.")
	}
	return v, nil
}

func checkDocuments(form *multipart.Form) ([]*multipart.FileHeader, error) {
	files := form.File["import_documents"]
	if len(form.File) != 1 || len(files) < 1 || len(files) > maxFiles {
		return nil, invalid("import_documents", "Pilih 1 sampai 10 dokumen impor.")
	}
	var sum int64
	for _, f := range files {
		f.Filename = strings.TrimSpace(path.Base(strings.ReplaceAll(f.Filename, "\\", "/")))
		if f.Filename == "" || f.Filename == "." || f.Filename == ".." || f.Filename == "/" ||
			!validText(f.Filename, 255) || strings.IndexFunc(f.Filename, unicode.IsControl) >= 0 || f.Size == 0 {
			return nil, invalid("import_documents", "Dokumen kosong atau nama berkas tidak valid.")
		}
		sum += f.Size
		if f.Size > maxFileBytes || sum > maxUploadBytes {
			return nil, failure(413, "PAYLOAD_TOO_LARGE", "Batas dokumen 10 MiB per berkas dan 25 MiB seluruhnya.")
		}
	}
	return files, nil
}

func (s *api) createRequest(w http.ResponseWriter, r *http.Request) error {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "multipart/form-data" {
		return failure(415, "UNSUPPORTED_MEDIA_TYPE", "Gunakan multipart/form-data.")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) || errors.Is(err, multipart.ErrMessageTooLarge) {
			return failure(413, "PAYLOAD_TOO_LARGE", "Ukuran permintaan melebihi batas.")
		}
		return failure(400, "INVALID_MULTIPART", "Formulir tidak dapat dibaca.")
	}
	defer r.MultipartForm.RemoveAll()
	v, err := parseRequest(r.MultipartForm)
	if err != nil {
		return err
	}
	files, err := checkDocuments(r.MultipartForm)
	if err != nil {
		return err
	}

	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id, number string
	err = tx.QueryRowContext(ctx, `INSERT INTO maka.pickup_requests
		(request_number, request_type, po_number, part_name, quantity, dimensi_part, weight, total_cbm,
		 pickup_address, destination_address, pickup_date, supplier_name, requester_name, shipping_options)
		VALUES ('REQ-' || left($1, 1) || nextval('maka.request_numbers'), $1, $2, $3, $4, $5, $6, $7,
		        $8, $9, $10, $11, $12, $13)
		RETURNING id, request_number`,
		v.kind, v.po, v.name, v.quantity, v.dimensions, v.weight, v.cbm,
		v.pickup, v.destination, v.date, v.supplier, v.requester, v.shipping).Scan(&id, &number)
	if err != nil {
		return err
	}
	for position, header := range files {
		file, err := header.Open()
		if err != nil {
			return err
		}
		content, err := io.ReadAll(file)
		file.Close()
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO maka.request_documents
			(request_id, position, filename, content) VALUES ($1, $2, $3, $4)`, id, position, header.Filename, content); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	w.Header().Set("Location", "/pickup-request/"+id)
	success(w, http.StatusCreated, "Permintaan berhasil dikirim.", map[string]string{"id": id, "request_number": number})
	return nil
}

func (s *api) requestDetail(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		return sql.ErrNoRows
	}
	var row json.RawMessage
	err := s.db.QueryRowContext(r.Context(), `
		SELECT to_jsonb(r) || jsonb_build_object('documents', (
			SELECT coalesce(jsonb_agg(jsonb_build_object('id', d.id, 'name', d.filename,
				'size', octet_length(d.content)) ORDER BY d.position), '[]')
			FROM maka.request_documents d WHERE d.request_id=r.id
		)) FROM maka.request_list r WHERE r.id=$1`, id).Scan(&row)
	if err != nil {
		return err
	}
	success(w, 200, "OK", []json.RawMessage{row})
	return nil
}

func (s *api) downloadDocument(w http.ResponseWriter, r *http.Request) error {
	id, doc := r.PathValue("id"), r.PathValue("document")
	if !uuidPattern.MatchString(id) || !uuidPattern.MatchString(doc) {
		return sql.ErrNoRows
	}
	var name string
	var content []byte
	err := s.db.QueryRowContext(r.Context(), `SELECT filename, content FROM maka.request_documents
		WHERE request_id=$1 AND id=$2`, id, doc).Scan(&name, &content)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	_, _ = w.Write(content)
	return nil
}
