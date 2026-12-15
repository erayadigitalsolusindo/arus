// Package pharmext: tambahan ARUS untuk modul Farmasi SIMRS (paket SIMRS).
//
// Isi: lot/batch per outlet (FEFO), pengeluaran stok ber-referensi POST /stock/issues (F4), dan kunci idempotensi
// (F2). Semua rute hanya melayani tenant yang punya baris simrs_tenant aktif; tenant retail tetap 404 seperti biasa.
// Kode sengaja mandiri supaya copot modul = hapus folder + satu blok di cmd/api/modules.go.
package pharmext

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/httpx"
	"aciraba/internal/stock"
)

const (
	KodeModul     = "pharmext"
	endpointIssue = "stock/issues"
	endpointVoid  = "stock/issues.void"
	maxLines      = 200
)

// maxQty = batas qty satu baris (selaras dengan modul stok).
var maxQty = decimal.New(1, 9)

var (
	ErrModulMati     = errors.New("modul pharmext tidak aktif untuk tenant ini")
	ErrIdemBeda      = errors.New("Idempotency-Key sudah dipakai dengan isi berbeda")
	ErrLotKurang     = errors.New("lot tidak cukup")
	ErrTidakBerlaku  = errors.New("data tidak memenuhi aturan")
	ErrResepDiproses = errors.New("resep sudah diproses")
)

type Handler struct {
	Pool   *pgxpool.Pool
	Perms  *authz.Resolver
	Tokens *pauth.TokenIssuer
	Log    *slog.Logger
	// Notify = sinyal SSE kotak masuk resep (opsional; nil = tanpa realtime, kotak masuk tetap bisa dipakai via GET /resep).
	Notify *NotifyHub
}

// Routes: rute baru, tidak menyentuh rute stok yang sudah ada.
func (h *Handler) Routes(r chi.Router) {
	r.Group(func(g chi.Router) {
		g.Use(httpx.RequireAuth(h.Tokens), h.Perms.Authenticate)
		g.With(authz.Require("stock_lots", authz.ActView)).Get("/stock/lots", h.lots)
		g.With(authz.Require("stock_issue", authz.ActCreate)).Post("/stock/issues", h.issue)
		g.With(authz.Require("stock_issue", authz.ActApprove)).Post("/stock/issues/{id}/void", h.void)
		g.With(authz.Require("simrs_resep", authz.ActCreate)).Post("/resep", h.resepMasuk)
		g.With(authz.Require("simrs_resep", authz.ActView)).Get("/resep", h.resepDaftar)
		g.With(authz.Require("simrs_resep", authz.ActView)).Get("/resep/stream", h.resepStream)
		g.With(authz.Require("simrs_resep", authz.ActApprove)).Post("/resep/{id}/serahkan", h.resepSerahkan)
		g.With(authz.Require("simrs_resep", authz.ActApprove)).Post("/resep/{id}/tolak", h.resepTolak)
	})
}

func (h *Handler) galat(w http.ResponseWriter, status int, kode, pesan string) {
	httpx.Error(w, status, kode, pesan)
}

// terjemah mengubah galat internal menjadi jawaban aman.
func (h *Handler) terjemah(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrModulMati):
		h.galat(w, http.StatusNotFound, "MODULE_INACTIVE", "Modul farmasi ARUS belum aktif untuk tenant ini.")
	case errors.Is(err, ErrIdemBeda):
		h.galat(w, http.StatusUnprocessableEntity, "IDEMPOTENCY_MISMATCH", "Idempotency-Key sudah dipakai dengan isi berbeda.")
	case errors.Is(err, ErrLotKurang):
		h.galat(w, http.StatusConflict, "LOT_INSUFFICIENT", "Lot obat tidak cukup untuk pengeluaran ini.")
	case errors.Is(err, ErrTidakBerlaku):
		h.galat(w, http.StatusUnprocessableEntity, "VALIDATION", err.Error())
	case errors.Is(err, ErrResepDiproses):
		h.galat(w, http.StatusConflict, "RESEP_PROCESSED", "Resep ini sudah diserahkan atau ditolak sebelumnya.")
	case errors.Is(err, stock.ErrInsufficient):
		h.galat(w, http.StatusConflict, "STOCK_INSUFFICIENT", "Stok tidak cukup untuk pengeluaran ini.")
	case errors.Is(err, stock.ErrItemNotFound), errors.Is(err, stock.ErrNotStocked):
		h.galat(w, http.StatusUnprocessableEntity, "ITEM_INVALID", "Barang tidak ditemukan atau bukan barang berstok.")
	case errors.Is(err, stock.ErrInvalid):
		h.galat(w, http.StatusUnprocessableEntity, "VALIDATION", err.Error())
	default:
		h.Log.Error("pharmext gagal", "err", err)
		h.galat(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
	}
}

