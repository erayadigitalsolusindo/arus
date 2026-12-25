package sales

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	gen "aciraba/internal/gen"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/sanitize"
	"aciraba/internal/shift"
	"aciraba/internal/wallet"
)

// Reservasi meja dengan DP (ROADMAP 11.11, FR-RES-02). Saldo DP = jumlah fnb_deposit_movements (hanya-tambah); setiap perubahannya
// mengunci baris reservasinya. DP adalah pembayaran, bukan diskon: ia menjadi baris pembayaran nota berjenis 'reservation'.
//
// Urutan kunci: outlet → pesanan atau reservasi → meja → shift.
var (
	ErrReservationClosed   = errors.New("reservasi sudah selesai atau dibatalkan")
	ErrReservationConflict = errors.New("meja sudah dipesan tamu lain di jam yang berdekatan")
	ErrTableReserved       = errors.New("meja dipesan untuk reservasi")
	ErrDepositInUse        = errors.New("DP masih dipakai pesanan yang terbuka")
	ErrDepositCashier      = errors.New("reservasi ber-DP hanya bisa dibatalkan kasir")
	ErrSaleDeposit         = errors.New("nota yang memakai DP tidak dapat diedit")
)

const (
	// Meja ditahan untuk tamunya dari 1 jam sebelum sampai 1 jam sesudah jam reservasi. Di luar itu meja bebas, jadi reservasi yang
	// lupa ditutup tidak mengunci meja selamanya. Dua reservasi di meja yang sama berjarak minimal dua kalinya.
	reservedHold = time.Hour
	reservedGap  = 2 * reservedHold

	maxReservationName = 60
	maxReservationNote = 200
	maxGuests          = 999
	maxReserveAhead    = 366 * 24 * time.Hour

	policyForfeit = "forfeit"
)

// ReservationInput = isi reservasi. At = "YYYY-MM-DDTHH:MM" menurut waktu outlet.
type ReservationInput struct {
	Name    string     `json:"name"`
	Phone   string     `json:"phone"`
	Guests  int        `json:"guests"`
	At      string     `json:"at"`
	TableID *uuid.UUID `json:"table_id"`
	Note    string     `json:"note"`
}

type ReservationMove struct {
	Kind      string    `json:"kind"` // RECEIVE | USE | RETURN | REFUND | FORFEIT
	Amount    string    `json:"amount"`
	Method    string    `json:"method,omitempty"`
	RefNo     string    `json:"ref_no,omitempty"`
	Actor     string    `json:"actor"`
	Approver  string    `json:"approver,omitempty"`
	SaleDocNo string    `json:"sale_doc_no,omitempty"`
	At        time.Time `json:"at"`
}

type Reservation struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	Phone     string     `json:"phone"`
	Guests    int        `json:"guests"`
	At        string     `json:"at"` // waktu outlet, seperti ReservationInput.At
	TableID   *uuid.UUID `json:"table_id,omitempty"`
	TableName string     `json:"table_name,omitempty"`
	Note      string     `json:"note"`
	Status    string     `json:"status"` // booked | arrived | cancelled | no_show
	// Held = mejanya sedang ditahan: pesanan lain ditolak (TABLE_RESERVED).
	Held        bool       `json:"held"`
	OrderID     *uuid.UUID `json:"order_id,omitempty"`
	OrderStatus string     `json:"order_status,omitempty"` // status pesanan yang sekarang memuatnya (mengikuti gabung meja)
	Deposit     string     `json:"deposit"`                // saldo DP yang belum dipakai, dikembalikan, atau hangus
	// Settle = nasib saldo DP bila diselesaikan sekarang: refund | forfeit. Kosong = tidak ada saldo, atau pesanannya masih terbuka.
	Settle    string            `json:"settle,omitempty"`
	CreatedBy string            `json:"created_by"`
	Moves     []ReservationMove `json:"moves"`
}

// ReservationDay = reservasi satu hari outlet. Unsettled = reservasi hari-hari sebelumnya yang DP-nya belum selesai.
type ReservationDay struct {
	Date      string        `json:"date"`
	Data      []Reservation `json:"data"`
	Unsettled []Reservation `json:"unsettled"`
}

// reservationClean = isian yang sudah diperiksa, kecuali waktunya (butuh zona waktu outlet).
type reservationClean struct {
	name, phone, note string
	guests            int
	table             pgtype.UUID
}

