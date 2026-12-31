package httpapi_test

import (
	"slices"
	"strings"
	"testing"
)

func TestSupplierDirectory(t *testing.T) {
	base := testServer(t) + "/warehouse"
	path := base + "/suppliers"
	type supplier struct{ Code, Name, Email, Phone, Address, Status, Version string }
	read := func() supplier {
		t.Helper()
		list := decode[struct{ Data []supplier }](t, call(t, "GET", path+"?view=directory", "", nil, 200))
		for _, s := range list.Data {
			if s.Code == "SUP-X" {
				return s
			}
		}
		t.Fatal("supplier not found")
		return supplier{}
	}
	data := `{"code":"sup-x","name":"PT Baru","email":"sales@example.com","phone":"021 555 0101","address":"Jakarta"}`
	post(t, path, strings.Replace(data, "sales@example.com", "bad", 1), 422)
	post(t, path, strings.Replace(data, "021 555 0101", "oops", 1), 422)
	post(t, path, data, 201)
	post(t, path, strings.Replace(data, "PT Baru", "PT Lain", 1), 409)
	s := read()
	if s.Name != "PT Baru" || s.Email != "sales@example.com" || s.Phone != "021 555 0101" || s.Address != "Jakarta" || s.Status != "Aktif" || s.Version == "" {
		t.Fatalf("unexpected supplier: %+v", s)
	}
	post(t, base+"/parts", `{"code":"SP-REL","name":"Part","supplier":"PT Baru"}`, 201)
	order := func(name string) string {
		return strings.Replace(orderBody(`[{"partCode":"SP-REL","quantity":1,"unitPrice":1}]`), "PT Astra Otoparts", name, 1)
	}
	po := decode[struct{ Data record }](t, post(t, base+"/orders", order(s.Name), 201)).Data
	update := func(status, version string, want int) {
		body := `{"name":"PT Ganti","email":"info@example.com","phone":"08123456789","status":"` + status + `","version":"` + version + `"}`
		call(t, "PUT", path+"/SUP-X", "application/json", []byte(body), want)
	}
	update("Invalid", s.Version, 422)
	update("Nonaktif", s.Version, 200)
	update("Aktif", s.Version, 409)
	next := read()
	if next.Status != "Nonaktif" || next.Name != "PT Ganti" || next.Address != s.Address || next.Version == s.Version || next.Email != "info@example.com" {
		t.Fatalf("bad update: %+v", next)
	}
	names := decode[struct{ Data []string }](t, call(t, "GET", path, "", nil, 200)).Data
	if slices.Contains(names, next.Name) {
		t.Fatal("inactive supplier offered")
	}
	post(t, base+"/orders", order(next.Name), 422)
	post(t, base+"/parts", `{"code":"SP-REL2","name":"Part","supplier":"PT Ganti"}`, 422)
	item := decode[struct{ Data record }](t, call(t, "GET", base+"/orders/"+po.Number, "", nil, 200)).Data
	parts := decode[struct{ Data []struct{ Supplier string } }](t, call(t, "GET", base+"/parts?search=SP-REL", "", nil, 200)).Data
	if item.Supplier != next.Name || len(parts) != 1 || parts[0].Supplier != next.Name {
		t.Fatal("supplier references were not updated")
	}
	update("Aktif", next.Version, 200)
	post(t, base+"/orders", order(next.Name), 201)
}
