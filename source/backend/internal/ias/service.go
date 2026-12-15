// Package ias mengirim ringkasan transaksi harian ARUS sebagai jurnal ke IAS (aplikasi akuntansi terpisah) lewat API
// bertanda tangan HMAC. ARUS tidak menyimpan buku besar; posting dan laporan keuangan ada di IAS.
package ias

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/sanitize"
)

const Module = "ias"

var (
	ErrDisabled     = errors.New("IAS_BASE_URL belum diisi di server")
	ErrNotConnected = errors.New("tenant belum terhubung ke IAS")
	ErrBusy         = errors.New("pengiriman jurnal masih berjalan")
	ErrNotFound     = errors.New("jurnal tidak ditemukan")
)

type FieldErrors map[string]string

func (FieldErrors) Error() string { return "validasi gagal" }

type Service struct {
	pool *pgxpool.Pool
	api  *client
	box  *secretBox
	log  *slog.Logger
	ctx  context.Context // umur proses: pengiriman di latar belakang berhenti saat shutdown
}

// NewService: baseURL = origin IAS (sama untuk semua tenant, diatur operator); kosong = fitur mati.
func NewService(ctx context.Context, pool *pgxpool.Pool, baseURL, jwtSecret string, log *slog.Logger) (*Service, error) {
	box, err := newSecretBox(jwtSecret)
	if err != nil {
		return nil, err
	}
	return &Service{pool: pool, box: box, log: log, ctx: ctx, api: &client{base: baseURL, http: &http.Client{Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}}, nil
}

type MapItem struct {
	Key         string `json:"key"`
	Name        string `json:"name,omitempty"` // nama metode bayar; peran diterjemahkan di klien
	Kind        string `json:"kind,omitempty"` // jenis metode bayar
	AccountCode string `json:"account_code"`
}

// MapGroup = pemetaan akun satu jenis transaksi; Sendable = bisa dipilih untuk dikirim.
type MapGroup struct {
	Key      string    `json:"key"`
	Sendable bool      `json:"sendable"`
	Items    []MapItem `json:"items"`
}

// Company = satu perusahaan IAS yang pernah dihubungkan; Connected=false = kuncinya sudah dihapus.
type Company struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	KeyID     string     `json:"key_id"`
	Connected bool       `json:"connected"`
	Groups    []MapGroup `json:"groups"`
}

// OutletTarget = perusahaan tujuan jurnal satu outlet. FromDate nil = berlaku untuk semua tanggal.
type OutletTarget struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CompanyID uuid.UUID `json:"company_id"`
	FromDate  *string   `json:"from_date"`
}

type Settings struct {
	Enabled     bool           `json:"enabled"`   // server punya alamat IAS
	Connected   bool           `json:"connected"` // minimal satu perusahaan terhubung
	Active      bool           `json:"active"`
	RunTime     string         `json:"run_time"` // jam kirim otomatis, HH:MM waktu outlet
	StartDate   string         `json:"start_date"`
	Running     bool           `json:"running"`
	LastRunAt   *time.Time     `json:"last_run_at"`
	ErrorCode   string         `json:"error_code"`
	ErrorDetail string         `json:"error_detail"`
	Companies   []Company      `json:"companies"`
	Outlets     []OutletTarget `json:"outlets"` // outlet yang boleh diakses pengguna
}

const staleRun = 30 * time.Minute // batas lama satu pengiriman; penanda "berjalan" yang lebih tua = ditinggal proses mati

// always = from_date untuk arah outlet yang berlaku sejak awal (belum ada jurnal terkirim).
const always = "0001-01-01"