func cleanReservation(in ReservationInput) (c reservationClean, f FieldErrors) {
	f = FieldErrors{}
	var code string
	if c.name, code = sanitize.Name(in.Name, maxReservationName); code != "" {
		f["name"] = code
	}
	if strings.TrimSpace(in.Phone) != "" {
		if c.phone, code = sanitize.Phone(in.Phone); code != "" {
			f["phone"] = code
		}
	}
	if c.guests = in.Guests; c.guests < 1 || c.guests > maxGuests {
		f["guests"] = sanitize.Invalid
	}
	var ok bool
	if c.note, ok = sanitize.Text(in.Note); !ok || utf8.RuneCountInString(c.note) > maxReservationNote {
		f["note"] = sanitize.Invalid
	}
	if in.TableID != nil {
		c.table = pgtype.UUID{Bytes: *in.TableID, Valid: true}
	}
	return c, f
}

func hashText(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

func outletZone(ctx context.Context, tx pgx.Tx, a authz.Actor) (loc *time.Location, policy string, err error) {
	var tz string
	if err = tx.QueryRow(ctx, `SELECT timezone, fnb_dp_policy FROM outlets WHERE tenant_id = $1 AND id = $2`, a.TenantID, a.OutletID).Scan(&tz, &policy); err != nil {
		return nil, "", err
	}
	loc, err = time.LoadLocation(tz)
	return loc, policy, err
}

// lockFnbOutlet mengunci outlet (FOR SHARE) dan memastikan Mode Restorannya aktif: mode tidak bisa dimatikan di sela transaksi ini.
func lockFnbOutlet(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID) (gen.FnbOrderOutletRow, error) {
	out, err := q.FnbOrderOutlet(ctx, gen.FnbOrderOutletParams{TenantID: tenant, ID: outlet})
	switch {
	case errors.Is(err, pgx.ErrNoRows) || (err == nil && !out.Active):
		return out, ErrOutletInactive
	case err == nil && !out.FnbEnabled:
		return out, ErrFnbDisabled
	}
	return out, err
}

func lockReservation(ctx context.Context, q *gen.Queries, a authz.Actor, id uuid.UUID) (gen.FnbReservation, error) {
	r, err := q.FnbReservationLock(ctx, gen.FnbReservationLockParams{TenantID: a.TenantID, OutletID: a.OutletID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// reserveTime membaca jam reservasi menurut waktu outlet dan memastikan mejanya bisa ditahan saat itu. Mejanya dikunci, jadi dua
// reservasi (atau reservasi dan pesanan baru) di meja yang sama antre.
func reserveTime(ctx context.Context, tx pgx.Tx, q *gen.Queries, a authz.Actor, raw string, table pgtype.UUID, except uuid.UUID, old *time.Time) (time.Time, error) {
	loc, _, err := outletZone(ctx, tx, a)
	if err != nil {
		return time.Time{}, err
	}
	at, err := time.ParseInLocation(dayTimeLayout, raw, loc)
	now := time.Now()
	// Jam yang tidak diubah tetap diterima, supaya reservasi yang tamunya terlambat masih bisa dibetulkan.
	if err != nil || at.After(now.Add(maxReserveAhead)) || (at.Before(now.Add(-reservedHold)) && (old == nil || !old.Equal(at))) {
		return at, FieldErrors{"at": sanitize.Invalid}
	}
	if !table.Valid {
		return at, nil
	}
	t, err := q.FnbTableLock(ctx, gen.FnbTableLockParams{TenantID: a.TenantID, OutletID: a.OutletID, ID: table.Bytes})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !t.Active) {
		return at, ErrTableUnavailable
	}
	if err != nil {
		return at, err
	}
	taken, err := tableReserved(ctx, q, a.TenantID, table.Bytes, except, at, reservedGap)
	if err == nil && taken {
		err = ErrReservationConflict
	}
	return at, err
}

// tableReserved: ada reservasi lain di meja itu yang jamnya berjarak kurang dari span dari at.
func tableReserved(ctx context.Context, q *gen.Queries, tenant, table, except uuid.UUID, at time.Time, span time.Duration) (bool, error) {
	return q.FnbTableReserved(ctx, gen.FnbTableReservedParams{TenantID: tenant, TableID: table, ExceptID: except,
		After: pgtype.Timestamptz{Time: at.Add(-span), Valid: true}, Before: pgtype.Timestamptz{Time: at.Add(span), Valid: true}})
}

func (s *Service) CreateReservation(ctx context.Context, a authz.Actor, key string, in ReservationInput) (Reservation, bool, error) {
	if !idemKeyPattern.MatchString(key) {
		return Reservation{}, false, ErrKeyRequired
	}
	c, f := cleanReservation(in)
	if len(f) > 0 {
		return Reservation{}, false, f
	}
	h := hashText("reservation", a.OutletID.String(), c.name, c.phone, fmt.Sprint(c.guests), in.At, uuid.UUID(c.table.Bytes).String(), c.note)
	return s.commitReservation(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		reused := func() error {
			ex, err := q.FnbReservationByKey(ctx, gen.FnbReservationByKeyParams{TenantID: a.TenantID, IdempotencyKey: key})
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				return nil
			case err != nil:
				return err
			case ex.RequestHash != h:
				return ErrKeyMismatch
			}
			return replay{ex.ID}
		}
		_, outErr := lockFnbOutlet(ctx, q, a.TenantID, a.OutletID)
		at, atErr := reserveTime(ctx, tx, q, a, in.At, c.table, uuid.Nil, nil) // mejanya dikunci dulu: kiriman ulang serentak mendapat reservasinya
		if err := reused(); err != nil {
			return uuid.Nil, err
		}
		if err := errors.Join(outErr, atErr); err != nil {
			return uuid.Nil, err
		}
		id, err := q.FnbReservationInsert(ctx, gen.FnbReservationInsertParams{TenantID: a.TenantID, OutletID: a.OutletID, Name: c.name, Phone: c.phone, Guests: int32(c.guests),
			ReservedAt: pgtype.Timestamptz{Time: at, Valid: true}, TableID: c.table, Note: c.note, IdempotencyKey: key, RequestHash: h, CreatedBy: actorID(a)})
		if errors.Is(err, pgx.ErrNoRows) { // kunci yang sama baru saja dipakai permintaan serentak
			return uuid.Nil, cmp.Or(reused(), ErrKeyMismatch)
		}
		if err != nil {
			return uuid.Nil, err
		}
		return id, auditReservation(ctx, tx, a, audit.ActionReservationCreate, id, c.name, map[string]any{"at": in.At, "guests": c.guests})
	})
}

func actorID(a authz.Actor) pgtype.UUID {
	return pgtype.UUID{Bytes: a.UserID, Valid: a.UserID != uuid.Nil}
}

// auditReservation: nomor telepon tamu sengaja tidak ikut dicatat.
func auditReservation(ctx context.Context, tx pgx.Tx, a authz.Actor, action string, id uuid.UUID, name string, details map[string]any) error {
	details["name"] = name
	return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: action, Entity: audit.EntityReservation, EntityID: id.String(), Details: details})
}

