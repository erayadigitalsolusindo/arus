package platformadmin

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"aciraba/internal/platform/httpx"
)

// Laporan lanjutan Platform Admin: penjualan per tenant, langganan yang mau habis, lokasi outlet.
// Uang dikirim sebagai string desimal (seperti live.go); hitung turunan (pertumbuhan, sisa hari) dilakukan klien.

type SalesReportRow struct {
	TenantID    uuid.UUID  `json:"tenant_id"`
	Code        string     `json:"code"`
	Name        string     `json:"name"`
	Active      bool       `json:"active"`
	PlanName    string     `json:"plan_name"`
	OutletCount int64      `json:"outlet_count"`
	SalesCount  int64      `json:"sales_count"`
	Revenue     string     `json:"revenue"`
	PrevCount   int64      `json:"prev_count"`
	PrevRevenue string     `json:"prev_revenue"`
	ActiveDays  int64      `json:"active_days"`
	LastSaleAt  *time.Time `json:"last_sale_at"`
	TenantType  string     `json:"tenant_type"`
	Location    string     `json:"location"`
	// Pembanding hanya hari penuh: CmpRevenue = omzet periode ini tanpa hari ini, PrevRevenue = CmpDays hari pertama periode sebelumnya.
	CmpRevenue string `json:"cmp_revenue"`
	CmpDays    int    `json:"cmp_days"`
}

type SalesMonth struct {
	Month      string `json:"month"` // YYYY-MM
	SalesCount int64  `json:"sales_count"`
	Revenue    string `json:"revenue"`
}

type ExpiringRow struct {
	TenantID    uuid.UUID  `json:"tenant_id"`
	Code        string     `json:"code"`
	Name        string     `json:"name"`
	Active      bool       `json:"active"`
	OwnerEmail  string     `json:"owner_email"`
	PlanName    string     `json:"plan_name"`
	PlanPrice   string     `json:"plan_price"`
	ExpiresAt   time.Time  `json:"expires_at"`
	Note        string     `json:"note"`
	OutletCount int64      `json:"outlet_count"`
	UserCount   int64      `json:"user_count"`
	LastLoginAt *time.Time `json:"last_login_at"`
	Revenue30d  string     `json:"revenue_30d"`
}

type OutletLocation struct {
	TenantID   uuid.UUID `json:"tenant_id"`
	TenantName string    `json:"tenant_name"`
	OutletID   uuid.UUID `json:"outlet_id"`
	OutletName string    `json:"outlet_name"`
	Address    string    `json:"address"`
	Active     bool      `json:"active"`
	Latitude   *float64  `json:"latitude"`
	Longitude  *float64  `json:"longitude"`
}

