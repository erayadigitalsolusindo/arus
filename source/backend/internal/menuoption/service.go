// Package menuoption: varian & tambahan menu (FR-MD-05). Satu kelompok pilihan dipakai banyak menu; kelompok hanya
// berlaku di outlet ber-Mode Restoran. Selisih harga dihitung server oleh modul sales lewat ForItems + Resolve.
package menuoption

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	gen "aciraba/internal/gen"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/sanitize"
)

var (
	ErrNotFound  = errors.New("kelompok pilihan tidak ditemukan")
	ErrNameTaken = errors.New("nama kelompok sudah dipakai")
	ErrTooMany   = errors.New("jumlah kelompok pilihan sudah maksimal")
)

// FieldErrors = kode galat per field, diterjemahkan klien.
type FieldErrors map[string]string

func (f FieldErrors) Error() string { return "input tidak valid" }

const (
	maxName    = 60
	maxChoices = 50
	maxItems   = 2000
	maxGroups  = 200

	codeTooMany   = "TOO_MANY"
	codeDuplicate = "DUPLICATE"
	codeMinActive = "MIN_ACTIVE" // pilihan aktif kurang dari batas minimal: menunya tidak akan bisa dijual
)

var maxPrice = decimal.New(1, 12)

type Choice struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Price  string    `json:"price"`
	Active bool      `json:"active"`
}

type Group struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Min       int       `json:"min_select"`
	Max       int       `json:"max_select"`
	Active    bool      `json:"active"`
	ItemCount int       `json:"item_count"`
	Choices   []Choice  `json:"choices"`
}

type ItemRef struct {
	ID   uuid.UUID `json:"id"`
	SKU  string    `json:"sku"`
	Name string    `json:"name"`
}

// Menu = seluruh pilihan aktif untuk layar kasir: kelompok sekali saja, lalu daftar id kelompok per menu.
type Menu struct {
	Groups []Group                   `json:"groups"`
	Items  map[uuid.UUID][]uuid.UUID `json:"items"`
}

type ChoiceInput struct {
	ID     *uuid.UUID `json:"id"` // kosong = pilihan baru
	Name   string     `json:"name"`
	Price  string     `json:"price"`
	Active bool       `json:"active"`
}

type Input struct {
	Name    string        `json:"name"`
	Min     int           `json:"min_select"`
	Max     int           `json:"max_select"`
	Choices []ChoiceInput `json:"choices"`
	// ItemIDs = menu yang memakai kelompok ini; nil = tidak diubah.
	ItemIDs *[]uuid.UUID `json:"item_ids"`
}

type Service struct{ pool *pgxpool.Pool }

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

type cleanChoice struct {
	id     *uuid.UUID
	name   string
	price  decimal.Decimal
	active bool
}

type clean struct {
	name     string
	min, max int32
	choices  []cleanChoice
	items    *[]uuid.UUID
}

func validate(in Input) (clean, FieldErrors) {
	f := FieldErrors{}
	name, code := sanitize.Name(in.Name, maxName)
	if code != "" {
		f["name"] = code
	}
	if in.Max < 1 || in.Max > maxChoices {
		f["max_select"] = sanitize.Invalid
	}
	if in.Min < 0 || in.Min > in.Max {
		f["min_select"] = sanitize.Invalid
	}
	c := clean{name: name, min: int32(in.Min), max: int32(in.Max), choices: make([]cleanChoice, 0, len(in.Choices))}
	switch {
	case len(in.Choices) == 0:
		f["choices"] = sanitize.Required
		return clean{}, f
	case len(in.Choices) > maxChoices:
		f["choices"] = codeTooMany
		return clean{}, f
	}
	names, ids, active := map[string]bool{}, map[uuid.UUID]bool{}, 0
	for i, ch := range in.Choices {
		k := "choices." + decimal.NewFromInt(int64(i)).String() + "."
		nm, code := sanitize.Name(ch.Name, maxName)
		lower := strings.ToLower(nm)
		switch {
		case code != "":
			f[k+"name"] = code
		case names[lower]:
			f[k+"name"] = codeDuplicate
		}
		names[lower] = true
		price := decimal.Zero
		if raw := strings.TrimSpace(ch.Price); raw != "" {
			p, err := decimal.NewFromString(raw)
			if err != nil || p.IsNegative() || p.GreaterThanOrEqual(maxPrice) || !p.Equal(p.Round(2)) {
				f[k+"price"] = sanitize.Invalid
			} else {
				price = p
			}
		}
		if ch.ID != nil {
			if ids[*ch.ID] {
				f[k+"name"] = codeDuplicate
			}
			ids[*ch.ID] = true
		}
		if ch.Active {
			active++
		}
		c.choices = append(c.choices, cleanChoice{id: ch.ID, name: nm, price: price, active: ch.Active})
	}
	if active < in.Min && f["min_select"] == "" {
		f["min_select"] = codeMinActive
	}
	if in.ItemIDs != nil {
		items := slices.Clone(*in.ItemIDs)
		slices.SortFunc(items, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		items = slices.Compact(items)
		if len(items) > maxItems {
			f["item_ids"] = codeTooMany
		}
		c.items = &items
	}
	return c, f
}

func toChoice(r gen.OptionChoiceListRow) Choice {
	return Choice{ID: r.ID, Name: r.Name, Price: r.Price.StringFixed(2), Active: r.Active}
}

// List membaca semua kelompok beserta pilihannya (jumlah kelompok dibatasi maxGroups, jadi tanpa paginasi).
func (s *Service) List(ctx context.Context, a authz.Actor) ([]Group, error) {
	out := []Group{}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		rows, err := q.OptionGroupList(ctx, a.TenantID)
		if err != nil {
			return err
		}
		ids, at := make([]uuid.UUID, 0, len(rows)), make(map[uuid.UUID]int, len(rows))
		for _, r := range rows {
			at[r.ID] = len(out)
			ids = append(ids, r.ID)
			out = append(out, Group{ID: r.ID, Name: r.Name, Min: int(r.MinSelect), Max: int(r.MaxSelect), Active: r.Active,
				ItemCount: int(r.ItemCount), Choices: []Choice{}})
		}
		cs, err := q.OptionChoiceList(ctx, gen.OptionChoiceListParams{TenantID: a.TenantID, GroupIds: ids})
		if err != nil {
			return err
		}
		for _, c := range cs {
			g := &out[at[c.GroupID]]
			g.Choices = append(g.Choices, toChoice(c))
		}
		return nil
	})
	return out, err
}

