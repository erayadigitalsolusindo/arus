package sales

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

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
	ErrOrderClosed = errors.New("pesanan sudah dibayar, dibatalkan, atau digabung")
	// Satu meja memuat paling banyak satu pesanan terbuka; rombongan yang bergabung memakai gabung meja.
	ErrOrderChanged = errors.New("jumlah item sudah berubah di perangkat lain")
	// Sebagian tagihan sudah menjadi nota: bayar sekaligus, batal seluruhnya, dan gabung ke meja lain ditolak.
	ErrOrderPartlyPaid  = errors.New("pesanan sudah dibayar sebagian")
	ErrLinePaid         = errors.New("item sudah dibayar")
	ErrTableOccupied    = errors.New("meja sedang dipakai pesanan lain")
	ErrTableUnavailable = errors.New("meja tidak ada atau sudah diarsipkan")
)

const maxOrderLabel = 60

// OrderInput = pesanan baru beserta kiriman item pertamanya.
type OrderInput struct {
	ServiceType string   `json:"service_type"` // dine_in | takeaway
	Label       string   `json:"label"`        // nama bebas, boleh kosong
	Lines       []LineIn `json:"lines"`
	// TableID = meja di outlet aktif (opsional; hanya dine_in).
	TableID *uuid.UUID `json:"table_id"`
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
	TableID      *uuid.UUID `json:"table_id,omitempty"`
	TableName    string     `json:"table_name,omitempty"`
	// MergedInto = pesanan yang sekarang memuat item pesanan ini (status merged).
	MergedInto *uuid.UUID `json:"merged_into,omitempty"`
	// Total berjalan tanpa isian kasir, termasuk yang sudah dibayar; hanya di daftar. Kosong = harganya tidak bisa dihitung.
	Total string `json:"total,omitempty"`
	// Paid = jumlah nota split bill yang sudah dibayar; kosong = belum ada.
	Paid string `json:"paid,omitempty"`
	// Deposit = DP reservasi yang akan memotong tagihan berikutnya (bukan bagian dari Paid); kosong = tidak ada. Sisa yang ditagih =
	// Total − Paid − Deposit di daftar, atau Quote.Total − Deposit, paling sedikit nol (kelebihannya dikembalikan ke tamu).
	Deposit string `json:"deposit,omitempty"`
	// Cancels = item yang dibatalkan (termasuk dari pesanan yang digabung ke dalamnya); tidak ikut Quote. Tidak ada di daftar.
	Cancels []ItemCancel `json:"cancels,omitempty"`
	// Quote = isi dan total pesanan yang masih terbuka (tidak ada di daftar); hanya bagian yang belum dibayar.
	Quote *Quote `json:"quote,omitempty"`
}

type ItemCancel struct {
	Name       string    `json:"name"`
	Qty        string    `json:"qty"`
	Reason     string    `json:"reason"`
	By         string    `json:"by"`
	ApprovedBy string    `json:"approved_by"`
	At         time.Time `json:"at"`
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
	head := "order|" + a.OutletID.String() + "|" + in.ServiceType + "|" + label
	var tableID uuid.UUID
	if in.TableID != nil {
		tableID = *in.TableID
		head += "|" + tableID.String()
		if in.ServiceType == "takeaway" {
			f["table_id"] = sanitize.Invalid
		}
	}
	if len(f) > 0 {
		return Order{}, false, f
	}
	h := orderHash(head, n)
	return s.commitOrder(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		out, err := q.FnbOrderOutlet(ctx, gen.FnbOrderOutletParams{TenantID: a.TenantID, ID: a.OutletID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return uuid.Nil, ErrOutletInactive
		case err != nil:
			return uuid.Nil, err
		}
		// Meja dikunci sebelum kunci idempoten dicek: kiriman ulang yang serentak mendapat pesanannya, bukan "meja terisi".
		var tableErr error
		if in.TableID != nil {
			_, tableErr = claimTable(ctx, q, a, tableID, uuid.Nil)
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
		if tableErr != nil {
			return uuid.Nil, tableErr
		}
		no, err := q.FnbOrderNextNo(ctx, gen.FnbOrderNextNoParams{TenantID: a.TenantID, OutletID: a.OutletID, Day: out.LocalDay})
		if err != nil {
			return uuid.Nil, err
		}
		id, err := q.FnbOrderInsert(ctx, gen.FnbOrderInsertParams{TenantID: a.TenantID, OutletID: a.OutletID, Day: out.LocalDay, QueueNo: no, ServiceType: in.ServiceType, Label: label,
			TableID: pgtype.UUID{Bytes: tableID, Valid: in.TableID != nil}})
		if err != nil {
			return uuid.Nil, err
		}
		if err := s.addBatch(ctx, tx, a, id, nil, key, h, n); err != nil {
			return uuid.Nil, err
		}
		return id, audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionFnbOrderCreate, Entity: audit.EntityFnbOrder, EntityID: id.String(),
			Details: map[string]any{"queue_no": no, "service_type": in.ServiceType, "label": label, "lines": len(n.lines)}})
	})
}

