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

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	gen "aciraba/internal/gen"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/sanitize"
)

// Split bill (FR-RES-10). Yang disimpan di pesanan hanya pembagian sisa yang BELUM dibayar (splitDoc); nominalnya selalu dihitung
// server saat dibaca. Satu tagihan yang dibayar menjadi satu nota biasa, dan bagian tiap nama di dalamnya tersimpan di
// fnb_order_line_payments. Semua perubahan mengunci baris pesanan seperti perubahan pesanan lainnya.

const (
	maxPayers    = 30
	maxPayerName = 40
	maxPortions  = 500 // porsi per baris

	codeSplitUnsupported = "SPLIT_UNSUPPORTED"
	codeSplitLocked      = "SPLIT_LOCKED"
)

// splitDoc = isi fnb_orders.split.
type splitDoc struct {
	Version  int                     `json:"version"` // naik setiap berubah; klien mengirim yang dilihatnya
	Names    []string                `json:"names"`
	Bills    [][]int                 `json:"bills"` // indeks nama yang ditagih bersama; setiap nama ada di tepat satu tagihan
	Lines    map[uuid.UUID]splitLine `json:"lines"`
	Discount dec                     `json:"discount"`
	ApplyTax bool                    `json:"apply_tax"`
}

// splitLine hanya berlaku selama sisa baris masih Qty: item yang dibatalkan, atau kembali karena notanya batal, menjadi belum dibagi.
type splitLine struct {
	Qty    dec   `json:"qty"`
	Payers []int `json:"payers"` // indeks nama; berulang = porsinya lebih banyak
}

// settled = nota-nota pesanan yang sudah dibayar.
type settled struct {
	count                                     int
	base, discount, service, taxStore, taxGov dec
	total, taxStorePct, taxGovPct             dec
}

func (s settled) paidText() string {
	if s.count == 0 {
		return ""
	}
	return s.total.StringFixed(2)
}

// billCalc = baris dan total satu tagihan yang sudah dihitung dari seluruh pesanan.
type billCalc struct {
	lines []calcLine
	t     totals
}

// useOrder menambahkan sisa pesanan yang belum dibayar ke n.lines beserta ketentuan yang sudah terkunci oleh nota pertamanya.
func (n *norm) useOrder(ctx context.Context, q *gen.Queries, tenant, order uuid.UUID, split []byte) ([]gen.FnbOrderLinesRow, []gen.FnbOrderPaidSalesRow, splitDoc, error) {
	rows, err := q.FnbOrderLines(ctx, gen.FnbOrderLinesParams{TenantID: tenant, OrderIds: []uuid.UUID{order}})
	if err != nil {
		return nil, nil, splitDoc{}, err
	}
	paid, err := q.FnbOrderPaidSales(ctx, gen.FnbOrderPaidSalesParams{TenantID: tenant, OrderIds: []uuid.UUID{order}})
	if err != nil {
		return nil, nil, splitDoc{}, err
	}
	doc, err := n.setOrder(rows, paid, split)
	return rows, paid, doc, err
}

func (n *norm) setOrder(rows []gen.FnbOrderLinesRow, paid []gen.FnbOrderPaidSalesRow, split []byte) (splitDoc, error) {
	var doc splitDoc
	if split != nil {
		if err := json.Unmarshal(split, &doc); err != nil {
			return doc, fmt.Errorf("fnb_orders.split: %w", err)
		}
	}
	n.lines = append(n.lines, unpaidLines(rows)...)
	if len(paid) == 0 {
		return doc, nil
	}
	n.paidBase = map[uuid.UUID]dec{}
	for _, r := range rows {
		n.paidBase[r.ItemID] = n.paidBase[r.ItemID].Add(r.PaidQty.Mul(r.Factor))
	}
	for _, p := range paid {
		n.settled.count++
		n.settled.base = n.settled.base.Add(p.Subtotal).Sub(p.Discount)
		n.settled.discount = n.settled.discount.Add(p.Discount)
		n.settled.service = n.settled.service.Add(p.ServiceCharge)
		n.settled.taxStore = n.settled.taxStore.Add(p.TaxStore)
		n.settled.taxGov = n.settled.taxGov.Add(p.TaxGov)
		n.settled.total = n.settled.total.Add(p.Total)
	}
	n.settled.taxStorePct, n.settled.taxGovPct = paid[0].TaxStorePct, paid[0].TaxGovPct
	n.rate = &serviceRate{pct: paid[0].ServicePct, taxable: paid[0].ServiceTaxable}
	n.split, n.applyTax = true, doc.ApplyTax
	n.discount = decimal.Max(decimal.Zero, doc.Discount.Sub(n.settled.discount))
	return doc, nil
}

// splitExtras menolak isian nota yang tidak bisa dibagi per nama. Diskon dan pajak diatur di pembagiannya, bukan saat membayar.
func (n norm) splitExtras() FieldErrors {
	f := FieldErrors{}
	for k, bad := range map[string]bool{"discount": n.discount.IsPositive(), "member_id": n.memberID != nil, "redeem_points": n.redeem > 0,
		"voucher_codes": len(n.vouchers) > 0, "other_costs": n.otherCost.IsPositive(), "credit": n.credit} {
		if bad {
			f[k] = codeSplitUnsupported
		}
	}
	return f
}

// ---- Hitung ----