// UpdateReservation mengubah reservasi yang tamunya belum datang.
func (s *Service) UpdateReservation(ctx context.Context, a authz.Actor, id uuid.UUID, in ReservationInput) (Reservation, error) {
	c, f := cleanReservation(in)
	if len(f) > 0 {
		return Reservation{}, f
	}
	out, _, err := s.commitReservation(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		if _, err := lockFnbOutlet(ctx, q, a.TenantID, a.OutletID); err != nil {
			return uuid.Nil, err
		}
		r, err := lockReservation(ctx, q, a, id)
		if err != nil {
			return uuid.Nil, err
		}
		if r.Status != "booked" {
			return uuid.Nil, ErrReservationClosed
		}
		at, err := reserveTime(ctx, tx, q, a, in.At, c.table, id, &r.ReservedAt.Time)
		if err != nil {
			return uuid.Nil, err
		}
		if err := q.FnbReservationUpdate(ctx, gen.FnbReservationUpdateParams{TenantID: a.TenantID, ID: id, Name: c.name, Phone: c.phone, Guests: int32(c.guests),
			ReservedAt: pgtype.Timestamptz{Time: at, Valid: true}, TableID: c.table, Note: c.note}); err != nil {
			return uuid.Nil, err
		}
		return id, auditReservation(ctx, tx, a, audit.ActionReservationUpdate, id, c.name, map[string]any{"previous_name": r.Name, "guests": c.guests, "previous_guests": r.Guests,
			"at": in.At, "previous_at": r.ReservedAt.Time.In(at.Location()).Format(dayTimeLayout)})
	})
	return out, err
}