// claimTable mengunci meja di outlet aktif dan memastikan bisa ditempati; mengembalikan namanya. reservation = reservasi yang tamunya
// sedang datang; meja yang ditahan untuk reservasi lain ditolak.
func claimTable(ctx context.Context, q *gen.Queries, a authz.Actor, id, reservation uuid.UUID) (string, error) {
	t, err := q.FnbTableLock(ctx, gen.FnbTableLockParams{TenantID: a.TenantID, OutletID: a.OutletID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !t.Active) {
		return "", ErrTableUnavailable
	}
	if err != nil {
		return "", err
	}
	busy, err := q.FnbTableOccupied(ctx, gen.FnbTableOccupiedParams{TenantID: a.TenantID, TableID: id})
	if err == nil && busy {
		err = ErrTableOccupied
	}
	if err != nil {
		return "", err
	}
	held, err := tableReserved(ctx, q, a.TenantID, id, reservation, time.Now(), reservedHold)
	if err == nil && held {
		err = ErrTableReserved
	}
	return t.Name, err
}

// MoveOrder memindahkan pesanan terbuka ke meja lain yang kosong. Aman diulang: sudah di meja itu = tidak ada perubahan.
func (s *Service) MoveOrder(ctx context.Context, a authz.Actor, id, table uuid.UUID) (Order, error) {
	o, _, err := s.commitOrder(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		o, err := lockOrder(ctx, q, a, id)
		if err != nil {
			return uuid.Nil, err
		}
		if o.Status != "open" {
			return uuid.Nil, ErrOrderClosed
		}
		if o.ServiceType != "dine_in" {
			return uuid.Nil, FieldErrors{"table_id": sanitize.Invalid}
		}
		if o.TableID.Valid && o.TableID.Bytes == table {
			return id, nil
		}
		to, err := claimTable(ctx, q, a, table, uuid.Nil)
		if err != nil {
			return uuid.Nil, err
		}
		from, err := q.FnbOrderMove(ctx, gen.FnbOrderMoveParams{TenantID: a.TenantID, ID: id, TableID: table})
		if err != nil {
			return uuid.Nil, err
		}
		return id, audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionFnbOrderMove, Entity: audit.EntityFnbOrder, EntityID: id.String(),
			Details: map[string]any{"queue_no": o.QueueNo, "label": o.Label, "from": from, "to": to}})
	})
	return o, err
}

