// Package kitchen: layar dapur/bar (KDS) Mode Restoran (FR-RES-03/04). Tiket = satu kiriman (order_id, batch_no) dan dibaca
// langsung dari pesanan; yang disimpan di sini hanya status dapur per baris, stasiun, dan kategori yang diarahkan kepadanya.
// Tidak ada harga di seluruh jawaban modul ini: petugas dapur memakainya tanpa hak menjual.
package kitchen

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	gen "aciraba/internal/gen"
	"aciraba/internal/menuoption"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/sanitize"
)

var (
	ErrNotFound    = errors.New("data dapur tidak ditemukan")
	ErrNameTaken   = errors.New("nama stasiun sudah dipakai di outlet ini")
	ErrFnbDisabled = errors.New("Mode Restoran tidak aktif di outlet ini")
	ErrForbidden   = errors.New("hanya petugas dapur yang boleh mengubah status ini")
)

const (
	maxStationName = 30
	maxLines       = 500
)

// steps = urutan status; hanya boleh maju atau mundur satu langkah (mundur = salah tekan).
var steps = []string{"new", "cooking", "ready", "served"}

// stopped = pembatalan sudah diketahui dapur; bukan langkah, dan hanya berlaku untuk pesanan atau item yang batal seluruhnya.
const stopped = "cancelled"

type FieldErrors map[string]string

func (f FieldErrors) Error() string { return "input tidak valid" }

type Service struct{ pool *pgxpool.Pool }

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

type Line struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Unit string    `json:"unit"`
	Qty  string    `json:"qty"` // yang harus dimasak; batal seluruhnya = jumlah yang tadinya dipesan
	// CancelledQty = bagian yang dibatalkan dari baris yang masih dimasak (batal sebagian).
	CancelledQty string `json:"cancelled_qty,omitempty"`
	// Cancelled = seluruh baris batal (item atau pesanannya): berhenti memasak.
	Cancelled bool     `json:"cancelled"`
	Options   []string `json:"options"`
	Note      string   `json:"note"`
	Status    string   `json:"status"`
	// StationID kosong = kategorinya belum diarahkan: tampil di semua stasiun.
	StationID *uuid.UUID `json:"station_id"`
	ReadyAt   *time.Time `json:"ready_at,omitempty"`
}

type Ticket struct {
	OrderID uuid.UUID `json:"order_id"`
	BatchNo int       `json:"batch_no"`
	// Nomor, meja, jenis, dan nama milik pesanan yang berlaku sekarang (tujuan akhir bila sudah digabung).
	QueueNo     int       `json:"queue_no"`
	ServiceType string    `json:"service_type"`
	TableName   string    `json:"table_name"`
	Label       string    `json:"label"`
	SentAt      time.Time `json:"sent_at"`
	// Cancelled = pesanan atau notanya dibatalkan: dapur harus berhenti.
	Cancelled bool   `json:"cancelled"`
	Lines     []Line `json:"lines"`
}

type Board struct {
	Now     time.Time   `json:"now"` // jam server: lama menunggu tidak bergantung pada jam perangkat
	Tickets []Ticket    `json:"tickets"`
	SoldOut []uuid.UUID `json:"sold_out"` // menu habis di outlet ini
}

// Board = tiket yang belum selesai di outlet aktif, terlama dulu.
func (s *Service) Board(ctx context.Context, a authz.Actor) (Board, error) {
	out := Board{Now: time.Now(), Tickets: []Ticket{}, SoldOut: []uuid.UUID{}}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		sold, err := q.KitchenSoldOut(ctx, gen.KitchenSoldOutParams{TenantID: a.TenantID, OutletID: a.OutletID})
		if err != nil {
			return err
		}
		out.SoldOut = append(out.SoldOut, sold...)
		rows, err := q.KitchenLines(ctx, gen.KitchenLinesParams{TenantID: a.TenantID, OutletID: a.OutletID})
		if err != nil {
			return err
		}
		for _, r := range rows {
			n := len(out.Tickets) - 1
			if n < 0 || out.Tickets[n].OrderID != r.OrderID || out.Tickets[n].BatchNo != int(r.BatchNo) {
				out.Tickets = append(out.Tickets, Ticket{OrderID: r.OrderID, BatchNo: int(r.BatchNo), QueueNo: int(r.QueueNo), ServiceType: r.ServiceType,
					TableName: r.TableName, Label: r.Label, SentAt: r.SentAt.Time, Cancelled: r.Cancelled})
				n++
			}
			// Split bill: satu tiket bisa berisi baris yang notanya batal dan yang tidak.
			out.Tickets[n].Cancelled = out.Tickets[n].Cancelled && r.Cancelled
			l := Line{ID: r.ID, Name: r.Name, Unit: r.UnitName, Qty: r.Qty.String(), Options: []string{}, Note: r.Note, Status: r.Status, Cancelled: r.Cancelled}
			if left := r.Qty.Sub(r.CancelledQty); !left.IsPositive() {
				l.Cancelled = true
			} else if r.CancelledQty.IsPositive() {
				l.Qty, l.CancelledQty = left.String(), r.CancelledQty.String()
			}
			for _, o := range menuoption.Parse(r.Options) {
				l.Options = append(l.Options, o.Name)
			}
			if r.StationID.Valid {
				id := uuid.UUID(r.StationID.Bytes)
				l.StationID = &id
			}
			if r.ReadyAt.Valid {
				l.ReadyAt = &r.ReadyAt.Time
			}
			out.Tickets[n].Lines = append(out.Tickets[n].Lines, l)
		}
		return nil
	})
	return out, err
}