func (s *Service) SalesReport(ctx context.Context, a Actor, from, to time.Time) ([]SalesReportRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT tenant_id, code, name, active, plan_name, outlet_count, sales_count, revenue, prev_count, prev_revenue, active_days, last_sale_at, tenant_type, location, cmp_revenue, cmp_days
		FROM platform_report_sales($1, $2, $3)`, a.ID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SalesReportRow{}
	for rows.Next() {
		var x SalesReportRow
		var rev, prev, cmp decimal.Decimal
		if err := rows.Scan(&x.TenantID, &x.Code, &x.Name, &x.Active, &x.PlanName, &x.OutletCount, &x.SalesCount, &rev, &x.PrevCount, &prev, &x.ActiveDays, &x.LastSaleAt, &x.TenantType, &x.Location, &cmp, &x.CmpDays); err != nil {
			return nil, err
		}
		if !a.Allows(x.TenantID) {
			continue
		}
		x.Revenue, x.PrevRevenue, x.CmpRevenue = rev.StringFixed(2), prev.StringFixed(2), cmp.StringFixed(2)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) SalesMonthly(ctx context.Context, a Actor, tenant uuid.UUID) ([]SalesMonth, error) {
	rows, err := s.Pool.Query(ctx, `SELECT month, sales_count, revenue FROM platform_report_sales_monthly($1, $2)`, a.ID, tenant)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SalesMonth{}
	for rows.Next() {
		var m time.Time
		var x SalesMonth
		var rev decimal.Decimal
		if err := rows.Scan(&m, &x.SalesCount, &rev); err != nil {
			return nil, err
		}
		x.Month, x.Revenue = m.Format("2006-01"), rev.StringFixed(2)
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) ExpiringReport(ctx context.Context, a Actor, days int) ([]ExpiringRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT tenant_id, code, name, active, owner_email, plan_name, plan_price, expires_at, note, outlet_count, user_count, last_login_at, revenue_30d
		FROM platform_report_expiring($1, $2)`, a.ID, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ExpiringRow{}
	for rows.Next() {
		var x ExpiringRow
		var owner *string
		var price, rev decimal.Decimal
		if err := rows.Scan(&x.TenantID, &x.Code, &x.Name, &x.Active, &owner, &x.PlanName, &price, &x.ExpiresAt, &x.Note, &x.OutletCount, &x.UserCount, &x.LastLoginAt, &rev); err != nil {
			return nil, err
		}
		if !a.Allows(x.TenantID) {
			continue
		}
		if owner != nil {
			x.OwnerEmail = *owner
		}
		x.PlanPrice, x.Revenue30d = price.StringFixed(0), rev.StringFixed(2)
		out = append(out, x)
	}
	return out, rows.Err()
}

// wibDay membaca tanggal YYYY-MM-DD sebagai awal hari WIB (zona operator, sama seperti filter daftar tenant).
func wibDay(v string) (time.Time, bool) {
	d, err := time.ParseInLocation("2006-01-02", v, time.FixedZone("WIB", 7*3600))
	return d, err == nil
}

// salesRange membaca ?from&to (YYYY-MM-DD WIB; to inklusif; bawaan 30 hari terakhir, maks 366 hari), membalas 422 bila salah.
func salesRange(w http.ResponseWriter, r *http.Request) (from, to time.Time, ok bool) {
	q := r.URL.Query()
	to = time.Now().In(time.FixedZone("WIB", 7*3600))
	to = time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, to.Location()).AddDate(0, 0, 1)
	from = to.AddDate(0, 0, -30)
	if v := q.Get("to"); v != "" {
		if to, ok = wibDay(v); !ok {
			httpx.ValidationError(w, map[string]string{"to": "INVALID"})
			return from, to, false
		}
		to = to.AddDate(0, 0, 1)
	}
	if v := q.Get("from"); v != "" {
		if from, ok = wibDay(v); !ok {
			httpx.ValidationError(w, map[string]string{"from": "INVALID"})
			return from, to, false
		}
	} else if q.Get("to") != "" {
		from = to.AddDate(0, 0, -30)
	}
	if !from.Before(to) || to.Sub(from) > 366*24*time.Hour {
		httpx.ValidationError(w, map[string]string{"from": "INVALID"})
		return from, to, false
	}
	return from, to, true
}