// MergeOrder memasukkan semua item pesanan id ke pesanan into lalu menutup id; mejanya menjadi kosong. Mengembalikan pesanan
// into. Aman diulang: sudah digabung ke into = tidak ada perubahan.
func (s *Service) MergeOrder(ctx context.Context, a authz.Actor, id, into uuid.UUID) (Order, error) {
	if id == into {
		return Order{}, FieldErrors{"into": sanitize.Invalid}
	}
	o, _, err := s.commitOrder(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		pair, err := q.FnbOrderLockPair(ctx, gen.FnbOrderLockPairParams{TenantID: a.TenantID, OutletID: a.OutletID, Ids: []uuid.UUID{id, into}})
		if err != nil {
			return uuid.Nil, err
		}
		if len(pair) != 2 {
			return uuid.Nil, ErrNotFound
		}
		src, dst := pair[0], pair[1]
		if src.ID != id {
			src, dst = dst, src
		}
		if src.MergedInto.Valid && src.MergedInto.Bytes == into {
			return into, nil
		}
		if src.Status != "open" || dst.Status != "open" {
			return uuid.Nil, ErrOrderClosed
		}
		// Pesanan tujuan boleh sudah dibayar sebagian: item yang masuk sama seperti item tambahan.
		if paid, err := q.FnbOrderPaidSales(ctx, gen.FnbOrderPaidSalesParams{TenantID: a.TenantID, OrderIds: []uuid.UUID{id}}); err != nil {
			return uuid.Nil, err
		} else if len(paid) > 0 {
			return uuid.Nil, ErrOrderPartlyPaid
		}
		moved, rows, err := sentLines(ctx, q, a.TenantID, id)
		if err != nil {
			return uuid.Nil, err
		}
		kept, _, err := sentLines(ctx, q, a.TenantID, into)
		if err != nil {
			return uuid.Nil, err
		}
		if len(moved)+len(kept) > maxLines {
			return uuid.Nil, FieldErrors{"lines": codeTooMany}
		}
		if err := q.FnbOrderMerge(ctx, gen.FnbOrderMergeParams{TenantID: a.TenantID, ID: id, IntoID: into}); err != nil {
			return uuid.Nil, err
		}
		return into, audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionFnbOrderMerge, Entity: audit.EntityFnbOrder, EntityID: id.String(),
			Details: map[string]any{"queue_no": src.QueueNo, "day": src.Day.Time.Format("2006-01-02"), "label": src.Label, "into": into.String(), "into_queue_no": dst.QueueNo, "into_label": dst.Label, "lines": auditLines(rows)}})
	})
	return o, err
}

func auditLines(rows []gen.FnbOrderLinesRow) []map[string]string {
	items := make([]map[string]string, 0, len(rows))
	for _, r := range rows {
		if r.Qty.IsPositive() {
			items = append(items, map[string]string{"name": r.Name, "qty": r.Qty.String()})
		}
	}
	return items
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
		return id, s.addBatch(ctx, tx, a, id, o.Split, key, h, n)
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

// sentLines membaca item pesanan yang belum dibayar (termasuk dari pesanan yang digabung ke dalamnya) sebagai baris hitung.
// Item yang batal atau lunas seluruhnya hanya ada di rows.
func sentLines(ctx context.Context, q *gen.Queries, tenant, order uuid.UUID) ([]normLine, []gen.FnbOrderLinesRow, error) {
	rows, err := q.FnbOrderLines(ctx, gen.FnbOrderLinesParams{TenantID: tenant, OrderIds: []uuid.UUID{order}})
	if err != nil {
		return nil, nil, err
	}
	return unpaidLines(rows), rows, nil
}

func unpaidLines(rows []gen.FnbOrderLinesRow) []normLine {
	out := make([]normLine, 0, len(rows))
	for _, r := range rows {
		if unpaidQty(r).IsPositive() {
			out = append(out, sentLine(r))
		}
	}
	return out
}

func unpaidQty(r gen.FnbOrderLinesRow) dec { return r.Qty.Sub(r.PaidQty) }

func sentLine(r gen.FnbOrderLinesRow) normLine {
	sel := menuoption.Parse(r.Options)
	l := normLine{in: LineIn{ItemID: r.ItemID, UnitID: &r.UnitID}, qty: unpaidQty(r), note: r.Note, optSig: menuoption.Signature(menuoption.IDs(sel)), sent: &sel}
	if r.PaidQty.IsPositive() {
		l.paid = &linePaid{qty: r.PaidQty, amount: r.PaidAmount, price: r.PaidPrice}
	}
	return l
}

// addBatch menyimpan satu kiriman. Baris pesanan sudah dikunci (atau baru dibuat) oleh pemanggil.
func (s *Service) addBatch(ctx context.Context, tx pgx.Tx, a authz.Actor, order uuid.UUID, split []byte, key, h string, n norm) error {
	q := gen.New(tx)
	fresh := slices.Clone(n.lines)
	rows, _, _, err := n.useOrder(ctx, q, a.TenantID, order, split)
	if err != nil {
		return err
	}
	batchNo := int32(1)
	for _, r := range rows {
		if r.OrderID == order { // kiriman dari pesanan yang digabung punya nomornya sendiri
			batchNo = max(batchNo, r.BatchNo+1)
		}
	}
	if len(n.lines) > maxLines {
		return FieldErrors{"lines": codeTooMany}
	}
	// Item baru dihitung bersama isi pesanan (stok dan grosir memakai jumlah gabungan). Item baru di depan, jadi indeks
	// galat lines.N = baris kiriman klien.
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
		if err := insertOrderLine(ctx, q, a.TenantID, order, batchNo, i+1, ql.ItemID, ql.UnitID, l.qty, l.note, ql.Options); err != nil {
			return err
		}
	}
	return nil
}

