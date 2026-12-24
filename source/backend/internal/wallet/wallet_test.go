package wallet

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/testdb"
)

type fixture struct {
	testdb.Env
	t        *testing.T
	svc      *Service
	tn       testdb.Tenant
	a        authz.Actor
	member   uuid.UUID
	supplier uuid.UUID
}

func setup(t *testing.T) *fixture {
	e := testdb.Open(t)
	f := &fixture{Env: e, t: t, svc: NewService(e.App), tn: e.NewTenant(t), member: uuid.New(), supplier: uuid.New()}
	f.a = authz.Actor{TenantID: f.tn.ID, UserID: f.tn.User, OutletID: f.tn.Outlet, Name: "Uji"}
	e.Exec(t, `INSERT INTO members (id, tenant_id, code, name) VALUES ($1, $2, 'M-1', 'Member')`, f.member, f.tn.ID)
	e.Exec(t, `INSERT INTO suppliers (id, tenant_id, name) VALUES ($1, $2, 'Pemasok')`, f.supplier, f.tn.ID)
	return f
}

func key() string { return "uji-" + uuid.NewString() }

func (f *fixture) cash(kind, key, amount string) (Account, bool, error) {
	return f.svc.Cash(context.Background(), f.a, MemberDeposit, kind, f.member, key, CashInput{Amount: json.Number(amount), MethodID: f.tn.Cash})
}

func fieldIs(err error, field, code string) bool {
	var fe FieldErrors
	return errors.As(err, &fe) && fe[field] == code
}

// checkLedger: tiap baris = saldo sebelumnya + amount, dan saldo tidak pernah minus.
func (f *fixture) checkLedger(want string) {
	f.t.Helper()
	broken := f.Num(f.t, `SELECT count(*) FROM (SELECT balance_after, sum(amount) OVER (ORDER BY id) AS running
		FROM member_deposit_movements WHERE tenant_id = $1 AND member_id = $2) x WHERE balance_after <> running OR balance_after < 0`, f.tn.ID, f.member)
	acc, err := f.svc.Account(context.Background(), f.a, MemberDeposit, f.member, 0)
	if err != nil || acc.Balance != want || broken != "0" {
		f.t.Fatalf("saldo %s (ingin %s), %s baris ledger tidak konsisten, %v", acc.Balance, want, broken, err)
	}
}

func TestDepositNeverNegativeConcurrently(t *testing.T) {
	f := setup(t)
	if _, _, err := f.cash(DepTopup, key(), "100"); err != nil {
		t.Fatal(err)
	}
	ok := 0
	for _, err := range testdb.Race(8, func(int) error { _, _, err := f.cash(DepWithdraw, key(), "30"); return err }) {
		switch {
		case err == nil:
			ok++
		case !fieldIs(err, "amount", "BALANCE_INSUFFICIENT"):
			t.Errorf("galat tak terduga: %v", err)
		}
	}
	if ok != 3 {
		t.Fatalf("%d penarikan 30 dari saldo 100 berhasil, ingin 3", ok)
	}
	f.checkLedger("10.00")
	// Lapis kedua: DB sendiri menolak saldo minus.
	_, err := f.Admin.Exec(context.Background(), `INSERT INTO member_deposit_movements (tenant_id, member_id, outlet_id, kind, amount, balance_after, doc_no, method_name, ref_no, note)
		VALUES ($1, $2, $3, 'SALE_PAYMENT', -1, -1, '', '', '', '')`, f.tn.ID, f.member, f.tn.Outlet)
	if err == nil {
		t.Fatal("DB menerima balance_after minus")
	}
}

func TestCashIdempotency(t *testing.T) {
	f := setup(t)
	k := key()
	for i, err := range testdb.Race(5, func(int) error { _, _, err := f.cash(DepTopup, k, "50"); return err }) {
		if err != nil {
			t.Errorf("kiriman ganda #%d: %v", i, err)
		}
	}
	f.checkLedger("50.00")
	if _, replayed, err := f.cash(DepTopup, k, "50"); err != nil || !replayed {
		t.Fatalf("ulang = replay: %v %v", replayed, err)
	}
	if _, _, err := f.cash(DepTopup, k, "51"); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("kunci sama nominal beda: %v", err)
	}
	if _, _, err := f.cash(DepWithdraw, k, "50"); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("kunci sama jenis beda: %v", err)
	}
	f.checkLedger("50.00")
}

