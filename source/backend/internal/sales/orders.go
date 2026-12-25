package sales

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	gen "aciraba/internal/gen"
	"aciraba/internal/menuoption"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/sanitize"
)

// Pesanan terbuka Mode Restoran (FR-RES-02/06). Item hanya bertambah lewat kiriman; harga tidak disimpan, melainkan dihitung
// price() setiap kali dibuka dan saat dibayar. Semua perubahan mengunci baris pesanan, jadi perangkat yang serentak antre.
//
// Nota hasil pesanan adalah nota biasa. Diedit → pesanan menunjuk revisinya; dibatalkan → pesanan tetap tertutup dan
// menunjuk nota batal itu (tidak dibuka lagi; bila perlu ditagih ulang, buat pesanan baru).
var (
	ErrFnbDisabled = errors.New("Mode Restoran tidak aktif di outlet ini")
	ErrOrderClosed = errors.New("pesanan sudah dibayar atau dibatalkan")
)

const maxOrderLabel = 60

// OrderInput = pesanan baru beserta kiriman item pertamanya.
type OrderInput struct {
	ServiceType string   `json:"service_type"` // dine_in | takeaway
	Label       string   `json:"label"`        // nama bebas, boleh kosong
	Lines       []LineIn `json:"lines"`
}

type Order struct {
	ID           uuid.UUID  `json:"id"`
	QueueNo      int        `json:"queue_no"`
	Day          string     `json:"day"`
	ServiceType  string     `json:"service_type"`
	Label        string     `json:"label"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"created_at"`
	SaleID       *uuid.UUID `json:"sale_id,omitempty"`
	CancelReason string     `json:"cancel_reason,omitempty"`
	LineCount    int        `json:"line_count"`
	// Quote = isi dan total pesanan yang masih terbuka (tidak ada di daftar).
	Quote *Quote `json:"quote,omitempty"`
}

func orderHash(prefix string, n norm) string {
	sum := sha256.Sum256([]byte(prefix + "|" + n.hash()))
	return hex.EncodeToString(sum[:])
}

// normalizeOrderLines memeriksa kiriman item. Potongan dan ubah harga butuh PIN dan hanya berlaku di nota.
func normalizeOrderLines(lines []LineIn) (norm, FieldErrors) {
	n, f := normalize(Request{Lines: lines})
	for i, l := range n.lines {
		if l.override != nil {
			f[fmt.Sprintf("lines.%d.unit_price", i)] = sanitize.Invalid
		}
		if l.discount.IsPositive() {
			f[fmt.Sprintf("lines.%d.discount", i)] = sanitize.Invalid
		}
	}
	return n, f
}

// CreateOrder membuka pesanan. replayed=true bila kunci yang sama sudah pernah membuatnya.
func (s *Service) CreateOrder(ctx context.Context, a authz.Actor, key string, in OrderInput) (Order, bool, error) {
	if !idemKeyPattern.MatchString(key) {
		return Order{}, false, ErrKeyRequired
	}
	n, f := normalizeOrderLines(in.Lines)
	if in.ServiceType != "dine_in" && in.ServiceType != "takeaway" {
		f["service_type"] = sanitize.Invalid
	}
	label, ok := sanitize.Text(in.Label)
	if !ok || utf8.RuneCountInString(label) > maxOrderLabel {
		f["label"] = sanitize.Invalid
	}
	if len(f) > 0 {
		return Order{}, false, f
	}
	h := orderHash("order|"+a.OutletID.String()+"|"+in.ServiceType+"|"+label, n)
	return s.commitOrder(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		out, err := q.FnbOrderOutlet(ctx, gen.FnbOrderOutletParams{TenantID: a.TenantID, ID: a.OutletID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return uuid.Nil, ErrOutletInactive
		case err != nil:
			return uuid.Nil, err
		}
		if err := orderReplay(ctx, q, a.TenantID, key, h); err != nil {
			return uuid.Nil, err
		}
		if !out.Active {
			return uuid.Nil, ErrOutletInactive
		}
		if !out.FnbEnabled {
			return uuid.Nil, ErrFnbDisabled
		}
		no, err := q.FnbOrderNextNo(ctx, gen.FnbOrderNextNoParams{TenantID: a.TenantID, OutletID: a.OutletID, Day: out.LocalDay})
		if err != nil {
			return uuid.Nil, err
		}
		id, err := q.FnbOrderInsert(ctx, gen.FnbOrderInsertParams{TenantID: a.TenantID, OutletID: a.OutletID, Day: out.LocalDay, QueueNo: no, ServiceType: in.ServiceType, Label: label})
		if err != nil {
			return uuid.Nil, err
		}
		if err := s.addBatch(ctx, tx, a, id, key, h, n); err != nil {
			return uuid.Nil, err
		}
		return id, audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionFnbOrderCreate, Entity: audit.EntityFnbOrder, EntityID: id.String(),
			Details: map[string]any{"queue_no": no, "service_type": in.ServiceType, "label": label, "lines": len(n.lines)}})
	})
}

