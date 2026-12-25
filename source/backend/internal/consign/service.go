// Package consign = setoran ke pemilik barang titipan dan laporan penjualan/hutang per pemilik.
// Saldo hutang pemilik = Σ ringkasan harian per pemilik (sales_daily_owner_summary, diperbarui di transaksi nota/retur)
// − item_owners.paid_total (diperbarui di transaksi setoran). Tidak ada pemindaian sale_lines.
package consign

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/sanitize"
)

// Modul izin: view = laporan & riwayat setoran; create = mencatat setoran.
const Module = "consignment"

var (
	ErrNotFound    = errors.New("data tidak ditemukan")
	ErrKeyRequired = errors.New("idempotency key wajib")
	ErrKeyMismatch = errors.New("idempotency key dipakai untuk isi berbeda")
	ErrOutletGone  = errors.New("outlet aktif tidak tersedia")

	idemKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{8,100}$`)
	maxAmount      = decimal.New(1, 12)
	maxReportDays  = 366
)

type FieldErrors map[string]string

func (f FieldErrors) Error() string { return "input tidak valid" }

type Service struct{ pool *pgxpool.Pool }

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

type PayoutInput struct {
	Amount   json.Number `json:"amount"`
	MethodID uuid.UUID   `json:"method_id"`
	RefNo    string      `json:"ref_no"`
	Note     string      `json:"note"`
}

type Payout struct {
	ID          uuid.UUID `json:"id"`
	Seq         int64     `json:"seq"`
	DocNo       string    `json:"doc_no"`
	PayDate     string    `json:"pay_date"`
	Amount      string    `json:"amount"`
	MethodName  string    `json:"method_name"`
	RefNo       string    `json:"ref_no"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"created_at"`
	BalanceLeft string    `json:"balance_after,omitempty"`
}

type payoutReplay struct{}

func (payoutReplay) Error() string { return "replay" }

// Saldo hutang pemilik = Σ(bagian pemilik − bagian yang dibalik retur) dari ringkasan harian − item_owners.paid_total.
const ownerNetSQL = `SELECT coalesce(sum(share - return_share), 0) FROM sales_daily_owner_summary WHERE tenant_id = $1 AND owner_id = $2`

func normalize(in PayoutInput) (amount decimal.Decimal, ref, note string, f FieldErrors) {
	f = FieldErrors{}
	if s := strings.TrimSpace(in.Amount.String()); s == "" {
		f["amount"] = sanitize.Required
	} else if d, err := decimal.NewFromString(s); err != nil || !d.IsPositive() || !d.Equal(d.Round(2)) || d.GreaterThanOrEqual(maxAmount) {
		f["amount"] = sanitize.Invalid
	} else {
		amount = d
	}
	if in.MethodID == uuid.Nil {
		f["method_id"] = sanitize.Required
	}
	var ok bool
	if ref, ok = sanitize.Text(in.RefNo); !ok || utf8.RuneCountInString(ref) > 100 {
		f["ref_no"] = sanitize.Invalid
	}
	if note, ok = sanitize.Text(in.Note); !ok || utf8.RuneCountInString(note) > 200 {
		f["note"] = sanitize.Invalid
	}
	return amount, ref, note, f
}

// CreatePayout mencatat setoran ke pemilik di outlet aktif. Idempoten per Idempotency-Key; tidak boleh melebihi saldo hutang.
func (s *Service) CreatePayout(ctx context.Context, a authz.Actor, owner uuid.UUID, key string, in PayoutInput) (Payout, bool, error) {
	if !idemKeyPattern.MatchString(key) {
		return Payout{}, false, ErrKeyRequired
	}
	amount, ref, note, f := normalize(in)
	if len(f) > 0 {
		return Payout{}, false, f
	}
	raw, _ := json.Marshal([]string{owner.String(), amount.String(), in.MethodID.String(), ref, note})
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])

	var out Payout
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		check := func() error {
			var rh string
			e := tx.QueryRow(ctx, `SELECT request_hash FROM owner_payouts WHERE tenant_id = $1 AND idempotency_key = $2`, a.TenantID, key).Scan(&rh)
			switch {
			case errors.Is(e, pgx.ErrNoRows):
				return nil
			case e != nil:
				return e
			case rh != hash:
				return ErrKeyMismatch
			}
			return payoutReplay{}
		}
		if e := check(); e != nil {
			return e
		}
		// Kunci baris pemilik: setoran bersamaan untuk pemilik yang sama berurutan sehingga cek saldo tidak balapan.
		var ownerName string
		var paidTotal decimal.Decimal
		if e := tx.QueryRow(ctx, `SELECT name, paid_total FROM item_owners WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, owner).Scan(&ownerName, &paidTotal); errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		} else if e != nil {
			return e
		}
		if e := check(); e != nil {
			return e
		}
		var mKind, mName string
		var mActive bool
		switch e := tx.QueryRow(ctx, `SELECT kind, name, active FROM payment_methods WHERE tenant_id = $1 AND id = $2`, a.TenantID, in.MethodID).Scan(&mKind, &mName, &mActive); {
		case errors.Is(e, pgx.ErrNoRows):
			return FieldErrors{"method_id": sanitize.Invalid}
		case e != nil:
			return e
		case !mActive:
			return FieldErrors{"method_id": "METHOD_INACTIVE"}
		case mKind == "deposit" || mKind == "supplier_credit" || mKind == "reservation":
			return FieldErrors{"method_id": sanitize.Invalid} // saldo titipan bukan sumber uang setoran
		case mKind != "cash" && ref == "":
			return FieldErrors{"ref_no": sanitize.Required}
		}
		var outletActive bool
		var today time.Time
		if e := tx.QueryRow(ctx, `SELECT active, (now() AT TIME ZONE timezone)::date FROM outlets WHERE tenant_id = $1 AND id = $2`, a.TenantID, a.OutletID).Scan(&outletActive, &today); errors.Is(e, pgx.ErrNoRows) || (e == nil && !outletActive) {
			return ErrOutletGone
		} else if e != nil {
			return e
		}
		var net decimal.Decimal
		if e := tx.QueryRow(ctx, ownerNetSQL, a.TenantID, owner).Scan(&net); e != nil {
			return e
		}
		bal := net.Sub(paidTotal)
		if amount.GreaterThan(bal) {
			return FieldErrors{"amount": "BALANCE_INSUFFICIENT"}
		}
		var no int64
		if e := tx.QueryRow(ctx, `INSERT INTO owner_payout_counters (tenant_id, last_no) VALUES ($1, 1)
			ON CONFLICT (tenant_id) DO UPDATE SET last_no = owner_payout_counters.last_no + 1 RETURNING last_no`, a.TenantID).Scan(&no); e != nil {
			return e
		}
		out = Payout{DocNo: fmt.Sprintf("SP-%06d", no), PayDate: today.Format("2006-01-02"), Amount: amount.StringFixed(2),
			MethodName: mName, RefNo: ref, Note: note, BalanceLeft: bal.Sub(amount).StringFixed(2)}
		var created time.Time
		if e := tx.QueryRow(ctx, `INSERT INTO owner_payouts (tenant_id, outlet_id, owner_id, doc_no, idempotency_key, request_hash, pay_date, amount,
			method_id, method_name, ref_no, note, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id, seq, created_at`,
			a.TenantID, a.OutletID, owner, out.DocNo, key, hash, today, amount, in.MethodID, mName, ref, note, nullUUID(a.UserID)).Scan(&out.ID, &out.Seq, &created); e != nil {
			return e
		}
		out.CreatedAt = created
		if _, e := tx.Exec(ctx, `UPDATE item_owners SET paid_total = paid_total + $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, owner, amount); e != nil {
			return e
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionItemOwnerPayout, Entity: audit.EntityItemOwner, EntityID: owner.String(),
			Details: map[string]any{"doc_no": out.DocNo, "owner": ownerName, "amount": out.Amount, "method": mName, "balance_after": out.BalanceLeft, "outlet_id": a.OutletID.String()}})
	})
	var rp payoutReplay
	if errors.As(err, &rp) {
		p, e := s.payoutByKey(ctx, a, key)
		return p, true, e
	}
	return out, false, err
}

func (s *Service) payoutByKey(ctx context.Context, a authz.Actor, key string) (Payout, error) {
	var p Payout
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		var d, created time.Time
		var amt decimal.Decimal
		if e := tx.QueryRow(ctx, `SELECT id, seq, doc_no, pay_date, amount, method_name, ref_no, note, created_at FROM owner_payouts
			WHERE tenant_id = $1 AND idempotency_key = $2`, a.TenantID, key).Scan(&p.ID, &p.Seq, &p.DocNo, &d, &amt, &p.MethodName, &p.RefNo, &p.Note, &created); e != nil {
			return e
		}
		p.PayDate, p.Amount, p.CreatedAt = d.Format("2006-01-02"), amt.StringFixed(2), created
		return nil
	})
	return p, err
}

// Payouts = riwayat setoran satu pemilik, terbaru dulu (keyset seq: before = 0 → halaman pertama).
func (s *Service) Payouts(ctx context.Context, a authz.Actor, owner uuid.UUID, before int64, limit int) ([]Payout, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	out := []Payout{}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		var one int
		if e := tx.QueryRow(ctx, `SELECT 1 FROM item_owners WHERE tenant_id = $1 AND id = $2`, a.TenantID, owner).Scan(&one); errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		} else if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT id, seq, doc_no, pay_date, amount, method_name, ref_no, note, created_at FROM owner_payouts
			WHERE tenant_id = $1 AND owner_id = $2 AND ($3::bigint = 0 OR seq < $3) ORDER BY seq DESC LIMIT $4`, a.TenantID, owner, before, limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var p Payout
			var d, created time.Time
			var amt decimal.Decimal
			if e := rows.Scan(&p.ID, &p.Seq, &p.DocNo, &d, &amt, &p.MethodName, &p.RefNo, &p.Note, &created); e != nil {
				return e
			}
			p.PayDate, p.Amount, p.CreatedAt = d.Format("2006-01-02"), amt.StringFixed(2), created
			out = append(out, p)
		}
		return rows.Err()
	})
	more := len(out) > limit
	if more {
		out = out[:limit]
	}
	return out, more, err
}

