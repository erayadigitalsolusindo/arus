// Kotak masuk resep: SIMRS mendorong (push) resep begitu dokter mengirimnya; staf farmasi ARUS menyerahkan
// (memotong stok lewat jalur ISSUE yang sama dengan POST /stock/issues, lihat buatIssue di handler.go) atau
// menolak dari sini. ARUS satu-satunya titik dispensing untuk resep yang sudah terdorong ke sini.
package pharmext

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/httpx"
	"aciraba/internal/stock"
)

var kelasSah = map[string]bool{"rawat_inap": true, "igd": true, "rawat_jalan": true}

// ---- POST /resep (push dari SIMRS) ----

type resepItemMasuk struct {
	ItemID   uuid.UUID `json:"item_id"`
	NamaObat string    `json:"nama_obat"`
	Qty      string    `json:"qty"`
	Dosis    string    `json:"dosis"`
}

type resepMasukInput struct {
	SimrsResepID string           `json:"simrs_resep_id"`
	Kelas        string           `json:"kelas"`
	Bucket       string           `json:"bucket"`
	PasienNama   string           `json:"pasien_nama"`
	DokterNama   string           `json:"dokter_nama"`
	Catatan      string           `json:"catatan"`
	Items        []resepItemMasuk `json:"items"`
}

func rapikanResepMasuk(in resepMasukInput) (resepMasukInput, error) {
	in.SimrsResepID = strings.TrimSpace(in.SimrsResepID)
	if in.SimrsResepID == "" || len([]rune(in.SimrsResepID)) > 64 {
		return in, fmt.Errorf("%w: simrs_resep_id wajib, maksimal 64 karakter", ErrTidakBerlaku)
	}
	if !kelasSah[in.Kelas] {
		return in, fmt.Errorf("%w: kelas harus rawat_inap, igd, atau rawat_jalan", ErrTidakBerlaku)
	}
	in.Bucket = strings.TrimSpace(in.Bucket)
	if in.Bucket == "" || in.Bucket == stock.BucketDisplay || !stock.BucketValid(in.Bucket) {
		return in, fmt.Errorf("%w: bucket depo wajib diisi dan harus bucket depo yang dikenal", ErrTidakBerlaku)
	}
	in.PasienNama = strings.TrimSpace(in.PasienNama)
	if in.PasienNama == "" || len([]rune(in.PasienNama)) > 200 {
		return in, fmt.Errorf("%w: pasien_nama wajib, maksimal 200 karakter", ErrTidakBerlaku)
	}
	if len([]rune(in.DokterNama)) > 200 {
		return in, fmt.Errorf("%w: dokter_nama maksimal 200 karakter", ErrTidakBerlaku)
	}
	if len([]rune(in.Catatan)) > 500 {
		return in, fmt.Errorf("%w: catatan maksimal 500 karakter", ErrTidakBerlaku)
	}
	if len(in.Items) == 0 || len(in.Items) > maxLines {
		return in, fmt.Errorf("%w: items harus 1-%d baris", ErrTidakBerlaku, maxLines)
	}
	for i, it := range in.Items {
		if it.ItemID == uuid.Nil {
			return in, fmt.Errorf("%w: items[%d].item_id wajib (obat belum dipetakan ke barang ARUS)", ErrTidakBerlaku, i)
		}
		q, err := decimal.NewFromString(strings.TrimSpace(it.Qty))
		if err != nil || !q.IsPositive() || !q.Equal(q.Round(3)) || q.GreaterThanOrEqual(maxQty) {
			return in, fmt.Errorf("%w: items[%d].qty harus > 0, maksimal 3 desimal", ErrTidakBerlaku, i)
		}
		in.Items[i].Qty = q.String()
		if len([]rune(it.NamaObat)) == 0 || len([]rune(it.NamaObat)) > 200 {
			return in, fmt.Errorf("%w: items[%d].nama_obat wajib, maksimal 200 karakter", ErrTidakBerlaku, i)
		}
		if len([]rune(it.Dosis)) > 200 {
			return in, fmt.Errorf("%w: items[%d].dosis maksimal 200 karakter", ErrTidakBerlaku, i)
		}
	}
	return in, nil
}

type resepRingkas struct {
	ID         string             `json:"id"`
	Status     string             `json:"status"`
	Kelas      string             `json:"kelas"`
	Bucket     string             `json:"bucket"`
	PasienNama string             `json:"pasien_nama"`
	DokterNama string             `json:"dokter_nama"`
	Catatan    string             `json:"catatan"`
	DibuatPada string             `json:"dibuat_pada"`
	Items      []resepItemRingkas `json:"items,omitempty"`
}

type resepItemRingkas struct {
	ItemID   string `json:"item_id"`
	NamaObat string `json:"nama_obat"`
	Qty      string `json:"qty"`
	Dosis    string `json:"dosis"`
}

