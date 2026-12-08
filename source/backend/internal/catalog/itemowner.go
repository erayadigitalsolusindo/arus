package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	gen "aciraba/internal/gen"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/httpx"
	"aciraba/internal/platform/sanitize"
)

// ItemOwnerModule = id modul izin pemilik barang titipan (authz.Modules).
const ItemOwnerModule = "item_owners"

// ItemOwner = pemilik barang titipan/konsinyasi (bukan akun login). commission_pct = bagian toko dari harga jual.
type ItemOwner struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Phone         string    `json:"phone"`
	Note          string    `json:"note"`
	CommissionPct string    `json:"commission_pct"`
	Active        bool      `json:"active"`
	CreatedAt     time.Time `json:"created_at"`
}

type ItemOwnerInput struct {
	Name, Phone, Note string
	CommissionPct     json.Number
}

type itemOwnerClean struct {
	name, phone, note string
	commission        decimal.Decimal
}

func validateItemOwner(in ItemOwnerInput) (itemOwnerClean, FieldErrors) {
	f := FieldErrors{}
	var c itemOwnerClean
	var code string
	if c.name, code = sanitize.Name(in.Name, maxName); code != "" {
		f["name"] = code
	}
	if in.Phone != "" {
		if c.phone, code = sanitize.Phone(in.Phone); code != "" {
			f["phone"] = code
		}
	}
	if c.note, code = optionalText(in.Note, maxNote); code != "" {
		f["note"] = code
	}
	if s := in.CommissionPct.String(); s != "" {
		d, err := decimal.NewFromString(s)
		if err != nil || d.IsNegative() || d.GreaterThan(decimal.NewFromInt(100)) || d.Exponent() < -2 {
			f["commission_pct"] = sanitize.Invalid
		} else {
			c.commission = d
		}
	}
	if len(f) > 0 {
		return itemOwnerClean{}, f
	}
	return c, nil
}

func itemOwnerOf(id uuid.UUID, name, phone, note string, pct decimal.Decimal, active bool, created pgtype.Timestamptz) ItemOwner {
	return ItemOwner{ID: id, Name: name, Phone: phone, Note: note, CommissionPct: pct.StringFixed(2), Active: active, CreatedAt: created.Time}
}

func itemOwnerConflict(err error) error {
	switch {
	case uniqueViolation(err, "item_owners_tenant_name_key"):
		return ErrNameTaken
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	}
	return err
}

func (s *Service) ListItemOwners(ctx context.Context, actor authz.Actor, p ListParams) ([]ItemOwner, int, error) {
	q, limit, offset, err := p.norm()
	if err != nil {
		return nil, 0, err
	}
	arg := gen.ItemOwnerListParams{TenantID: actor.TenantID, Q: likeEscape(q), PageLimit: int32(limit), PageOffset: int32(offset)}
	if p.Active != nil {
		arg.Active = pgtype.Bool{Bool: *p.Active, Valid: true}
	}
	out := []ItemOwner{}
	total := 0
	err = db.WithTenant(ctx, s.pool, actor.TenantID, func(tx pgx.Tx) error {
		rows, err := gen.New(tx).ItemOwnerList(ctx, arg)
		for _, r := range rows {
			out = append(out, itemOwnerOf(r.ID, r.Name, r.Phone, r.Note, r.CommissionPct, r.Active, r.CreatedAt))
			total = int(r.Total)
		}
		return err
	})
	return out, total, err
}