// ArriveReservation: tamu datang. Membuka pesanan kosong di mejanya (atau di meja pengganti) dalam satu transaksi; DP menempel ke
// pesanan itu. Aman diulang: yang sudah datang tidak membuka pesanan kedua.
func (s *Service) ArriveReservation(ctx context.Context, a authz.Actor, id uuid.UUID, table *uuid.UUID) (Reservation, error) {
	out, _, err := s.commitReservation(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		out, err := lockFnbOutlet(ctx, q, a.TenantID, a.OutletID)
		if err != nil {
			return uuid.Nil, err
		}
		r, err := lockReservation(ctx, q, a, id)
		if err != nil || r.Status == "arrived" {
			return id, err
		}
		if r.Status != "booked" {
			return uuid.Nil, ErrReservationClosed
		}
		if table != nil {
			r.TableID = pgtype.UUID{Bytes: *table, Valid: true}
		}
		if r.TableID.Valid {
			if _, err := claimTable(ctx, q, a, r.TableID.Bytes, id); err != nil {
				return uuid.Nil, err
			}
		}
		no, err := q.FnbOrderNextNo(ctx, gen.FnbOrderNextNoParams{TenantID: a.TenantID, OutletID: a.OutletID, Day: out.LocalDay})
		if err != nil {
			return uuid.Nil, err
		}
		order, err := q.FnbOrderInsert(ctx, gen.FnbOrderInsertParams{TenantID: a.TenantID, OutletID: a.OutletID, Day: out.LocalDay, QueueNo: no, ServiceType: "dine_in", Label: r.Name, TableID: r.TableID})
		if err != nil {
			return uuid.Nil, err
		}
		if err := q.FnbReservationArrive(ctx, gen.FnbReservationArriveParams{TenantID: a.TenantID, ID: id, OrderID: order, TableID: r.TableID}); err != nil {
			return uuid.Nil, err
		}
		return id, auditReservation(ctx, tx, a, audit.ActionReservationArrive, id, r.Name, map[string]any{"queue_no": no, "order_id": order.String()})
	})
	return out, err
}

// ReceiveInput = DP yang diterima. Hanya metode biasa: QRIS EraPay butuh verifikasi ke penyedia luar dan belum didukung di sini.
type ReceiveInput struct {
	Amount   json.Number `json:"amount"`
	MethodID uuid.UUID   `json:"method_id"`
	RefNo    string      `json:"ref_no"`
}

// SettleInput menutup reservasi dan/atau saldo DP-nya. Dikembalikan atau hangus ditentukan aturan outlet, bukan kasir.
type SettleInput struct {
	Outcome  string      `json:"outcome"` // cancelled | no_show; wajib selama tamunya belum datang
	MethodID uuid.UUID   `json:"method_id"`
	RefNo    string      `json:"ref_no"`
	Approval *ApprovalIn `json:"approval"`
}

// moneyMethod memeriksa metode untuk uang DP yang masuk atau keluar.
func moneyMethod(ctx context.Context, tx pgx.Tx, a authz.Actor, id uuid.UUID, ref string) (kind, name string, err error) {
	var active, gateway bool
	err = tx.QueryRow(ctx, `SELECT m.kind, m.name, m.active, EXISTS (SELECT 1 FROM erapay_methods e WHERE e.tenant_id = m.tenant_id AND e.method_id = m.id)
		FROM payment_methods m WHERE m.tenant_id = $1 AND m.id = $2`, a.TenantID, id).Scan(&kind, &name, &active, &gateway)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", "", FieldErrors{"method_id": sanitize.Invalid}
	case err != nil:
		return "", "", err
	case !active:
		return "", "", FieldErrors{"method_id": "METHOD_INACTIVE"}
	case gateway || kind == wallet.KindDeposit || kind == wallet.KindSupplierCredit || kind == wallet.KindReservation:
		return "", "", FieldErrors{"method_id": sanitize.Invalid}
	case kind != "cash" && ref == "":
		return "", "", FieldErrors{"ref_no": sanitize.Required}
	}
	return kind, name, nil
}

func cleanRef(raw string, f FieldErrors) string {
	ref, ok := sanitize.Text(raw)
	if !ok || utf8.RuneCountInString(ref) > 100 {
		f["ref_no"] = sanitize.Invalid
	}
	return ref
}

// depositReplay: kunci idempotensi yang sama sudah pernah menggerakkan DP reservasi ini.
func depositReplay(ctx context.Context, q *gen.Queries, tenant uuid.UUID, key, h string) error {
	ex, err := q.FnbDepositByKey(ctx, gen.FnbDepositByKeyParams{TenantID: tenant, IdempotencyKey: pgtype.Text{String: key, Valid: true}})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil
	case err != nil:
		return err
	case ex.RequestHash.String != h:
		return ErrKeyMismatch
	}
	return replay{ex.ReservationID}
}