// sendToKitchen mencatat jualan langsung (tanpa pesanan terbuka) di outlet Mode Restoran sebagai pesanan yang sudah lunas:
// itemnya sampai ke dapur lewat jalur yang sama dan notanya mendapat nomor antrean.
func sendToKitchen(ctx context.Context, q *gen.Queries, a authz.Actor, n norm, sale uuid.UUID, day pgtype.Date, lines []calcLine) error {
	no, err := q.FnbOrderNextNo(ctx, gen.FnbOrderNextNoParams{TenantID: a.TenantID, OutletID: a.OutletID, Day: day})
	if err != nil {
		return err
	}
	in := gen.FnbOrderInsertPaidParams{TenantID: a.TenantID, OutletID: a.OutletID, Day: day, QueueNo: no, ServiceType: n.service, SaleID: pgtype.UUID{Bytes: sale, Valid: true}}
	if in.ServiceType == "" {
		in.ServiceType = "takeaway"
	}
	if n.table != nil {
		in.TableID = pgtype.UUID{Bytes: *n.table, Valid: true}
	}
	id, err := q.FnbOrderInsertPaid(ctx, in)
	if err != nil {
		return err
	}
	batch := gen.FnbOrderBatchInsertParams{TenantID: a.TenantID, OrderID: id, BatchNo: 1, IdempotencyKey: "sale:" + sale.String(), CreatedBy: pgtype.UUID{Bytes: a.UserID, Valid: a.UserID != uuid.Nil}}
	if n.occurredAt != nil { // nota offline: lama menunggu dihitung dari waktu jualnya, dan yang sudah lama lewat tidak muncul lagi di dapur
		batch.CreatedAt = pgtype.Timestamptz{Time: *n.occurredAt, Valid: true}
	}
	if _, err := q.FnbOrderBatchInsert(ctx, batch); err != nil {
		return err
	}
	for i, l := range lines {
		if err := insertOrderLine(ctx, q, a.TenantID, id, 1, i+1, l.item.row.ID, l.unitID, l.qty, l.note, l.options); err != nil {
			return err
		}
	}
	return nil
}

func insertOrderLine(ctx context.Context, q *gen.Queries, tenant, order uuid.UUID, batch int32, position int, item, unit uuid.UUID, qty dec, note string, sel []menuoption.Selected) error {
	if sel == nil {
		sel = []menuoption.Selected{}
	}
	options, err := json.Marshal(sel)
	if err != nil {
		return err
	}
	return q.FnbOrderLineInsert(ctx, gen.FnbOrderLineInsertParams{TenantID: tenant, OrderID: order, BatchNo: batch, Position: int32(position),
		ItemID: item, UnitID: unit, Qty: qty, Note: note, Options: options})
}

