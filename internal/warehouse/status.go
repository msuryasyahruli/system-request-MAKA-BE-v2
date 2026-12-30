package warehouse

import (
	"context"
	"database/sql"
	"slices"
)

// Accepted receipts are the only way to complete a purchase order.
var transitions = map[string]map[string][]string{
	"orders": {
		"Menunggu": {"Diproses", "Dibatalkan"},
		"Diproses": {"Dibatalkan"},
	},
	"shipping": {
		"Siap Kirim": {"Perjalanan", "Tertunda"},
		"Perjalanan": {"Terkirim", "Tertunda"},
		"Tertunda":   {"Perjalanan"},
	},
}

func NextStatuses(kind, status string) []string {
	return transitions[kind][status]
}

func UpdateStatus(ctx context.Context, db *sql.DB, kind, number, next string) error {
	options, ok := transitions[kind]
	if !ok {
		return sql.ErrNoRows
	}
	allowed := false
	for _, statuses := range options {
		if slices.Contains(statuses, next) {
			allowed = true
			break
		}
	}
	if !allowed {
		return invalid("status", "Status tujuan tidak valid untuk dokumen ini.")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current string
	err = tx.QueryRowContext(ctx, `SELECT status FROM maka.documents WHERE kind=$1 AND number=$2 FOR UPDATE`, kind, number).Scan(&current)
	if err != nil {
		return err
	}
	if !slices.Contains(options[current], next) {
		return &Problem{Conflict: true, Message: "Perubahan status tidak diizinkan. Periksa status dokumen terbaru."}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE maka.documents SET status=$1 WHERE number=$2", next, number); err != nil {
		return err
	}
	return tx.Commit()
}
