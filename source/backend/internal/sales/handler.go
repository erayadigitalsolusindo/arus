package sales

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aciraba/internal/approval"
	"aciraba/internal/authz"
	"aciraba/internal/plan"
	pauth "aciraba/internal/platform/auth"
	"aciraba/internal/platform/httpx"
	"aciraba/internal/shift"
	"aciraba/internal/stock"
	"aciraba/internal/wallet"
)

// Module = modul izin penjualan (authz.Modules): view = lihat nota, create = simpan nota.
const Module = "sales_orders"

type Handler struct {
	svc      *Service
	resolver *authz.Resolver
	tokens   *pauth.TokenIssuer
	log      *slog.Logger
	notify   func(tenant, outlet uuid.UUID)
	kitchen  func(tenant, outlet uuid.UUID)
}

// WithNotifier memasang penerima sinyal "penjualan berubah" (dasbor langsung); dipanggil setelah commit.
func (h *Handler) WithNotifier(fn func(tenant, outlet uuid.UUID)) *Handler {
	h.notify = fn
	return h
}

// WithKitchenNotifier memasang penerima sinyal "pesanan berubah" (layar dapur dan kasir); dipanggil setelah commit.
func (h *Handler) WithKitchenNotifier(fn func(tenant, outlet uuid.UUID)) *Handler {
	h.kitchen = fn
	return h
}

// orderChanged tidak ditunggu: Redis yang lambat atau mati tidak menahan jawaban ke kasir.
func (h *Handler) orderChanged(a authz.Actor, outlet uuid.UUID) {
	if h.kitchen != nil {
		go h.kitchen(a.TenantID, outlet)
	}
}

func (h *Handler) changed(a authz.Actor, outlet uuid.UUID) {
	h.orderChanged(a, outlet) // nota baru, diedit, atau batal juga mengubah tiket dapur
	if h.notify != nil {
		h.notify(a.TenantID, outlet)
	}
}

func NewHandler(svc *Service, resolver *authz.Resolver, tokens *pauth.TokenIssuer, log *slog.Logger) *Handler {
	return &Handler{svc: svc, resolver: resolver, tokens: tokens, log: log}
}

func (h *Handler) Routes(r chi.Router) {
	r.Route("/sales", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		r.With(authz.Require(Module, authz.ActCreate)).Post("/", h.Create)
		r.With(authz.RequireAny([2]string{Module, authz.ActCreate}, authz.AsWaiter)).Post("/quote", h.Quote)
		r.With(authz.Require(Module, authz.ActView)).Get("/", h.List)
		r.With(authz.Require(ModuleList, authz.ActView)).Get("/all", h.ListAll)
		r.With(authz.Require(ModuleList, authz.ActView)).Get("/{id}/detail", h.Detail)
		r.With(authz.Require(Module, authz.ActView)).Get("/{id}", h.Get)
		r.With(authz.Require(Module, authz.ActView)).Get("/{id}/receipt", h.Receipt)
		r.With(authz.Require(Module, authz.ActView)).Post("/{id}/receipt/reprint", h.Reprint)
		r.With(authz.Require(Module, authz.ActView)).Post("/{id}/receipt/split", h.SplitReceipts)
		r.With(authz.Require(Module, authz.ActView)).Post("/{id}/erapay/check", h.CheckEraPay)
		r.With(authz.Require(Module, authz.ActView)).Post("/{id}/erapay/confirm", h.ConfirmEraPay)
		r.With(authz.Require(Module, authz.ActUpdate)).Put("/{id}", h.Edit)
		r.With(authz.Require(Module, authz.ActUpdate)).Post("/{id}/quote", h.QuoteEdit)
		r.With(authz.Require(Module, authz.ActDelete)).Post("/{id}/void", h.Void)
	})
}

func actor(r *http.Request) authz.Actor {
	a, _ := authz.ActorFrom(r.Context())
	return a
}

// Create: header `Idempotency-Key` wajib (UUID/acak 8–100 karakter dibuat klien per percobaan bayar).
// 201 = nota baru; 200 + `Idempotent-Replay: true` = kunci yang sama sudah pernah menyimpan (nota yang sama dikembalikan).
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req Request
	if !httpx.DecodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	sale, replayed, err := h.svc.Create(r.Context(), actor(r), r.Header.Get("Idempotency-Key"), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusCreated
	if replayed {
		w.Header().Set("Idempotent-Replay", "true")
		status = http.StatusOK
	} else {
		h.changed(actor(r), actor(r).OutletID)
	}
	httpx.JSON(w, status, sale)
}

// Quote: hitung harga/total di server tanpa menyimpan (pratinjau kasir).
func (h *Handler) Quote(w http.ResponseWriter, r *http.Request) {
	var req Request
	if !httpx.DecodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	q, err := h.svc.Quote(r.Context(), actor(r), previewOf(actor(r), req))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, q)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
		return
	}
	sale, err := h.svc.Get(r.Context(), actor(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, sale)
}