func (s *Service) Settings(ctx context.Context, a authz.Actor) (out Settings, err error) {
	out = Settings{Enabled: s.api.base != "", RunTime: "01:00", StartDate: time.Now().Format(dateLayout), Companies: []Company{}, Outlets: []OutletTarget{}}
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		var since *time.Time
		var code, detail *string
		err := tx.QueryRow(ctx, `SELECT active, to_char(run_time,'HH24:MI'), to_char(start_date,'YYYY-MM-DD'), running_since, last_run_at, last_error_code, last_error_detail FROM ias_settings WHERE tenant_id = $1`, a.TenantID).
			Scan(&out.Active, &out.RunTime, &out.StartDate, &since, &out.LastRunAt, &code, &detail)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		out.Running = since != nil && time.Since(*since) < staleRun
		out.ErrorCode, out.ErrorDetail = deref(code), deref(detail)
		rows, err := tx.Query(ctx, `SELECT id, name, coalesce(key_id, ''), key_id IS NOT NULL FROM ias_companies WHERE tenant_id = $1 ORDER BY created_at, id`, a.TenantID)
		if err != nil {
			return err
		}
		companies, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (c Company, err error) {
			err = r.Scan(&c.ID, &c.Name, &c.KeyID, &c.Connected)
			return
		})
		if err != nil || len(companies) == 0 {
			return err
		}
		out.Companies = companies
		maps, err := loadMaps(ctx, tx, a.TenantID)
		if err != nil {
			return err
		}
		rows, err = tx.Query(ctx, `SELECT id, name, kind FROM payment_methods WHERE tenant_id = $1 ORDER BY active DESC, name LIMIT 200`, a.TenantID)
		if err != nil {
			return err
		}
		methods, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (m MapItem, err error) {
			var id uuid.UUID
			err = r.Scan(&id, &m.Name, &m.Kind)
			m.Key = methodKey(id)
			return
		})
		if err != nil {
			return err
		}
		for i := range companies {
			c := &companies[i]
			out.Connected = out.Connected || c.Connected
			c.Groups = mapGroups(methods, maps[c.ID], len(companies) > 1)
		}
		rows, err = tx.Query(ctx, `SELECT o.id, o.name, coalesce(h.company_id, $3), CASE WHEN h.from_date > $4::text::date THEN to_char(h.from_date, 'YYYY-MM-DD') END
			FROM outlets o LEFT JOIN LATERAL (SELECT company_id, from_date FROM ias_outlet_companies h WHERE h.tenant_id = o.tenant_id AND h.outlet_id = o.id
				ORDER BY from_date DESC LIMIT 1) h ON true
			WHERE o.tenant_id = $1 AND o.id = ANY($2) ORDER BY o.active DESC, o.code`, a.TenantID, outletIDs(a), companies[0].ID, always)
		if err != nil {
			return err
		}
		out.Outlets, err = pgx.CollectRows(rows, pgx.RowToStructByPos[OutletTarget])
		return err
	})
	return
}

// mapGroups menyusun pemetaan satu perusahaan. multi = ada perusahaan lain, jadi akun antarperusahaan ikut diminta.
func mapGroups(methods []MapItem, acc map[string]string, multi bool) (out []MapGroup) {
	for _, g := range groups {
		m := MapGroup{Key: g.key, Sendable: len(g.sources) > 0, Items: []MapItem{}}
		if g.key == sharedGroup {
			for _, x := range methods {
				x.AccountCode = acc[x.Key]
				m.Items = append(m.Items, x)
			}
		}
		if g.key != transferGroup || multi {
			for _, k := range g.roles {
				m.Items = append(m.Items, MapItem{Key: k, AccountCode: acc[k]})
			}
		}
		out = append(out, m)
	}
	return
}

// loadMaps membaca pemetaan akun semua perusahaan tenant.
func loadMaps(ctx context.Context, tx pgx.Tx, tenant uuid.UUID) (map[uuid.UUID]map[string]string, error) {
	rows, err := tx.Query(ctx, `SELECT company_id, key, account_code FROM ias_account_map WHERE tenant_id = $1`, tenant)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]map[string]string{}
	var id uuid.UUID
	var k, c string
	_, err = pgx.ForEachRow(rows, []any{&id, &k, &c}, func() error {
		if out[id] == nil {
			out[id] = map[string]string{}
		}
		out[id][k] = c
		return nil
	})
	return out, err
}

// conn = kredensial (kosong bila diputus) dan pemetaan akun satu perusahaan IAS.
type conn struct {
	creds
	name string
	acc  map[string]string
}