// share = bagian satu nama.
type share struct{ subtotal, discount, service, taxStore, taxGov, other, total dec }

// portion = bagian satu nama di satu baris (indeks baris).
type portion struct {
	line               int
	qty, amount, exact dec
}

// allocate membagi total menurut bobot: tiap bagian dibulatkan ke rupiah penuh (0,5 ke atas) dari exact, dan sisanya (termasuk sen)
// masuk ke bagian terakhir yang berbobot. exact boleh berbeda dari total: total sudah dikurangi pembulatan bagian yang dibayar
// lebih dulu, sedangkan exact belum, supaya bagian orang lain tidak bergeser. caps (opsional) = batas atas tiap bagian.
func allocate(total, exact dec, weights, caps []dec) []dec {
	out := make([]dec, len(weights))
	if len(weights) == 0 {
		return out
	}
	sum, last, later := decimal.Zero, len(weights)-1, decimal.Zero
	for i, w := range weights {
		if w.IsPositive() {
			sum, last = sum.Add(w), i
		}
	}
	for _, c := range caps {
		later = later.Add(c)
	}
	left := total
	for i, w := range weights {
		if i == last {
			break
		}
		if !w.IsPositive() {
			continue
		}
		v := decimal.Min(exact.Mul(w).DivRound(sum, 12).Round(0), left)
		if caps != nil {
			later = later.Sub(caps[i])
			v = decimal.Max(decimal.Min(v, caps[i]), left.Sub(later)) // yang belakangan harus sanggup menampung sisanya
		}
		out[i], left = v, left.Sub(v)
	}
	out[last] = left
	return out
}

// splitTotals membagi potongan, layanan, pajak, dan biaya lain menurut porsi subtotal.
func splitTotals(subs []dec, t totals) []share {
	base := t.subtotal.Sub(t.discount)
	service := base.Mul(t.servicePct).Div(hundred)
	taxed := base
	if t.serviceTaxable {
		taxed = base.Add(service)
	}
	discount := allocate(t.discount, t.discount, subs, subs)
	services := allocate(t.service, service, subs, nil)
	store := allocate(t.taxStore, taxed.Mul(t.taxStorePct).Div(hundred), subs, nil)
	gov := allocate(t.taxGov, taxed.Mul(t.taxGovPct).Div(hundred), subs, nil)
	other := allocate(t.other, t.other, subs, nil)
	out := make([]share, len(subs))
	for i, s := range subs {
		out[i] = share{subtotal: s, discount: discount[i], service: services[i], taxStore: store[i], taxGov: gov[i], other: other[i],
			total: s.Sub(discount[i]).Add(services[i]).Add(store[i]).Add(gov[i]).Add(other[i])}
	}
	return out
}

func (s share) add(o share) share {
	return share{s.subtotal.Add(o.subtotal), s.discount.Add(o.discount), s.service.Add(o.service), s.taxStore.Add(o.taxStore), s.taxGov.Add(o.taxGov), s.other.Add(o.other), s.total.Add(o.total)}
}

// splitQty membagi qty menurut bobot dalam langkah yang masih bisa dicatat di stok (qty dasar 3 desimal); sisanya di bobot terakhir.
// false = terlalu kecil untuk dibagi sebanyak itu.
func splitQty(qty, factor dec, weights []int) ([]dec, bool) {
	step := decimal.Zero
	for _, s := range []string{"0.001", "0.002", "0.004", "0.005", "0.008", "0.01", "0.02", "0.05", "0.1", "0.2", "0.5", "1"} {
		d := decimal.RequireFromString(s)
		if b := d.Mul(factor); b.Equal(b.Round(3)) {
			step = d
			break
		}
	}
	sum := 0
	for _, w := range weights {
		sum += w
	}
	if step.IsZero() || sum == 0 {
		return nil, false
	}
	out, left, last := make([]dec, len(weights)), qty, 0
	for i, w := range weights {
		if w == 0 {
			continue
		}
		out[i], last = qty.Mul(decimal.NewFromInt(int64(w))).Div(decimal.NewFromInt(int64(sum))).Div(step).Floor().Mul(step), i
		if !out[i].IsPositive() {
			return nil, false
		}
		left = left.Sub(out[i])
	}
	out[last] = out[last].Add(left)
	return out, true
}

// weigh menghitung porsi tiap nama; ada slot tambahan di belakang untuk yang belum dibagi. false = indeks nama tidak dikenal.
func weigh(payers []int, names int) ([]int, bool) {
	w := make([]int, names+1)
	for _, p := range payers {
		if p < 0 || p >= names {
			return nil, false
		}
		w[p]++
	}
	return w, len(payers) > 0 && len(payers) <= maxPortions
}

// addPortions membagi satu baris (qty, amount, exact) ke parts menurut bobotnya.
func addPortions(parts [][]portion, line int, weights []int, qtys []dec, amount, exact dec) {
	w := make([]dec, len(weights))
	sum, last := decimal.Zero, 0
	for i, x := range weights {
		w[i] = decimal.NewFromInt(int64(x))
		sum = sum.Add(w[i])
		if x > 0 {
			last = i
		}
	}
	amounts, left := allocate(amount, exact, w, nil), exact
	for i, x := range weights {
		if x == 0 {
			continue
		}
		e := left
		if i != last {
			e = exact.Mul(w[i]).DivRound(sum, 8)
			left = left.Sub(e)
		}
		parts[i] = append(parts[i], portion{line: line, qty: qtys[i], amount: amounts[i], exact: decimal.Max(e, decimal.Zero)})
	}
}

