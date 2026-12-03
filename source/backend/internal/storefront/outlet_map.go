package storefront

import (
	"context"
	"net/http"

	"aciraba/internal/platform/httpx"
)

// Titik kasar (±1 km) outlet aktif untuk peta di landing ARUS; fungsi DB-nya sengaja tidak membawa nama/alamat.
type MapPoint struct {
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	Outlets int     `json:"n"`
}

func (s *Service) OutletMap(ctx context.Context) ([]MapPoint, error) {
	rows, err := s.pool.Query(ctx, `SELECT latitude::float8, longitude::float8, outlets FROM public_outlet_map()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MapPoint{}
	for rows.Next() {
		var p MapPoint
		if err := rows.Scan(&p.Lat, &p.Lng, &p.Outlets); err != nil {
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