// Items membaca menu yang memakai satu kelompok.
func (s *Service) Items(ctx context.Context, a authz.Actor, id uuid.UUID) ([]ItemRef, error) {
	out := []ItemRef{}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		rows, err := gen.New(tx).OptionGroupItems(ctx, gen.OptionGroupItemsParams{TenantID: a.TenantID, GroupID: id})
		for _, r := range rows {
			out = append(out, ItemRef{ID: r.ID, SKU: r.Sku, Name: r.Name})
		}
		return err
	})
	return out, err
}

// Save membuat (id nil) atau mengganti isi satu kelompok: aturan, daftar pilihan, dan menu pemakainya.
func (s *Service) Save(ctx context.Context, a authz.Actor, id *uuid.UUID, in Input) (uuid.UUID, error) {
	c, f := validate(in)
	if len(f) > 0 {
		return uuid.Nil, f
	}
	var gid uuid.UUID
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		action, details := audit.ActionOptionGroupCreate, map[string]any{}
		if id == nil {
			n, err := q.OptionGroupCount(ctx, a.TenantID)
			if err != nil {
				return err
			}
			if n >= maxGroups {
				return ErrTooMany
			}
			if gid, err = q.OptionGroupInsert(ctx, gen.OptionGroupInsertParams{TenantID: a.TenantID, Name: c.name, MinSelect: c.min, MaxSelect: c.max}); err != nil {
				return err
			}
		} else {
			gid, action = *id, audit.ActionOptionGroupUpdate
			old, err := q.OptionGroupLock(ctx, gen.OptionGroupLockParams{TenantID: a.TenantID, ID: gid})
			if err != nil {
				return err
			}
			oldChoices, err := q.OptionChoiceList(ctx, gen.OptionChoiceListParams{TenantID: a.TenantID, GroupIds: []uuid.UUID{gid}})
			if err != nil {
				return err
			}
			before := make([]cleanChoice, 0, len(oldChoices))
			for _, o := range oldChoices {
				before = append(before, cleanChoice{name: o.Name, price: o.Price, active: o.Active})
			}
			details["before"] = summary(old.Name, old.MinSelect, old.MaxSelect, before)
			if err := q.OptionGroupUpdate(ctx, gen.OptionGroupUpdateParams{TenantID: a.TenantID, ID: gid, Name: c.name, MinSelect: c.min, MaxSelect: c.max}); err != nil {
				return err
			}
		}
		details["name"], details["after"] = c.name, summary(c.name, c.min, c.max, c.choices)
		if err := saveChoices(ctx, q, a.TenantID, gid, c.choices); err != nil {
			return err
		}
		if c.items != nil {
			details["items"] = len(*c.items)
			if err := saveItems(ctx, q, a.TenantID, gid, *c.items); err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: action, Entity: audit.EntityOptionGroup, EntityID: gid.String(), Details: details})
	})
	return gid, mapErr(err)
}

