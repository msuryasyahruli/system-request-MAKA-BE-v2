package httpapi_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

type pickup struct {
	ID        string  `json:"id"`
	Number    string  `json:"request_number"`
	Type      string  `json:"request_type"`
	Status    string  `json:"shipment_status"`
	Quantity  int     `json:"quantity"`
	CBM       float64 `json:"total_cbm"`
	Names     string  `json:"import_documents"`
	Documents []struct {
		ID   string
		Name string
		Size int
	}
}

func sendRequest(t *testing.T, base string, fields map[string]string, files []string, want int) []byte {
	t.Helper()
	values := map[string]string{
		"po_number": "PO-123", "part_name": "Motor", "quantity": "4", "dimensi_part": "40x30x20",
		"weight": "2", "total_cbm": "0.024", "pickup_address": "Jl. Industri",
		"destination_address": "Bekasi", "pickup_date": "2026-12-29", "supplier_name": "Supplier",
		"requester_name": "Rina", "shipping_options": "Ocean",
	}
	for k, v := range fields {
		values[k] = v
	}
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	for k, v := range values {
		if err := form.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range files {
		file, err := form.CreateFormFile("import_documents", name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte("contents of " + name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	return call(t, "POST", base+"/pickup-request", form.FormDataContentType(), buf.Bytes(), want)
}

func TestPickupLifecycle(t *testing.T) {
	base := testServer(t)
	create := func() pickup {
		return decode[struct{ Data pickup }](t, sendRequest(t, base, map[string]string{"requester_name": "Rini%_S"}, []string{"invoice.pdf"}, 201)).Data
	}
	first, second := create(), create()
	if first.Number == second.Number || !strings.HasPrefix(first.Number, "REQ-P") {
		t.Fatal("expected distinct pickup numbers")
	}
	path := base + "/pickup-request/" + first.ID
	detail := decode[struct{ Data []pickup }](t, call(t, "GET", path, "", nil, 200)).Data[0]
	if detail.Type != "Pickup" || detail.Status != "Waiting" {
		t.Fatalf("invalid default: %+v", detail)
	}
	docPath := "/documents/" + detail.Documents[0].ID
	call(t, "GET", base+"/pickup-request/"+second.ID+docPath, "", nil, 404)
	type page struct {
		Data       []pickup
		Pagination pagination
	}
	filter := base + "/pickup-request?search=rini%25_s&limit=1"
	list := decode[page](t, call(t, "GET", filter+"&page=2", "", nil, 200))
	if list.Pagination != (pagination{2, 1, 2, 2}) || len(list.Data) != 1 || list.Data[0].ID != first.ID {
		t.Fatalf("bad page %+v", list)
	}
	call(t, "PUT", path, "application/json", []byte(`{"shipment_status":"unknown"}`), 422)
	call(t, "PUT", path, "application/json", []byte(`{"shipment_status":"Finished","quantity":999}`), 400)
	call(t, "PUT", path, "application/json", []byte(`{"shipment_status":"Finished"}`), 200)
	updated := decode[page](t, call(t, "GET", filter+"&status=Finished", "", nil, 200))
	if updated.Pagination.TotalData != 1 || updated.Data[0].Status != "Finished" || updated.Data[0].ID != first.ID {
		t.Fatalf("wrong filtered rows: %+v", updated)
	}
	removed := decode[struct{ Status, Message string }](t, call(t, "DELETE", path, "", nil, 200))
	if removed.Status != "success" || removed.Message == "" {
		t.Fatal("missing deletion feedback")
	}
	call(t, "GET", path, "", nil, 404)
	call(t, "GET", path+docPath, "", nil, 404)
	call(t, "DELETE", path, "", nil, 404)
	call(t, "GET", base+"/pickup-request/"+second.ID, "", nil, 200)
}

func TestDeliveryWithImportDocuments(t *testing.T) {
	base := testServer(t)
	files := []string{"packing list.pdf", "tagihan.xlsx"}
	created := decode[struct{ Data pickup }](t, sendRequest(t, base, map[string]string{"request_type": "Delivery"}, files, 201)).Data
	if created.ID == "" || !strings.HasPrefix(created.Number, "REQ-D") {
		t.Fatalf("missing receipt reference: %+v", created)
	}
	path := base + "/pickup-request/" + created.ID
	result := decode[struct{ Data []pickup }](t, call(t, "GET", path, "", nil, 200))
	if len(result.Data) != 1 {
		t.Fatalf("expected a single-item detail array: %+v", result)
	}
	item := result.Data[0]
	if item.ID != created.ID || item.Type != "Delivery" || item.Status != "Waiting" || item.Quantity != 4 || item.CBM != 0.024 ||
		item.Names != "packing list.pdf · tagihan.xlsx" || len(item.Documents) != 2 {
		t.Fatalf("unexpected delivery details: %+v", item)
	}
	for i, file := range item.Documents {
		want := "contents of " + files[i]
		if file.Name != files[i] || file.Size != len(want) {
			t.Fatalf("wrong document metadata: %+v", file)
		}
		res, err := http.Get(path + "/documents/" + file.ID)
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		_, err = buf.ReadFrom(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || buf.String() != want ||
			!strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment;") {
			t.Fatalf("download of %s did not match the upload", file.Name)
		}
	}
}
