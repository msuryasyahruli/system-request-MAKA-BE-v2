package warehouse

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"strings"
)

// An order can have several discrepancy reports but only one accepted receipt.
// Lock the order before checking status to serialize competing receipts.
func createReceipt(ctx context.Context, tx *sql.Tx, v Values) (string, error) {
	if v.Reference == "" || v.DeliveryNote == "" || v.Warehouse == "" || v.Supplier == "" {
		return "", invalid("reference", "Lengkapi referensi PO, supplier, gudang dan surat jalan.")
	}
	var status, supplier, location, ordered string
	err := tx.QueryRowContext(ctx, `SELECT status, supplier, warehouse, to_char(document_date,'YYYY-MM-DD')
		FROM maka.documents WHERE kind='orders' AND number=$1 FOR UPDATE`, v.Reference).
		Scan(&status, &supplier, &location, &ordered)
	if errors.Is(err, sql.ErrNoRows) {
		return "", invalid("reference", "Nomor PO tidak ditemukan.")
	}
	if err != nil {
		return "", err
	}
	if status == "Selesai" || status == "Dibatalkan" {
		return "", &Problem{Conflict: true, Message: "PO sudah selesai atau dibatalkan."}
	}
	if v.Supplier != supplier || v.Warehouse != location {
		return "", invalid("reference", "Supplier dan gudang harus sesuai dengan PO.")
	}
	if v.Date < ordered {
		return "", invalid("date", "Penerimaan tidak boleh sebelum tanggal PO.")
	}

	var expected map[string]int64
	var data []byte
	err = tx.QueryRowContext(ctx, `SELECT json_object_agg(part_code, qty)
		FROM (SELECT part_code, sum(quantity) AS qty FROM maka.document_items WHERE number=$1 GROUP BY part_code) totals`,
		v.Reference).Scan(&data)
	if err != nil {
		return "", err
	}
	if err = json.Unmarshal(data, &expected); err != nil {
		return "", err
	}

	received := make(map[string]int64)
	good := true
	for i, item := range v.Items {
		condition, rack := strings.TrimSpace(item.Condition), strings.TrimSpace(item.Rack)
		if rack == "" || condition == "" || len(rack) > 200 || len(condition) > 200 || strings.ContainsRune(rack+condition, 0) {
			return "", invalid("items", "Isi kondisi dan lokasi rak setiap item.")
		}
		if expected[item.PartCode] == 0 {
			return "", invalid("items", "Sparepart tidak terdaftar pada PO.")
		}
		good = good && strings.EqualFold(condition, "Baik")
		received[item.PartCode] += *item.Quantity
		v.Items[i] = Line{PartCode: item.PartCode, Quantity: item.Quantity,
			OrderedQuantity: expected[item.PartCode], Condition: condition, Rack: rack}
	}
	status = "Tidak Sesuai"
	if good && maps.Equal(expected, received) {
		status = "Diterima"
		if err := adjustStock(ctx, tx, received); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE maka.documents SET status='Selesai' WHERE number=$1", v.Reference); err != nil {
			return "", err
		}
	}

	var number string
	err = tx.QueryRowContext(ctx, `INSERT INTO maka.documents
		(number,kind,document_date,status,supplier,reference,warehouse,delivery_note,notes)
		VALUES('GR-' || nextval('maka.gr_numbers'),'receiving',$1,$2,$3,$4,$5,$6,$7) RETURNING number`,
		v.Date, status, supplier, v.Reference, v.Warehouse, v.DeliveryNote, v.Notes).Scan(&number)
	return number, err
}

// Apply one change per part in code order to avoid deadlocks on overlapping
// documents. A partial update is always rolled back by the caller.
func adjustStock(ctx context.Context, tx *sql.Tx, changes map[string]int64) error {
	payload, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		WITH locked AS MATERIALIZED (
			SELECT p.code, item.value::bigint AS delta
			FROM maka.parts p JOIN jsonb_each_text($1::jsonb) item ON item.key=p.code
			ORDER BY p.code FOR NO KEY UPDATE OF p
		)
		UPDATE maka.parts p SET stock = p.stock + locked.delta
		FROM locked WHERE p.code=locked.code AND p.stock + locked.delta BETWEEN 0 AND 9007199254740991`, string(payload))
	if err != nil {
		return err
	}
	updated, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if int(updated) != len(changes) {
		return &Problem{Conflict: true, Message: "Stok tidak mencukupi atau melebihi batas. Periksa kembali jumlah barang."}
	}
	return nil
}