// ReportRow = ringkasan satu pemilik: penjualan periode, retur periode, setoran periode, dan saldo hutang saat ini.
type ReportRow struct {
	OwnerID          uuid.UUID `json:"owner_id"`
	Name             string    `json:"name"`
	Active           bool      `json:"active"`
	CommissionPct    string    `json:"commission_pct"`
	Gross            string    `json:"gross"`        // penjualan kotor barang pemilik (periode)
	Commission       string    `json:"commission"`   // komisi toko dari penjualan (periode)
	Share            string    `json:"share"`        // bagian pemilik dari penjualan (periode)
	ReturnShare      string    `json:"return_share"` // bagian pemilik yang dibalik retur (periode)
	ReturnCommission string    `json:"return_commission"`
	Paid             string    `json:"paid"`    // setoran (periode)
	Balance          string    `json:"balance"` // hutang ke pemilik saat ini (semua waktu)
}

const reportSQL = `
WITH s AS (
  SELECT owner_id,
         coalesce(sum(gross)             FILTER (WHERE day BETWEEN $2 AND $3), 0) AS gross,
         coalesce(sum(commission)        FILTER (WHERE day BETWEEN $2 AND $3), 0) AS commission,
         coalesce(sum(share)             FILTER (WHERE day BETWEEN $2 AND $3), 0) AS share,
         coalesce(sum(return_share)      FILTER (WHERE day BETWEEN $2 AND $3), 0) AS return_share,
         coalesce(sum(return_commission) FILTER (WHERE day BETWEEN $2 AND $3), 0) AS return_commission,
         coalesce(sum(share - return_share), 0) AS net_all
  FROM sales_daily_owner_summary WHERE tenant_id = $1 GROUP BY owner_id
), pay AS (
  SELECT owner_id, sum(amount) AS paid FROM owner_payouts
  WHERE tenant_id = $1 AND pay_date BETWEEN $2 AND $3 GROUP BY owner_id
)
SELECT w.id, w.name, w.active, w.commission_pct,
       coalesce(s.gross, 0), coalesce(s.commission, 0), coalesce(s.share, 0),
       coalesce(s.return_share, 0), coalesce(s.return_commission, 0), coalesce(pay.paid, 0),
       coalesce(s.net_all, 0) - w.paid_total
FROM item_owners w
LEFT JOIN s   ON s.owner_id   = w.id
LEFT JOIN pay ON pay.owner_id = w.id
WHERE w.tenant_id = $1
ORDER BY lower(w.name), w.id`