// splitCalc = pembagian sisa pesanan yang sudah dihitung. Indeks len(doc.Names) = item yang belum dibagi (tanpa nama).
type splitCalc struct {
	doc    splitDoc
	n      norm
	lines  []calcLine
	rows   []gen.FnbOrderLinesRow // sejajar dengan lines
	paid   []gen.FnbOrderPaidSalesRow
	t      totals
	parts  [][]portion // per nama
	shares []share
	bills  [][]int // indeks nama per tagihan
	dp     string  // Split.Deposit
}

func (s *Service) splitOrder(ctx context.Context, tx pgx.Tx, a authz.Actor, id uuid.UUID, service string, raw []byte) (splitCalc, error) {
	q := gen.New(tx)
	c := splitCalc{n: norm{service: service}}
	rows, paid, doc, err := c.n.useOrder(ctx, q, a.TenantID, id, raw)
	if err != nil {
		return c, err
	}
	c.paid, c.doc, c.n.split = paid, doc, true
	deposits, err := orderDeposits(ctx, q, a.TenantID, id)
	if err != nil {
		return c, err
	}
	c.dp = deposits[id]
	if len(paid) == 0 {
		c.n.discount, c.n.applyTax = doc.Discount, doc.ApplyTax
	}
	var ids []uuid.UUID
	for _, r := range rows {
		if unpaidQty(r).IsPositive() { // urutan sama dengan unpaidLines
			c.rows, ids = append(c.rows, r), append(ids, r.ItemID)
		}
	}
	out, err := q.SalesOutletInfo(ctx, gen.SalesOutletInfoParams{TenantID: a.TenantID, ID: a.OutletID})
	if err != nil {
		return c, err
	}
	infos, err := s.loadInfo(ctx, q, a, ids, out.FnbEnabled, false)
	if err != nil {
		return c, err
	}
	c.n.useServiceRate(out)
	var fe FieldErrors
	if c.lines, c.t, fe = price(c.n, infos, out.TaxStorePct, out.TaxGovPct); len(fe) > 0 {
		return c, fe
	}

	names := len(doc.Names)
	c.parts = make([][]portion, names+1)
	for i, r := range c.rows {
		l := c.lines[i]
		w, qtys, ok := []int(nil), []dec(nil), false
		if d, has := doc.Lines[r.ID]; has && d.Qty.Equal(l.qty) {
			if w, ok = weigh(d.Payers, names); ok {
				qtys, ok = splitQty(l.qty, l.factor, w)
			}
		}
		if !ok {
			w, qtys = make([]int, names+1), make([]dec, names+1)
			w[names], qtys[names] = 1, l.qty
		}
		exact := l.unitPrice.Mul(r.Qty).Sub(r.PaidExact)
		addPortions(c.parts, i, w, qtys, l.total, exact)
	}
	c.shares = splitTotals(partTotals(c.parts), c.t)
	c.bills = doc.Bills
	if len(c.parts[names]) > 0 {
		c.bills = append(slices.Clone(doc.Bills), []int{names})
	}
	return c, nil
}

func partTotals(parts [][]portion) []dec {
	out := make([]dec, len(parts))
	for i, ps := range parts {
		for _, p := range ps {
			out[i] = out[i].Add(p.amount)
		}
	}
	return out
}

func (c splitCalc) name(i int) string {
	if i == len(c.doc.Names) {
		return ""
	}
	return c.doc.Names[i]
}

func (c splitCalc) names(bill []int) []string {
	out := []string{}
	for _, i := range bill {
		if i < len(c.doc.Names) {
			out = append(out, c.doc.Names[i])
		}
	}
	return out
}

func (c splitCalc) billShare(bill []int) (sum share) {
	for _, i := range bill {
		sum = sum.add(c.shares[i])
	}
	return sum
}