// moveDeposit menulis satu baris ledger dan memperbarui r.Balance. Reservasinya sudah dikunci pemanggil. m berisi sisanya.
func moveDeposit(ctx context.Context, q *gen.Queries, a authz.Actor, r *gen.FnbDepositBalancesRow, m gen.FnbDepositInsertParams) error {
	r.Balance = r.Balance.Add(m.Amount)
	m.TenantID, m.OutletID, m.ReservationID, m.BalanceAfter, m.ActorID = a.TenantID, r.OutletID, r.ID, r.Balance, actorID(a)
	added, err := q.FnbDepositInsert(ctx, m)
	if err == nil && added == 0 {
		err = ErrKeyMismatch
	}
	return err
}

func (s *Service) ReceiveDeposit(ctx context.Context, a authz.Actor, id uuid.UUID, key string, in ReceiveInput) (Reservation, bool, error) {
	if !idemKeyPattern.MatchString(key) {
		return Reservation{}, false, ErrKeyRequired
	}
	f := FieldErrors{}
	amount, code := parseDec(in.Amount, 2, true)
	if code != "" {
		f["amount"] = code
	} else if !amount.IsPositive() {
		f["amount"] = sanitize.Invalid
	}
	ref := cleanRef(in.RefNo, f)
	if len(f) > 0 {
		return Reservation{}, false, f
	}
	h := hashText("dp_receive", id.String(), amount.String(), in.MethodID.String(), ref)
	return s.commitReservation(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		_, outErr := lockFnbOutlet(ctx, q, a.TenantID, a.OutletID)
		r, err := lockReservation(ctx, q, a, id)
		if err != nil {
			return uuid.Nil, err
		}
		if err := depositReplay(ctx, q, a.TenantID, key, h); err != nil {
			return uuid.Nil, err
		}
		if outErr != nil {
			return uuid.Nil, outErr
		}
		if r.Status != "booked" {
			return uuid.Nil, ErrReservationClosed
		}
		if err := shift.Guard(ctx, tx, a); err != nil {
			return uuid.Nil, err
		}
		kind, name, err := moneyMethod(ctx, tx, a, in.MethodID, ref)
		if err != nil {
			return uuid.Nil, err
		}
		bal, err := q.FnbDepositBalances(ctx, gen.FnbDepositBalancesParams{TenantID: a.TenantID, Ids: []uuid.UUID{id}})
		if err != nil {
			return uuid.Nil, err
		}
		if err := moveDeposit(ctx, q, a, &bal[0], gen.FnbDepositInsertParams{Kind: "RECEIVE", Amount: amount, Method: text(kind), MethodID: pgtype.UUID{Bytes: in.MethodID, Valid: true},
			RefNo: ref, IdempotencyKey: text(key), RequestHash: text(h)}); err != nil {
			return uuid.Nil, err
		}
		return id, auditReservation(ctx, tx, a, audit.ActionReservationDeposit, id, r.Name, map[string]any{"amount": amount.StringFixed(2), "method": name, "balance_after": bal[0].Balance.StringFixed(2)})
	})
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }

// settleOf = nasib saldo DP: "" = belum bisa diselesaikan (pesanannya masih terbuka). Yang mengikuti aturan outlet hanya tamu yang
// batal; sisa DP dari pesanan yang sudah dibayar (mis. notanya dibatalkan) selalu milik tamu.
func settleOf(orderStatus, policy string) string {
	switch orderStatus {
	case "open":
		return ""
	case "paid":
		return "refund"
	}
	return policy
}