// conns membaca semua perusahaan tenant; ErrNotConnected bila tidak ada satu pun yang terhubung.
func (s *Service) conns(ctx context.Context, tenant uuid.UUID) (out map[uuid.UUID]conn, err error) {
	if s.api.base == "" {
		return nil, ErrDisabled
	}
	out = map[uuid.UUID]conn{}
	connected := false
	err = db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		maps, err := loadMaps(ctx, tx, tenant)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, name, coalesce(key_id, ''), coalesce(secret_enc, '') FROM ias_companies WHERE tenant_id = $1`, tenant)
		if err != nil {
			return err
		}
		var id uuid.UUID
		var name, key, enc string
		_, err = pgx.ForEachRow(rows, []any{&id, &name, &key, &enc}, func() (err error) {
			c := conn{name: name, acc: maps[id]}
			if key != "" {
				connected = true
				c.KeyID = key
				if c.Secret, err = s.box.open(enc, tenant.String()); err != nil {
					return err
				}
			}
			out[id] = c
			return nil
		})
		return err
	})
	if err == nil && !connected {
		err = ErrNotConnected
	}
	return
}

type ScheduleInput struct {
	Active    bool   `json:"active"`
	RunTime   string `json:"run_time"` // HH:MM
	StartDate string `json:"start_date"`
}

// SaveSchedule mengatur kirim otomatis; berlaku untuk semua perusahaan tenant.
func (s *Service) SaveSchedule(ctx context.Context, a authz.Actor, in ScheduleInput) error {
	fe := FieldErrors{}
	start, err := time.Parse(dateLayout, in.StartDate)
	if err != nil || start.Year() < 2000 || start.Year() > 2100 {
		fe["start_date"] = sanitize.Invalid
	}
	if t, err := time.Parse(timeLayout, in.RunTime); err != nil || t.Format(timeLayout) != in.RunTime {
		fe["run_time"] = sanitize.Invalid
	}
	if len(fe) > 0 {
		return fe
	}
	return db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO ias_settings (tenant_id, active, start_date, run_time) VALUES ($1,$2,$3,$4::text::time)
			ON CONFLICT (tenant_id) DO UPDATE SET active = EXCLUDED.active, start_date = EXCLUDED.start_date, run_time = EXCLUDED.run_time, updated_at = now()`,
			a.TenantID, in.Active, pgDate(start), in.RunTime); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionIASConnect, Entity: audit.EntityIAS,
			Details: map[string]any{"active": in.Active, "run_time": in.RunTime, "start_date": in.StartDate}})
	})
}

type ConnectInput struct {
	KeyID  string `json:"key_id"`
	Secret string `json:"secret"`
}

// Connect menguji kunci ke IAS lalu menyimpannya terenkripsi pada perusahaan pemilik kunci itu. Perusahaan yang sudah ada hanya
// berganti kunci, jadi kunci milik perusahaan lain tidak pernah menimpa tujuan jurnal yang sekarang.
func (s *Service) Connect(ctx context.Context, a authz.Actor, in ConnectInput) error {
	if s.api.base == "" {
		return ErrDisabled
	}
	cr := creds{KeyID: strings.TrimSpace(in.KeyID), Secret: strings.TrimSpace(in.Secret)}
	fe := FieldErrors{}
	if cr.KeyID == "" || len(cr.KeyID) > 100 {
		fe["key_id"] = sanitize.Invalid
	}
	if cr.Secret == "" || len(cr.Secret) > 200 {
		fe["secret"] = sanitize.Invalid
	}
	if len(fe) > 0 {
		return fe
	}
	if err := s.api.check(ctx, cr); err != nil {
		return err
	}
	rc, err := s.api.company(ctx, cr)
	if err != nil {
		return err
	}
	enc, err := s.box.seal(cr.Secret, a.TenantID.String())
	if err != nil {
		return err
	}
	return db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		// Koneksi dari sebelum ada banyak perusahaan: kenali lewat kuncinya, atau pakai barisnya bila sudah diputus.
		if _, err := tx.Exec(ctx, `UPDATE ias_companies SET ias_company_id = $2 WHERE tenant_id = $1 AND ias_company_id IS NULL AND (key_id IS NULL OR key_id = $3)
			AND NOT EXISTS (SELECT 1 FROM ias_companies x WHERE x.tenant_id = $1 AND x.ias_company_id = $2)`, a.TenantID, rc.ID, cr.KeyID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ias_companies (tenant_id, ias_company_id, name, key_id, secret_enc) VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (tenant_id, ias_company_id) DO UPDATE SET name = EXCLUDED.name, key_id = EXCLUDED.key_id, secret_enc = EXCLUDED.secret_enc`,
			a.TenantID, rc.ID, rc.Name, cr.KeyID, enc); err != nil {
			return err
		}
		// Kirim otomatis mati sampai pengguna menyalakannya: outlet dan akun perlu diarahkan dulu.
		if _, err := tx.Exec(ctx, `INSERT INTO ias_settings (tenant_id, active, start_date) VALUES ($1, false, $2)
			ON CONFLICT (tenant_id) DO UPDATE SET last_error_code = NULL, last_error_detail = NULL, updated_at = now()`, a.TenantID, time.Now().Format(dateLayout)); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionIASConnect, Entity: audit.EntityIAS,
			Details: map[string]any{"key_id": cr.KeyID, "company": rc.Name}})
	})
}

// Disconnect menghapus kunci satu perusahaan; pemetaan, arah outlet, dan catatan jurnal terkirim tetap ada.
func (s *Service) Disconnect(ctx context.Context, a authz.Actor, company uuid.UUID) error {
	return db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE ias_companies SET key_id = NULL, secret_enc = NULL WHERE tenant_id = $1 AND id = $2`, a.TenantID, company)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionIASDisconnect, Entity: audit.EntityIAS, EntityID: company.String()})
	})
}