type StatusInput struct {
	LineIDs []uuid.UUID `json:"line_ids"`
	From    string      `json:"from"` // status yang dilihat penekan; kosong untuk to = cancelled
	To      string      `json:"to"`
}

// SetStatus memindahkan baris dari status From ke To. Baris yang statusnya sudah bukan From dilewati tanpa galat, jadi aman
// diulang dan aman bila dua layar menekan bersamaan; layar mengambil ulang keadaan sebenarnya. Mengembalikan jumlah yang berubah.
func (s *Service) SetStatus(ctx context.Context, a authz.Actor, in StatusInput) (int64, error) {
	f := FieldErrors{}
	from, to := slices.Index(steps, in.From), slices.Index(steps, in.To)
	stop := in.To == stopped && in.From == ""
	if !stop && (from < 0 || to < 0 || (to-from != 1 && from-to != 1)) {
		f["to"] = sanitize.Invalid
	}
	ids := slices.Clone(in.LineIDs)
	slices.SortFunc(ids, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
	ids = slices.Compact(ids)
	if len(ids) == 0 || len(ids) > maxLines {
		f["line_ids"] = sanitize.Invalid
	}
	if len(f) > 0 {
		return 0, f
	}
	// Kasir/pelayan tanpa izin dapur hanya mengantar: siap ↔ tersaji.
	if !a.Perms.Has(Module, authz.ActUpdate) && (stop || from < 2 || to < 2) {
		return 0, ErrForbidden
	}
	froms := []string{in.From}
	if stop {
		froms = steps[:3]
	}
	var changed int64
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		// Dikunci sebelum batal/tidaknya dibaca: pembatalan yang serentak sudah selesai atau menunggu kita.
		if _, err := q.KitchenLockStatus(ctx, gen.KitchenLockStatusParams{TenantID: a.TenantID, LineIds: ids}); err != nil {
			return err
		}
		rows, err := q.KitchenLineOrders(ctx, gen.KitchenLineOrdersParams{TenantID: a.TenantID, OutletID: a.OutletID, LineIds: ids})
		if err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return ErrNotFound
		}
		apply := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			if r.Cancelled == stop { // pesanan yang baru saja batal tidak dilanjutkan, dan yang berjalan tidak bisa disingkirkan
				apply = append(apply, r.LineID)
			}
		}
		for _, st := range froms {
			n, err := q.KitchenSetStatus(ctx, gen.KitchenSetStatusParams{TenantID: a.TenantID, LineIds: apply, FromStatus: st, ToStatus: in.To,
				UpdatedBy: pgtype.UUID{Bytes: a.UserID, Valid: a.UserID != uuid.Nil}})
			if err != nil {
				return err
			}
			changed += n
		}
		return nil
	})
	return changed, err
}

// ---- Menu habis ----

type Menu struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	SoldOut bool      `json:"sold_out"`
}

// Menus mencari menu untuk ditandai habis (yang habis di atas; paling banyak 100).
func (s *Service) Menus(ctx context.Context, a authz.Actor, search string) ([]Menu, error) {
	out := []Menu{}
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		rows, err := gen.New(tx).KitchenMenus(ctx, gen.KitchenMenusParams{TenantID: a.TenantID, OutletID: a.OutletID, Search: search})
		for _, r := range rows {
			out = append(out, Menu(r))
		}
		return err
	})
	return out, err
}

// SetSoldOut menandai menu habis di outlet aktif atau membukanya lagi. Berlaku sampai dibuka sendiri oleh petugas; aman diulang.
func (s *Service) SetSoldOut(ctx context.Context, a authz.Actor, item uuid.UUID, soldOut bool) error {
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		m, err := q.KitchenMenuGet(ctx, gen.KitchenMenuGetParams{TenantID: a.TenantID, OutletID: a.OutletID, ItemID: item})
		if err != nil {
			return err
		}
		if !m.FnbEnabled {
			return ErrFnbDisabled
		}
		var changed int64
		action := audit.ActionFnbMenuAvailable
		if soldOut {
			if !m.Active {
				return ErrNotFound
			}
			action = audit.ActionFnbMenuSoldOut
			changed, err = q.KitchenSoldOutSet(ctx, gen.KitchenSoldOutSetParams{TenantID: a.TenantID, OutletID: a.OutletID, ItemID: item})
		} else {
			changed, err = q.KitchenSoldOutClear(ctx, gen.KitchenSoldOutClearParams{TenantID: a.TenantID, OutletID: a.OutletID, ItemID: item})
		}
		if err != nil || changed == 0 {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: action, Entity: audit.EntityFnbMenu, EntityID: item.String(), Details: map[string]any{"name": m.Name}})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ---- Stasiun ----

