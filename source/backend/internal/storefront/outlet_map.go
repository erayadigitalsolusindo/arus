package storefront

import (
	"context"
	"net/http"

	"aciraba/internal/platform/httpx"
)

// Outlet aktif untuk peta di landing ARUS. Sengaja tanpa telepon/email; nama pemilik dan alamat memang tampil publik.
type MapPoint struct {
	Outlet  string  `json:"outlet"`
	Tenant  string  `json:"tenant"`
	Owner   string  `json:"owner"`
	Address string  `json:"address"`
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
}

func (s *Service) OutletMap(ctx context.Context) ([]MapPoint, error) {
	rows, err := s.pool.Query(ctx, `SELECT outlet_name, tenant_name, owner_name, address, latitude::float8, longitude::float8 FROM public_outlet_map()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MapPoint{}
	for rows.Next() {
		var p MapPoint
		if err := rows.Scan(&p.Outlet, &p.Tenant, &p.Owner, &p.Address, &p.Lat, &p.Lng); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (h *Handler) outletMap(w http.ResponseWriter, r *http.Request) {
	pts, err := h.svc.OutletMap(r.Context())
	if err != nil {
		h.log.Error("peta outlet publik gagal", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "INTERNAL", "Terjadi kesalahan")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	httpx.JSON(w, http.StatusOK, pts)
}
