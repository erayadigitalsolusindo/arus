package outlet

import (
	"context"
	"errors"
	"net/http"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	gen "aciraba/internal/gen"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/httpx"
	"aciraba/internal/platform/sanitize"
)

var (
	ErrTableNameTaken = errors.New("nama meja sudah dipakai di outlet ini")
	ErrTableOccupied  = errors.New("meja masih dipakai pesanan terbuka")
)

const (
	maxTableName = 30
	maxTableArea = 40
)

// Table = meja Mode Restoran (FR-RES-01). Kosong/terisi tidak ada di sini: diturunkan klien dari daftar pesanan terbuka.
type Table struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Area   string    `json:"area"`
	Active bool      `json:"active"`
}

type TableInput struct {
	Name   string `json:"name"`
	Area   string `json:"area"`
	Active bool   `json:"active"` // hanya saat mengubah; meja baru selalu aktif
}

// Tables = semua meja outlet aktif, termasuk yang diarsipkan.
func (s *Service) Tables(ctx context.Context, a authz.Actor) ([]Table, error) {
	out := []Table{}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		rows, err := gen.New(tx).FnbTableList(ctx, gen.FnbTableListParams{TenantID: a.TenantID, OutletID: a.OutletID})
		for _, r := range rows {
			out = append(out, Table(r))
		}
		return err
	})
	return out, err
}

// SaveTable membuat (id nil) atau mengubah meja di outlet aktif. Meja yang terisi tidak bisa diarsipkan.
func (s *Service) SaveTable(ctx context.Context, a authz.Actor, id *uuid.UUID, in TableInput) (Table, error) {
	f := FieldErrors{}
	name, code := sanitize.Name(in.Name, maxTableName)
	if code != "" {
		f["name"] = code
	}
	area, ok := sanitize.Text(in.Area)
	if !ok {
		f["area"] = sanitize.Invalid
	} else if utf8.RuneCountInString(area) > maxTableArea {
		f["area"] = sanitize.TooLong
	}
	if len(f) > 0 {
		return Table{}, f
	}
	var out Table
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		entry := audit.Entry{Action: audit.ActionFnbTableCreate, Entity: audit.EntityFnbTable, Details: map[string]any{"name": name, "area": area}}
		if id == nil {
			r, err := q.FnbTableInsert(ctx, gen.FnbTableInsertParams{TenantID: a.TenantID, OutletID: a.OutletID, Name: name, Area: area})
			if err != nil {
				return err
			}
			out = Table(r)
		} else {
			// Kunci meja: pesanan yang sedang menempatinya antre (sales.claimTable mengunci baris yang sama).
			cur, err := q.FnbTableForUpdate(ctx, gen.FnbTableForUpdateParams{TenantID: a.TenantID, OutletID: a.OutletID, ID: *id})
			if err != nil {
				return err
			}
			if cur.Active && !in.Active {
				if busy, err := q.FnbTableOccupied(ctx, gen.FnbTableOccupiedParams{TenantID: a.TenantID, TableID: *id}); err != nil {
					return err
				} else if busy {
					return ErrTableOccupied
				}
			}
			r, err := q.FnbTableUpdate(ctx, gen.FnbTableUpdateParams{TenantID: a.TenantID, ID: *id, Name: name, Area: area, Active: in.Active})
			if err != nil {
				return err
			}
			out = Table(r)
			entry.Action = audit.ActionFnbTableUpdate
			entry.Details = map[string]any{"before": map[string]any{"name": cur.Name, "area": cur.Area, "active": cur.Active},
				"after": map[string]any{"name": name, "area": area, "active": in.Active}}
		}
		entry.EntityID = out.ID.String()
		return audit.Record(ctx, tx, audit.FromActor(a), entry)
	})
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Table{}, ErrNotFound
	case errors.As(err, &pg) && pg.ConstraintName == "fnb_tables_name_key":
		return Table{}, ErrTableNameTaken
	}
	return out, err
}

func (h *Handler) ListTables(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Tables(r.Context(), actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": list})
}

// SaveTable: POST tanpa {id} = meja baru, PUT dengan {id} = ubah.
func (h *Handler) SaveTable(w http.ResponseWriter, r *http.Request) {
	var id *uuid.UUID
	status := http.StatusCreated
	if raw := chi.URLParam(r, "id"); raw != "" {
		v, err := uuid.Parse(raw)
		if err != nil {
			httpx.Error(w, http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
			return
		}
		id, status = &v, http.StatusOK
	}
	var req TableInput
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	t, err := h.svc.SaveTable(r.Context(), actor(r), id, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, status, t)
}