type Station struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Active bool      `json:"active"`
}

type Route struct {
	CategoryID uuid.UUID  `json:"category_id"`
	Name       string     `json:"name"`
	StationID  *uuid.UUID `json:"station_id"`
}

type StationInput struct {
	Name   string `json:"name"`
	Active bool   `json:"active"` // hanya saat mengubah; stasiun baru selalu aktif
}

// Stations = semua stasiun outlet aktif (termasuk arsip) dan stasiun tiap kategori barang.
func (s *Service) Stations(ctx context.Context, a authz.Actor) (stations []Station, routes []Route, err error) {
	stations, routes = []Station{}, []Route{}
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		st, err := q.KitchenStations(ctx, gen.KitchenStationsParams{TenantID: a.TenantID, OutletID: a.OutletID})
		if err != nil {
			return err
		}
		for _, r := range st {
			stations = append(stations, Station(r))
		}
		rs, err := q.KitchenRoutes(ctx, gen.KitchenRoutesParams{TenantID: a.TenantID, OutletID: a.OutletID})
		for _, r := range rs {
			x := Route{CategoryID: r.CategoryID, Name: r.Name}
			if r.StationID.Valid {
				id := uuid.UUID(r.StationID.Bytes)
				x.StationID = &id
			}
			routes = append(routes, x)
		}
		return err
	})
	return stations, routes, err
}

// SaveStation membuat (id nil) atau mengubah stasiun. Stasiun yang diarsipkan melepas menunya ke semua layar.
func (s *Service) SaveStation(ctx context.Context, a authz.Actor, id *uuid.UUID, in StationInput) (Station, error) {
	name, code := sanitize.Name(in.Name, maxStationName)
	if code != "" {
		return Station{}, FieldErrors{"name": code}
	}
	var out Station
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		entry := audit.Entry{Action: audit.ActionFnbStationCreate, Entity: audit.EntityFnbStation, Details: map[string]any{"name": name}}
		if id == nil {
			r, err := q.KitchenStationInsert(ctx, gen.KitchenStationInsertParams{TenantID: a.TenantID, OutletID: a.OutletID, Name: name})
			if err != nil {
				return err
			}
			out = Station(r)
		} else {
			cur, err := q.KitchenStationLock(ctx, gen.KitchenStationLockParams{TenantID: a.TenantID, OutletID: a.OutletID, ID: *id})
			if err != nil {
				return err
			}
			r, err := q.KitchenStationUpdate(ctx, gen.KitchenStationUpdateParams{TenantID: a.TenantID, ID: *id, Name: name, Active: in.Active})
			if err != nil {
				return err
			}
			out = Station(r)
			entry.Action = audit.ActionFnbStationUpdate
			entry.Details = map[string]any{"before": map[string]any{"name": cur.Name, "active": cur.Active}, "after": map[string]any{"name": name, "active": in.Active}}
		}
		entry.EntityID = out.ID.String()
		return audit.Record(ctx, tx, audit.FromActor(a), entry)
	})
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Station{}, ErrNotFound
	case errors.As(err, &pg) && pg.ConstraintName == "fnb_stations_name_key":
		return Station{}, ErrNameTaken
	}
	return out, err
}

// SetRoute mengarahkan satu kategori ke satu stasiun; station nil = belum diarahkan (tampil di semua stasiun).
func (s *Service) SetRoute(ctx context.Context, a authz.Actor, category uuid.UUID, station *uuid.UUID) error {
	err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		q := gen.New(tx)
		name, err := q.KitchenCategoryName(ctx, gen.KitchenCategoryNameParams{TenantID: a.TenantID, ID: category})
		if err != nil {
			return err
		}
		details := map[string]any{"category": name, "station": ""}
		if station == nil {
			err = q.KitchenRouteClear(ctx, gen.KitchenRouteClearParams{TenantID: a.TenantID, OutletID: a.OutletID, CategoryID: category})
		} else {
			var st gen.KitchenStationLockRow
			if st, err = q.KitchenStationLock(ctx, gen.KitchenStationLockParams{TenantID: a.TenantID, OutletID: a.OutletID, ID: *station}); err != nil {
				return err
			}
			if !st.Active {
				return ErrNotFound
			}
			details["station"] = st.Name
			err = q.KitchenRouteSet(ctx, gen.KitchenRouteSetParams{TenantID: a.TenantID, OutletID: a.OutletID, CategoryID: category, StationID: *station})
		}
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionFnbStationRoute, Entity: audit.EntityFnbStation, EntityID: category.String(), Details: details})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
