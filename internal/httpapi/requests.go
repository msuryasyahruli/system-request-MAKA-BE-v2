package httpapi

import (
	"database/sql"
	"net/http"
	"slices"
	"strings"
)

var shipmentStatuses = []string{"Waiting", "On process", "On delivery", "Has arrived", "Finished"}

func (s *api) updateRequest(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		return sql.ErrNoRows
	}
	var input struct {
		Status string `json:"shipment_status"`
	}
	if err := readJSON(w, r, &input); err != nil {
		return err
	}
	if !slices.Contains(shipmentStatuses, input.Status) {
		return invalid("shipment_status", "Status pengiriman tidak valid.")
	}
	err := s.db.QueryRowContext(r.Context(),
		"UPDATE maka.pickup_requests SET shipment_status=$1 WHERE id=$2 RETURNING id", input.Status, id).Scan(&id)
	if err != nil {
		return err
	}
	success(w, 200, "Status diperbarui.", nil)
	return nil
}

func (s *api) deleteRequest(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		return sql.ErrNoRows
	}
	err := s.db.QueryRowContext(r.Context(), "DELETE FROM maka.pickup_requests WHERE id=$1 RETURNING id", id).Scan(&id)
	if err != nil {
		return err
	}
	success(w, 200, "Permintaan dihapus.", nil)
	return nil
}

func (s *api) listRequests(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	p, order, err := listOptions(q, map[string]string{
		"request": "request_number", "type": "request_type", "po": "po_number",
		"part": "part_name", "quantity": "quantity", "supplier": "supplier_name",
		"requester": "requester_name", "date": "pickup_date", "status": "shipment_status",
	}, "request_date DESC, id DESC")
	if err != nil {
		return err
	}
	status := q.Get("status")
	if status != "" && !slices.Contains(shipmentStatuses, status) {
		return invalid("status", "Status pengiriman tidak valid.")
	}
	res, err := s.page(r.Context(), p, `SELECT * FROM maka.request_list
		WHERE ($1 = '' OR strpos(lower(concat_ws(' ', request_number, po_number, requester_name, part_name, supplier_name)), lower($1)) > 0)
		AND ($2 = '' OR shipment_status = $2)`, order, strings.TrimSpace(q.Get("search")), status)
	if err != nil {
		return err
	}
	jsonResponse(w, 200, res)
	return nil
}