// rev = sidik jari isi dan nominal satu tagihan. Pembayaran wajib membawanya, jadi yang dibayar selalu yang dilihat kasir.
// Kosong = tidak ada item, tidak bisa dibayar.
func (c splitCalc) rev(bill []int) string {
	h, any := sha256.New(), false
	for _, i := range bill {
		s := c.shares[i]
		fmt.Fprintf(h, "%q|%s|%s|%s|%s|%s\n", c.name(i), s.subtotal, s.discount, s.service, s.taxStore, s.taxGov)
		for _, p := range c.parts[i] {
			any = true
			fmt.Fprintf(h, "%s|%s|%s\n", c.rows[p.line].ID, p.qty, p.amount)
		}
	}
	if !any {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func (c splitCalc) find(rev string) ([]int, bool) {
	i := slices.IndexFunc(c.bills, func(b []int) bool { return rev != "" && c.rev(b) == rev })
	if i < 0 {
		return nil, false
	}
	return c.bills[i], true
}

// ---- Bentuk jawaban ----

type SplitShare struct {
	Name     string `json:"name"`
	Subtotal string `json:"subtotal"`
	Discount string `json:"discount"`
	Service  string `json:"service"`
	TaxStore string `json:"tax_store"`
	TaxGov   string `json:"tax_gov"`
	Total    string `json:"total"`
}

func (s share) view(name string) SplitShare {
	return SplitShare{Name: name, Subtotal: s.subtotal.StringFixed(2), Discount: s.discount.StringFixed(2), Service: s.service.StringFixed(2),
		TaxStore: s.taxStore.StringFixed(2), TaxGov: s.taxGov.StringFixed(2), Total: s.total.StringFixed(2)}
}

// SplitBillView = satu tagihan yang belum dibayar. Rev dikirim balik saat membayar; kosong = belum ada itemnya.
type SplitBillView struct {
	Rev     string       `json:"rev"`
	Members []int        `json:"members"` // indeks Split.Names; kosong = item yang belum dibagi
	Total   SplitShare   `json:"total"`
	Shares  []SplitShare `json:"shares"`
}

type SplitItem struct {
	Line         // qty dan total = sisa yang belum dibayar
	Payers []int `json:"payers"`
}

type SplitPaid struct {
	SaleID uuid.UUID `json:"sale_id"`
	DocNo  string    `json:"doc_no"`
	Names  []string  `json:"names"`
	Total  string    `json:"total"`
}

// Split = pembagian tagihan satu pesanan terbuka. Total = yang sudah dibayar + sisa.
type Split struct {
	Version  int      `json:"version"`
	Names    []string `json:"names"`
	Discount string   `json:"discount"` // untuk seluruh pesanan
	ApplyTax bool     `json:"apply_tax"`
	// Locked = sudah ada nota yang dibayar: diskon dan pajak tidak bisa diubah lagi.
	Locked    bool            `json:"locked"`
	Lines     []SplitItem     `json:"lines"`
	Bills     []SplitBillView `json:"bills"`
	PaidSales []SplitPaid     `json:"paid_sales"`
	Total     string          `json:"total"`
	Paid      string          `json:"paid"`
	Remaining string          `json:"remaining"`
	// Deposit = DP reservasi yang memotong tagihan yang dibayar berikutnya; sisanya terbawa. Tidak mengurangi Remaining.
	Deposit string `json:"deposit,omitempty"`
}

func (c splitCalc) view() Split {
	out := Split{Version: c.doc.Version, Names: c.names(seq(len(c.doc.Names))), Discount: c.doc.Discount.StringFixed(2), ApplyTax: c.doc.ApplyTax, Locked: len(c.paid) > 0,
		Lines: []SplitItem{}, Bills: []SplitBillView{}, PaidSales: []SplitPaid{},
		Total: c.t.total.Add(c.n.settled.total).StringFixed(2), Paid: c.n.settled.total.StringFixed(2), Remaining: c.t.total.StringFixed(2), Deposit: c.dp}
	unassigned := map[int]bool{}
	for _, p := range c.parts[len(c.doc.Names)] {
		unassigned[p.line] = true
	}
	for i, l := range c.lines {
		it := SplitItem{Line: l.view(), Payers: []int{}}
		it.LineID = &c.rows[i].ID
		if !unassigned[i] {
			it.Payers = c.doc.Lines[c.rows[i].ID].Payers
		}
		out.Lines = append(out.Lines, it)
	}
	for _, b := range c.bills {
		v := SplitBillView{Rev: c.rev(b), Members: []int{}, Total: c.billShare(b).view(strings.Join(c.names(b), ", ")), Shares: []SplitShare{}}
		for _, i := range b {
			v.Shares = append(v.Shares, c.shares[i].view(c.name(i)))
			if i < len(c.doc.Names) {
				v.Members = append(v.Members, i)
			}
		}
		out.Bills = append(out.Bills, v)
	}
	for _, p := range c.paid {
		out.PaidSales = append(out.PaidSales, SplitPaid{SaleID: p.ID, DocNo: p.DocNo, Names: append([]string{}, p.Payers...), Total: p.Total.StringFixed(2)})
	}
	return out
}

func seq(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// ---- Use-case ----

func (s *Service) GetSplit(ctx context.Context, a authz.Actor, id uuid.UUID) (Split, error) {
	c, _, err := s.readSplit(ctx, a, id)
	if err != nil {
		return Split{}, err
	}
	return c.view(), nil
}

func (s *Service) readSplit(ctx context.Context, a authz.Actor, id uuid.UUID) (c splitCalc, o gen.FnbOrderGetRow, err error) {
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		o, err = gen.New(tx).FnbOrderGet(ctx, gen.FnbOrderGetParams{TenantID: a.TenantID, OutletID: a.OutletID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if o.Status != "open" {
			return ErrOrderClosed
		}
		c, err = s.splitOrder(ctx, tx, a, id, o.ServiceType, o.Split)
		return err
	})
	return c, o, err
}

// SplitInput = pembagian lengkap sisa tagihan (menggantikan yang tersimpan). Baris yang tidak disebut = belum dibagi.
type SplitInput struct {
	Version  int              `json:"version"` // Split.Version yang dilihat
	Names    []string         `json:"names"`
	Bills    [][]int          `json:"bills"` // nama yang tidak disebut ditagih sendiri
	Lines    []SplitLineInput `json:"lines"`
	Discount json.Number      `json:"discount"`
	ApplyTax bool             `json:"apply_tax"`
}

type SplitLineInput struct {
	LineID uuid.UUID   `json:"line_id"`
	Qty    json.Number `json:"qty"` // sisa qty yang dilihat
	Payers []int       `json:"payers"`
}

func cleanNames(in []string, f FieldErrors) []string {
	if len(in) > maxPayers {
		f["names"] = codeTooMany
		return nil
	}
	out := make([]string, len(in))
	for i, raw := range in {
		name, code := sanitize.Name(raw, maxPayerName)
		if code == "" && slices.ContainsFunc(out[:i], func(x string) bool { return strings.EqualFold(x, name) }) {
			code = codeVoucherDuplicate
		}
		if code != "" {
			f[fmt.Sprintf("names.%d", i)] = code
		}
		out[i] = name
	}
	return out
}

// cleanBills melengkapi pengelompokan tagihan: setiap nama tepat sekali.
func cleanBills(in [][]int, names int, f FieldErrors) [][]int {
	out, seen := [][]int{}, make([]bool, names)
	for i, b := range in {
		if len(b) == 0 {
			continue
		}
		for _, p := range b {
			if p < 0 || p >= names || seen[p] {
				f[fmt.Sprintf("bills.%d", i)] = sanitize.Invalid
				return nil
			}
			seen[p] = true
		}
		b = slices.Clone(b)
		slices.Sort(b)
		out = append(out, b)
	}
	for p, ok := range seen {
		if !ok {
			out = append(out, []int{p})
		}
	}
	slices.SortFunc(out, func(x, y []int) int { return cmp.Compare(x[0], y[0]) })
	return out
}

func (s *Service) SaveSplit(ctx context.Context, a authz.Actor, id uuid.UUID, in SplitInput) (Split, error) {
	f := FieldErrors{}
	doc := splitDoc{Version: in.Version + 1, Lines: map[uuid.UUID]splitLine{}, ApplyTax: in.ApplyTax}
	doc.Names = cleanNames(in.Names, f)
	doc.Bills = cleanBills(in.Bills, len(doc.Names), f)
	var code string
	if doc.Discount, code = parseDec(in.Discount, 2, false); code != "" {
		f["discount"] = code
	}
	for i, l := range in.Lines {
		if len(l.Payers) == 0 {
			continue
		}
		k := fmt.Sprintf("lines.%d.", i)
		qty, code := parseDec(l.Qty, 3, true)
		if code != "" {
			f[k+"qty"] = code
		}
		if _, ok := weigh(l.Payers, len(doc.Names)); !ok {
			f[k+"payers"] = sanitize.Invalid
		}
		doc.Lines[l.LineID] = splitLine{Qty: qty, Payers: l.Payers}
	}
	if len(f) > 0 {
		return Split{}, f
	}
	var out Split
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		o, err := lockOrder(ctx, q, a, id)
		if err != nil {
			return err
		}
		if o.Status != "open" {
			return ErrOrderClosed
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			return err
		}
		var old splitDoc
		if o.Split != nil {
			if err := json.Unmarshal(o.Split, &old); err != nil {
				return err
			}
		}
		if old.Version != in.Version {
			return ErrOrderChanged
		}
		if !canPay(a) && !doc.Discount.Equal(old.Discount) { // pelayan mengatur pembagian, bukan potongan harga
			return FieldErrors{"discount": codeSplitLocked}
		}
		c, err := s.splitOrder(ctx, tx, a, id, o.ServiceType, raw)
		if err != nil {
			return err
		}
		if len(c.paid) > 0 && (!doc.Discount.Equal(old.Discount) || doc.ApplyTax != old.ApplyTax) {
			return FieldErrors{"discount": codeSplitLocked}
		}
		for i, l := range in.Lines {
			if len(l.Payers) == 0 {
				continue
			}
			j := slices.IndexFunc(c.rows, func(r gen.FnbOrderLinesRow) bool { return r.ID == l.LineID })
			if j < 0 || !c.lines[j].qty.Equal(doc.Lines[l.LineID].Qty) {
				return ErrOrderChanged
			}
			w, _ := weigh(l.Payers, len(doc.Names))
			if _, ok := splitQty(c.lines[j].qty, c.lines[j].factor, w); !ok {
				return FieldErrors{fmt.Sprintf("lines.%d.payers", i): sanitize.Invalid}
			}
		}
		if err := c.discountError(); err != nil {
			return err
		}
		out = c.view()
		return q.FnbOrderSetSplit(ctx, gen.FnbOrderSetSplitParams{TenantID: a.TenantID, ID: id, Split: raw})
	})
	return out, err
}

// discountError: potongan diperiksa terhadap seluruh pesanan selama belum ada yang dibayar; sesudah itu sudah terkunci.
func (c splitCalc) discountError() error {
	if len(c.paid) > 0 {
		return nil
	}
	if c.doc.Discount.GreaterThan(c.t.subtotal) {
		return FieldErrors{"discount": codeDiscountOver}
	}
	if fe := manualDiscountError(c.lines, c.t); len(fe) > 0 {
		return fe
	}
	return nil
}

// SplitPayInput = pembayaran satu tagihan. Hanya pembayaran, catatan, salesman, dan persetujuan yang dipakai dari Request.
type SplitPayInput struct {
	Request
	Rev string `json:"rev"`
}

// PaySplit menjadikan satu tagihan satu nota. Pesanan selesai bila tidak ada sisa.
func (s *Service) PaySplit(ctx context.Context, a authz.Actor, id uuid.UUID, key string, in SplitPayInput) (sale Sale, replayed bool, err error) {
	if !idemKeyPattern.MatchString(key) {
		return Sale{}, false, ErrKeyRequired
	}
	in.ServiceType, in.TableID, in.ApplyTax = "", nil, false // dari pesanan dan pembagiannya
	n, f := normalizeOrder(in.Request)
	if len(in.Lines) > 0 {
		f["lines"] = sanitize.Invalid
	}
	for k, code := range n.splitExtras() {
		f[k] = code
	}
	if len(f) > 0 {
		return Sale{}, false, f
	}
	h := orderHash("order_split_pay|"+id.String()+"|"+in.Rev, n)
	if n.eraPolled, err = s.pollExternalPayments(ctx, a.TenantID, n); err != nil {
		return Sale{}, false, err
	}
	return s.commitSale(ctx, a, key, func(tx pgx.Tx) error {
		q := gen.New(tx)
		o, err := lockOrder(ctx, q, a, id)
		if err != nil {
			return err
		}
		if err := replayOf(ctx, q, a.TenantID, key, h); err != nil {
			return err
		}
		if o.Status != "open" {
			return ErrOrderClosed
		}
		c, err := s.splitOrder(ctx, tx, a, id, o.ServiceType, o.Split)
		if err != nil {
			return err
		}
		bill, ok := c.find(in.Rev)
		if !ok {
			return ErrOrderChanged
		}
		if err := c.discountError(); err != nil {
			return err
		}
		names := c.names(bill)
		for i, p := range n.payments {
			if p.payer != "" && !slices.Contains(names, p.payer) {
				return FieldErrors{fmt.Sprintf("payments.%d.payer", i): sanitize.Invalid}
			}
		}
		if n.deposits, err = lockDeposits(ctx, q, a.TenantID, id); err != nil {
			return err
		}
		n.service, n.rate = o.ServiceType, c.n.rate
		position := c.bill(bill, &n)
		if err := s.save(ctx, tx, a, n, key, h, in.Approval, nil); err != nil {
			return err
		}
		ex, err := q.SalesByIdemKey(ctx, gen.SalesByIdemKeyParams{TenantID: a.TenantID, IdempotencyKey: key})
		if err != nil {
			return err
		}
		for _, i := range bill {
			for _, p := range c.parts[i] {
				if err := q.FnbLinePaymentInsert(ctx, gen.FnbLinePaymentInsertParams{TenantID: a.TenantID, OrderID: id, LineID: c.rows[p.line].ID, SaleID: ex.ID,
					SalePosition: int32(position[p.line]), Payer: c.name(i), PayerNo: int32(i), Qty: p.qty, UnitPrice: c.lines[p.line].unitPrice, Amount: p.amount, Exact: p.exact}); err != nil {
					return err
				}
			}
		}
		raw, left, err := c.without(bill)
		if err != nil {
			return err
		}
		if err := q.FnbOrderSetSplit(ctx, gen.FnbOrderSetSplitParams{TenantID: a.TenantID, ID: id, Split: raw}); err != nil {
			return err
		}
		if !left {
			if err := q.FnbOrderMarkPaid(ctx, gen.FnbOrderMarkPaidParams{TenantID: a.TenantID, ID: id, SaleID: pgtype.UUID{Bytes: ex.ID, Valid: true}}); err != nil {
				return err
			}
			if err := refundLeftover(ctx, tx, a, n.deposits, ex.ID); err != nil {
				return err
			}
		}
		total := c.billShare(bill).total
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionFnbBillPay, Entity: audit.EntityFnbOrder, EntityID: id.String(),
			Details: map[string]any{"queue_no": o.QueueNo, "day": o.Day.Time.Format("2006-01-02"), "label": o.Label, "sale_id": ex.ID.String(), "names": names,
				"total": total.String(), "remaining": c.t.total.Sub(total).String()}})
	})
}