func saveChoices(ctx context.Context, q *gen.Queries, tenant, gid uuid.UUID, choices []cleanChoice) error {
	keep := []uuid.UUID{}
	for _, ch := range choices {
		if ch.id != nil {
			keep = append(keep, *ch.id)
		}
	}
	if err := q.OptionChoiceDeleteExcept(ctx, gen.OptionChoiceDeleteExceptParams{TenantID: tenant, GroupID: gid, Keep: keep}); err != nil {
		return err
	}
	for i, ch := range choices {
		if ch.id == nil {
			if err := q.OptionChoiceInsert(ctx, gen.OptionChoiceInsertParams{TenantID: tenant, GroupID: gid, Name: ch.name, Price: ch.price, Position: int32(i + 1), Active: ch.active}); err != nil {
				return err
			}
			continue
		}
		n, err := q.OptionChoiceUpdate(ctx, gen.OptionChoiceUpdateParams{TenantID: tenant, GroupID: gid, ID: *ch.id, Name: ch.name, Price: ch.price, Position: int32(i + 1), Active: ch.active})
		if err != nil {
			return err
		}
		if n != 1 { // milik kelompok lain, atau baru saja dihapus pengguna lain
			return FieldErrors{"choices": sanitize.Invalid}
		}
	}
	return nil
}

func saveItems(ctx context.Context, q *gen.Queries, tenant, gid uuid.UUID, ids []uuid.UUID) error {
	n, err := q.OptionItemsFound(ctx, gen.OptionItemsFoundParams{TenantID: tenant, Ids: ids})
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		return FieldErrors{"item_ids": sanitize.Invalid}
	}
	if err := q.OptionGroupItemsClear(ctx, gen.OptionGroupItemsClearParams{TenantID: tenant, GroupID: gid, Keep: ids}); err != nil {
		return err
	}
	return q.OptionGroupItemsAdd(ctx, gen.OptionGroupItemsAddParams{TenantID: tenant, GroupID: gid, ItemIds: ids})
}

func summary(name string, minSel, maxSel int32, choices []cleanChoice) map[string]any {
	list := make([]string, 0, len(choices))
	for _, c := range choices {
		s := c.name + " " + c.price.StringFixed(2)
		if !c.active {
			s += " (nonaktif)"
		}
		list = append(list, s)
	}
	return map[string]any{"name": name, "min_select": minSel, "max_select": maxSel, "choices": strings.Join(list, ", ")}
}

// SetActive mengarsipkan (false) atau mengaktifkan kembali (true) satu kelompok.
func (s *Service) SetActive(ctx context.Context, a authz.Actor, id uuid.UUID, active bool) error {
	return mapErr(db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		name, err := gen.New(tx).OptionGroupSetActive(ctx, gen.OptionGroupSetActiveParams{TenantID: a.TenantID, ID: id, Active: active})
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionOptionGroupActive, Entity: audit.EntityOptionGroup,
			EntityID: id.String(), Details: map[string]any{"name": name, "active": active}})
	}))
}

func mapErr(err error) error {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case errors.As(err, &pg) && pg.ConstraintName == "option_groups_tenant_name_key":
		return ErrNameTaken
	}
	return err
}

// Menu membaca pilihan aktif semua menu untuk layar kasir.
func (s *Service) Menu(ctx context.Context, a authz.Actor) (Menu, error) {
	out := Menu{Groups: []Group{}, Items: map[uuid.UUID][]uuid.UUID{}}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		byItem, err := ForItems(ctx, gen.New(tx), a.TenantID, nil, false)
		if err != nil {
			return err
		}
		seen := map[uuid.UUID]bool{}
		for item, groups := range byItem {
			for _, g := range groups {
				out.Items[item] = append(out.Items[item], g.ID)
				if !seen[g.ID] {
					seen[g.ID] = true
					out.Groups = append(out.Groups, g)
				}
			}
		}
		return nil
	})
	return out, err
}

// ForItems membaca kelompok aktif beserta pilihan aktifnya per menu; items nil = semua menu. withInactive ikut membawa pilihan
// yang sedang habis (nota offline: dipilih saat masih ada).
func ForItems(ctx context.Context, q *gen.Queries, tenant uuid.UUID, items []uuid.UUID, withInactive bool) (map[uuid.UUID][]Group, error) {
	links, err := q.OptionLinks(ctx, gen.OptionLinksParams{TenantID: tenant, ItemIds: items})
	if err != nil || len(links) == 0 {
		return map[uuid.UUID][]Group{}, err
	}
	seen, ids := map[uuid.UUID]bool{}, []uuid.UUID{}
	for _, l := range links {
		if !seen[l.GroupID] {
			seen[l.GroupID] = true
			ids = append(ids, l.GroupID)
		}
	}
	rows, err := q.OptionChoiceList(ctx, gen.OptionChoiceListParams{TenantID: tenant, GroupIds: ids})
	if err != nil {
		return nil, err
	}
	choices := make(map[uuid.UUID][]Choice, len(ids))
	for _, r := range rows {
		if r.Active || withInactive {
			choices[r.GroupID] = append(choices[r.GroupID], toChoice(r))
		}
	}
	out := map[uuid.UUID][]Group{}
	for _, l := range links {
		cs := choices[l.GroupID]
		if cs == nil {
			cs = []Choice{}
		}
		out[l.ItemID] = append(out[l.ItemID], Group{ID: l.GroupID, Name: l.Name, Min: int(l.MinSelect), Max: int(l.MaxSelect), Active: true, Choices: cs})
	}
	return out, nil
}
