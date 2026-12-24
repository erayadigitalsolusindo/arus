package consign

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"aciraba/internal/authz"
	"aciraba/internal/platform/testdb"
)

// Setoran ke pemilik barang titipan: tidak pernah melebihi hutang (juga saat serentak), idempoten, terpisah per tenant.
// Perhitungan bagian pemilik dari nota/retur diuji di sales (TestOwnerSummaryReportAndPayout).
func TestPayoutInvariants(t *testing.T) {
	e := testdb.Open(t)
	ctx := context.Background()
	svc, tn, owner := NewService(e.App), e.NewTenant(t), uuid.New()
	a := authz.Actor{TenantID: tn.ID, UserID: tn.User, OutletID: tn.Outlet}
	e.Exec(t, `INSERT INTO item_owners (id, tenant_id, name) VALUES ($1, $2, 'Pemilik')`, owner, tn.ID)
	// Hutang 100 = bagian pemilik 130 dikurangi retur 30, dari dua outlet.
	e.Exec(t, `INSERT INTO sales_daily_owner_summary (tenant_id, outlet_id, day, owner_id, share, return_share) VALUES ($1, $2, '2026-01-01', $4, 80, 30), ($1, $3, '2026-01-02', $4, 50, 0)`,
		tn.ID, tn.Outlet, tn.Outlet2, owner)
	pay := func(a authz.Actor, k, amount string, method uuid.UUID) (Payout, bool, error) {
		return svc.CreatePayout(ctx, a, owner, k, PayoutInput{Amount: json.Number(amount), MethodID: method})
	}
	key := func() string { return "uji-" + uuid.NewString() }
	insufficient := func(err error) bool {
		var fe FieldErrors
		return errors.As(err, &fe) && fe["amount"] == "BALANCE_INSUFFICIENT"
	}
	state := func(want string) {
		t.Helper()
		got := e.Num(t, `SELECT concat(w.paid_total, ' ', (SELECT coalesce(sum(amount), 0) FROM owner_payouts WHERE tenant_id = w.tenant_id AND owner_id = w.id)) FROM item_owners w WHERE w.id = $1`, owner)
		if got != want+" "+want {
			t.Fatalf("paid_total dan Σ setoran = %q, ingin %s", got, want)
		}
	}

	if _, _, err := pay(a, key(), "100.01", tn.Cash); !insufficient(err) {
		t.Fatalf("melebihi hutang: %v", err)
	}
	ok := 0
	for _, err := range testdb.Race(6, func(int) error { _, _, err := pay(a, key(), "40", tn.Cash); return err }) {
		if err == nil {
			ok++
		} else if !insufficient(err) {
			t.Errorf("galat tak terduga: %v", err)
		}
	}
	if ok != 2 {
		t.Fatalf("%d setoran 40 dari hutang 100 berhasil, ingin 2", ok)
	}
	state("80.00")

	k := key()
	for i, err := range testdb.Race(5, func(int) error { _, _, err := pay(a, k, "15", tn.Cash); return err }) {
		if err != nil {
			t.Errorf("kiriman ganda #%d: %v", i, err)
		}
	}
	state("95.00")
	if _, _, err := pay(a, k, "5", tn.Cash); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("kunci sama isi beda: %v", err)
	}
	if _, _, err := pay(a, key(), "5", tn.Deposit); err == nil {
		t.Fatal("setoran dari saldo deposit member diterima")
	}

	// Retur sesudah setoran membuat hutang minus: setoran berikutnya ditolak, bukan dihitung dari nol.
	e.Exec(t, `UPDATE sales_daily_owner_summary SET return_share = return_share + 20 WHERE tenant_id = $1 AND outlet_id = $2`, tn.ID, tn.Outlet)
	if _, _, err := pay(a, key(), "0.01", tn.Cash); !insufficient(err) {
		t.Fatalf("setoran saat hutang minus: %v", err)
	}
	state("95.00")

	o := e.NewTenant(t)
	oa := authz.Actor{TenantID: o.ID, UserID: o.User, OutletID: o.Outlet}
	if _, _, err := pay(oa, key(), "1", o.Cash); !errors.Is(err, ErrNotFound) {
		t.Errorf("tenant lain menyetor: %v", err)
	}
	if _, _, err := svc.Payouts(ctx, oa, owner, 0, 10); !errors.Is(err, ErrNotFound) {
		t.Errorf("tenant lain membaca riwayat: %v", err)
	}
	if rows, err := svc.Report(ctx, oa, "2026-01-01", "2026-12-31"); err != nil || len(rows) != 0 {
		t.Errorf("laporan tenant lain: %v %v", rows, err)
	}
}