// OpenOrders = pesanan terbuka di outlet aktif beserta total berjalannya, terlama dulu.
func (s *Service) OpenOrders(ctx context.Context, a authz.Actor) ([]Order, error) {
	out := []Order{}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		rows, err := q.FnbOrdersOpen(ctx, gen.FnbOrdersOpenParams{TenantID: a.TenantID, OutletID: a.OutletID})
		if err != nil || len(rows) == 0 {
			return err
		}
		ids := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		lines, err := q.FnbOrderLines(ctx, gen.FnbOrderLinesParams{TenantID: a.TenantID, OrderIds: ids})
		if err != nil {
			return err
		}
		byOrder, itemIDs, seen := map[uuid.UUID][]gen.FnbOrderLinesRow{}, []uuid.UUID{}, map[uuid.UUID]bool{}
		for _, l := range lines {
			byOrder[l.RootID] = append(byOrder[l.RootID], l)
			if !seen[l.ItemID] {
				seen[l.ItemID] = true
				itemIDs = append(itemIDs, l.ItemID)
			}
		}
		outlet, err := q.SalesOutletInfo(ctx, gen.SalesOutletInfoParams{TenantID: a.TenantID, ID: a.OutletID})
		if err != nil {
			return err
		}
		infos, err := s.loadInfo(ctx, q, a, itemIDs, outlet.FnbEnabled, false)
		if err != nil {
			return err
		}
		paid, err := q.FnbOrderPaidSales(ctx, gen.FnbOrderPaidSalesParams{TenantID: a.TenantID, OrderIds: ids})
		if err != nil {
			return err
		}
		deposits, err := orderDeposits(ctx, q, a.TenantID, ids...)
		if err != nil {
			return err
		}
		for _, r := range rows {
			o := Order{Deposit: deposits[r.ID], ID: r.ID, QueueNo: int(r.QueueNo), Day: r.Day.Time.Format("2006-01-02"), ServiceType: r.ServiceType, Label: r.Label,
				Status: "open", CreatedAt: r.CreatedAt.Time, TableID: uuidPtr(r.TableID), TableName: r.TableName}
			n := norm{service: r.ServiceType}
			if _, err := n.setOrder(byOrder[r.ID], slices.DeleteFunc(slices.Clone(paid), func(p gen.FnbOrderPaidSalesRow) bool { return p.OrderID != r.ID }), r.Split); err != nil {
				return err
			}
			o.LineCount = len(n.lines)
			n.useServiceRate(outlet)
			if _, t, fe := price(n, infos, outlet.TaxStorePct, outlet.TaxGovPct); len(fe) == 0 {
				o.Total = t.total.Add(n.settled.total).StringFixed(2)
			}
			o.Paid = n.settled.paidText()
			out = append(out, o)
		}
		return nil
	})
	return out, err
}

func uuidPtr(v pgtype.UUID) *uuid.UUID {
	if !v.Valid {
		return nil
	}
	id := uuid.UUID(v.Bytes)
	return &id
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
		next := len(n.lines)
		extras := n.splitExtras()
		rows, _, _, err := n.useOrder(ctx, q, a.TenantID, id, o.Split)
		if err != nil {
			return err
		}
		out = Order{ID: o.ID, QueueNo: int(o.QueueNo), Day: o.Day.Time.Format("2006-01-02"), ServiceType: o.ServiceType, Label: o.Label, Status: o.Status,
			CreatedAt: o.CreatedAt.Time, CancelReason: o.CancelReason, LineCount: len(n.lines) - next, Paid: n.settled.paidText(),
			SaleID: uuidPtr(o.SaleID), TableID: uuidPtr(o.TableID), TableName: o.TableName, MergedInto: uuidPtr(o.MergedInto)}
		deposits, err := orderDeposits(ctx, q, a.TenantID, id)
		if err != nil {
			return err
		}
		out.Deposit = deposits[id]
		ids := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		cancels, err := q.FnbCancels(ctx, gen.FnbCancelsParams{TenantID: a.TenantID, LineIds: ids})
		if err != nil {
			return err
		}
		for _, c := range cancels {
			out.Cancels = append(out.Cancels, ItemCancel{Name: c.Name, Qty: c.Qty.String(), Reason: c.Reason, By: c.CancelledBy, ApprovedBy: c.ApprovedBy, At: c.CreatedAt.Time})
		}
		if o.Status != "open" {
			return nil
		}
		if n.settled.count > 0 && len(extras) > 0 {
			return extras
		}
		n.service = o.ServiceType
		quote, err := s.quoteTx(ctx, tx, a, n, nil, uuid.Nil)
		if err != nil {
			return err
		}
		for _, r := range rows { // urutan sama dengan unpaidLines
			if unpaidQty(r).IsPositive() {
				quote.Lines[next].LineID = &r.ID
				next++
			}
		}
		out.Quote = &quote
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return out, nil
}