func TestCashValidationAndTenantIsolation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for _, bad := range []string{"0", "-5", "1.005", "abc", "1000000000000"} {
		if _, _, err := f.cash(DepTopup, key(), bad); !fieldIs(err, "amount", "INVALID") {
			t.Errorf("nominal %q: %v", bad, err)
		}
	}
	// Saldo titipan tidak bisa diisi dari saldo titipan; non-tunai wajib no. referensi.
	for _, m := range []uuid.UUID{f.tn.Deposit, f.tn.SupplierCredit} {
		if _, _, err := f.svc.Cash(ctx, f.a, MemberDeposit, DepTopup, f.member, key(), CashInput{Amount: "10", MethodID: m}); !fieldIs(err, "method_id", "INVALID") {
			t.Errorf("metode titipan: %v", err)
		}
	}
	if _, _, err := f.svc.Cash(ctx, f.a, MemberDeposit, DepTopup, f.member, key(), CashInput{Amount: "10", MethodID: f.tn.Transfer}); !fieldIs(err, "ref_no", "REQUIRED") {
		t.Errorf("transfer tanpa referensi: %v", err)
	}
	if _, _, err := f.cash(DepTopup, key(), "70"); err != nil {
		t.Fatal(err)
	}
	other := f.NewTenant(t)
	oa := authz.Actor{TenantID: other.ID, UserID: other.User, OutletID: other.Outlet}
	if _, err := f.svc.Account(ctx, oa, MemberDeposit, f.member, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("tenant lain membaca saldo: %v", err)
	}
	if _, _, err := f.svc.Cash(ctx, oa, MemberDeposit, DepWithdraw, f.member, key(), CashInput{Amount: "10", MethodID: other.Cash}); !errors.Is(err, ErrNotFound) {
		t.Errorf("tenant lain menarik saldo: %v", err)
	}
	if _, _, err := f.svc.Cash(ctx, f.a, MemberDeposit, DepTopup, f.member, key(), CashInput{Amount: "10", MethodID: other.Cash}); !fieldIs(err, "method_id", "INVALID") {
		t.Errorf("metode bayar tenant lain: %v", err)
	}
	f.checkLedger("70.00")
}

// Kredit pemasok: pencairan dibatasi saldo; pembalikan yang melebihi saldo membatalkan seluruh transaksi.
func TestSupplierCreditCashOutAndReverse(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	ref := uuid.New()
	apply := func(fn func(tx pgx.Tx) error) error { return db.WithTenant(ctx, f.App, f.tn.ID, fn) }
	if err := apply(func(tx pgx.Tx) error {
		_, err := SupplierCredit.Apply(ctx, tx, Move{TenantID: f.tn.ID, OwnerID: f.supplier, OutletID: f.tn.Outlet, Kind: CrPurchaseReturn,
			Amount: decimal.NewFromInt(100), RefID: ref, DocNo: "RB-1"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	out := func(amount int) error {
		_, _, err := f.svc.Cash(ctx, f.a, SupplierCredit, CrCashOut, f.supplier, key(), CashInput{Amount: json.Number(fmt.Sprint(amount)), MethodID: f.tn.Cash})
		return err
	}
	if err := out(101); !fieldIs(err, "amount", "BALANCE_INSUFFICIENT") {
		t.Fatalf("cairkan melebihi saldo: %v", err)
	}
	if err := out(60); err != nil {
		t.Fatal(err)
	}
	reverse := func() error {
		return apply(func(tx pgx.Tx) error {
			_, err := SupplierCredit.ReverseByRef(ctx, tx, f.tn.ID, ref, CrPurchaseReturn, CrPurchaseReturnVoid, f.tn.Outlet, f.tn.User, "RB-1", "")
			return err
		})
	}
	var ie *InsufficientError
	if err := reverse(); !errors.As(err, &ie) || !ie.Balance.Equal(decimal.NewFromInt(40)) {
		t.Fatalf("balik 100 dari saldo 40: %v", err)
	}
	if got := f.Num(t, `SELECT sum(amount) FROM supplier_credit_movements WHERE tenant_id = $1`, f.tn.ID); got != "40.00" {
		t.Fatalf("saldo setelah pembalikan gagal: %s", got)
	}
}