// bill memasang isi satu tagihan ke n (satu baris nota per baris pesanan) dan mengembalikan nomor baris notanya per indeks baris.
func (c splitCalc) bill(bill []int, n *norm) map[int]int {
	sum := map[int]portion{}
	for _, i := range bill {
		for _, p := range c.parts[i] {
			x := sum[p.line]
			sum[p.line] = portion{line: p.line, qty: x.qty.Add(p.qty), amount: x.amount.Add(p.amount)}
		}
	}
	calc, position := &billCalc{}, map[int]int{}
	for i, l := range c.lines {
		p, ok := sum[i]
		if !ok {
			continue
		}
		l.qty, l.baseQty, l.total = p.qty, p.qty.Mul(l.factor), p.amount
		l.commission, l.ownerShare = splitOwnerShare(l.item.row.OwnerID.Valid, l.total, l.item.row.OwnerCommissionPct)
		nl := c.n.lines[i]
		nl.qty = p.qty
		calc.lines, n.lines = append(calc.lines, l), append(n.lines, nl)
		position[i] = len(calc.lines)
	}
	s := c.billShare(bill)
	calc.t = c.t
	calc.t.subtotal, calc.t.discount, calc.t.service, calc.t.taxStore, calc.t.taxGov, calc.t.total = s.subtotal, s.discount, s.service, s.taxStore, s.taxGov, s.total
	n.calc = calc
	return position
}