// SettleReservation membatalkan reservasi (batal / tidak datang), atau menyelesaikan sisa DP dari pesanan yang sudah ditutup. Yang
// menyangkut uang butuh izin kasir, shift terbuka, dan PIN penyetuju seperti batal nota.
func (s *Service) SettleReservation(ctx context.Context, a authz.Actor, id uuid.UUID, key string, in SettleInput) (Reservation, bool, error) {
	if !idemKeyPattern.MatchString(key) {
		return Reservation{}, false, ErrKeyRequired
	}
	f := FieldErrors{}
	ref := cleanRef(in.RefNo, f)
	if in.Outcome != "" && in.Outcome != "cancelled" && in.Outcome != "no_show" {
		f["outcome"] = sanitize.Invalid
	}
	if len(f) > 0 {
		return Reservation{}, false, f
	}
	h := hashText("dp_settle", id.String(), in.Outcome, in.MethodID.String(), ref)
	return s.commitReservation(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		r, err := lockReservation(ctx, q, a, id)
		if err != nil {
			return uuid.Nil, err
		}
		if err := depositReplay(ctx, q, a.TenantID, key, h); err != nil {
			return uuid.Nil, err
		}
		bal, err := q.FnbDepositBalances(ctx, gen.FnbDepositBalancesParams{TenantID: a.TenantID, Ids: []uuid.UUID{id}})
		if err != nil {
			return uuid.Nil, err
		}
		left := bal[0].Balance
		switch {
		case r.Status == "booked" && in.Outcome == "":
			return uuid.Nil, FieldErrors{"outcome": sanitize.Required}
		case r.Status != "booked" && left.IsZero():
			if r.Status == in.Outcome { // dikirim ulang, atau perangkat lain sudah membatalkannya
				return id, nil
			}
			return uuid.Nil, ErrReservationClosed
		}
		action, details := audit.ActionReservationSettle, map[string]any{}
		if r.Status == "booked" {
			if action = audit.ActionReservationCancel; in.Outcome == "no_show" {
				action = audit.ActionReservationNoShow
			}
			if err := q.FnbReservationClose(ctx, gen.FnbReservationCloseParams{TenantID: a.TenantID, ID: id, Status: in.Outcome}); err != nil {
				return uuid.Nil, err
			}
		}
		if left.IsZero() {
			return id, auditReservation(ctx, tx, a, action, id, r.Name, details)
		}
		if !canPay(a) {
			return uuid.Nil, ErrDepositCashier
		}
		var order string
		if r.OrderID.Valid {
			st, err := q.FnbOrderFinalStatus(ctx, gen.FnbOrderFinalStatusParams{TenantID: a.TenantID, OrderIds: []uuid.UUID{r.OrderID.Bytes}})
			if err != nil {
				return uuid.Nil, err
			}
			order = st[0].Status
		}
		_, policy, err := outletZone(ctx, tx, a)
		if err != nil {
			return uuid.Nil, err
		}
		fate := settleOf(order, policy)
		if fate == "" {
			return uuid.Nil, ErrDepositInUse
		}
		if err := shift.Guard(ctx, tx, a); err != nil {
			return uuid.Nil, err
		}
		m := gen.FnbDepositInsertParams{Kind: "FORFEIT", Amount: left.Neg(), IdempotencyKey: text(key), RequestHash: text(h)}
		if fate != policyForfeit {
			kind, name, err := moneyMethod(ctx, tx, a, in.MethodID, ref)
			if err != nil {
				return uuid.Nil, err
			}
			m.Kind, m.Method, m.MethodID, m.RefNo = "REFUND", text(kind), pgtype.UUID{Bytes: in.MethodID, Valid: true}, ref
			details["method"] = name
		}
		ap, err := s.approveEdit(ctx, tx, a, a.OutletID, in.Approval)
		if err != nil {
			return uuid.Nil, err
		}
		m.ApprovedBy = pgtype.UUID{Bytes: ap.ID, Valid: true}
		if err := moveDeposit(ctx, q, a, &bal[0], m); err != nil {
			return uuid.Nil, err
		}
		details["deposit"], details["amount"], details["approver_id"], details["approver"] = fate, left.StringFixed(2), ap.ID.String(), ap.Name
		return id, auditReservation(ctx, tx, a, action, id, r.Name, details)
	})
}

// ---- DP di pesanan dan nota ----

// lockDeposits mengunci semua reservasi yang DP-nya menempel ke pesanan ini (termasuk lewat gabung meja) dan membaca saldonya.
func lockDeposits(ctx context.Context, q *gen.Queries, tenant, order uuid.UUID) ([]gen.FnbDepositBalancesRow, error) {
	ids, err := q.FnbReservationLockByOrder(ctx, gen.FnbReservationLockByOrderParams{TenantID: tenant, OrderID: order})
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	return q.FnbDepositBalances(ctx, gen.FnbDepositBalancesParams{TenantID: tenant, Ids: ids})
}

