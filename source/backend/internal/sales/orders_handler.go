package sales

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"aciraba/internal/authz"
	"aciraba/internal/platform/httpx"
)

// OrderRoutes: /orders — pesanan terbuka Mode Restoran di outlet aktif. Izin mengikuti nota (sales_orders): membuat, menambah,
// memindah/menggabung meja, membayar, dan batal item = create; membatalkan pesanan = delete, sama seperti batal nota. Kedua
// pembatalan selalu butuh PIN penyetuju edit nota (sale_edit).
func (h *Handler) OrderRoutes(r chi.Router) {
	r.Route("/orders", func(r chi.Router) {
		r.Use(httpx.RequireAuth(h.tokens), h.resolver.Authenticate)
		view, create := authz.Require(Module, authz.ActView), authz.Require(Module, authz.ActCreate)
		r.With(view).Get("/", h.ListOrders)
		r.With(view).Get("/{id}", h.GetOrder)
		r.With(create).Post("/", h.CreateOrder)
		r.With(create).Post("/{id}/items", h.AddOrderLines)
		r.With(create).Post("/{id}/quote", h.QuoteOrder)
		r.With(create).Post("/{id}/bill", h.OrderBill)
		r.With(create).Post("/{id}/pay", h.PayOrder)
		r.With(view).Get("/{id}/split", h.GetSplit)
		r.With(create).Put("/{id}/split", h.SaveSplit)
		r.With(create).Post("/{id}/split/bill", h.SplitBill)
		r.With(create).Post("/{id}/split/pay", h.PaySplit)
		r.With(create).Post("/{id}/move", h.MoveOrder)
		r.With(create).Post("/{id}/merge", h.MergeOrder)
		r.With(create).Post("/{id}/items/cancel", h.CancelItem)
		r.With(authz.Require(Module, authz.ActDelete)).Post("/{id}/cancel", h.CancelOrder)
	})
}

// saved menulis hasil simpan idempoten: 201 = baru; 200 + Idempotent-Replay = kunci yang sama sudah pernah menyimpan.
func (h *Handler) saved(w http.ResponseWriter, r *http.Request, body any, replayed bool, err error) {
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusCreated
	if replayed {
		w.Header().Set("Idempotent-Replay", "true")
		status = http.StatusOK
	}
	httpx.JSON(w, status, body)
}

func (h *Handler) ListOrders(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.OpenOrders(r.Context(), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": list})
}

func (h *Handler) GetOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	o, err := h.svc.GetOrder(r.Context(), actor(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}

func (h *Handler) CreateOrder(w http.ResponseWriter, r *http.Request) {
	var req OrderInput
	if !httpx.DecodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	o, replayed, err := h.svc.CreateOrder(r.Context(), actor(r), r.Header.Get("Idempotency-Key"), req)
	if err == nil {
		h.orderChanged(actor(r), actor(r).OutletID)
	}
	h.saved(w, r, o, replayed, err)
}

func (h *Handler) AddOrderLines(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Lines []LineIn `json:"lines"`
	}
	if !httpx.DecodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	o, replayed, err := h.svc.AddOrderLines(r.Context(), actor(r), id, r.Header.Get("Idempotency-Key"), req.Lines)
	if err == nil {
		h.orderChanged(actor(r), actor(r).OutletID)
	}
	h.saved(w, r, o, replayed, err)
}

func (h *Handler) MoveOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req struct {
		TableID uuid.UUID `json:"table_id"`
	}
	if !httpx.DecodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	o, err := h.svc.MoveOrder(r.Context(), actor(r), id, req.TableID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.orderChanged(actor(r), actor(r).OutletID)
	httpx.JSON(w, http.StatusOK, o)
}

// MergeOrder: {id} digabung ke pesanan `into`; jawabannya pesanan `into`.
func (h *Handler) MergeOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Into uuid.UUID `json:"into"`
	}
	if !httpx.DecodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	o, err := h.svc.MergeOrder(r.Context(), actor(r), id, req.Into)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.orderChanged(actor(r), actor(r).OutletID)
	httpx.JSON(w, http.StatusOK, o)
}

func (h *Handler) QuoteOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req Request
	if !httpx.DecodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	o, err := h.svc.QuoteOrder(r.Context(), actor(r), id, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}

// OrderBill: isi struk tagihan sementara; body = isian kasir seperti quote, tanpa lines.
func (h *Handler) OrderBill(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req Request
	if !httpx.DecodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	b, err := h.svc.OrderBill(r.Context(), actor(r), id, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, b)
}

func (h *Handler) PayOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req Request
	if !httpx.DecodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	sale, replayed, err := h.svc.PayOrder(r.Context(), actor(r), id, r.Header.Get("Idempotency-Key"), req)
	if err == nil && !replayed {
		h.changed(actor(r), actor(r).OutletID)
	}
	h.saved(w, r, sale, replayed, err)
}

// CancelItem: header Idempotency-Key wajib, karena batal sebagian yang dikirim ulang tidak boleh mengurangi dua kali.
func (h *Handler) CancelItem(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req CancelItemInput
	if !httpx.DecodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	o, replayed, err := h.svc.CancelItem(r.Context(), actor(r), id, r.Header.Get("Idempotency-Key"), req)
	if err == nil {
		h.orderChanged(actor(r), actor(r).OutletID)
	}
	h.saved(w, r, o, replayed, err)
}

func (h *Handler) CancelOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req VoidInput
	if !httpx.DecodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	o, err := h.svc.CancelOrder(r.Context(), actor(r), id, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.orderChanged(actor(r), actor(r).OutletID)
	httpx.JSON(w, http.StatusOK, o)
}

func (h *Handler) GetSplit(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	out, err := h.svc.GetSplit(r.Context(), actor(r), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}

func (h *Handler) SaveSplit(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req SplitInput
	if !httpx.DecodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	out, err := h.svc.SaveSplit(r.Context(), actor(r), id, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.orderChanged(actor(r), actor(r).OutletID)
	httpx.JSON(w, http.StatusOK, out)
}

// SplitBill: tagihan sementara satu tagihan; each = satu lembar per nama.
func (h *Handler) SplitBill(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Rev  string `json:"rev"`
		Each bool   `json:"each"`
	}
	if !httpx.DecodeJSONLimit(w, r, &req, 16<<10) {
		return
	}
	out, err := h.svc.SplitBill(r.Context(), actor(r), id, req.Rev, req.Each)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out})
}

func (h *Handler) PaySplit(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req SplitPayInput
	if !httpx.DecodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	sale, replayed, err := h.svc.PaySplit(r.Context(), actor(r), id, r.Header.Get("Idempotency-Key"), req)
	if err == nil && !replayed {
		h.changed(actor(r), actor(r).OutletID)
	}
	h.saved(w, r, sale, replayed, err)
}

// SplitReceipts (POST /sales/{id}/receipt/split): struk per nama dari nota lunas; hanya membaca.
func (h *Handler) SplitReceipts(w http.ResponseWriter, r *http.Request) {
	id, ok := saleReturnPathID(w, r)
	if !ok {
		return
	}
	var req SplitReceiptInput
	if !httpx.DecodeJSONLimit(w, r, &req, 256<<10) {
		return
	}
	out, err := h.svc.SplitReceipts(r.Context(), actor(r), id, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out})
}