// without = pembagian sesudah satu tagihan dibayar; left = masih ada sisa.
func (c splitCalc) without(bill []int) (raw []byte, left bool, err error) {
	doc := splitDoc{Version: c.doc.Version + 1, Names: []string{}, Bills: [][]int{}, Lines: map[uuid.UUID]splitLine{}, Discount: c.doc.Discount, ApplyTax: c.doc.ApplyTax}
	index := map[int]int{}
	for i, name := range c.doc.Names {
		if !slices.Contains(bill, i) {
			index[i] = len(doc.Names)
			doc.Names = append(doc.Names, name)
		}
	}
	for _, b := range c.doc.Bills {
		var kept []int
		for _, i := range b {
			if j, ok := index[i]; ok {
				kept = append(kept, j)
			}
		}
		if len(kept) > 0 {
			doc.Bills = append(doc.Bills, kept)
		}
	}
	for i, ps := range c.parts {
		if slices.Contains(bill, i) {
			continue
		}
		left = left || len(ps) > 0
		if i == len(c.doc.Names) {
			continue
		}
		for _, p := range ps {
			id := c.rows[p.line].ID
			l := doc.Lines[id]
			l.Qty = l.Qty.Add(p.qty)
			doc.Lines[id] = l
		}
	}
	for id, l := range doc.Lines {
		for _, i := range c.doc.Lines[id].Payers {
			if j, ok := index[i]; ok {
				l.Payers = append(l.Payers, j)
			}
		}
		doc.Lines[id] = l
	}
	raw, err = json.Marshal(doc)
	return raw, left, err
}