// SalesReport: GET /platform/reports/sales?from=YYYY-MM-DD&to=YYYY-MM-DD.
func (h *Handler) SalesReport(w http.ResponseWriter, r *http.Request) {
	a, _ := ActorFrom(r.Context())
	from, to, ok := salesRange(w, r)
	if !ok {
		return
	}
	items, err := h.svc.SalesReport(r.Context(), a, from, to)
	if err != nil {
		h.internal(w, r, "laporan penjualan platform gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "from": from, "to": to})
}

// SalesPayments: GET /platform/reports/sales/payments?from&to — pemakaian metode pembayaran per tenant (disaring cakupan admin).
func (h *Handler) SalesPayments(w http.ResponseWriter, r *http.Request) {
	a, _ := ActorFrom(r.Context())
	from, to, ok := salesRange(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.Pool.Query(r.Context(), `SELECT tenant_id, kind, erapay, sales_count, amount FROM platform_report_sales_payments($1, $2, $3)`, a.ID, from, to)
	if err != nil {
		h.internal(w, r, "pemakaian pembayaran tenant gagal", err)
		return
	}
	defer rows.Close()
	type row struct {
		TenantID   uuid.UUID `json:"tenant_id"`
		Kind       string    `json:"kind"`
		EraPay     bool      `json:"erapay"`
		SalesCount int64     `json:"sales_count"`
		Amount     string    `json:"amount"`
	}
	out := []row{}
	for rows.Next() {
		var x row
		var amt decimal.Decimal
		if err := rows.Scan(&x.TenantID, &x.Kind, &x.EraPay, &x.SalesCount, &amt); err != nil {
			h.internal(w, r, "pemakaian pembayaran tenant gagal", err)
			return
		}
		if a.Allows(x.TenantID) {
			x.Amount = amt.StringFixed(2)
			out = append(out, x)
		}
	}
	if err := rows.Err(); err != nil {
		h.internal(w, r, "pemakaian pembayaran tenant gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out})
}

// SalesDaily: GET /platform/reports/sales/daily?from&to — omzet per tenant per hari (WIB), disaring cakupan admin.
func (h *Handler) SalesDaily(w http.ResponseWriter, r *http.Request) {
	a, _ := ActorFrom(r.Context())
	from, to, ok := salesRange(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.Pool.Query(r.Context(), `SELECT tenant_id, day, sales_count, revenue FROM platform_report_sales_daily($1, $2, $3)`, a.ID, from, to)
	if err != nil {
		h.internal(w, r, "penjualan harian tenant gagal", err)
		return
	}
	defer rows.Close()
	type row struct {
		TenantID   uuid.UUID `json:"tenant_id"`
		Day        string    `json:"day"` // YYYY-MM-DD
		SalesCount int64     `json:"sales_count"`
		Revenue    string    `json:"revenue"`
	}
	out := []row{}
	for rows.Next() {
		var x row
		var d time.Time
		var rev decimal.Decimal
		if err := rows.Scan(&x.TenantID, &d, &x.SalesCount, &rev); err != nil {
			h.internal(w, r, "penjualan harian tenant gagal", err)
			return
		}
		if a.Allows(x.TenantID) {
			x.Day, x.Revenue = d.Format("2006-01-02"), rev.StringFixed(2)
			out = append(out, x)
		}
	}
	if err := rows.Err(); err != nil {
		h.internal(w, r, "penjualan harian tenant gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": out})
}

// SalesDetail: GET /platform/reports/sales/{id}/detail?from&to (JSON dari platform_report_sales_detail).
func (h *Handler) SalesDetail(w http.ResponseWriter, r *http.Request) {
	a, _ := ActorFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil || !a.Allows(id) {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
		return
	}
	from, to, ok := salesRange(w, r)
	if !ok {
		return
	}
	var raw json.RawMessage
	if err := h.svc.Pool.QueryRow(r.Context(), `SELECT platform_report_sales_detail($1, $2, $3, $4)`, a.ID, id, from, to).Scan(&raw); err != nil {
		h.internal(w, r, "rincian penjualan tenant gagal", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

// SalesMonthly: GET /platform/reports/sales/{id}/monthly.
func (h *Handler) SalesMonthly(w http.ResponseWriter, r *http.Request) {
	a, _ := ActorFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
		return
	}
	items, err := h.svc.SalesMonthly(r.Context(), a, id)
	if err != nil {
		h.internal(w, r, "tren penjualan tenant gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

// ExpiringReport: GET /platform/reports/expiring?days=30.
func (h *Handler) ExpiringReport(w http.ResponseWriter, r *http.Request) {
	a, _ := ActorFrom(r.Context())
	days := 30
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 365 {
			httpx.ValidationError(w, map[string]string{"days": "INVALID"})
			return
		}
		days = n
	}
	items, err := h.svc.ExpiringReport(r.Context(), a, days)
	if err != nil {
		h.internal(w, r, "laporan paket berakhir gagal", err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}