// depositPayment = baris pembayaran nota dari DP: seluruh DP, paling banyak sebesar total nota. false = tidak ada DP.
func depositPayment(ctx context.Context, q *gen.Queries, tenant uuid.UUID, deposits []gen.FnbDepositBalancesRow, total dec) (normPayment, bool, error) {
	sum := decimal.Zero
	for _, d := range deposits {
		sum = sum.Add(d.Balance)
	}
	if sum = decimal.Min(sum, total); !sum.IsPositive() {
		return normPayment{}, false, nil
	}
	m, err := q.SalesPaymentMethodByKind(ctx, gen.SalesPaymentMethodByKindParams{TenantID: tenant, Kind: wallet.KindReservation})
	return normPayment{method: m.Kind, methodID: &m.ID, name: m.Name, amount: sum, bearer: m.FeeBearer}, true, err
}

// useDeposits mencatat DP yang menjadi pembayaran nota, dari reservasi terlama.
func useDeposits(ctx context.Context, q *gen.Queries, a authz.Actor, deposits []gen.FnbDepositBalancesRow, amount dec, sale uuid.UUID) error {
	for i := range deposits {
		part := decimal.Min(amount, deposits[i].Balance)
		if !part.IsPositive() {
			continue
		}
		if err := moveDeposit(ctx, q, a, &deposits[i], gen.FnbDepositInsertParams{Kind: "USE", Amount: part.Neg(), SaleID: pgtype.UUID{Bytes: sale, Valid: true}}); err != nil {
			return err
		}
		amount = amount.Sub(part)
	}
	return nil
}

// refundLeftover mengembalikan kelebihan DP secara tunai begitu pesanannya lunas (R09b): keluar dari laci shift saat itu.
func refundLeftover(ctx context.Context, tx pgx.Tx, a authz.Actor, deposits []gen.FnbDepositBalancesRow, sale uuid.UUID) error {
	q := gen.New(tx)
	for i := range deposits {
		d := &deposits[i]
		if !d.Balance.IsPositive() {
			continue
		}
		cash, err := q.SalesPaymentMethodByKind(ctx, gen.SalesPaymentMethodByKindParams{TenantID: a.TenantID, Kind: "cash"})
		if err != nil {
			return err
		}
		amount := d.Balance
		if err := moveDeposit(ctx, q, a, d, gen.FnbDepositInsertParams{Kind: "REFUND", Amount: amount.Neg(), Method: text("cash"), MethodID: pgtype.UUID{Bytes: cash.ID, Valid: true},
			SaleID: pgtype.UUID{Bytes: sale, Valid: true}}); err != nil {
			return err
		}
		if err := audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionReservationSettle, Entity: audit.EntityReservation, EntityID: d.ID.String(),
			Details: map[string]any{"deposit": "refund", "amount": amount.StringFixed(2), "method": cash.Name, "sale_id": sale.String()}}); err != nil {
			return err
		}
	}
	return nil
}

// returnDeposits: nota batal, DP yang dipakainya kembali menjadi saldo reservasinya. Bila pesanannya masih terbuka, tagihan berikutnya
// memakainya lagi; bila sudah ditutup, kasir mengembalikannya dari daftar reservasi.
func returnDeposits(ctx context.Context, q *gen.Queries, a authz.Actor, sale uuid.UUID) error {
	ids, err := q.FnbReservationLockBySale(ctx, gen.FnbReservationLockBySaleParams{TenantID: a.TenantID, SaleID: sale})
	if err != nil || len(ids) == 0 {
		return err
	}
	ref := pgtype.UUID{Bytes: sale, Valid: true}
	rows, err := q.FnbDepositBalances(ctx, gen.FnbDepositBalancesParams{TenantID: a.TenantID, Ids: ids, SaleID: ref})
	if err != nil {
		return err
	}
	for i := range rows {
		if rows[i].Used.IsPositive() {
			if err := moveDeposit(ctx, q, a, &rows[i], gen.FnbDepositInsertParams{Kind: "RETURN", Amount: rows[i].Used, SaleID: ref}); err != nil {
				return err
			}
		}
	}
	return nil
}

// orderDeposits = DP yang masih bisa dipakai per pesanan; pesanan tanpa DP tidak ada di map.
func orderDeposits(ctx context.Context, q *gen.Queries, tenant uuid.UUID, orders ...uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := q.FnbOrderDeposits(ctx, gen.FnbOrderDepositsParams{TenantID: tenant, OrderIds: orders})
	out := make(map[uuid.UUID]string, len(rows))
	for _, r := range rows {
		out[r.RootID] = r.Amount.StringFixed(2)
	}
	return out, err
}

// ---- Baca ----