// SetOutlet mengarahkan jurnal satu outlet ke perusahaan lain, mulai sehari setelah jurnal terakhirnya (atau sejak awal bila
// belum ada), sehingga tidak ada hari yang terbagi atau tercatat di dua perusahaan.
func (s *Service) SetOutlet(ctx context.Context, a authz.Actor, outlet, company uuid.UUID) error {
	if !slices.Contains(outletIDs(a), outlet) {
		return ErrNotFound
	}
	unlock, err := s.lock(ctx, a.TenantID) // jangan berpindah di tengah pengiriman
	if err != nil {
		return err
	}
	defer unlock()
	return db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM ias_companies WHERE tenant_id = $1 AND id = $2 AND key_id IS NOT NULL)`, a.TenantID, company).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return FieldErrors{"company_id": sanitize.Invalid}
		}
		var from pgtype.Date
		if err := tx.QueryRow(ctx, `SELECT coalesce(max(day) + 1, $3::text::date) FROM ias_journals WHERE tenant_id = $1 AND outlet_id = $2 AND status <> 'removed'`,
			a.TenantID, outlet, always).Scan(&from); err != nil {
			return err
		}
		// Draf yang sudah dihapus di IAS dilupakan, supaya harinya bisa dikirim ke perusahaan baru.
		if _, err := tx.Exec(ctx, `DELETE FROM ias_journals WHERE tenant_id = $1 AND outlet_id = $2 AND day >= $3`, a.TenantID, outlet, from); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM ias_outlet_companies WHERE tenant_id = $1 AND outlet_id = $2 AND from_date >= $3`, a.TenantID, outlet, from); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ias_outlet_companies (tenant_id, outlet_id, from_date, company_id)
			SELECT $1::uuid, $2::uuid, $3::date, $4::uuid WHERE ias_outlet_company($1, $2, $3) <> $4`, a.TenantID, outlet, from, company); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionIASMap, Entity: audit.EntityIAS,
			Details: map[string]any{"outlet_id": outlet, "company_id": company, "from": from.Time.Format(dateLayout)}})
	})
}

// Accounts membaca akun satu perusahaan dari IAS, sekaligus menyamakan nama perusahaannya.
func (s *Service) Accounts(ctx context.Context, a authz.Actor, company uuid.UUID) ([]Account, string, error) {
	conns, err := s.conns(ctx, a.TenantID)
	if err != nil {
		return nil, "", err
	}
	c, ok := conns[company]
	if !ok {
		return nil, "", ErrNotFound
	}
	if c.KeyID == "" {
		return nil, "", ErrNotConnected
	}
	rc, err := s.api.company(ctx, c.creds)
	if err != nil {
		return nil, "", err
	}
	if rc.Name != c.name {
		if err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE ias_companies SET name = $3, ias_company_id = coalesce(ias_company_id, $4) WHERE tenant_id = $1 AND id = $2`, a.TenantID, company, rc.Name, rc.ID)
			return err
		}); err != nil {
			return nil, "", err
		}
	}
	accounts, err := s.api.accounts(ctx, c.creds)
	return accounts, rc.Name, err
}