// ---- Struk ----

func portionLine(l Line, p portion, payer string) Line {
	l.Qty, l.LineTotal, l.Payer = p.qty.String(), p.amount.StringFixed(2), payer
	return l
}

// SplitBill = tagihan sementara satu tagihan (Rev), atau satu lembar per nama bila each. Hanya membaca.
func (s *Service) SplitBill(ctx context.Context, a authz.Actor, id uuid.UUID, rev string, each bool) ([]Receipt, error) {
	c, o, err := s.readSplit(ctx, a, id)
	if err != nil {
		return nil, err
	}
	bill, ok := c.find(rev)
	if !ok {
		return nil, ErrOrderChanged
	}
	groups := [][]int{bill}
	if each {
		groups = nil
		for _, i := range bill {
			if len(c.parts[i]) > 0 {
				groups = append(groups, []int{i})
			}
		}
	}
	out := []Receipt{}
	order := Order{QueueNo: int(o.QueueNo), Status: o.Status, TableName: o.TableName}
	for _, g := range groups {
		sh, zero := c.billShare(g), decimal.Zero.StringFixed(2)
		quote := Quote{Subtotal: sh.subtotal.StringFixed(2), Discount: sh.discount.StringFixed(2), ServicePct: c.t.servicePct.StringFixed(2), ServiceTaxable: c.t.serviceTaxable,
			ServiceCharge: sh.service.StringFixed(2), TaxStorePct: c.t.taxStorePct.StringFixed(2), TaxGovPct: c.t.taxGovPct.StringFixed(2), TaxStore: sh.taxStore.StringFixed(2),
			TaxGov: sh.taxGov.StringFixed(2), OtherCost: zero, RedeemAmount: zero, Total: sh.total.StringFixed(2), Vouchers: []VoucherInfo{}}
		for _, i := range g {
			for _, p := range c.parts[i] {
				payer := c.name(i)
				if len(g) == 1 {
					payer = "" // namanya sudah di kepala struk
				}
				quote.Lines = append(quote.Lines, portionLine(c.lines[p.line].view(), p, payer))
			}
		}
		r, err := s.billReceipt(ctx, a, order, quote, norm{})
		if err != nil {
			return nil, err
		}
		r.Payer = strings.Join(c.names(g), ", ")
		out = append(out, r)
	}
	return out, nil
}

// SplitReceiptInput = pembagian untuk mencetak struk per nama dari nota yang sudah lunas. Tanpa names, dipakai bagian yang tersimpan saat
// nota dibayar lewat split bill. Item yang tidak disebut dicetak di lembar tanpa nama.
type SplitReceiptInput struct {
	Names []string `json:"names"`
	Lines []struct {
		Position int   `json:"position"` // mulai 1, urutan Sale.Lines
		Payers   []int `json:"payers"`
	} `json:"lines"`
}