func (s *Service) commitReservation(ctx context.Context, a authz.Actor, fn func(tx pgx.Tx) (uuid.UUID, error)) (Reservation, bool, error) {
	var id uuid.UUID
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) (err error) {
		id, err = fn(tx)
		return err
	})
	var rp replay
	replayed := errors.As(err, &rp)
	if replayed {
		id = rp.id
	} else if err != nil {
		return Reservation{}, false, err
	}
	var out []Reservation
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) (err error) {
		out, err = readReservations(ctx, tx, a, gen.FnbReservationsParams{OnlyID: pgtype.UUID{Bytes: id, Valid: true}})
		return err
	})
	if err == nil && len(out) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Reservation{}, false, err
	}
	return out[0], replayed, nil
}

// Reservations = reservasi satu hari (kosong = hari ini) di outlet aktif, beserta yang terlewat tetapi DP-nya belum selesai.
func (s *Service) Reservations(ctx context.Context, a authz.Actor, date string) (out ReservationDay, err error) {
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		loc, _, err := outletZone(ctx, tx, a)
		if err != nil {
			return err
		}
		now := time.Now().In(loc)
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		day := today
		if date != "" {
			if day, err = time.ParseInLocation(dayLayout, date, loc); err != nil {
				return FieldErrors{"date": sanitize.Invalid}
			}
		}
		out.Date = day.Format(dayLayout)
		if out.Data, err = readReservations(ctx, tx, a, gen.FnbReservationsParams{T0: pgtype.Timestamptz{Time: day, Valid: true}, T1: pgtype.Timestamptz{Time: day.AddDate(0, 0, 1), Valid: true}}); err != nil {
			return err
		}
		out.Unsettled, err = readReservations(ctx, tx, a, gen.FnbReservationsParams{Unsettled: true, T0: pgtype.Timestamptz{Time: today, Valid: true}, T1: pgtype.Timestamptz{Time: today, Valid: true}})
		return err
	})
	return out, err
}

func readReservations(ctx context.Context, tx pgx.Tx, a authz.Actor, p gen.FnbReservationsParams) ([]Reservation, error) {
	q := gen.New(tx)
	p.TenantID, p.OutletID = a.TenantID, a.OutletID
	out := []Reservation{}
	rows, err := q.FnbReservations(ctx, p)
	if err != nil || len(rows) == 0 {
		return out, err
	}
	loc, policy, err := outletZone(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	var ids, orders []uuid.UUID
	for _, r := range rows {
		ids = append(ids, r.ID)
		if r.OrderID.Valid {
			orders = append(orders, r.OrderID.Bytes)
		}
	}
	moves, err := q.FnbReservationMoves(ctx, gen.FnbReservationMovesParams{TenantID: a.TenantID, OutletID: a.OutletID, ReservationIds: ids})
	if err != nil {
		return nil, err
	}
	finals, err := q.FnbOrderFinalStatus(ctx, gen.FnbOrderFinalStatusParams{TenantID: a.TenantID, OrderIds: orders})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		v := Reservation{ID: r.ID, Name: r.Name, Phone: r.Phone, Guests: int(r.Guests), At: r.ReservedAt.Time.In(loc).Format(dayTimeLayout), TableID: uuidPtr(r.TableID), TableName: r.TableName,
			Note: r.Note, Status: r.Status, Held: r.Status == "booked" && r.TableID.Valid && time.Since(r.ReservedAt.Time).Abs() < reservedHold, OrderID: uuidPtr(r.OrderID),
			Deposit: r.Balance.StringFixed(2), CreatedBy: r.CreatedBy, Moves: []ReservationMove{}}
		if i := slices.IndexFunc(finals, func(f gen.FnbOrderFinalStatusRow) bool {
			return r.OrderID.Valid && f.StartID == uuid.UUID(r.OrderID.Bytes)
		}); i >= 0 {
			v.OrderStatus = finals[i].Status
		}
		if r.Balance.IsPositive() {
			v.Settle = settleOf(v.OrderStatus, policy)
		}
		for _, m := range moves {
			if m.ReservationID == r.ID {
				v.Moves = append(v.Moves, ReservationMove{Kind: m.Kind, Amount: m.Amount.StringFixed(2), Method: m.Method, RefNo: m.RefNo, Actor: m.Actor, Approver: m.Approver, SaleDocNo: m.SaleDocNo, At: m.CreatedAt.Time})
			}
		}
		out = append(out, v)
	}
	return out, nil
}