// OrderBill = tagihan sementara (belum dibayar) dalam bentuk struk, dari hitungan yang sama dengan QuoteOrder. Hanya membaca.
// in.Lines ditolak: item yang belum dikirim belum dipesan. Pesanan yang sudah digabung menghasilkan tagihan pesanan tujuannya.
func (s *Service) OrderBill(ctx context.Context, a authz.Actor, id uuid.UUID, in Request) (Receipt, error) {
	in.Payments = nil
	n, f := normalizeOrder(in)
	if len(in.Lines) > 0 {
		f["lines"] = sanitize.Invalid
	}
	if len(f) > 0 {
		return Receipt{}, f
	}
	o, err := s.quoteOrder(ctx, a, id, n)
	for err == nil && o.MergedInto != nil {
		o, err = s.quoteOrder(ctx, a, *o.MergedInto, n)
	}
	if err != nil {
		return Receipt{}, err
	}
	if o.Quote == nil {
		return Receipt{}, ErrOrderClosed
	}
	return s.billReceipt(ctx, a, o, *o.Quote, n)
}

func (s *Service) billReceipt(ctx context.Context, a authz.Actor, o Order, q Quote, n norm) (Receipt, error) {
	zero := decimal.Zero.StringFixed(2)
	out := Receipt{Bill: true, TableName: o.TableName, Deposit: o.Deposit, Sale: Sale{Status: o.Status, OutletID: a.OutletID, CreatedAt: time.Now(), Note: n.note, QueueNo: o.QueueNo, Revision: 1,
		Lines: q.Lines, Payments: []Payment{}, Vouchers: q.Vouchers, RedeemAmount: q.RedeemAmount, OtherCosts: []CostInfo{},
		Subtotal: q.Subtotal, Discount: q.Discount, ServicePct: q.ServicePct, ServiceTaxable: q.ServiceTaxable, ServiceCharge: q.ServiceCharge,
		TaxStorePct: q.TaxStorePct, TaxGovPct: q.TaxGovPct, TaxStore: q.TaxStore, TaxGov: q.TaxGov, OtherCost: q.OtherCost, Total: q.Total,
		Paid: zero, Change: zero, Surcharge: zero, Receivable: zero}}
	for _, c := range n.costs {
		out.Sale.OtherCosts = append(out.Sale.OtherCosts, CostInfo{Name: c.name, Amount: c.amount.StringFixed(2)})
	}
	if q.Member != nil {
		out.Sale.Member = &MemberInfo{ID: q.Member.ID, Code: q.Member.Code, Name: q.Member.Name}
	}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		var tz string
		var err error
		if out.Store, tz, err = receiptStore(ctx, tx, a.TenantID, a.OutletID); err != nil {
			return err
		}
		out.LocalTime = localTime(out.Sale.CreatedAt, tz)
		return tx.QueryRow(ctx, `SELECT coalesce((SELECT name FROM users WHERE tenant_id = $1 AND id = $2), '')`, a.TenantID, a.UserID).Scan(&out.Sale.CashierName)
	})
	return out, err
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
		if paid, err := q.FnbOrderPaidSales(ctx, gen.FnbOrderPaidSalesParams{TenantID: a.TenantID, OrderIds: []uuid.UUID{id}}); err != nil {
			return err
		} else if len(paid) > 0 {
			return ErrOrderPartlyPaid
		}
		if len(n.lines) == 0 { // tamu reservasi yang belum memesan
			return FieldErrors{"lines": sanitize.Required}
		}
		if n.deposits, err = lockDeposits(ctx, q, a.TenantID, id); err != nil {
			return err
		}
		n.service = o.ServiceType // sesudah hash: jenis dari pesanan, bukan dari isian kasir
		if err := s.save(ctx, tx, a, n, key, h, in.Approval, nil); err != nil {
			return err
		}
		ex, err := q.SalesByIdemKey(ctx, gen.SalesByIdemKeyParams{TenantID: a.TenantID, IdempotencyKey: key})
		if err != nil {
			return err
		}
		if err := q.FnbOrderMarkPaid(ctx, gen.FnbOrderMarkPaidParams{TenantID: a.TenantID, ID: id, SaleID: pgtype.UUID{Bytes: ex.ID, Valid: true}}); err != nil {
			return err
		}
		return refundLeftover(ctx, tx, a, n.deposits, ex.ID)
	})
}

// CancelItemInput = batal satu baris pesanan, seluruhnya atau sebagian. FromQty = jumlah yang dilihat pembatal: bila sudah
// berubah (perangkat lain membatalkan lebih dulu) ditolak, jadi item yang sama tidak batal dua kali.
type CancelItemInput struct {
	LineID   uuid.UUID   `json:"line_id"`
	Qty      json.Number `json:"qty"`
	FromQty  json.Number `json:"from_qty"`
	Reason   string      `json:"reason"`
	Approval *ApprovalIn `json:"approval"`
}