// SplitReceipts menyusun satu struk per nama dari nota yang sudah lunas. Tidak menulis apa pun: nota, stok, dan shift tetap.
func (s *Service) SplitReceipts(ctx context.Context, a authz.Actor, id uuid.UUID, in SplitReceiptInput) ([]Receipt, error) {
	f := FieldErrors{}
	names := cleanNames(in.Names, f)
	if len(f) > 0 {
		return nil, f
	}
	sale, err := s.Get(ctx, a, id)
	if err != nil {
		return nil, err
	}
	if sale.Status != "completed" {
		return nil, ErrNotEditable
	}
	if d, err := decimal.NewFromString(sale.Receivable); err != nil || !d.IsZero() {
		return nil, FieldErrors{"credit": codeSplitUnsupported}
	}
	var parts [][]portion
	if len(names) == 0 {
		if names, parts, err = s.savedParts(ctx, a, id); err != nil {
			return nil, err
		}
		if len(names) == 0 {
			return nil, FieldErrors{"names": sanitize.Required}
		}
	} else {
		parts = make([][]portion, len(names)+1)
		payers := map[int][]int{}
		for _, l := range in.Lines {
			payers[l.Position] = l.Payers
		}
		for i, l := range sale.Lines {
			qty, amount := decimal.RequireFromString(l.Qty), decimal.RequireFromString(l.LineTotal)
			w, qtys := make([]int, len(names)+1), make([]dec, len(names)+1)
			w[len(names)], qtys[len(names)] = 1, qty
			if p := payers[i+1]; len(p) > 0 {
				var ok bool
				if w, ok = weigh(p, len(names)); ok {
					qtys, ok = splitQty(qty, decimal.RequireFromString(l.Factor), w)
				}
				if !ok {
					return nil, FieldErrors{fmt.Sprintf("lines.%d.payers", i): sanitize.Invalid}
				}
			}
			addPortions(parts, i, w, qtys, amount, amount)
		}
	}
	full, err := s.Receipt(ctx, a, id)
	if err != nil {
		return nil, err
	}
	d := decimal.RequireFromString
	shares := splitTotals(partTotals(parts), totals{subtotal: d(sale.Subtotal), discount: d(sale.Discount), service: d(sale.ServiceCharge), servicePct: d(sale.ServicePct),
		serviceTaxable: sale.ServiceTaxable, taxStore: d(sale.TaxStore), taxStorePct: d(sale.TaxStorePct), taxGov: d(sale.TaxGov), taxGovPct: d(sale.TaxGovPct), other: d(sale.OtherCost)})
	out := []Receipt{}
	for i, ps := range parts {
		if len(ps) == 0 {
			continue
		}
		name := ""
		if i < len(names) {
			name = names[i]
		}
		out = append(out, personReceipt(full, sale, name, ps, shares[i]))
	}
	return out, nil
}

// savedParts membaca bagian per nama yang tersimpan saat nota dibayar; tanpa nama = nota biasa.
func (s *Service) savedParts(ctx context.Context, a authz.Actor, id uuid.UUID) (names []string, parts [][]portion, err error) {
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		rows, err := gen.New(tx).FnbSaleShares(ctx, gen.FnbSaleSharesParams{TenantID: a.TenantID, SaleID: id})
		for _, r := range rows {
			if len(names) == 0 || names[len(names)-1] != r.Payer {
				names, parts = append(names, r.Payer), append(parts, nil)
			}
			parts[len(parts)-1] = append(parts[len(parts)-1], portion{line: int(r.SalePosition) - 1, qty: r.Qty, amount: r.Amount})
		}
		return err
	})
	if len(names) == 1 && names[0] == "" {
		names = nil
	}
	return names, parts, err
}

func personReceipt(full Receipt, sale Sale, name string, parts []portion, sh share) Receipt {
	zero := decimal.Zero.StringFixed(2)
	r := full
	r.Payer = name
	r.Sale.Lines = nil
	for _, p := range parts {
		l := sale.Lines[p.line]
		l.Discount = zero // sudah termasuk di total barisnya
		r.Sale.Lines = append(r.Sale.Lines, portionLine(l, p, ""))
	}
	r.Sale.Member, r.Sale.Vouchers, r.Sale.OtherCosts, r.Sale.RedeemAmount, r.Sale.PointsEarned, r.Sale.PointsRedeemed = nil, []VoucherInfo{}, []CostInfo{}, zero, 0, 0
	r.Sale.Subtotal, r.Sale.Discount, r.Sale.ServiceCharge = sh.subtotal.StringFixed(2), sh.discount.StringFixed(2), sh.service.StringFixed(2)
	r.Sale.TaxStore, r.Sale.TaxGov, r.Sale.OtherCost, r.Sale.Total = sh.taxStore.StringFixed(2), sh.taxGov.StringFixed(2), sh.other.StringFixed(2), sh.total.StringFixed(2)
	// Pembayaran atas namanya hanya dicetak bila menutup bagiannya; selain itu (dibayari orang lain) cukup tertulis lunas.
	paid, fee := decimal.Zero, decimal.Zero
	r.Sale.Payments = []Payment{}
	for _, p := range sale.Payments {
		if name != "" && p.Payer == name {
			paid = paid.Add(decimal.RequireFromString(p.Amount))
			if p.FeeBearer == "customer" {
				fee = fee.Add(decimal.RequireFromString(p.Fee))
			}
			r.Sale.Payments = append(r.Sale.Payments, p)
		}
	}
	if paid.LessThan(sh.total) {
		paid, fee, r.Sale.Payments = sh.total, decimal.Zero, []Payment{}
	}
	r.Sale.Paid, r.Sale.Change, r.Sale.Surcharge = paid.StringFixed(2), paid.Sub(sh.total).StringFixed(2), fee.StringFixed(2)
	return r
}

// groupByPayer mengganti baris struk nota split bill dengan bagian tiap nama (satu item bersama tampil di beberapa nama).
func groupByPayer(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, sale *Sale) error {
	rows, err := gen.New(tx).FnbSaleShares(ctx, gen.FnbSaleSharesParams{TenantID: tenant, SaleID: sale.ID})
	if err != nil || !slices.ContainsFunc(rows, func(r gen.FnbSaleSharesRow) bool { return r.Payer != "" }) {
		return err
	}
	lines := make([]Line, len(rows))
	for i, r := range rows {
		lines[i] = portionLine(sale.Lines[r.SalePosition-1], portion{qty: r.Qty, amount: r.Amount}, r.Payer)
	}
	sale.Lines = lines
	return nil
}