// AddOrderLines menambah satu kiriman item ke pesanan yang masih terbuka.
func (s *Service) AddOrderLines(ctx context.Context, a authz.Actor, id uuid.UUID, key string, lines []LineIn) (Order, bool, error) {
	if !idemKeyPattern.MatchString(key) {
		return Order{}, false, ErrKeyRequired
	}
	n, f := normalizeOrderLines(lines)
	if len(f) > 0 {
		return Order{}, false, f
	}
	h := orderHash("order_lines|"+id.String(), n)
	return s.commitOrder(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		o, err := lockOrder(ctx, q, a, id)
		if err != nil {
			return uuid.Nil, err
		}
		if err := orderReplay(ctx, q, a.TenantID, key, h); err != nil {
			return uuid.Nil, err
		}
		if o.Status != "open" {
			return uuid.Nil, ErrOrderClosed
		}
		return id, s.addBatch(ctx, tx, a, id, key, h, n)
	})
}

// commitOrder menjalankan fn dalam satu transaksi lalu membaca kembali pesanannya; replay = kunci sudah pernah dipakai.
func (s *Service) commitOrder(ctx context.Context, a authz.Actor, fn func(tx pgx.Tx) (uuid.UUID, error)) (Order, bool, error) {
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
		return Order{}, false, err
	}
	o, err := s.GetOrder(ctx, a, id)
	return o, replayed, err
}

func orderReplay(ctx context.Context, q *gen.Queries, tenant uuid.UUID, key, h string) error {
	ex, err := q.FnbOrderBatchByKey(ctx, gen.FnbOrderBatchByKeyParams{TenantID: tenant, IdempotencyKey: key})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil
	case err != nil:
		return err
	case ex.RequestHash != h:
		return ErrKeyMismatch
	}
	return replay{ex.OrderID}
}

