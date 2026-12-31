package warehouse

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
)

// A Problem can be safely reported to the caller. SQL errors stay private.
type Problem struct {
	Field    string
	Message  string
	Conflict bool
}

func (p *Problem) Error() string { return p.Message }

func invalid(field, message string) *Problem {
	return &Problem{Field: field, Message: message}
}

type Line struct {
	PartCode        string  `json:"partCode"`
	Quantity        *int64  `json:"quantity"`
	UnitPrice       *int64  `json:"unitPrice"`
	OrderedQuantity int64   `json:"orderedQuantity"`
	Condition       string  `json:"condition"`
	Rack            string  `json:"rack"`
	Weight          float64 `json:"weight"`
	Remarks         string  `json:"remarks"`
}

type Values struct {
	Number        string `json:"number"`
	Date          string `json:"date"`
	Supplier      string `json:"supplier"`
	EstimatedDate string `json:"estimatedDate"`
	Warehouse     string `json:"warehouse"`
	Method        string `json:"method"`
	Reference     string `json:"reference"`
	DeliveryNote  string `json:"deliveryNote"`
	Destination   string `json:"destination"`
	Address       string `json:"address"`
	Courier       string `json:"courier"`
	Tracking      string `json:"tracking"`
	Notes         string `json:"notes"`
	Items         []Line `json:"items"`
}

func validDate(s string) bool {
	d, err := time.Parse(time.DateOnly, s)
	return err == nil && d.Year() > 0
}

func (v *Values) validate(kind string) error {
	if !validDate(v.Date) {
		return invalid("date", "Tanggal dokumen tidak valid.")
	}
	if len(v.Items) < 1 || len(v.Items) > 100 {
		return invalid("items", "Masukkan 1 sampai 100 item sparepart.")
	}
	for key, val := range map[string]*string{
		"supplier": &v.Supplier, "warehouse": &v.Warehouse, "method": &v.Method, "reference": &v.Reference,
		"deliveryNote": &v.DeliveryNote, "destination": &v.Destination, "address": &v.Address,
		"courier": &v.Courier, "tracking": &v.Tracking, "notes": &v.Notes,
	} {
		*val = strings.TrimSpace(*val)
		if utf8.RuneCountInString(*val) > 1000 || strings.ContainsRune(*val, 0) {
			return invalid(key, "Teks tidak valid atau lebih dari 1000 karakter.")
		}
	}
	if v.Number != "" {
		return invalid("number", "Nomor dibuat oleh server.")
	}
	if kind == "orders" {
		if v.Supplier == "" {
			return invalid("supplier", "Pilih supplier.")
		}
		if !validDate(v.EstimatedDate) || v.EstimatedDate < v.Date {
			return invalid("estimatedDate", "Estimasi tiba tidak boleh sebelum tanggal pesanan.")
		}
		if v.Warehouse == "" {
			return invalid("warehouse", "Isi gudang tujuan.")
		}
		if !slices.Contains([]string{"Air", "Ocean", "Darat"}, v.Method) {
			return invalid("method", "Metode pengiriman tidak valid.")
		}
	}
	var total int64
	for i := range v.Items {
		line := &v.Items[i]
		line.PartCode = strings.TrimSpace(line.PartCode)
		if line.PartCode == "" || len(line.PartCode) > 64 || strings.ContainsRune(line.PartCode, 0) {
			return invalid("items", "Pilih kode sparepart yang terdaftar.")
		}
		if line.Quantity == nil || *line.Quantity < 0 || (*line.Quantity == 0 && kind != "receiving") || *line.Quantity > 2147483647 {
			return invalid("items", "Jumlah sparepart tidak valid.")
		}
		if kind == "orders" {
			if line.UnitPrice == nil || *line.UnitPrice < 0 || *line.UnitPrice > (9007199254740991-total) / *line.Quantity {
				return invalid("items", "Harga satuan atau total pesanan tidak valid.")
			}
			total += *line.UnitPrice * *line.Quantity
			*line = Line{PartCode: line.PartCode, Quantity: line.Quantity, UnitPrice: line.UnitPrice}
		}
	}
	return nil
}

func createOrder(ctx context.Context, tx *sql.Tx, v Values) (string, error) {
	var number string
	err := tx.QueryRowContext(ctx, `
		INSERT INTO maka.documents(number,kind,document_date,status,supplier,estimated_date,warehouse,method,notes)
		SELECT 'PO-' || nextval('maka.po_numbers'),'orders',$1,'Menunggu',name,$3,$4,$5,$6
		FROM maka.suppliers WHERE name=$2 AND status='Aktif' RETURNING number`,
		v.Date, v.Supplier, v.EstimatedDate, v.Warehouse, v.Method, v.Notes).Scan(&number)
	if errors.Is(err, sql.ErrNoRows) {
		return "", invalid("supplier", "Pilih supplier yang aktif.")
	}
	return number, err
}

// Save all lines in one round trip and let the part foreign key reject unknown codes.
func insertLines(ctx context.Context, tx *sql.Tx, number string, lines []Line) error {
	body, err := json.Marshal(lines)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO maka.document_items
		(number,position,part_code,quantity,unit_price,ordered_quantity,condition,rack,weight,remarks)
		SELECT $1, position, item->>'partCode', (item->>'quantity')::int, coalesce((item->>'unitPrice')::bigint, 0),
		       (item->>'orderedQuantity')::bigint, item->>'condition', item->>'rack',
		       (item->>'weight')::numeric, item->>'remarks'
		FROM jsonb_array_elements($2::jsonb) WITH ORDINALITY AS parts(item,position)`, number, string(body))
	var pg *pq.Error
	if errors.As(err, &pg) && pg.Code == "23503" {
		return invalid("items", "Kode sparepart belum terdaftar.")
	}
	return err
}

func Create(ctx context.Context, db *sql.DB, kind string, values Values) (json.RawMessage, error) {
	if err := values.validate(kind); err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var number string
	switch kind {
	case "orders":
		number, err = createOrder(ctx, tx, values)
	case "receiving":
		number, err = createReceipt(ctx, tx, values)
	case "shipping":
		number, err = createShipment(ctx, tx, values)
	default:
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	if err := insertLines(ctx, tx, number, values.Items); err != nil {
		return nil, err
	}
	if kind == "shipping" {
		if err := reserveStock(ctx, tx, values.Items); err != nil {
			return nil, err
		}
	}
	var data json.RawMessage
	if err := tx.QueryRowContext(ctx, "SELECT row_to_json(d) FROM maka.warehouse_list d WHERE number=$1", number).Scan(&data); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return data, nil
}
