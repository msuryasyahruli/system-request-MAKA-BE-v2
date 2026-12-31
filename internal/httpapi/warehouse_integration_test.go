package httpapi_test

import (
	"encoding/csv"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func post(t *testing.T, path string, body string, want int) []byte {
	t.Helper()
	return call(t, "POST", path, "application/json", []byte(body), want)
}

func stock(t *testing.T, base, code string) int {
	t.Helper()
	body := call(t, "GET", base+"/parts?search="+url.QueryEscape(code), "", nil, 200)
	parts := decode[struct {
		Data []struct {
			Code  string
			Stock int
		}
	}](t, body).Data
	if len(parts) != 1 || parts[0].Code != code {
		t.Fatalf("expected one part %s: %+v", code, parts)
	}
	return parts[0].Stock
}

type record struct {
	Kind, Number, Status, Date, Supplier, Reference, Tracking string
	Quantity, Total                                           int
	Values                                                    struct {
		EstimatedDate, Warehouse, Notes, Method, DeliveryNote, Address string
		Items                                                          []struct {
			PartCode, Name, Condition, Rack      string
			UnitPrice, Quantity, OrderedQuantity int
		}
	}
}

type recordPage struct {
	Data       []record
	Pagination pagination
	Summary    struct {
		Total    int
		Counts   map[string]int
		Partners []string
	}
}

func orderBody(items string) string {
	return `{"date":"2026-12-12","supplier":"PT Astra Otoparts","warehouse":"Gudang Utama",
	"estimatedDate":"2026-12-18","method":"Darat","notes":"Urgent","items":` + items + `}`
}

func placeOrder(t *testing.T, base, items string) record {
	t.Helper()
	return decode[struct{ Data record }](t, post(t, base+"/orders", orderBody(items), 201)).Data
}

func TestWarehousePurchaseOrder(t *testing.T) {
	base := testServer(t) + "/warehouse"
	orders := base + "/orders"
	post(t, orders, orderBody(`[{"partCode":"MISSING","quantity":1,"unitPrice":1}]`), 422)
	post(t, orders, orderBody(`[{"partCode":"SP-001","quantity":0,"unitPrice":1}]`), 422)
	order := placeOrder(t, base, `[{"partCode":"SP-001","quantity":2,"unitPrice":45000},{"partCode":"SP-014","quantity":3,"unitPrice":85000}]`)
	if len(order.Number) < 4 || order.Number[:3] != "PO-" || order.Status != "Menunggu" || order.Quantity != 5 || order.Total != 345000 {
		t.Fatalf("unexpected order: %+v", order)
	}
	item := decode[struct{ Data record }](t, call(t, "GET", orders+"/"+order.Number, "", nil, 200)).Data
	if item.Kind != "orders" || item.Supplier != "PT Astra Otoparts" || item.Date != "2026-12-12" ||
		item.Values.EstimatedDate != "2026-12-18" || item.Values.Warehouse != "Gudang Utama" ||
		item.Values.Method != "Darat" || item.Values.Notes != "Urgent" || len(item.Values.Items) != 2 ||
		item.Values.Items[0].Name != "Filter Oli" || item.Values.Items[1].UnitPrice != 85000 {
		t.Fatalf("bad order details: %+v", item)
	}
	path := orders + "?search=" + order.Number + "&party=PT+Astra+Otoparts&status=Menunggu&limit=25&sort=total&direction=desc"
	page := decode[recordPage](t, call(t, "GET", path, "", nil, 200))
	if page.Pagination.TotalData != 1 || len(page.Data) != 1 || page.Data[0].Total != 345000 ||
		page.Summary.Counts["Menunggu"] < 1 || !slices.Contains(page.Summary.Partners, "PT Astra Otoparts") {
		t.Fatalf("bad list: %+v", page)
	}
}

func TestReceivingUsesTheOrderAndBooksStockOnce(t *testing.T) {
	base := testServer(t) + "/warehouse"
	initial := stock(t, base, "SP-009")
	order := placeOrder(t, base, `[{"partCode":"SP-009","quantity":4,"unitPrice":1000},{"partCode":"SP-009","quantity":6,"unitPrice":1000}]`)
	type reference struct {
		Number, Supplier string
		Items            []struct {
			PartCode string
			Quantity int
		}
	}
	pending := func() []reference {
		return decode[struct{ Data []reference }](t, call(t, "GET", base+"/receivable-orders", "", nil, 200)).Data
	}
	isOrder := func(r reference) bool { return r.Number == order.Number }
	refs := pending()
	i := slices.IndexFunc(refs, isOrder)
	if i < 0 || refs[i].Supplier != order.Supplier || len(refs[i].Items) != 1 || refs[i].Items[0].Quantity != 10 {
		t.Fatalf("incorrect receipt options: %+v", refs)
	}
	body := func(qty, condition, supplier string) string {
		return `{"date":"2026-12-19","warehouse":"Gudang Utama","supplier":"` + supplier + `","reference":"` + order.Number + `",
			"deliveryNote":"SJ-111","items":[{"partCode":"SP-009","orderedQuantity":` + qty + `,"quantity":` + qty + `,"condition":"` + condition + `","rack":"AB1"}]}`
	}
	post(t, base+"/receiving", body("10", "Baik", "Wrong supplier"), 422)
	for _, data := range []string{body("8", "Baik", order.Supplier), body("10", "Rusak 2", order.Supplier)} {
		row := decode[struct{ Data record }](t, post(t, base+"/receiving", data, 201)).Data
		if row.Status != "Tidak Sesuai" || row.Reference != order.Number || stock(t, base, "SP-009") != initial {
			t.Fatalf("discrepancy incorrectly booked: %+v", row)
		}
	}
	good := body("10", "Baik", order.Supplier)
	row := decode[struct{ Data record }](t, post(t, base+"/receiving", good, 201)).Data
	if row.Status != "Diterima" || row.Quantity != 10 || row.Reference != order.Number {
		t.Fatalf("wrong receipt: %+v", row)
	}
	detail := decode[struct{ Data record }](t, call(t, "GET", base+"/receiving/"+row.Number, "", nil, 200)).Data
	if detail.Values.DeliveryNote != "SJ-111" || detail.Values.Items[0].OrderedQuantity != 10 || detail.Values.Items[0].Rack != "AB1" {
		t.Fatalf("bad details: %+v", detail)
	}
	post(t, base+"/receiving", good, 409)
	po := decode[struct{ Data record }](t, call(t, "GET", base+"/orders/"+order.Number, "", nil, 200)).Data
	if stock(t, base, "SP-009") != initial+10 || po.Status != "Selesai" || slices.ContainsFunc(pending(), isOrder) {
		t.Fatal("accepted receipt must close PO and book stock once")
	}
}

func shipmentBody(items string) string {
	return `{"date":"2026-12-20","destination":"Cabang Bandung","courier":"JNE Cargo","address":"Jl. Industri","tracking":"TEST-DO","items":` + items + `}`
}

func TestShippingReservesStockAtomically(t *testing.T) {
	base := testServer(t) + "/warehouse"
	path := base + "/shipping"
	post(t, base+"/parts", `{"code":"SP-RACE","supplier":"PT Astra Otoparts","name":"Test item","stock":10,"price":500}`, 201)
	initial := stock(t, base, "SP-002")
	post(t, path, shipmentBody(`[{"partCode":"SP-002","quantity":1,"weight":1},{"partCode":"SP-RACE","quantity":7,"weight":1},{"partCode":"SP-RACE","quantity":4,"weight":1}]`), 409)
	if stock(t, base, "SP-002") != initial || stock(t, base, "SP-RACE") != 10 {
		t.Fatal("stock changed despite rejected shipment")
	}
	post(t, path, shipmentBody(`[{"partCode":"SP-002","quantity":1,"weight":0}]`), 422)

	body := shipmentBody(`[{"partCode":"SP-RACE","quantity":2,"weight":0.5},{"partCode":"SP-RACE","quantity":5,"weight":1}]`)
	codes := make(chan int, 2)
	start := make(chan struct{})
	for i := 0; i < 2; i++ {
		go func() {
			<-start
			resp, err := http.Post(path, "application/json", strings.NewReader(body))
			if err != nil {
				codes <- 0
				return
			}
			resp.Body.Close()
			codes <- resp.StatusCode
		}()
	}
	close(start)
	got := []int{<-codes, <-codes}
	slices.Sort(got)
	if !slices.Equal(got, []int{201, 409}) || stock(t, base, "SP-RACE") != 3 {
		t.Fatalf("expected exactly one successful reservation: %v", got)
	}
	page := decode[recordPage](t, call(t, "GET", path+"?search=TEST-DO&status=Siap+Kirim", "", nil, 200))
	if len(page.Data) != 1 || page.Data[0].Quantity != 7 || page.Data[0].Tracking != "TEST-DO" {
		t.Fatalf("bad shipments: %+v", page)
	}
	row := decode[struct{ Data record }](t, call(t, "GET", path+"/"+page.Data[0].Number, "", nil, 200)).Data
	if row.Values.Address != "Jl. Industri" || len(row.Values.Items) != 2 {
		t.Fatalf("wrong shipment: %+v", row)
	}
}

func TestDocumentStatusTransitions(t *testing.T) {
	base := testServer(t) + "/warehouse"
	status := func(path, next string, want int) {
		t.Helper()
		call(t, "PATCH", path+"/status", "application/json", []byte(`{"status":"`+next+`"}`), want)
	}
	order := placeOrder(t, base, `[{"partCode":"SP-003","quantity":2,"unitPrice":68000}]`)
	po := base + "/orders/" + order.Number
	status(po, "Selesai", 422)
	status(po, "Diproses", 200)
	status(po, "Dibatalkan", 200)
	status(po, "Diproses", 409)
	post(t, base+"/receiving", `{"reference":"`+order.Number+`","date":"2026-12-14","warehouse":"Gudang Utama","supplier":"PT Astra Otoparts",
		"deliveryNote":"SJ-ABC","items":[{"partCode":"SP-003","quantity":2,"rack":"X1","condition":"Baik"}]}`, 409)
	initial := stock(t, base, "SP-003")
	ship := decode[struct{ Data record }](t, post(t, base+"/shipping", strings.Replace(shipmentBody(`[{"partCode":"SP-003","quantity":2,"weight":1}]`), "TEST-DO", "TEST-STATUS", 1), 201)).Data
	path := base + "/shipping/" + ship.Number
	status(path, "Terkirim", 409)
	status(path, "Tertunda", 200)
	status(path, "Perjalanan", 200)
	status(path, "Terkirim", 200)
	status(path, "Perjalanan", 409)
	detail := decode[struct{ Data record }](t, call(t, "GET", path, "", nil, 200)).Data
	if detail.Status != "Terkirim" || stock(t, base, "SP-003") != initial-2 {
		t.Fatal("status must not reserve stock twice")
	}
}

func TestFilteredWarehouseCSV(t *testing.T) {
	base := testServer(t) + "/warehouse"
	for _, dest := range []string{"=FORMULA", "Other destination"} {
		body := shipmentBody(`[{"partCode":"SP-004","quantity":1,"weight":0.5}]`)
		body = strings.Replace(body, "Cabang Bandung", dest, 1)
		body = strings.Replace(body, "TEST-DO", "CSV-TRACK", 1)
		post(t, base+"/shipping", body, 201)
	}
	path := base + "/shipping/export?search=csv-track&party=%3DFORMULA&status=Siap+Kirim"
	body := call(t, "GET", path, "", nil, 200)
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(body), "\uFEFF"))).ReadAll()
	if err != nil || len(rows) != 2 || rows[0][0] != "No. Kirim" || rows[1][2] != "'=FORMULA" ||
		rows[1][4] != "CSV-TRACK" || rows[1][5] != "Siap Kirim" {
		t.Fatalf("unexpected export: %q (%v)", body, err)
	}
	call(t, "GET", base+"/shipping/export?search=never-present", "", nil, 204)
}

