package httpapi_test

import (
	"encoding/csv"
	"strings"
	"testing"
)

func TestOrderReportIncludesBothBoundaryDates(t *testing.T) {
	base := testServer(t) + "/warehouse"
	for _, day := range []string{"01", "02", "03", "04"} {
		body := orderBody(`[{"partCode":"SP-002","quantity":6,"unitPrice":1000}]`)
		post(t, base+"/orders", strings.Replace(body, "2026-12-12", "2026-11-"+day, 1), 201)
	}
	path := base + "/report?start=2026-11-02&end=2026-11-03"
	body := call(t, "GET", path+"&type=Dipesan", "", nil, 200)
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(body), "\uFEFF"))).ReadAll()
	if err != nil || len(rows) != 3 || rows[0][0] != "Kode PO" || rows[1][1] != "2026-11-02" ||
		rows[2][1] != "2026-11-03" || rows[2][3] != "Ban Tubeless" || rows[1][4] != "6" {
		t.Fatalf("unexpected report %q (%v)", body, err)
	}
	call(t, "GET", path+"&type=Diterima", "", nil, 204)
	call(t, "GET", path+"&type=Unknown", "", nil, 422)
	call(t, "GET", base+"/report?type=all&start=2026-12-15&end=2026-12-14", "", nil, 422)
}

func TestDashboardTracksPurchaseOrders(t *testing.T) {
	base := testServer(t) + "/warehouse"
	order := placeOrder(t, base, `[{"partCode":"SP-001","quantity":3,"unitPrice":45000},{"partCode":"SP-014","quantity":1,"unitPrice":85000}]`)
	type dashboard struct {
		Data []struct {
			Kode, Tanggal, Supplier, Sparepart, Unit, Status string
			Qty                                              int
		}
		Pagination pagination
		Summary    struct {
			Total, LowStock int
			Counts          map[string]int
		}
	}
	path := base + "/dashboard?party=PT+Astra+Otoparts&search=" + order.Number + "&sort=qty&direction=desc"
	view := decode[dashboard](t, call(t, "GET", path+"&status=Dipesan", "", nil, 200))
	if view.Pagination.TotalData != 1 || len(view.Data) != 1 || view.Data[0].Kode != order.Number ||
		view.Data[0].Qty != 4 || view.Data[0].Sparepart != "Filter Oli, Busi Iridium" ||
		view.Data[0].Tanggal != "2026-12-12" || view.Summary.LowStock < 1 || view.Summary.Counts["Dipesan"] < 1 {
		t.Fatalf("incorrect order summary: %+v", view)
	}
	call(t, "PATCH", base+"/orders/"+order.Number+"/status", "application/json", []byte(`{"status":"Diproses"}`), 200)
	after := decode[dashboard](t, call(t, "GET", path+"&status=Dikirim", "", nil, 200))
	if len(after.Data) != 1 || after.Data[0].Status != "Dikirim" || after.Summary.Total != view.Summary.Total ||
		after.Summary.Counts["Dikirim"] != view.Summary.Counts["Dikirim"]+1 ||
		after.Summary.Counts["Dipesan"] != view.Summary.Counts["Dipesan"]-1 {
		t.Fatalf("dashboard did not follow the change in PO status: %+v", after)
	}
}
