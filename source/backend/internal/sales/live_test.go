package sales

import (
	"context"
	"strings"
	"testing"
	"time"

	"aciraba/internal/live"
)

// Ringkasan "Penjualan Langsung" hari ini: omzet, retur, jam, nota terbaru; nota batal tidak dihitung.
func TestLiveTodaySummary(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	it := e.item(t, "goods", "1000", "400", 50, false)
	a := e.actor(e.tenant)
	svc := live.NewService(e.app)

	empty, err := svc.Today(ctx, a)
	if err != nil || empty.Sales.Count != 0 || empty.Sales.Total != "0.00" || len(empty.Hours) != 24 || len(empty.Recent) != 0 {
		t.Fatalf("hari kosong: %+v %v", empty, err)
	}

	s1, _, err := e.svc.Create(ctx, a, key(), Request{Lines: []LineIn{line(it, "2")}, Payments: []PaymentIn{pay("cash", "2000")}})
	if err != nil {
		t.Fatal(err)
	}
	b, c, d := e.item(t, "goods", "1000", "400", 50, false), e.item(t, "goods", "1000", "400", 50, false), e.item(t, "goods", "1000", "400", 50, false)
	s2, _, err := e.svc.Create(ctx, a, key(), Request{Lines: []LineIn{line(it, "1"), line(b, "1"), line(c, "0.5"), line(d, "0.5")}, Payments: []PaymentIn{pay("cash", "3000")}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.Today(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if got.Sales.Count != 2 || got.Sales.Total != "5000.00" || got.Average != "2500.00" || got.Net != "5000.00" {
		t.Fatalf("ringkasan: %+v", got)
	}
	if len(got.Recent) != 2 || got.Recent[0].DocNo != s2.DocNo || got.Recent[0].Cashier != "Kasir Uji" || got.Recent[0].LineCount != 4 {
		t.Fatalf("terbaru: %+v", got.Recent)
	}
	if r := got.Recent[0]; r.Method != "Tunai" || len(r.Items) != 4 || r.Items[0].Qty != "1" || r.Items[3].Qty != "0.5" || !strings.HasPrefix(r.Items[0].Name, "Barang ") {
		t.Fatalf("isi struk: %+v", r)
	}
	// Terlaris dipakai ulang sebentar (hitungan saat hari masih kosong); service baru = tanpa simpanan.
	if len(got.TopItems) != 0 || !got.TopItemsAt.Before(got.AsOf) {
		t.Fatalf("terlaris harus dari simpanan: %+v %v", got.TopItems, got.TopItemsAt)
	}
	now, err := live.NewService(e.app).Today(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(now.TopItems) != 4 || now.TopItems[0].Qty != "3" || now.TopItems[0].Unit != "Pcs" || now.TopItems[1].Qty != "1" || !now.TopItemsAt.Equal(now.AsOf) {
		t.Fatalf("terlaris: %+v", now.TopItems)
	}
	if len(now.Methods) != 1 || now.Methods[0] != (live.MethodTotal{Name: "Tunai", Total: "5000.00"}) || now.Receivable != "0.00" {
		t.Fatalf("metode: %+v %s", now.Methods, now.Receivable)
	}
	// Tenant lain tidak melihat apa pun, walau service (dan simpanannya) sama.
	o := a
	o.TenantID = e.other
	if x, err := svc.Today(ctx, o); err == nil {
		t.Fatalf("outlet tenant lain terbaca: %+v", x)
	}
	loc, err := time.LoadLocation(got.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	h := time.Now().In(loc).Hour()
	if got.Hours[h].Count < 1 { // tepi pergantian jam: boleh jatuh di jam sebelumnya
		n := 0
		for _, x := range got.Hours {
			n += x.Count
		}
		if n != 2 {
			t.Fatalf("jam: %+v", got.Hours)
		}
	}

	// Batal nota → tidak masuk omzet; kasir/outlet lain tidak bocor.
	e.exec(t, `UPDATE sales SET status = 'void', void_reason = 'uji', voided_at = now(), voided_by = $2 WHERE id = $1`, s1.ID, e.user)
	got, err = svc.Today(ctx, a)
	if err != nil || got.Sales.Count != 1 || got.Sales.Total != "3000.00" {
		t.Fatalf("setelah batal: %+v %v", got, err)
	}
}