// CancelItem membatalkan item pesanan terbuka dengan alasan + PIN penyetuju. Item terakhir yang batal ikut membatalkan
// pesanannya, supaya tidak ada pesanan kosong yang menahan meja atau menjadi nota nol.
func (s *Service) CancelItem(ctx context.Context, a authz.Actor, id uuid.UUID, key string, in CancelItemInput) (Order, bool, error) {
	if !idemKeyPattern.MatchString(key) {
		return Order{}, false, ErrKeyRequired
	}
	reason, f := cleanReason(in.Reason)
	if f == nil {
		f = FieldErrors{}
	}
	qty, code := parseDec(in.Qty, 3, true)
	if code != "" || !qty.IsPositive() {
		f["qty"] = sanitize.Invalid
	}
	from, code := parseDec(in.FromQty, 3, true)
	if code != "" || qty.GreaterThan(from) {
		f["from_qty"] = sanitize.Invalid
	}
	if len(f) > 0 {
		return Order{}, false, f
	}
	sum := sha256.Sum256([]byte("order_item_cancel|" + id.String() + "|" + in.LineID.String() + "|" + qty.String() + "|" + from.String() + "|" + reason))
	h := hex.EncodeToString(sum[:])
	return s.commitOrder(ctx, a, func(tx pgx.Tx) (uuid.UUID, error) {
		q := gen.New(tx)
		o, err := lockOrder(ctx, q, a, id)
		if err != nil {
			return uuid.Nil, err
		}
		used, err := q.FnbCancelByKey(ctx, gen.FnbCancelByKeyParams{TenantID: a.TenantID, IdempotencyKey: key})
		switch {
		case err == nil && used == h:
			return uuid.Nil, replay{id}
		case err == nil:
			return uuid.Nil, ErrKeyMismatch
		case !errors.Is(err, pgx.ErrNoRows):
			return uuid.Nil, err
		}
		if o.Status != "open" {
			return uuid.Nil, ErrOrderClosed
		}
		sent, rows, err := sentLines(ctx, q, a.TenantID, id)
		if err != nil {
			return uuid.Nil, err
		}
		i := slices.IndexFunc(rows, func(r gen.FnbOrderLinesRow) bool { return r.ID == in.LineID })
		if i < 0 {
			return uuid.Nil, ErrNotFound
		}
		l := rows[i]
		// Bagian yang dibayar per orang (mis. sepertiga porsi) tidak bisa dilepas dari sisanya; tiga dari sepuluh gelas yang sudah
		// dibayar bisa.
		if l.PaidQty.IsPositive() && (!unpaidQty(l).IsPositive() || !l.PaidAmount.Equal(l.PaidPrice.Mul(l.PaidQty).Round(2))) {
			return uuid.Nil, ErrLinePaid
		}
		if !unpaidQty(l).Equal(from) {
			return uuid.Nil, ErrOrderChanged
		}
		left := unpaidQty(l).Sub(qty)
		if base := left.Mul(l.Factor); !base.Equal(base.Round(3)) { // sisanya tidak bisa dicatat di stok, jadi tidak bisa dibayar
			return uuid.Nil, FieldErrors{"qty": sanitize.Invalid}
		}
		ap, err := s.approveEdit(ctx, tx, a, a.OutletID, in.Approval)
		if err != nil {
			return uuid.Nil, err
		}
		kitchen, err := lockKitchen(ctx, q, a.TenantID, []gen.FnbOrderLinesRow{l})
		if err != nil {
			return uuid.Nil, err
		}
		added, err := q.FnbCancelInsert(ctx, gen.FnbCancelInsertParams{TenantID: a.TenantID, LineID: l.ID, Qty: qty, Reason: reason, IdempotencyKey: key, RequestHash: h,
			CancelledBy: pgtype.UUID{Bytes: a.UserID, Valid: a.UserID != uuid.Nil}, ApprovedBy: ap.ID})
		if err != nil {
			return uuid.Nil, err
		}
		if added == 0 { // kunci yang sama baru saja dipakai untuk pesanan lain
			return uuid.Nil, ErrKeyMismatch
		}
		last := left.IsZero() && len(sent) == 1
		if last {
			paid, err := q.FnbOrderPaidSales(ctx, gen.FnbOrderPaidSalesParams{TenantID: a.TenantID, OrderIds: []uuid.UUID{id}})
			if err != nil {
				return uuid.Nil, err
			}
			if len(paid) > 0 { // sisanya sudah dibayar: pesanan selesai, bukan batal
				last = false
				err = q.FnbOrderMarkPaid(ctx, gen.FnbOrderMarkPaidParams{TenantID: a.TenantID, ID: id, SaleID: pgtype.UUID{Bytes: paid[len(paid)-1].ID, Valid: true}})
			} else {
				err = q.FnbOrderCancel(ctx, gen.FnbOrderCancelParams{TenantID: a.TenantID, ID: id, Reason: pgtype.Text{String: reason, Valid: true}})
			}
			if err != nil {
				return uuid.Nil, err
			}
		}
		return id, audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionFnbItemCancel, Entity: audit.EntityFnbOrder, EntityID: id.String(),
			Details: map[string]any{"queue_no": o.QueueNo, "day": o.Day.Time.Format("2006-01-02"), "label": o.Label, "name": l.Name, "qty": qty.String(), "from_qty": from.String(),
				"kitchen_status": kitchen[l.ID], "reason": reason, "approver_id": ap.ID.String(), "approver": ap.Name, "order_cancelled": last}})
	})
}