func TestDocumentRequiresExplicitNumbersEvenWhenZeroIsValid(t *testing.T) {
	base := testServer(t) + "/warehouse"
	post(t, base+"/orders", orderBody(`[{"partCode":"SP-001","quantity":1}]`), 422)
	post(t, base+"/orders", orderBody(`[{"partCode":"SP-001","quantity":1,"unitPrice":null}]`), 422)
	order := placeOrder(t, base, `[{"partCode":"SP-001","quantity":1,"unitPrice":0}]`)
	body := `{"date":"2026-12-13","supplier":"PT Astra Otoparts","warehouse":"Gudang Utama",
		"deliveryNote":"SJ-ZERO","reference":"` + order.Number + `",
		"items":[{"partCode":"SP-001","condition":"Baik","rack":"A-1","quantity":null}]}`
	post(t, base+"/receiving", body, 422)
	post(t, base+"/receiving", strings.Replace(body, "null", "0", 1), 201)
}

func TestWarehouseCatalog(t *testing.T) {
	base := testServer(t) + "/warehouse"
	part := `{"code":"SP-TEST","name":"Bearing 6204","supplier":"PT Test Lokal","stock":3,"price":35000,"minStock":5}`
	post(t, base+"/parts", part, 422)
	post(t, base+"/suppliers", `{"name":"PT Test Lokal"}`, 201)
	list := decode[struct{ Data []string }](t, call(t, "GET", base+"/suppliers", "", nil, 200))
	if !slices.Contains(list.Data, "PT Test Lokal") {
		t.Fatalf("missing supplier: %+v", list)
	}
	post(t, base+"/parts", part, 201)
	post(t, base+"/parts", part, 409)
	if got := stock(t, base, "SP-TEST"); got != 3 {
		t.Fatalf("initial stock %d, want 3", got)
	}
	body := call(t, "GET", base+"/parts?lowStock=true&search=bearing+6204", "", nil, 200)
	parts := decode[struct {
		Data []struct {
			Code, Name, Supplier string
			Price, MinStock      int
		}
	}](t, body).Data
	if len(parts) != 1 || parts[0].Code != "SP-TEST" || parts[0].Name != "Bearing 6204" || parts[0].Price != 35000 ||
		parts[0].MinStock != 5 || parts[0].Supplier != "PT Test Lokal" {
		t.Fatalf("bad catalog: %+v", parts)
	}
}