// Report = penjualan, retur, setoran periode [from, to] (tanggal lokal outlet) dan saldo hutang saat ini per pemilik.
// Membaca ringkasan harian (baris = outlet x hari x pemilik), bukan sale_lines. Seluruh tenant tanpa pembatasan outlet,
// karena hutang konsinyasi bersifat tingkat tenant.
func (s *Service) Report(ctx context.Context, a authz.Actor, from, to string) ([]ReportRow, error) {
	f, ok1 := parseDate(from)
	t, ok2 := parseDate(to)
	fe := FieldErrors{}
	if !ok1 {
		fe["from"] = sanitize.Invalid
	}
	if !ok2 {
		fe["to"] = sanitize.Invalid
	}
	if ok1 && ok2 && (t.Before(f) || t.Sub(f) > time.Duration(maxReportDays)*24*time.Hour) {
		fe["to"] = sanitize.Invalid
	}
	if len(fe) > 0 {
		return nil, fe
	}
	out := []ReportRow{}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		rows, e := tx.Query(ctx, reportSQL, a.TenantID, f, t)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportRow
			var pct, gross, comm, share, rshare, rcomm, paid, bal decimal.Decimal
			if e := rows.Scan(&r.OwnerID, &r.Name, &r.Active, &pct, &gross, &comm, &share, &rshare, &rcomm, &paid, &bal); e != nil {
				return e
			}
			r.CommissionPct, r.Gross, r.Commission, r.Share = pct.StringFixed(2), gross.StringFixed(2), comm.StringFixed(2), share.StringFixed(2)
			r.ReturnShare, r.ReturnCommission, r.Paid, r.Balance = rshare.StringFixed(2), rcomm.StringFixed(2), paid.StringFixed(2), bal.StringFixed(2)
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil
}

func nullUUID(u uuid.UUID) any {
	if u == uuid.Nil {
		return nil
	}
	return u
}