func (h *Handler) resepMasuk(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	body, err := readBody(w, r)
	if err != nil {
		h.galat(w, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "Badan request terlalu besar.")
		return
	}
	var in resepMasukInput
	if json.Unmarshal(body, &in) != nil {
		h.galat(w, http.StatusBadRequest, "INVALID", "Badan permintaan tidak valid.")
		return
	}
	in, err = rapikanResepMasuk(in)
	if err != nil {
		h.terjemah(w, err)
		return
	}

	var hasil resepRingkas
	var baru bool
	err = db.WithTenant(r.Context(), h.Pool, a.TenantID, func(tx pgx.Tx) error {
		if err := h.wajibAktif(r.Context(), tx, a.TenantID); err != nil {
			return err
		}
		var existing string
		err := tx.QueryRow(r.Context(), `SELECT id::text FROM simrs_resep WHERE tenant_id = $1 AND simrs_resep_id = $2`,
			a.TenantID, in.SimrsResepID).Scan(&existing)
		if err == nil {
			hasil.ID, hasil.Status = existing, ""
			return tx.QueryRow(r.Context(), `SELECT status FROM simrs_resep WHERE tenant_id = $1 AND id = $2`,
				a.TenantID, existing).Scan(&hasil.Status)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		resepID := uuid.New()
		if _, err := tx.Exec(r.Context(), `INSERT INTO simrs_resep
			(id, tenant_id, outlet_id, simrs_resep_id, kelas, bucket, pasien_nama, dokter_nama, catatan)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			resepID, a.TenantID, a.OutletID, in.SimrsResepID, in.Kelas, in.Bucket, in.PasienNama, in.DokterNama, in.Catatan); err != nil {
			return err
		}
		for _, it := range in.Items {
			if _, err := tx.Exec(r.Context(), `INSERT INTO simrs_resep_item (tenant_id, resep_id, item_id, nama_obat, qty, dosis)
				VALUES ($1, $2, $3, $4, $5, $6)`, a.TenantID, resepID, it.ItemID, it.NamaObat, it.Qty, it.Dosis); err != nil {
				return err
			}
		}
		if err := audit.Record(r.Context(), tx, audit.FromActor(a), audit.Entry{
			Action: "resep.masuk", Entity: audit.EntityStock, EntityID: resepID.String(),
			Details: map[string]any{"simrs_resep_id": in.SimrsResepID, "outlet_id": a.OutletID.String(), "items": len(in.Items)},
		}); err != nil {
			return err
		}
		hasil.ID, hasil.Status, baru = resepID.String(), "menunggu", true
		return nil
	})
	if err != nil {
		h.terjemah(w, err)
		return
	}
	status := http.StatusOK
	if baru {
		status = http.StatusCreated
		h.Notify.Beri(a.TenantID, a.OutletID)
	}
	httpx.JSON(w, status, map[string]any{"id": hasil.ID, "status": hasil.Status})
}

// ---- GET /resep ----

func (h *Handler) resepDaftar(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	if status == "" {
		status = "menunggu"
	}
	if status != "menunggu" && status != "diserahkan" && status != "ditolak" {
		h.galat(w, http.StatusUnprocessableEntity, "VALIDATION", "status harus menunggu, diserahkan, atau ditolak.")
		return
	}
	var out []resepRingkas
	err := db.WithTenant(r.Context(), h.Pool, a.TenantID, func(tx pgx.Tx) error {
		if err := h.wajibAktif(r.Context(), tx, a.TenantID); err != nil {
			return err
		}
		rows, err := tx.Query(r.Context(), `SELECT id::text, status, kelas, bucket, pasien_nama, dokter_nama, catatan, dibuat_pada
			FROM simrs_resep WHERE tenant_id = $1 AND outlet_id = $2 AND status = $3 ORDER BY dibuat_pada`,
			a.TenantID, a.OutletID, status)
		if err != nil {
			return err
		}
		out = []resepRingkas{}
		ids := map[int]string{}
		for rows.Next() {
			var rr resepRingkas
			var dibuat time.Time
			if err := rows.Scan(&rr.ID, &rr.Status, &rr.Kelas, &rr.Bucket, &rr.PasienNama, &rr.DokterNama, &rr.Catatan, &dibuat); err != nil {
				rows.Close()
				return err
			}
			rr.DibuatPada = dibuat.Format(time.RFC3339)
			ids[len(out)] = rr.ID
			out = append(out, rr)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range out {
			irows, err := tx.Query(r.Context(), `SELECT item_id::text, nama_obat, qty::text, dosis FROM simrs_resep_item
				WHERE tenant_id = $1 AND resep_id = $2`, a.TenantID, ids[i])
			if err != nil {
				return err
			}
			for irows.Next() {
				var it resepItemRingkas
				if err := irows.Scan(&it.ItemID, &it.NamaObat, &it.Qty, &it.Dosis); err != nil {
					irows.Close()
					return err
				}
				out[i].Items = append(out[i].Items, it)
			}
			irows.Close()
			if err := irows.Err(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		h.terjemah(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out, "jumlah": len(out)})
}

// ---- POST /resep/{id}/serahkan ----

func (h *Handler) resepSerahkan(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.galat(w, http.StatusUnprocessableEntity, "VALIDATION", "id resep wajib UUID.")
		return
	}
	var hasil map[string]any
	err = db.WithTenant(r.Context(), h.Pool, a.TenantID, func(tx pgx.Tx) error {
		if err := h.wajibAktif(r.Context(), tx, a.TenantID); err != nil {
			return err
		}
		var simrsID, kelas, bucket, status, outletID string
		if err := tx.QueryRow(r.Context(), `SELECT simrs_resep_id, kelas, bucket, status, outlet_id::text FROM simrs_resep
			WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, a.TenantID, id).Scan(&simrsID, &kelas, &bucket, &status, &outletID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: resep tidak ditemukan", ErrTidakBerlaku)
			}
			return err
		}
		if status != "menunggu" {
			return ErrResepDiproses
		}
		if outletID != a.OutletID.String() {
			return fmt.Errorf("%w: resep ini bukan milik outlet aktif Anda", ErrTidakBerlaku)
		}
		rows, err := tx.Query(r.Context(), `SELECT item_id::text, qty::text FROM simrs_resep_item WHERE tenant_id = $1 AND resep_id = $2`, a.TenantID, id)
		if err != nil {
			return err
		}
		var lines []IssueLine
		for rows.Next() {
			var itemID, qty string
			if err := rows.Scan(&itemID, &qty); err != nil {
				rows.Close()
				return err
			}
			lines = append(lines, IssueLine{ItemID: uuid.MustParse(itemID), Qty: qty})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		issue, err := h.buatIssue(r.Context(), tx, a, "PRESCRIPTION", "RESEP-"+simrsID, "Resep "+simrsID, bucket, lines, "resep.serahkan")
		if err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE simrs_resep SET status = 'diserahkan', issue_id = $1, diproses_oleh = $2, diproses_pada = now()
			WHERE tenant_id = $3 AND id = $4`, issue.DokumenID, nullUUID(a.UserID), a.TenantID, id); err != nil {
			return err
		}
		hasil = map[string]any{"id": id.String(), "status": "diserahkan", "issue_id": issue.DokumenID, "issue_nomor": issue.Nomor}
		return nil
	})
	if err != nil {
		h.terjemah(w, err)
		return
	}
	h.Notify.Beri(a.TenantID, a.OutletID)
	httpx.JSON(w, http.StatusOK, hasil)
}

// ---- POST /resep/{id}/tolak ----

type resepTolakInput struct {
	Alasan string `json:"alasan"`
}

func (h *Handler) resepTolak(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		h.galat(w, http.StatusUnprocessableEntity, "VALIDATION", "id resep wajib UUID.")
		return
	}
	body, err := readBody(w, r)
	if err != nil {
		h.galat(w, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "Badan request terlalu besar.")
		return
	}
	var in resepTolakInput
	if len(strings.TrimSpace(string(body))) > 0 {
		if json.Unmarshal(body, &in) != nil {
			h.galat(w, http.StatusBadRequest, "INVALID", "Badan permintaan tidak valid.")
			return
		}
	}
	if len([]rune(in.Alasan)) > 300 {
		h.galat(w, http.StatusUnprocessableEntity, "VALIDATION", "alasan maksimal 300 karakter.")
		return
	}
	err = db.WithTenant(r.Context(), h.Pool, a.TenantID, func(tx pgx.Tx) error {
		if err := h.wajibAktif(r.Context(), tx, a.TenantID); err != nil {
			return err
		}
		var status, outletID string
		if err := tx.QueryRow(r.Context(), `SELECT status, outlet_id::text FROM simrs_resep WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
			a.TenantID, id).Scan(&status, &outletID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: resep tidak ditemukan", ErrTidakBerlaku)
			}
			return err
		}
		if status != "menunggu" {
			return ErrResepDiproses
		}
		if outletID != a.OutletID.String() {
			return fmt.Errorf("%w: resep ini bukan milik outlet aktif Anda", ErrTidakBerlaku)
		}
		catatan := strings.TrimSpace(in.Alasan)
		if _, err := tx.Exec(r.Context(), `UPDATE simrs_resep SET status = 'ditolak', catatan = $1, diproses_oleh = $2, diproses_pada = now()
			WHERE tenant_id = $3 AND id = $4`, catatan, nullUUID(a.UserID), a.TenantID, id); err != nil {
			return err
		}
		return audit.Record(r.Context(), tx, audit.FromActor(a), audit.Entry{
			Action: "resep.tolak", Entity: audit.EntityStock, EntityID: id.String(),
			Details: map[string]any{"alasan": catatan},
		})
	})
	if err != nil {
		h.terjemah(w, err)
		return
	}
	h.Notify.Beri(a.TenantID, a.OutletID)
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id.String(), "status": "ditolak"})
}

// ---- GET /resep/stream (SSE) ----

func (h *Handler) resepStream(w http.ResponseWriter, r *http.Request) {
	a, _ := authz.ActorFrom(r.Context())
	h.Notify.Layani(w, r, a.TenantID, a.OutletID)
}
