package ias

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// DP reservasi: diterima = kewajiban, dipakai = memotong kewajiban saat nota, dikembalikan = kebalikan penerimaan, hangus = pendapatan
// lain (bukan penjualan). Tanpa akun khusus, DP tercatat di akun piutang dan jurnal tetap seimbang.
func TestReservationDepositJournal(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	const day, next = "2026-03-10", "2026-03-11"
	company := e.connect(t, "sk_uji")
	if err := e.svc.SaveSchedule(ctx, e.a, ScheduleInput{Active: true, RunTime: "07:30", StartDate: "2026-03-01"}); err != nil {
		t.Fatal(err)
	}
	dp, res, sh := uuid.New(), uuid.New(), uuid.New()
	e.exec(t, `INSERT INTO payment_methods (id, tenant_id, name, kind, is_system) VALUES ($1, $2, 'DP Reservasi', 'reservation', true)`, dp, e.a.TenantID)
	e.exec(t, `INSERT INTO cash_shifts (id, tenant_id, outlet_id, user_id, doc_no, opening_cash, opened_at) VALUES ($1, $2, $3, $4, 'SHF-DP', 0, now())`, sh, e.a.TenantID, e.a.OutletID, e.a.UserID)
	e.exec(t, `INSERT INTO fnb_reservations (id, tenant_id, outlet_id, name, guests, reserved_at, idempotency_key, request_hash) VALUES ($1, $2, $3, 'Uji', 2, now(), 'uji-dp-jurnal', '')`, res, e.a.TenantID, e.a.OutletID)
	move := func(at, kind, amount, after string, method, sale any) {
		t.Helper()
		e.exec(t, `INSERT INTO fnb_deposit_movements (tenant_id, outlet_id, reservation_id, kind, amount, balance_after, method, method_id, sale_id, shift_id, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, CASE WHEN $7::uuid IS NOT NULL THEN 'cash' END, $7, $8, $9, $10::timestamptz)`, e.a.TenantID, e.a.OutletID, res, kind, amount, after, method, sale, sh, at)
	}
	move(day+" 10:00+07", "RECEIVE", "100000", "100000", e.cash, nil)
	sale := e.sale(t, next+" 12:00+07", "completed", "60000", "0", "0", "0", "60000", "60000", "0", "0", "1", "0", "0", pay{dp, "reservation", "60000", "0", "store"})
	move(next+" 12:00+07", "USE", "-60000", "40000", nil, sale)
	move(next+" 12:01+07", "REFUND", "-15000", "25000", e.cash, nil)
	move(next+" 12:02+07", "FORFEIT", "-25000", "0", nil, nil)

	m := map[string]string{MapSalesRevenue: "4100", MapOtherIncome: "4200", MapReceivable: "1210", MapCOGS: "5100", MapInventory: "1310", methodKey(e.cash): "1110"}
	if err := e.svc.SaveMap(ctx, e.a, company, m); err != nil {
		t.Fatal(err)
	}
	dref := func(day string) string { return e.a.OutletID.String() + ":" + SourceReservationsDaily + ":" + day }
	e.sync(t, day, map[string]int{"created": 1})
	e.wantNet(t, dref(day), map[string]string{"1110": "100000", "1210": "-100000"})

	m[methodKey(dp)] = "2130"
	if err := e.svc.SaveMap(ctx, e.a, company, m); err != nil {
		t.Fatal(err)
	}
	e.sync(t, day, map[string]int{"updated": 1})
	e.wantNet(t, dref(day), map[string]string{"1110": "100000", "2130": "-100000"})
	e.sync(t, next, map[string]int{"created": 2})
	e.wantNet(t, e.ref(next), map[string]string{"2130": "60000", "4100": "-60000"})
	e.wantNet(t, dref(next), map[string]string{"2130": "40000", "1110": "-15000", "4200": "-25000"})
}