func TestCatalogEdit(t *testing.T) {
	base := testServer(t) + "/warehouse"
	post(t, base+"/suppliers", `{"name":"Supplier A"}`, 201)
	post(t, base+"/suppliers", `{"name":"Supplier B"}`, 201)
	post(t, base+"/parts", `{"code":"SP-EDIT","name":"Filter","supplier":"Supplier A","category":"Filter","price":750,"minStock":7,"stock":12}`, 201)
	type part struct {
		Name, Supplier, Category, Version string
		Stock, Price, MinStock            int
	}
	read := func() part {
		body := call(t, "GET", base+"/parts?search=SP-EDIT", "", nil, 200)
		return decode[struct{ Data []part }](t, body).Data[0]
	}
	before := read()
	if before.Version == "" || before.Category != "Filter" {
		t.Fatalf("missing category or version: %+v", before)
	}
	update := func(fields string, want int) {
		call(t, "PUT", base+"/parts/SP-EDIT", "application/json", []byte(`{"version":"`+before.Version+`","name":"Busi","category":"Pengapian",`+fields+`}`), want)
	}
	update(`"supplier":"Supplier B"`, 422)
	update(`"supplier":"Supplier B","stock":-1`, 422)
	update(`"supplier":"Unknown","stock":4`, 422)
	update(`"supplier":"Supplier B","stock":0`, 200)
	update(`"supplier":"Supplier A","stock":12`, 409)
	after := read()
	if after.Stock != 0 || after.Category != "Pengapian" || after.Name != "Busi" || after.Supplier != "Supplier B" || after.Price != 750 || after.MinStock != 7 || after.Version == before.Version {
		t.Fatalf("unexpected part after edit: %+v", after)
	}
}