// lockKitchen mengunci status dapur baris-baris itu sampai transaksi selesai (dapur yang menekan status antre) dan membacanya.
func lockKitchen(ctx context.Context, q *gen.Queries, tenant uuid.UUID, lines []gen.FnbOrderLinesRow) (map[uuid.UUID]string, error) {
	ids := make([]uuid.UUID, len(lines))
	for i, l := range lines {
		ids[i] = l.ID
	}
	rows, err := q.KitchenLockStatus(ctx, gen.KitchenLockStatusParams{TenantID: tenant, LineIds: ids})
	out := make(map[uuid.UUID]string, len(rows))
	for _, r := range rows {
		out[r.LineID] = r.Status
	}
	return out, err
}

// CancelOrder membatalkan pesanan terbuka dengan alasan + PIN penyetuju (tercatat di audit beserta itemnya). Semua item
// tersimpan sudah masuk dapur, jadi tanpa PIN ini menjadi jalan memutar batal item.
func (s *Service) CancelOrder(ctx context.Context, a authz.Actor, id uuid.UUID, in VoidInput) (Order, error) {
	reason, f := cleanReason(in.Reason)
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
		if paid, err := q.FnbOrderPaidSales(ctx, gen.FnbOrderPaidSalesParams{TenantID: a.TenantID, OrderIds: []uuid.UUID{id}}); err != nil {
			return uuid.Nil, err
		} else if len(paid) > 0 {
			return uuid.Nil, ErrOrderPartlyPaid
		}
		_, rows, err := sentLines(ctx, q, a.TenantID, id)
		if err != nil {
			return uuid.Nil, err
		}
		ap, err := s.approveEdit(ctx, tx, a, a.OutletID, in.Approval)
		if err != nil {
			return uuid.Nil, err
		}
		rows = slices.DeleteFunc(rows, func(r gen.FnbOrderLinesRow) bool { return !r.Qty.IsPositive() })
		kitchen, err := lockKitchen(ctx, q, a.TenantID, rows)
		if err != nil {
			return uuid.Nil, err
		}
		lines := auditLines(rows)
		for i, r := range rows {
			lines[i]["kitchen_status"] = kitchen[r.ID]
		}
		if err := q.FnbOrderCancel(ctx, gen.FnbOrderCancelParams{TenantID: a.TenantID, ID: id, Reason: pgtype.Text{String: reason, Valid: true}}); err != nil {
			return uuid.Nil, err
		}
		return id, audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionFnbOrderCancel, Entity: audit.EntityFnbOrder, EntityID: id.String(),
			Details: map[string]any{"queue_no": o.QueueNo, "day": o.Day.Time.Format("2006-01-02"), "label": o.Label, "reason": reason, "lines": lines, "approver_id": ap.ID.String(), "approver": ap.Name}})
	})
	return o, err
}
