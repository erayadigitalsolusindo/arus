package payable

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"aciraba/internal/authz"
	"aciraba/internal/platform/testdb"
)

type fixture struct {
	testdb.Env
	svc      *Service
	tn       testdb.Tenant
	a        authz.Actor
	supplier uuid.UUID
}

func setup(t *testing.T) *fixture {
	e := testdb.Open(t)
	f := &fixture{Env: e, svc: NewService(e.App), tn: e.NewTenant(t), supplier: uuid.New()}
	f.a = authz.Actor{TenantID: f.tn.ID, UserID: f.tn.User, OutletID: f.tn.Outlet, Outlets: map[uuid.UUID]bool{f.tn.Outlet: true}}
	e.Exec(t, `INSERT INTO suppliers (id, tenant_id, name) VALUES ($1, $2, 'Pemasok')`, f.supplier, f.tn.ID)
	return f
}

// debt menanam satu nota pembelian kredit beserta hutangnya di outlet itu.
func (f *fixture) debt(t *testing.T, outlet uuid.UUID, amount int) uuid.UUID {
	t.Helper()
	pid, pb := uuid.New(), uuid.New()
	f.Exec(t, `INSERT INTO purchases (id, tenant_id, outlet_id, doc_no, idempotency_key, request_hash, supplier_id, supplier_invoice_no, purchase_date, payment_type, subtotal, total)
		VALUES ($1, $2, $3, $4, $5, 'h', $6, $4, '2026-01-01', 'credit', $7, $7)`, pid, f.tn.ID, outlet, "PB-"+pid.String()[:8], "uji-"+pid.String(), f.supplier, amount)
	f.Exec(t, `INSERT INTO payables (id, tenant_id, outlet_id, supplier_id, purchase_id, amount) VALUES ($1, $2, $3, $4, $5, $6)`, pb, f.tn.ID, outlet, f.supplier, pid, amount)
	return pb
}

func (f *fixture) paid(t *testing.T, id uuid.UUID) string {
	t.Helper()
	return f.Num(t, `SELECT coalesce(sum(amount), 0)::numeric(18,2) FROM payable_payments WHERE payable_id = $1`, id)
}

func key() string { return "uji-" + uuid.NewString() }

func fieldIs(err error, field, code string) bool {
	var fe FieldErrors
	return errors.As(err, &fe) && fe[field] == code
}

func (f *fixture) pay(a authz.Actor, id uuid.UUID, k, amount string, method uuid.UUID) error {
	_, _, err := f.svc.Pay(context.Background(), a, id, k, PayInput{MethodID: method, Amount: json.Number(amount)})
	return err
}

func TestPayNeverExceedsBalanceConcurrently(t *testing.T) {
	f := setup(t)
	id := f.debt(t, f.tn.Outlet, 100)
	if err := f.pay(f.a, id, key(), "100.01", f.tn.Cash); !fieldIs(err, "amount", "OVERPAID") {
		t.Fatalf("lebih bayar: %v", err)
	}
	ok := 0
	for _, err := range testdb.Race(6, func(int) error { return f.pay(f.a, id, key(), "40", f.tn.Cash) }) {
		if err == nil {
			ok++
		} else if !fieldIs(err, "amount", "OVERPAID") {
			t.Errorf("galat tak terduga: %v", err)
		}
	}
	if got := f.paid(t, id); ok != 2 || got != "80.00" {
		t.Fatalf("%d pembayaran, total %s; ingin 2 dan 80.00", ok, got)
	}
}

func TestPayIdempotency(t *testing.T) {
	f := setup(t)
	id, second := f.debt(t, f.tn.Outlet, 100), f.debt(t, f.tn.Outlet, 100)
	k := key()
	for i, err := range testdb.Race(5, func(int) error { return f.pay(f.a, id, k, "100", f.tn.Cash) }) { // melunasi: pengulangan tetap berhasil
		if err != nil {
			t.Errorf("kiriman ganda #%d: %v", i, err)
		}
	}
	if got := f.paid(t, id); got != "100.00" {
		t.Fatalf("terbayar %s", got)
	}
	if err := f.pay(f.a, id, k, "10", f.tn.Cash); !errors.Is(err, ErrKeyMismatch) {
		t.Errorf("kunci sama nominal beda: %v", err)
	}
	if err := f.pay(f.a, second, k, "100", f.tn.Cash); !errors.Is(err, ErrKeyMismatch) {
		t.Errorf("kunci sama nota beda: %v", err)
	}
}