// ---- GET /stock/lots ----

type Lot struct {
	ID          string  `json:"id"`
	ItemID      string  `json:"item_id"`
	OutletID    string  `json:"outlet_id"`
	Batch       string  `json:"batch_no"`
	Kedaluwarsa *string `json:"expiry_date"`
	Qty         string  `json:"qty"`
}

func (h *Handler) lots(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	q := r.URL.Query()
	itemID, err := uuid.Parse(strings.TrimSpace(q.Get("item_id")))
	if err != nil {
		h.galat(w, http.StatusUnprocessableEntity, "VALIDATION", "item_id wajib UUID.")
		return
	}
	outlet := a.OutletID
	if v := strings.TrimSpace(q.Get("outlet_id")); v != "" {
		id, err := uuid.Parse(v)
		if err != nil || (id != a.OutletID && !a.Outlets[id]) {
			h.galat(w, http.StatusForbidden, "OUTLET_FORBIDDEN", "Anda tidak memiliki akses ke outlet ini.")
			return
		}
		outlet = id
	}
	args := []any{a.TenantID, outlet, itemID}
	sql := `SELECT id::text, item_id::text, outlet_id::text, batch_no, expiry_date, qty::text
		FROM simrs_lots WHERE tenant_id = $1 AND outlet_id = $2 AND item_id = $3 AND aktif AND qty > 0`
	if v := strings.TrimSpace(q.Get("kedaluwarsa_sebelum")); v != "" {
		if _, err := time.Parse("2006-01-02", v); err != nil {
			h.galat(w, http.StatusUnprocessableEntity, "VALIDATION", "kedaluwarsa_sebelum harus tanggal YYYY-MM-DD.")
			return
		}
		args = append(args, v)
		sql += fmt.Sprintf(" AND expiry_date IS NOT NULL AND expiry_date <= $%d", len(args))
	}
	sql += ` ORDER BY expiry_date NULLS LAST, created_at`
	var out []Lot
	err = db.WithTenant(r.Context(), h.Pool, a.TenantID, func(tx pgx.Tx) error {
		if err := h.wajibAktif(r.Context(), tx, a.TenantID); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		out = []Lot{}
		for rows.Next() {
			var l Lot
			var exp pgtype.Date
			if err := rows.Scan(&l.ID, &l.ItemID, &l.OutletID, &l.Batch, &exp, &l.Qty); err != nil {
				return err
			}
			if exp.Valid {
				s := exp.Time.Format("2006-01-02")
				l.Kedaluwarsa = &s
			}
			out = append(out, l)
		}
		return rows.Err()
	})
	if err != nil {
		h.terjemah(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out, "jumlah": len(out)})
}

// ---- POST /stock/issues ----

type IssueInput struct {
	Ref    string      `json:"ref"`
	Note   string      `json:"note"`
	Bucket string      `json:"bucket"` // kosong = stock.BucketDisplay (perilaku lama)
	Lines  []IssueLine `json:"lines"`
}

type IssueLine struct {
	ItemID uuid.UUID `json:"item_id"`
	Qty    string    `json:"qty"`
}

type IssueResult struct {
	DokumenID string       `json:"dokumen_id"`
	Nomor     string       `json:"nomor"`
	Baris     []IssueBaris `json:"lines"`
}

