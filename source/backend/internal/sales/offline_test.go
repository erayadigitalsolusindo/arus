package sales

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"aciraba/internal/menuoption"
)

// Nota offline: stok boleh minus, created_at = waktu transaksi, penanda offline; kirim ulang tidak menggandakan.
func TestOfflineSaleKeepsOccurredAtAndAllowsNegativeStock(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	a := e.actor(e.tenant)
	it := e.item(t, "goods", "1000", "400", 1, false)
	at := time.Now().Add(-30 * time.Minute).UTC().Truncate(time.Second)
	req := Request{Lines: []LineIn{line(it, "3")}, Payments: []PaymentIn{pay("cash", "3000")}, Offline: true, OccurredAt: &at}

	s, _, err := e.svc.Create(ctx, a, "off-key-0001", req)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.stockOf(t, it); got != "-2" {
		t.Fatalf("stok: %s", got)
	}
	var off bool
	var created time.Time
	if err := e.admin.QueryRow(ctx, `SELECT offline, created_at FROM sales WHERE id = $1`, s.ID).Scan(&off, &created); err != nil {
		t.Fatal(err)
	}
	if !off || !created.Equal(at) {
		t.Fatalf("offline=%v created_at=%v want %v", off, created, at)
	}
	if _, rp, err := e.svc.Create(ctx, a, "off-key-0001", req); err != nil || !rp {
		t.Fatalf("replay: %v %v", rp, err)
	}
	// Nota online biasa tetap menolak stok kurang; waktu di luar rentang ditolak.
	if _, _, err := e.svc.Create(ctx, a, key(), Request{Lines: []LineIn{line(it, "1")}, Payments: []PaymentIn{pay("cash", "1000")}}); err == nil {
		t.Fatal("stok minus harus ditolak untuk nota online")
	}
	old := time.Now().Add(-30 * 24 * time.Hour)
	req.OccurredAt = &old
	_, _, err = e.svc.Create(ctx, a, key(), req)
	fieldErr(t, err, "occurred_at", "INVALID")
}

// Nota tunai offline di outlet restoran sudah dibayar tamu: biaya layanan tidak ditambahkan saat sinkron, jenis pesanannya tetap
// tersimpan, dan pilihan yang keburu ditandai habis tidak menggagalkannya.
func TestOfflineRestaurantSaleIsNotRejected(t *testing.T) {
	e, a, geprek, _ := serviceEnv(t)
	ctx := context.Background()
	var choice uuid.UUID
	if _, err := menuoption.NewService(e.app).Save(ctx, a, nil, menuoption.Input{Name: "Level Pedas", Min: 1, Max: 1,
		Choices: []menuoption.ChoiceInput{{Name: "Level 0", Price: "0", Active: true}}, ItemIDs: &[]uuid.UUID{geprek}}); err != nil {
		t.Fatal(err)
	}
	if err := e.admin.QueryRow(ctx, `SELECT id FROM option_choices WHERE tenant_id = $1`, e.tenant).Scan(&choice); err != nil {
		t.Fatal(err)
	}
	in := Request{ServiceType: "dine_in", Lines: []LineIn{{ItemID: geprek, Qty: "1", Options: []uuid.UUID{choice}}}}
	q, err := e.svc.Quote(ctx, a, in)
	if err != nil || q.ServiceCharge == "0.00" {
		t.Fatalf("online harus dikenai layanan: %v %+v", err, q)
	}
	e.exec(t, `UPDATE option_choices SET active = false WHERE id = $1`, choice)
	at := time.Now().Add(-time.Minute)
	in.Payments, in.Offline, in.OccurredAt = []PaymentIn{pay("cash", q.Subtotal)}, true, &at
	s, _, err := e.svc.Create(ctx, a, key(), in)
	if err != nil || s.ServiceCharge != "0.00" || s.Total != q.Subtotal || len(s.Lines[0].Options) != 1 {
		t.Fatalf("offline: %v %+v", err, s)
	}
	var service string
	if err := e.admin.QueryRow(ctx, `SELECT service_type FROM fnb_orders WHERE sale_id = $1`, s.ID).Scan(&service); err != nil || service != "dine_in" {
		t.Fatalf("jenis: %v %q", err, service)
	}
}