func TestOutletAndTenantIsolation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	mine, branch := f.debt(t, f.tn.Outlet, 100), f.debt(t, f.tn.Outlet2, 100)
	other := f.NewTenant(t)
	oa := authz.Actor{TenantID: other.ID, UserID: other.User, OutletID: other.Outlet, Outlets: map[uuid.UUID]bool{other.Outlet: true, f.tn.Outlet: true}}
	for name, c := range map[string]struct {
		a      authz.Actor
		id     uuid.UUID
		method uuid.UUID
	}{"outlet tanpa akses": {f.a, branch, f.tn.Cash}, "tenant lain": {oa, mine, other.Cash}} {
		if _, err := f.svc.Get(ctx, c.a, c.id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s membaca: %v", name, err)
		}
		if err := f.pay(c.a, c.id, key(), "10", c.method); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s membayar: %v", name, err)
		}
	}
	if l, err := f.svc.List(ctx, f.a, ListParams{}); err != nil || len(l.Data) != 1 || l.Data[0].ID != mine || l.Summary.Outstanding != "100.00" {
		t.Errorf("daftar hanya outlet yang boleh: %+v %v", l, err)
	}
	// Pelunasan kolektif tidak menyentuh nota di outlet tanpa akses, otomatis maupun dipilih manual.
	in := SettleInput{SupplierID: f.supplier, Mode: "auto", MethodID: f.tn.Cash, Amount: "150"}
	if _, _, err := f.svc.Settle(ctx, f.a, key(), in); !fieldIs(err, "amount", "OVERPAID") {
		t.Errorf("auto melebihi hutang outlet sendiri: %v", err)
	}
	in = SettleInput{SupplierID: f.supplier, Mode: "manual", MethodID: f.tn.Cash, Allocations: []SettleAlloc{{PayableID: branch, Amount: "10"}}}
	if _, _, err := f.svc.Settle(ctx, f.a, key(), in); !fieldIs(err, "allocations.0.payable_id", "INVALID") {
		t.Errorf("manual ke outlet tanpa akses: %v", err)
	}
	if f.paid(t, mine) != "0.00" || f.paid(t, branch) != "0.00" {
		t.Error("ada pembayaran tercatat dari permintaan yang ditolak")
	}
}

// Kiriman ganda serentak yang melunasi semua nota harus mengembalikan pelunasan yang sama, bukan "sudah lunas".
func TestSettleSameKeyConcurrently(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	one, two := f.debt(t, f.tn.Outlet, 60), f.debt(t, f.tn.Outlet, 40)
	k, in := key(), SettleInput{SupplierID: f.supplier, Mode: "auto", MethodID: f.tn.Cash, Amount: "100"}
	ids := make([]uuid.UUID, 5)
	for i, err := range testdb.Race(len(ids), func(i int) error {
		s, _, err := f.svc.Settle(ctx, f.a, k, in)
		ids[i] = s.ID
		return err
	}) {
		if err != nil || ids[i] != ids[0] {
			t.Errorf("kiriman ganda #%d: %s %v", i, ids[i], err)
		}
	}
	if f.paid(t, one) != "60.00" || f.paid(t, two) != "40.00" {
		t.Fatalf("terbayar %s dan %s", f.paid(t, one), f.paid(t, two))
	}
	in.Amount = "50"
	if _, _, err := f.svc.Settle(ctx, f.a, k, in); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("kunci sama isi beda: %v", err)
	}
}

// Kredit pemasok tidak cukup: tidak ada pembayaran yang tersisa setengah jadi.
func TestPayWithInsufficientSupplierCredit(t *testing.T) {
	f := setup(t)
	id := f.debt(t, f.tn.Outlet, 100)
	if err := f.pay(f.a, id, key(), "10", f.tn.SupplierCredit); !fieldIs(err, "amount", "CREDIT_INSUFFICIENT") {
		t.Fatalf("bayar dari kredit kosong: %v", err)
	}
	if _, _, err := f.svc.Settle(context.Background(), f.a, key(), SettleInput{SupplierID: f.supplier, Mode: "auto", MethodID: f.tn.SupplierCredit, Amount: "10"}); !fieldIs(err, "amount", "CREDIT_INSUFFICIENT") {
		t.Fatalf("pelunasan dari kredit kosong: %v", err)
	}
	if n := f.Num(t, `SELECT (SELECT count(*) FROM payable_payments WHERE tenant_id = $1) + (SELECT count(*) FROM payable_settlements WHERE tenant_id = $1)`, f.tn.ID); n != "0" {
		t.Fatalf("%s baris pembayaran tersisa", n)
	}
}