type IssueBaris struct {
	ItemID      string  `json:"item_id"`
	Qty         string  `json:"qty"`
	LotID       string  `json:"lot_id"`
	Batch       string  `json:"batch"`
	Kedaluwarsa *string `json:"kedaluwarsa"`
}

func (h *Handler) issue(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	kunci, isi, hash, ok := h.bacaIdem(w, r)
	if !ok {
		return
	}
	var in IssueInput
	if json.Unmarshal(isi, &in) != nil {
		h.galat(w, http.StatusBadRequest, "INVALID", "Badan permintaan tidak valid.")
		return
	}
	bucket, err := rapikanBucket(in.Bucket)
	if err != nil {
		h.terjemah(w, err)
		return
	}
	lines, err := rapikanBaris(in)
	if err != nil {
		h.terjemah(w, err)
		return
	}
	req := in
	req.Bucket = bucket
	req.Lines = lines
	hash = hashDari(req)

	var hasil any
	var status int
	replay, err := h.denganIdem(r.Context(), a, endpointIssue, kunci, hash, func(tx pgx.Tx) (any, int, error) {
		return h.prosesIssue(r.Context(), tx, a, req)
	}, &hasil, &status)
	if err != nil {
		h.terjemah(w, err)
		return
	}
	if replay {
		w.Header().Set("Idempotent-Replay", "true")
	}
	httpx.JSON(w, status, hasil)
}

func (h *Handler) prosesIssue(ctx context.Context, tx pgx.Tx, a authz.Actor, in IssueInput) (any, int, error) {
	hasil, err := h.buatIssue(ctx, tx, a, "PRESCRIPTION", in.Ref, in.Note, in.Bucket, in.Lines, "stock.issue")
	if err != nil {
		return nil, 0, err
	}
	return hasil, http.StatusCreated, nil
}