// Receipt: model struk (toko + nota) untuk dicetak klien.
func (h *Handler) Receipt(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
		return
	}
	rc, err := h.svc.Receipt(r.Context(), actor(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, rc)
}

// Reprint: catat satu cetak ulang struk (FR-POS-15) dan kembalikan nomor salinannya.
func (h *Handler) Reprint(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
		return
	}
	n, err := h.svc.Reprint(r.Context(), actor(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]int{"copy": n})
}

// CheckEraPay: cek status EraPay nota yang disimpan paksa sekarang juga ({"result": paid|voided|pending|settled}).
func (h *Handler) CheckEraPay(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
		return
	}
	res, err := h.svc.CheckEraPay(r.Context(), actor(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if res == EraPayVoided {
		h.changed(actor(r), actor(r).OutletID)
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"result": res})
}

// ConfirmEraPay: POST /sales/{id}/erapay/confirm {approval:{user_id,pin}} — konfirmasi lunas manual oleh penyetuju.
func (h *Handler) ConfirmEraPay(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
		return
	}
	var req struct {
		Approval *ApprovalIn `json:"approval"`
	}
	if !httpx.DecodeJSONLimit(w, r, &req, 4<<10) {
		return
	}
	if err := h.svc.ConfirmEraPay(r.Context(), actor(r), id, req.Approval); err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"result": EraPayPaid})
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var fields FieldErrors
	var se *StockError
	var cl *CreditLimitError
	if approval.Fail(w, err) {
		return
	}
	switch {
	case errors.Is(err, ErrFnbDisabled):
		httpx.Error(w, http.StatusConflict, "FNB_DISABLED", "Mode Restoran tidak aktif di outlet ini.")
	case errors.Is(err, ErrOrderClosed):
		httpx.Error(w, http.StatusConflict, "ORDER_CLOSED", "Pesanan ini sudah dibayar, dibatalkan, atau digabung.")
	case errors.Is(err, ErrOrderChanged):
		httpx.Error(w, http.StatusConflict, "ORDER_CHANGED", "Pesanan ini baru saja berubah di perangkat lain. Muat ulang lalu periksa lagi.")
	case errors.Is(err, ErrOrderPartlyPaid):
		httpx.Error(w, http.StatusConflict, "ORDER_PARTLY_PAID", "Pesanan ini sudah dibayar sebagian. Bayar sisanya lewat Pisah tagihan, atau batalkan item yang belum dibayar satu per satu.")
	case errors.Is(err, ErrLinePaid):
		httpx.Error(w, http.StatusConflict, "ORDER_LINE_PAID", "Item ini sudah dibayar sebagian atau seluruhnya, sehingga tidak bisa dibatalkan.")
	case errors.Is(err, ErrSaleSplit):
		httpx.Error(w, http.StatusConflict, "SALE_SPLIT", "Nota dari split bill tidak bisa diedit. Batalkan notanya; selama pesanannya masih terbuka, itemnya kembali ke sisa tagihan.")
	case errors.Is(err, ErrTableOccupied):
		httpx.Error(w, http.StatusConflict, "TABLE_OCCUPIED", "Meja ini sedang dipakai pesanan yang belum dibayar.")
	case errors.Is(err, ErrTableReserved):
		httpx.Error(w, http.StatusConflict, "TABLE_RESERVED", "Meja ini dipesan untuk reservasi. Pakai meja lain, atau pindahkan atau batalkan reservasinya dulu.")
	case errors.Is(err, ErrReservationConflict):
		httpx.Error(w, http.StatusConflict, "RESERVATION_CONFLICT", "Meja ini sudah dipesan tamu lain di jam yang berdekatan (jarak minimal 2 jam).")
	case errors.Is(err, ErrReservationClosed):
		httpx.Error(w, http.StatusConflict, "RESERVATION_CLOSED", "Reservasi ini sudah selesai atau dibatalkan di perangkat lain.")
	case errors.Is(err, ErrDepositInUse):
		httpx.Error(w, http.StatusConflict, "DEPOSIT_IN_USE", "DP ini masih menempel ke pesanan yang terbuka. Bayar atau batalkan pesanannya dulu.")
	case errors.Is(err, ErrDepositCashier):
		httpx.Error(w, http.StatusForbidden, "DEPOSIT_CASHIER_ONLY", "Reservasi yang sudah ber-DP hanya bisa dibatalkan kasir.")
	case errors.Is(err, ErrSaleDeposit):
		httpx.Error(w, http.StatusConflict, "SALE_DEPOSIT", "Nota yang memakai DP reservasi tidak bisa diedit. Batalkan notanya; DP-nya kembali ke reservasi.")
	case errors.Is(err, ErrTableUnavailable):
		httpx.Error(w, http.StatusConflict, "TABLE_UNAVAILABLE", "Meja tidak ditemukan atau sudah diarsipkan.")
	case errors.As(err, &fields):
		httpx.ValidationError(w, fields)
	case errors.As(err, &se):
		httpx.Error(w, http.StatusConflict, "STOCK_INSUFFICIENT", "Stok "+se.Name+" tidak mencukupi.")
	case errors.Is(err, stock.ErrNotStocked):
		httpx.Error(w, http.StatusUnprocessableEntity, "NOT_STOCKED", "Barang ini tidak memiliki stok.")
	case errors.Is(err, ErrKeyRequired):
		httpx.Error(w, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Header Idempotency-Key wajib (8–100 karakter).")
	case errors.Is(err, ErrKeyMismatch):
		httpx.Error(w, http.StatusUnprocessableEntity, "IDEMPOTENCY_MISMATCH", "Idempotency-Key sudah dipakai untuk permintaan yang berbeda.")
	case errors.Is(err, shift.ErrRequired):
		httpx.Error(w, http.StatusConflict, "SHIFT_REQUIRED", "Buka shift kasir dulu sebelum menyimpan nota.")
	case errors.Is(err, plan.ErrTxLimit):
		httpx.Error(w, http.StatusPaymentRequired, "PLAN_TX_LIMIT_REACHED", "Batas transaksi harian paket tercapai. Upgrade paket untuk menambah batas.")
	case errors.Is(err, ErrOutletInactive):
		httpx.Error(w, http.StatusConflict, "OUTLET_NOT_FOUND", "Outlet aktif tidak ditemukan atau tidak aktif.")
	case errors.As(err, &cl):
		httpx.Error(w, http.StatusForbidden, "CREDIT_LIMIT_EXCEEDED", "Piutang member melewati limit kredit. Butuh persetujuan Owner/Supervisor (PIN).")
	case errors.Is(err, ErrReceivablePaid):
		httpx.Error(w, http.StatusConflict, "RECEIVABLE_PAID", "Piutang nota ini sudah dibayar sebagian atau seluruhnya, sehingga nota tidak dapat diubah atau dibatalkan.")
	case errors.Is(err, ErrSaleHasReturns):
		httpx.Error(w, http.StatusConflict, "SALE_HAS_RETURNS", "Nota ini sudah memiliki retur aktif sehingga tidak dapat diubah atau dibatalkan.")
	case errors.Is(err, ErrSaleReturnInactive):
		httpx.Error(w, http.StatusConflict, "RETURN_NOT_ACTIVE", "Retur ini sudah dibatalkan.")
	case errors.Is(err, ErrSaleReturnRefunded):
		httpx.Error(w, http.StatusConflict, "SALE_RETURN_REFUNDED", "Dana kembali retur ini sudah diserahkan ke pelanggan; retur tidak dapat dibatalkan.")
	case errors.Is(err, ErrSaleReturnLocked):
		httpx.Error(w, http.StatusConflict, "SALE_RETURN_LOCKED", "Piutang nota sudah dibayar setelah retur dibuat; retur tidak dapat dibatalkan.")
	case errors.Is(err, wallet.ErrInsufficient):
		httpx.Error(w, http.StatusConflict, "DEPOSIT_INSUFFICIENT", "Saldo deposit member tidak mencukupi.")
	case errors.Is(err, stock.ErrInsufficient):
		httpx.Error(w, http.StatusConflict, "RETURN_STOCK_INSUFFICIENT", "Stok di bucket Retur tidak cukup.")
	case errors.Is(err, ErrSaleNotReturnable):
		httpx.Error(w, http.StatusConflict, "SALE_NOT_RETURNABLE", "Nota ini tidak dapat diretur karena sudah dibatalkan atau diganti revisi.")
	case errors.Is(err, ErrNotEditable):
		httpx.Error(w, http.StatusConflict, "SALE_NOT_EDITABLE", "Nota ini tidak dapat diubah lagi (sudah dibatalkan atau digantikan revisi).")
	case errors.Is(err, ErrEditWindow):
		httpx.Error(w, http.StatusForbidden, "EDIT_WINDOW_CLOSED", "Batas waktu edit nota sudah lewat.")
	case errors.Is(err, ErrOutletMismatch):
		httpx.Error(w, http.StatusConflict, "OUTLET_MISMATCH", "Nota ini milik outlet lain; pindah ke outlet nota itu dulu.")
	case errors.Is(err, ErrOutletForbidden):
		httpx.Error(w, http.StatusForbidden, "OUTLET_FORBIDDEN", "Anda tidak memiliki akses ke outlet nota ini.")
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
	default:
		h.log.ErrorContext(r.Context(), "sales", "err", err, "path", r.URL.Path)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan pada server.")
	}
}