// lockOrder mengunci pesanan di outlet aktif pemanggil (outlet/tenant lain = tidak ditemukan).
func lockOrder(ctx context.Context, q *gen.Queries, a authz.Actor, id uuid.UUID) (gen.FnbOrderLockRow, error) {
	o, err := q.FnbOrderLock(ctx, gen.FnbOrderLockParams{TenantID: a.TenantID, OutletID: a.OutletID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return o, ErrNotFound
	}
	return o, err
}

// sentLines membaca item pesanan sebagai baris hitung.
func sentLines(ctx context.Context, q *gen.Queries, tenant, order uuid.UUID) ([]normLine, []gen.FnbOrderLinesRow, error) {
	rows, err := q.FnbOrderLines(ctx, gen.FnbOrderLinesParams{TenantID: tenant, OrderID: order})
	if err != nil {
		return nil, nil, err
	}
	out := make([]normLine, 0, len(rows))
	for _, r := range rows {
		sel := menuoption.Parse(r.Options)
		out = append(out, normLine{in: LineIn{ItemID: r.ItemID, UnitID: &r.UnitID}, qty: r.Qty, note: r.Note, optSig: menuoption.Signature(menuoption.IDs(sel)), sent: &sel})
	}
	return out, rows, nil
}

// addBatch menyimpan satu kiriman. Baris pesanan sudah dikunci (atau baru dibuat) oleh pemanggil.
func (s *Service) addBatch(ctx context.Context, tx pgx.Tx, a authz.Actor, order uuid.UUID, key, h string, n norm) error {
	q := gen.New(tx)
	sent, rows, err := sentLines(ctx, q, a.TenantID, order)
	if err != nil {
		return err
	}
	batchNo := int32(1)
	if len(rows) > 0 {
		batchNo = rows[len(rows)-1].BatchNo + 1
	}
	if len(n.lines)+len(sent) > maxLines {
		return FieldErrors{"lines": codeTooMany}
	}
	// Item baru dihitung bersama isi pesanan (stok dan grosir memakai jumlah gabungan). Item baru di depan, jadi indeks
	// galat lines.N = baris kiriman klien.
	fresh := n.lines
	n.lines = append(append([]normLine(nil), fresh...), sent...)
	quote, err := s.quoteTx(ctx, tx, a, n, nil, uuid.Nil)
	if err != nil {
		return err
	}
	for i := range fresh {
		if issue := quote.Lines[i].Issue; issue != "" {
			return FieldErrors{fmt.Sprintf("lines.%d.item_id", i): issue}
		}
	}
	added, err := q.FnbOrderBatchInsert(ctx, gen.FnbOrderBatchInsertParams{TenantID: a.TenantID, OrderID: order, BatchNo: batchNo, IdempotencyKey: key, RequestHash: h,
		CreatedBy: pgtype.UUID{Bytes: a.UserID, Valid: a.UserID != uuid.Nil}})
	if err != nil {
		return err
	}
	if added == 0 { // kunci yang sama baru saja dipakai permintaan serentak: batalkan yang ini
		if err := orderReplay(ctx, q, a.TenantID, key, h); err != nil {
			return err
		}
		return ErrKeyMismatch
	}
	for i, l := range fresh {
		ql := quote.Lines[i]
		options, err := json.Marshal(ql.Options)
		if err != nil {
			return err
		}
		if err := q.FnbOrderLineInsert(ctx, gen.FnbOrderLineInsertParams{TenantID: a.TenantID, OrderID: order, BatchNo: batchNo, Position: int32(i + 1),
			ItemID: ql.ItemID, UnitID: ql.UnitID, Qty: l.qty, Note: l.note, Options: options}); err != nil {
			return err
		}
	}
	return nil
}

// OpenOrders = pesanan terbuka di outlet aktif, terlama dulu.
func (s *Service) OpenOrders(ctx context.Context, a authz.Actor) ([]Order, error) {
	out := []Order{}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		rows, err := gen.New(tx).FnbOrdersOpen(ctx, gen.FnbOrdersOpenParams{TenantID: a.TenantID, OutletID: a.OutletID})
		for _, r := range rows {
			out = append(out, Order{ID: r.ID, QueueNo: int(r.QueueNo), Day: r.Day.Time.Format("2006-01-02"), ServiceType: r.ServiceType, Label: r.Label,
				Status: "open", CreatedAt: r.CreatedAt.Time, LineCount: int(r.LineCount)})
		}
		return err
	})
	return out, err
}

func (s *Service) GetOrder(ctx context.Context, a authz.Actor, id uuid.UUID) (Order, error) {
	return s.quoteOrder(ctx, a, id, norm{})
}

// QuoteOrder = pratinjau total pesanan dengan isian kasir (pajak, member, kupon, biaya lain). in.Lines = item yang BELUM
// dikirim; di jawaban item itu berada di depan, disusul isi pesanan.
func (s *Service) QuoteOrder(ctx context.Context, a authz.Actor, id uuid.UUID, in Request) (Order, error) {
	in.Payments = nil
	n, f := normalizeOrder(in)
	if len(f) > 0 {
		return Order{}, f
	}
	return s.quoteOrder(ctx, a, id, n)
}

// normalizeOrder = normalize tanpa mewajibkan baris (isi pesanan ada di server).
func normalizeOrder(in Request) (norm, FieldErrors) {
	in.Offline, in.OccurredAt = false, nil // pesanan selalu dibayar online
	n, f := normalize(in)
	if len(in.Lines) == 0 {
		delete(f, "lines")
	}
	return n, f
}