// buatIssue = inti pengeluaran resmi (potong stok lewat lot FEFO + audit), dipakai POST /stock/issues dan
// POST /resep/{id}/serahkan supaya potong stok hanya punya SATU sumber.
func (h *Handler) buatIssue(ctx context.Context, tx pgx.Tx, a authz.Actor, refType, refNo, note, bucket string, lines []IssueLine, auditAction string) (IssueResult, error) {
	issueID := uuid.New()
	var outletCode string
	if err := tx.QueryRow(ctx, `SELECT code FROM outlets WHERE tenant_id = $1 AND id = $2 AND active`, a.TenantID, a.OutletID).Scan(&outletCode); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return IssueResult{}, fmt.Errorf("%w: outlet tidak aktif", ErrTidakBerlaku)
		}
		return IssueResult{}, err
	}
	hari := time.Now()
	var no int
	if err := tx.QueryRow(ctx, `INSERT INTO simrs_issue_counters (tenant_id, outlet_id, day, last_no)
		VALUES ($1, $2, $3, 1)
		ON CONFLICT (tenant_id, outlet_id, day) DO UPDATE SET last_no = simrs_issue_counters.last_no + 1
		RETURNING last_no`, a.TenantID, a.OutletID, hari).Scan(&no); err != nil {
		return IssueResult{}, err
	}
	docNo := fmt.Sprintf("ISS-%s-%s-%04d", strings.ToUpper(outletCode), hari.Format("060102"), no)
	if _, err := tx.Exec(ctx, `INSERT INTO simrs_issues (id, tenant_id, outlet_id, doc_no, ref_type, ref_no, note, bucket, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		issueID, a.TenantID, a.OutletID, docNo, refType, refNo, note, bucket, nullUUID(a.UserID)); err != nil {
		return IssueResult{}, err
	}

	hasil := IssueResult{DokumenID: issueID.String(), Nomor: docNo, Baris: []IssueBaris{}}
	for _, l := range lines {
		qty, _ := decimal.NewFromString(l.Qty)
		alokasi, err := h.alokasiLot(ctx, tx, a, l.ItemID, qty)
		if err != nil {
			return IssueResult{}, err
		}
		for _, al := range alokasi {
			if _, err := stock.Apply(ctx, tx, stock.Movement{
				TenantID: a.TenantID, OutletID: a.OutletID, ItemID: l.ItemID, Bucket: bucket,
				Delta: al.Qty.Neg(), RefType: stock.RefIssue, RefID: issueID, Note: docNo, ActorID: a.UserID,
			}); err != nil {
				return IssueResult{}, err
			}
			if err := h.tulisLot(ctx, tx, a, al); err != nil {
				return IssueResult{}, err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO simrs_issue_lines (tenant_id, issue_id, item_id, qty, lot_id, batch_no, expiry_date)
				VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				a.TenantID, issueID, l.ItemID, al.Qty.String(), al.LotID, al.Batch, al.Expiry); err != nil {
				return IssueResult{}, err
			}
			hasil.Baris = append(hasil.Baris, IssueBaris{ItemID: l.ItemID.String(), Qty: al.Qty.String(),
				LotID: al.LotID.String(), Batch: al.Batch, Kedaluwarsa: al.ExpiryText})
		}
	}
	if err := audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{
		Action: auditAction, Entity: audit.EntityStock, EntityID: issueID.String(),
		Details: map[string]any{"doc_no": docNo, "ref": refNo, "outlet_id": a.OutletID.String(), "lines": len(hasil.Baris)},
	}); err != nil {
		return IssueResult{}, err
	}
	return hasil, nil
}

// alokasi = potongan lot yang dipakai untuk satu baris (FEFO: kedaluwarsa terdekat lebih dulu).
type alokasi struct {
	LotID      uuid.UUID
	Batch      string
	Expiry     pgtype.Date
	ExpiryText *string
	Qty        decimal.Decimal
}

func (h *Handler) alokasiLot(ctx context.Context, tx pgx.Tx, a authz.Actor, item uuid.UUID, perlu decimal.Decimal) ([]alokasi, error) {
	rows, err := tx.Query(ctx, `SELECT id, batch_no, expiry_date, qty::text FROM simrs_lots
		WHERE tenant_id = $1 AND outlet_id = $2 AND item_id = $3 AND aktif AND qty > 0
		ORDER BY expiry_date NULLS LAST, created_at
		FOR UPDATE`, a.TenantID, a.OutletID, item)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []alokasi
	sisa := perlu
	for rows.Next() && sisa.IsPositive() {
		var al alokasi
		var exp pgtype.Date
		var qtyText string
		if err := rows.Scan(&al.LotID, &al.Batch, &exp, &qtyText); err != nil {
			return nil, err
		}
		if exp.Valid {
			al.Expiry = exp
			s := exp.Time.Format("2006-01-02")
			al.ExpiryText = &s
		}
		ada, _ := decimal.NewFromString(qtyText)
		al.Qty = decimal.Min(ada, sisa)
		sisa = sisa.Sub(al.Qty)
		out = append(out, al)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if sisa.IsPositive() {
		return nil, fmt.Errorf("%w: item %s kurang %s", ErrLotKurang, item, sisa.String())
	}
	return out, nil
}

// tulisLot mengurangi lot. Ledger stock_movements append-only (UPDATE dicabut dari role aplikasi), jadi
// tautan movement ke lot tidak ditulis di sini; alokasi tersimpan di simrs_issue_lines.
func (h *Handler) tulisLot(ctx context.Context, tx pgx.Tx, a authz.Actor, al alokasi) error {
	_, err := tx.Exec(ctx, `UPDATE simrs_lots SET qty = qty - $1, aktif = (qty - $1) > 0
		WHERE tenant_id = $2 AND id = $3`, al.Qty.String(), a.TenantID, al.LotID)
	return err
}

// ---- POST /stock/issues/{id}/void ----

func (h *Handler) void(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.galat(w, http.StatusUnprocessableEntity, "VALIDATION", "id dokumen wajib UUID.")
		return
	}
	kunci, isi, hash, ok := h.bacaIdem(w, r)
	if !ok {
		return
	}
	if len(strings.TrimSpace(string(isi))) > 0 {
		h.galat(w, http.StatusBadRequest, "INVALID", "Pembatalan tidak menerima badan permintaan.")
		return
	}
	var hasil any
	var status int
	replay, err := h.denganIdem(r.Context(), a, endpointVoid, kunci, hash, func(tx pgx.Tx) (any, int, error) {
		return h.prosesVoid(r.Context(), tx, a, id)
	}, &hasil, &status)
	if err != nil {
		h.terjemah(w, err)
		return
	}
	if replay {
		w.Header().Set("Idempotent-Replay", "true")
	}
	httpx.JSON(w, status, hasil)
}

func (h *Handler) prosesVoid(ctx context.Context, tx pgx.Tx, a authz.Actor, id uuid.UUID) (any, int, error) {
	var outlet uuid.UUID
	var docNo, statusIssue, bucket string
	if err := tx.QueryRow(ctx, `SELECT outlet_id, doc_no, status, bucket FROM simrs_issues
		WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id).Scan(&outlet, &docNo, &statusIssue, &bucket); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, fmt.Errorf("%w: dokumen tidak ditemukan", ErrTidakBerlaku)
		}
		return nil, 0, err
	}
	if outlet != a.OutletID && !a.Outlets[outlet] {
		return nil, 0, fmt.Errorf("%w: outlet dokumen tidak boleh diakses", ErrTidakBerlaku)
	}
	if statusIssue != "posted" {
		return nil, 0, fmt.Errorf("%w: dokumen sudah dibatalkan", ErrTidakBerlaku)
	}
	rows, err := tx.Query(ctx, `SELECT item_id, qty::text, lot_id FROM simrs_issue_lines WHERE tenant_id = $1 AND issue_id = $2`, a.TenantID, id)
	if err != nil {
		return nil, 0, err
	}
	type bl struct {
		item uuid.UUID
		qty  decimal.Decimal
		lot  uuid.UUID
	}
	var baris []bl
	for rows.Next() {
		var b bl
		var q string
		if err := rows.Scan(&b.item, &q, &b.lot); err != nil {
			rows.Close()
			return nil, 0, err
		}
		b.qty, _ = decimal.NewFromString(q)
		baris = append(baris, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	for _, b := range baris {
		if _, err := stock.Apply(ctx, tx, stock.Movement{
			TenantID: a.TenantID, OutletID: outlet, ItemID: b.item, Bucket: bucket,
			Delta: b.qty, RefType: stock.RefIssueVoid, RefID: id, Note: docNo + " (batal)", ActorID: a.UserID,
		}); err != nil {
			return nil, 0, err
		}
		if _, err := tx.Exec(ctx, `UPDATE simrs_lots SET qty = qty + $1, aktif = true WHERE tenant_id = $2 AND id = $3`,
			b.qty.String(), a.TenantID, b.lot); err != nil {
			return nil, 0, err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE simrs_issues SET status = 'void', voided_by = $1, voided_at = now()
		WHERE tenant_id = $2 AND id = $3`, nullUUID(a.UserID), a.TenantID, id); err != nil {
		return nil, 0, err
	}
	if err := audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{
		Action: "stock.issue.void", Entity: audit.EntityStock, EntityID: id.String(),
		Details: map[string]any{"doc_no": docNo, "outlet_id": outlet.String()},
	}); err != nil {
		return nil, 0, err
	}
	return map[string]any{"dokumen_id": id.String(), "nomor": docNo, "status": "void"}, http.StatusOK, nil
}

// ---- idempotensi ----

func (h *Handler) bacaIdem(w http.ResponseWriter, r *http.Request) (kunci string, isi []byte, hash string, ok bool) {
	kunci = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(kunci) < 8 || len(kunci) > 100 {
		h.galat(w, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Header Idempotency-Key wajib 8–100 karakter.")
		return "", nil, "", false
	}
	isi, err := readBody(w, r)
	if err != nil {
		h.galat(w, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "Badan request terlalu besar.")
		return "", nil, "", false
	}
	sum := sha256.Sum256(isi)
	return kunci, isi, hex.EncodeToString(sum[:]), true
}

// denganIdem menjalankan fn sekali per kunci. Kiriman ulang dengan isi sama mengembalikan hasil lama.
func (h *Handler) denganIdem(ctx context.Context, a authz.Actor, endpoint, kunci, hash string,
	fn func(tx pgx.Tx) (any, int, error), hasil *any, status *int) (replay bool, err error) {
	err = db.WithTenant(ctx, h.Pool, a.TenantID, func(tx pgx.Tx) error {
		if err := h.wajibAktif(ctx, tx, a.TenantID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO simrs_idempotency (tenant_id, endpoint, key, request_hash, status_http)
			VALUES ($1, $2, $3, $4, 0) ON CONFLICT DO NOTHING`, a.TenantID, endpoint, kunci, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			var simpanHash string
			var raw []byte
			if err := tx.QueryRow(ctx, `SELECT request_hash, status_http, respons FROM simrs_idempotency
				WHERE tenant_id = $1 AND endpoint = $2 AND key = $3`, a.TenantID, endpoint, kunci).
				Scan(&simpanHash, status, &raw); err != nil {
				return err
			}
			if simpanHash != hash {
				return ErrIdemBeda
			}
			replay = true
			return json.Unmarshal(raw, hasil)
		}
		out, kode, err := fn(tx)
		if err != nil {
			return err
		}
		*hasil, *status = out, kode
		raw, err := json.Marshal(out)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE simrs_idempotency SET status_http = $1, respons = $2
			WHERE tenant_id = $3 AND endpoint = $4 AND key = $5`, kode, raw, a.TenantID, endpoint, kunci)
		return err
	})
	return replay, err
}

func (h *Handler) wajibAktif(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) error {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM simrs_tenant WHERE tenant_id = $1 AND kode = $2 AND aktif`, tenant, KodeModul).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrModulMati
	}
	return nil
}

