package warehouse

import (
	"context"
	"database/sql"
	"strings"
)

func createShipment(ctx context.Context, tx *sql.Tx, v Values) (string, error) {
	if v.Destination == "" || v.Courier == "" || v.Address == "" {
		return "", invalid("destination", "Lengkapi tujuan, alamat, dan kurir pengiriman.")
	}
	for i, item := range v.Items {
		if item.Weight < 0.01 {
			return "", invalid("items", "Berat setiap baris minimal 0,01 kg.")
		}
		if len(item.Remarks) > 1000 || strings.ContainsRune(item.Remarks, 0) {
			return "", invalid("items", "Keterangan item tidak valid.")
		}
		v.Items[i] = Line{PartCode: item.PartCode, Quantity: item.Quantity, Weight: item.Weight, Remarks: strings.TrimSpace(item.Remarks)}
	}
	var number string
	err := tx.QueryRowContext(ctx, `INSERT INTO maka.documents
		(number,kind,document_date,status,destination,address,courier,tracking,notes)
		VALUES('DO-' || nextval('maka.do_numbers'),'shipping',$1,'Siap Kirim',$2,$3,$4,$5,$6)
		RETURNING number`, v.Date, v.Destination, v.Address, v.Courier, v.Tracking, v.Notes).Scan(&number)
	return number, err
}

func reserveStock(ctx context.Context, tx *sql.Tx, items []Line) error {
	changes := make(map[string]int64)
	for _, item := range items {
		changes[item.PartCode] -= *item.Quantity
	}
	return adjustStock(ctx, tx, changes)
}