func (s *Service) quoteOrder(ctx context.Context, a authz.Actor, id uuid.UUID, n norm) (Order, error) {
	var out Order
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		o, err := q.FnbOrderGet(ctx, gen.FnbOrderGetParams{TenantID: a.TenantID, OutletID: a.OutletID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		sent, _, err := sentLines(ctx, q, a.TenantID, id)
		if err != nil {
			return err
		}
		out = Order{ID: o.ID, QueueNo: int(o.QueueNo), Day: o.Day.Time.Format("2006-01-02"), ServiceType: o.ServiceType, Label: o.Label, Status: o.Status,
			CreatedAt: o.CreatedAt.Time, CancelReason: o.CancelReason, LineCount: len(sent)}
		if o.SaleID.Valid {
			v := uuid.UUID(o.SaleID.Bytes)
			out.SaleID = &v
		}
		if o.Status != "open" {
			return nil
		}
		n.lines = append(n.lines, sent...)
		quote, err := s.quoteTx(ctx, tx, a, n, nil, uuid.Nil)
		out.Quote = &quote
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// PayOrder menjadikan pesanan satu nota dan menutupnya dalam satu transaksi. Item diambil dari pesanan; in.Lines ditolak.
func (s *Service) PayOrder(ctx context.Context, a authz.Actor, id uuid.UUID, key string, in Request) (sale Sale, replayed bool, err error) {
	if !idemKeyPattern.MatchString(key) {
		return Sale{}, false, ErrKeyRequired
	}
	n, f := normalizeOrder(in)
	if len(in.Lines) > 0 {
		f["lines"] = sanitize.Invalid
	}
	if len(f) > 0 {
		return Sale{}, false, f
	}
	if n.eraPolled, err = s.pollExternalPayments(ctx, a.TenantID, n); err != nil {
		return Sale{}, false, err
	}
	return s.commitSale(ctx, a, key, func(tx pgx.Tx) error {
		q := gen.New(tx)
		o, err := lockOrder(ctx, q, a, id)
		if err != nil {
			return err
		}
		if n.lines, _, err = sentLines(ctx, q, a.TenantID, id); err != nil {
			return err
		}
		h := orderHash("order_pay|"+id.String(), n)
		if err := replayOf(ctx, q, a.TenantID, key, h); err != nil {
			return err
		}
		if o.Status != "open" {
			return ErrOrderClosed
		}
		if err := s.save(ctx, tx, a, n, key, h, in.Approval, nil); err != nil {
			return err
		}
		ex, err := q.SalesByIdemKey(ctx, gen.SalesByIdemKeyParams{TenantID: a.TenantID, IdempotencyKey: key})
		if err != nil {
			return err
		}
		return q.FnbOrderMarkPaid(ctx, gen.FnbOrderMarkPaidParams{TenantID: a.TenantID, ID: id, SaleID: pgtype.UUID{Bytes: ex.ID, Valid: true}})
	})
}

// CancelOrder membatalkan pesanan terbuka dengan alasan (tercatat di audit beserta itemnya).
func (s *Service) CancelOrder(ctx context.Context, a authz.Actor, id uuid.UUID, reason string) (Order, error) {
	reason, f := cleanReason(reason)
	if len(f) > 0 {
		return Order{}, f
	}
	o, _, err := s.commitOrder(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		o, err := lockOrder(ctx, q, a, id)
		if err != nil {
			return uuid.Nil, err
		}
		if o.Status != "open" {
			return uuid.Nil, ErrOrderClosed
		}
		_, rows, err := sentLines(ctx, q, a.TenantID, id)
		if err != nil {
			return uuid.Nil, err
		}
		if err := q.FnbOrderCancel(ctx, gen.FnbOrderCancelParams{TenantID: a.TenantID, ID: id, Reason: pgtype.Text{String: reason, Valid: true}}); err != nil {
			return uuid.Nil, err
		}
		items := make([]map[string]string, 0, len(rows))
		for _, r := range rows {
			items = append(items, map[string]string{"name": r.Name, "qty": r.Qty.String()})
		}
		return id, audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionFnbOrderCancel, Entity: audit.EntityFnbOrder, EntityID: id.String(),
			Details: map[string]any{"queue_no": o.QueueNo, "day": o.Day.Time.Format("2006-01-02"), "label": o.Label, "reason": reason, "lines": items}})
	})
	return o, err
}