// ---- utilitas ----

// rapikanBucket: kosong = bucket toko biasa (display, perilaku lama). Terisi = harus bucket yang sah
// (toko atau departemen RS yang didaftarkan pharmext lewat DaftarBucket).
func rapikanBucket(bucket string) (string, error) {
	bucket = strings.TrimSpace(bucket)
	if bucket == "" {
		return stock.BucketDisplay, nil
	}
	if !stock.BucketValid(bucket) {
		return "", fmt.Errorf("%w: bucket %q tidak dikenal", ErrTidakBerlaku, bucket)
	}
	return bucket, nil
}

func rapikanBaris(in IssueInput) ([]IssueLine, error) {
	if len(in.Lines) == 0 || len(in.Lines) > maxLines {
		return nil, fmt.Errorf("%w: lines harus 1–%d baris", ErrTidakBerlaku, maxLines)
	}
	if len([]rune(in.Ref)) > 100 {
		return nil, fmt.Errorf("%w: ref maksimal 100 karakter", ErrTidakBerlaku)
	}
	if len([]rune(in.Note)) > 500 {
		return nil, fmt.Errorf("%w: catatan maksimal 500 karakter", ErrTidakBerlaku)
	}
	lihat := map[uuid.UUID]bool{}
	out := make([]IssueLine, 0, len(in.Lines))
	for i, l := range in.Lines {
		if l.ItemID == uuid.Nil {
			return nil, fmt.Errorf("%w: lines[%d].item_id wajib", ErrTidakBerlaku, i)
		}
		if lihat[l.ItemID] {
			return nil, fmt.Errorf("%w: item %s muncul lebih dari sekali", ErrTidakBerlaku, l.ItemID)
		}
		lihat[l.ItemID] = true
		q, err := decimal.NewFromString(strings.TrimSpace(l.Qty))
		if err != nil || !q.IsPositive() || !q.Equal(q.Round(3)) || q.GreaterThanOrEqual(maxQty) {
			return nil, fmt.Errorf("%w: lines[%d].qty harus > 0, maksimal 3 desimal", ErrTidakBerlaku, i)
		}
		out = append(out, IssueLine{ItemID: l.ItemID, Qty: q.String()})
	}
	return out, nil
}

func hashDari(v any) string {
	b, _ := json.Marshal(v)
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func nullUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil} }

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	return io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
}