// SaveMap menyimpan pemetaan satu perusahaan yang dikirim saja; kode kosong = hapus pemetaannya.
func (s *Service) SaveMap(ctx context.Context, a authz.Actor, company uuid.UUID, items map[string]string) error {
	accounts, _, err := s.Accounts(ctx, a, company)
	if err != nil {
		return err
	}
	return db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM payment_methods WHERE tenant_id = $1`, a.TenantID)
		if err != nil {
			return err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		var keys []string
		for _, g := range groups {
			keys = append(keys, g.roles...)
		}
		for _, id := range ids {
			keys = append(keys, methodKey(id))
		}
		fe := FieldErrors{}
		for k, code := range items {
			if !slices.Contains(keys, k) || code != "" && !slices.ContainsFunc(accounts, func(x Account) bool { return x.Code == code }) {
				fe[k] = sanitize.Invalid
			}
		}
		if len(fe) > 0 {
			return fe
		}
		for k, code := range items {
			if code == "" {
				_, err = tx.Exec(ctx, `DELETE FROM ias_account_map WHERE tenant_id = $1 AND company_id = $2 AND key = $3`, a.TenantID, company, k)
			} else {
				_, err = tx.Exec(ctx, `INSERT INTO ias_account_map (tenant_id, company_id, key, account_code) VALUES ($1,$2,$3,$4)
					ON CONFLICT (tenant_id, company_id, key) DO UPDATE SET account_code = EXCLUDED.account_code`, a.TenantID, company, k, code)
			}
			if err != nil {
				return err
			}
		}
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionIASMap, Entity: audit.EntityIAS, EntityID: company.String(), Details: map[string]any{"items": items}})
	})
}

// Journal = satu jurnal terkirim untuk daftar di layar.
type Journal struct {
	ID             uuid.UUID `json:"id"`
	OutletName     string    `json:"outlet_name"`
	CompanyName    string    `json:"company_name"`
	Source         string    `json:"source"`
	Day            string    `json:"day"`
	Adjustment     bool      `json:"adjustment"`
	Status         string    `json:"status"`
	ReversalStatus *string   `json:"reversal_status"`
	Number         *string   `json:"number"`
	Memo           string    `json:"memo"`
	Total          string    `json:"total"`
	DocCount       int64     `json:"doc_count"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func outletIDs(a authz.Actor) []uuid.UUID {
	ids := []uuid.UUID{a.OutletID}
	for id, ok := range a.Outlets {
		if ok && id != a.OutletID {
			ids = append(ids, id)
		}
	}
	return ids
}

const pageSize = 50

// Journals: keyset (day DESC, id DESC); cursor = id baris terakhir halaman sebelumnya.
func (s *Service) Journals(ctx context.Context, a authz.Actor, from, to, cursor string) (out []Journal, next string, err error) {
	f, t, fe := parseRange(from, to, 366)
	var cur pgtype.UUID
	if cursor != "" && cur.Scan(cursor) != nil {
		fe["cursor"] = sanitize.Invalid
	}
	if len(fe) > 0 {
		return nil, "", fe
	}
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT j.id, o.name,
				coalesce((SELECT c.name FROM ias_companies c WHERE c.tenant_id = j.tenant_id AND c.id = ias_outlet_company(j.tenant_id, j.outlet_id, j.day)), ''),
				j.source, to_char(j.day,'YYYY-MM-DD'), j.seq > 0, j.status, j.reversal_status, j.number, j.memo, j.total::text, j.doc_count, j.updated_at
			FROM ias_journals j JOIN outlets o ON o.tenant_id = j.tenant_id AND o.id = j.outlet_id
			WHERE j.tenant_id = $1 AND j.day BETWEEN $2 AND $3 AND j.outlet_id = ANY($4)
			  AND ($5::uuid IS NULL OR (j.day, j.id) < (SELECT c.day, c.id FROM ias_journals c WHERE c.tenant_id = $1 AND c.id = $5))
			ORDER BY j.day DESC, j.id DESC LIMIT $6`, a.TenantID, pgDate(f), pgDate(t), outletIDs(a), cur, pageSize+1)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (x Journal, err error) {
			err = r.Scan(&x.ID, &x.OutletName, &x.CompanyName, &x.Source, &x.Day, &x.Adjustment, &x.Status, &x.ReversalStatus, &x.Number, &x.Memo, &x.Total, &x.DocCount, &x.UpdatedAt)
			return
		})
		return err
	})
	if len(out) > pageSize {
		out = out[:pageSize]
		next = out[pageSize-1].ID.String()
	}
	return
}

func parseRange(from, to string, maxDays int) (f, t time.Time, fe FieldErrors) {
	fe = FieldErrors{}
	f, e1 := time.Parse(dateLayout, from)
	t, e2 := time.Parse(dateLayout, to)
	if e1 != nil {
		fe["from"] = sanitize.Invalid
	}
	if e2 != nil || t.Before(f) || t.After(f.AddDate(0, 0, maxDays-1)) {
		fe["to"] = sanitize.Invalid
	}
	return
}