func (s *Service) CreateItemOwner(ctx context.Context, actor authz.Actor, in ItemOwnerInput) (*ItemOwner, error) {
	c, f := validateItemOwner(in)
	if f != nil {
		return nil, f
	}
	var out ItemOwner
	err := db.WithTenant(ctx, s.pool, actor.TenantID, func(tx pgx.Tx) error {
		r, err := gen.New(tx).ItemOwnerCreate(ctx, gen.ItemOwnerCreateParams{TenantID: actor.TenantID, Name: c.name, Phone: c.phone, Note: c.note, CommissionPct: c.commission})
		if err != nil {
			return err
		}
		out = itemOwnerOf(r.ID, r.Name, r.Phone, r.Note, r.CommissionPct, r.Active, r.CreatedAt)
		return audit.Record(ctx, tx, audit.FromActor(actor), audit.Entry{
			Action: audit.ActionItemOwnerCreate, Entity: audit.EntityItemOwner, EntityID: r.ID.String(),
			Details: map[string]any{"name": out.Name, "commission_pct": out.CommissionPct},
		})
	})
	if err = itemOwnerConflict(err); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) UpdateItemOwner(ctx context.Context, actor authz.Actor, id uuid.UUID, in ItemOwnerInput) (*ItemOwner, error) {
	c, f := validateItemOwner(in)
	if f != nil {
		return nil, f
	}
	var out ItemOwner
	err := db.WithTenant(ctx, s.pool, actor.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		cur, err := q.ItemOwnerGet(ctx, gen.ItemOwnerGetParams{TenantID: actor.TenantID, ID: id})
		if err != nil {
			return err
		}
		r, err := q.ItemOwnerUpdate(ctx, gen.ItemOwnerUpdateParams{TenantID: actor.TenantID, ID: id, Name: c.name, Phone: c.phone, Note: c.note, CommissionPct: c.commission})
		if err != nil {
			return err
		}
		out = itemOwnerOf(r.ID, r.Name, r.Phone, r.Note, r.CommissionPct, r.Active, r.CreatedAt)
		return audit.Record(ctx, tx, audit.FromActor(actor), audit.Entry{
			Action: audit.ActionItemOwnerUpdate, Entity: audit.EntityItemOwner, EntityID: id.String(),
			Details: map[string]any{
				"before": map[string]any{"name": cur.Name, "phone": cur.Phone, "commission_pct": cur.CommissionPct.StringFixed(2)},
				"after":  map[string]any{"name": out.Name, "phone": out.Phone, "commission_pct": out.CommissionPct},
			},
		})
	})
	if err = itemOwnerConflict(err); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Service) SetItemOwnerActive(ctx context.Context, actor authz.Actor, id uuid.UUID, active bool) (*ItemOwner, error) {
	var out ItemOwner
	err := db.WithTenant(ctx, s.pool, actor.TenantID, func(tx pgx.Tx) error {
		r, err := gen.New(tx).ItemOwnerSetActive(ctx, gen.ItemOwnerSetActiveParams{TenantID: actor.TenantID, ID: id, Active: active})
		if err != nil {
			return err
		}
		out = itemOwnerOf(r.ID, r.Name, r.Phone, r.Note, r.CommissionPct, r.Active, r.CreatedAt)
		return audit.Record(ctx, tx, audit.FromActor(actor), audit.Entry{
			Action: audit.ActionItemOwnerActive, Entity: audit.EntityItemOwner, EntityID: id.String(),
			Details: map[string]any{"name": out.Name, "active": active},
		})
	})
	if err = itemOwnerConflict(err); err != nil {
		return nil, err
	}
	return &out, nil
}

// ---- HTTP ----

type itemOwnerRequest struct {
	Name          string      `json:"name"`
	Phone         string      `json:"phone"`
	Note          string      `json:"note"`
	CommissionPct json.Number `json:"commission_pct"`
}

func (q itemOwnerRequest) input() ItemOwnerInput {
	return ItemOwnerInput{Name: q.Name, Phone: q.Phone, Note: q.Note, CommissionPct: q.CommissionPct}
}

func (h *Handler) listItemOwners(w http.ResponseWriter, r *http.Request) {
	list, total, err := h.svc.ListItemOwners(r.Context(), actor(r), listParams(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": list, "total": total})
}

// lookupItemOwners = id + nama untuk combobox pemilik di form barang.
func (h *Handler) lookupItemOwners(w http.ResponseWriter, r *http.Request) {
	list, total, err := h.svc.ListItemOwners(r.Context(), actor(r), listParams(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]Entry, 0, len(list))
	for _, o := range list {
		out = append(out, Entry{ID: o.ID, Name: o.Name, Active: o.Active, CreatedAt: o.CreatedAt})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out, "total": total})
}

func (h *Handler) createItemOwner(w http.ResponseWriter, r *http.Request) {
	var req itemOwnerRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	o, err := h.svc.CreateItemOwner(r.Context(), actor(r), req.input())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, o)
}

func (h *Handler) updateItemOwner(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req itemOwnerRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	o, err := h.svc.UpdateItemOwner(r.Context(), actor(r), id, req.input())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}

func (h *Handler) activeItemOwner(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req activeRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.Active == nil {
		httpx.ValidationError(w, map[string]string{"active": "REQUIRED"})
		return
	}
	o, err := h.svc.SetItemOwnerActive(r.Context(), actor(r), id, *req.Active)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}
