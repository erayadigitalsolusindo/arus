package ias

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/audit"
	"aciraba/internal/authz"
	"aciraba/internal/platform/db"
	"aciraba/internal/platform/sanitize"
)

// lock menjaga satu pengiriman per tenant (lintas instance) dengan advisory lock pada satu koneksi.
func (s *Service) lock(ctx context.Context, tenant uuid.UUID) (unlock func(), err error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	var ok bool
	key := "ias|" + tenant.String()
	if err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1, 0))`, key).Scan(&ok); err != nil || !ok {
		conn.Release()
		if err == nil {
			err = ErrBusy
		}
		return nil, err
	}
	return func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(c, `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, key); err != nil {
			_ = conn.Conn().Close(c) // koneksi yang masih memegang kunci tidak boleh kembali ke pool
		}
		conn.Release()
	}, nil
}

// errorCode memetakan galat ke kode stabil untuk klien + rinciannya.
func errorCode(err error) (code, detail string) {
	var miss *MissingMappingError
	var ae *Error
	switch {
	case errors.As(err, &miss):
		return "IAS_MAPPING_INCOMPLETE", strings.Join(append(slices.Clone(miss.Keys), miss.Methods...), ", ")
	case errors.As(err, &ae) && ae.Status == http.StatusUnauthorized:
		return "IAS_AUTH", ""
	case errors.As(err, &ae) && ae.Status == http.StatusForbidden:
		return "IAS_FORBIDDEN", ae.Code
	case errors.As(err, &ae):
		return "IAS_REJECTED", ae.Code
	case errors.Is(err, ErrUnreachable):
		return "IAS_UNREACHABLE", ""
	case errors.Is(err, ErrNotConnected):
		return "IAS_NOT_CONNECTED", ""
	case errors.Is(err, ErrReversalPending):
		return "IAS_REVERSAL_PENDING", ""
	}
	return "INTERNAL", ""
}

// setStatus memakai context sendiri supaya hasil tetap tercatat saat pengirimannya dibatalkan.
func (s *Service) setStatus(tenant uuid.UUID, running bool, code, detail string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) (err error) {
		if running {
			_, err = tx.Exec(ctx, `UPDATE ias_settings SET running_since = now() WHERE tenant_id = $1`, tenant)
		} else {
			_, err = tx.Exec(ctx, `UPDATE ias_settings SET running_since = NULL, last_run_at = now(), last_error_code = NULLIF($2, ''),
				last_error_detail = NULLIF($3, '') WHERE tenant_id = $1`, tenant, code, detail)
		}
		return err
	}); err != nil {
		s.log.Warn("ias: status pengiriman tidak tersimpan", "tenant", tenant, "err", err)
	}
}

// Sync mengirim jurnal sumber `srcs` outlet-outlet untuk rentang tanggal (inklusif). Mengembalikan jumlah per aksi.
// Dipakai kirim otomatis: tidak menjurnal transaksi sebelum tanggal mulai. Kirim manual (Start) mengikuti rentang pilihan pengguna.
func (s *Service) Sync(ctx context.Context, tenant uuid.UUID, outlets []uuid.UUID, srcs []dailySource, from, to time.Time) (map[string]int, error) {
	unlock, err := s.lock(ctx, tenant)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var start time.Time
	if err := db.WithTenant(ctx, s.pool, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT start_date FROM ias_settings WHERE tenant_id = $1`, tenant).Scan(&start)
	}); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotConnected
	} else if err != nil {
		return nil, err
	}
	if from.Before(start) {
		from = start
	}
	return s.sync(ctx, tenant, outlets, srcs, from, to)
}

// sync butuh lock. Jurnal yang ditolak IAS (mis. akunnya dinonaktifkan) atau belum lengkap pemetaannya tidak menghentikan
// hari/sumber lain, dan kunci yang ditolak hanya menghentikan perusahaannya; galat pertama dikembalikan dan dicatat. Galat lain
// (IAS tidak terjangkau) menghentikan semuanya.
func (s *Service) sync(ctx context.Context, tenant uuid.UUID, outlets []uuid.UUID, srcs []dailySource, from, to time.Time) (counts map[string]int, err error) {
	counts = map[string]int{}
	conns, err := s.conns(ctx, tenant)
	if err != nil {
		return counts, err
	}
	s.setStatus(tenant, true, "", "")
	where := ""
	defer func() {
		code, detail := "", ""
		if err != nil {
			code, detail = errorCode(err)
			detail = strings.Trim(where+": "+detail, ": ")
		}
		s.setStatus(tenant, false, code, detail)
	}()
	for _, outlet := range outlets {
		for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
			for _, src := range srcs {
				j := &job{s: s, conns: conns, tenant: tenant, outlet: outlet, src: src, day: day}
				action, jerr := j.run(ctx, false)
				if jerr == nil {
					if action != "" {
						counts[action]++
					}
					continue
				}
				if err == nil {
					err, where = jerr, src.label+" "+day.Format(dateLayout)
					if c := conns[j.company]; len(conns) > 1 && c.name != "" {
						where = c.name + " · " + where
					}
				}
				if hasStatus(jerr, http.StatusUnauthorized) || hasStatus(jerr, http.StatusForbidden) {
					c := conns[j.company]
					c.creds = creds{} // perusahaan lain tetap dikirim
					conns[j.company] = c
					continue
				}
				var miss *MissingMappingError
				if !errors.Is(jerr, ErrNotConnected) && !errors.As(jerr, &miss) && !hasStatus(jerr, http.StatusUnprocessableEntity) && !hasStatus(jerr, http.StatusBadRequest) {
					return counts, jerr
				}
			}
		}
	}
	return counts, err
}

// Start menjalankan pengiriman satu jenis transaksi di latar belakang untuk outlet yang boleh diakses pengguna.
func (s *Service) Start(ctx context.Context, a authz.Actor, group, fromS, toS string) error {
	from, to, fe := parseRange(fromS, toS, 31)
	srcs := sourcesOf(group)
	if group == "" || srcs == nil {
		fe["group"] = sanitize.Invalid
	}
	if to.After(time.Now().AddDate(0, 0, 1)) {
		fe["to"] = sanitize.Invalid
	}
	if len(fe) > 0 {
		return fe
	}
	if _, err := s.conns(ctx, a.TenantID); err != nil {
		return err
	}
	unlock, err := s.lock(s.ctx, a.TenantID)
	if err != nil {
		return err
	}
	if err := db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionIASSync, Entity: audit.EntityIAS, Details: map[string]any{"group": group, "from": fromS, "to": toS}})
	}); err != nil {
		unlock()
		return err
	}
	s.setStatus(a.TenantID, true, "", "") // sebelum menjawab, supaya klien langsung melihat "berjalan"
	go func() {
		defer unlock()
		c, cancel := context.WithTimeout(s.ctx, staleRun)
		defer cancel()
		counts, err := s.sync(c, a.TenantID, outletIDs(a), srcs, from, to)
		s.log.Info("ias: jurnal harian dikirim", "tenant", a.TenantID, "from", fromS, "to", toS, "counts", counts, "err", err)
	}()
	return nil
}

// Resend mengirim ulang satu sumber-outlet-hari, termasuk yang sudah dibalik atau drafnya dihapus di IAS.
func (s *Service) Resend(ctx context.Context, a authz.Actor, id uuid.UUID) (string, error) {
	conns, err := s.conns(ctx, a.TenantID)
	if err != nil {
		return "", err
	}
	unlock, err := s.lock(ctx, a.TenantID)
	if err != nil {
		return "", err
	}
	defer unlock()
	j := &job{s: s, conns: conns, tenant: a.TenantID}
	err = db.WithTenant(ctx, s.pool, a.TenantID, func(tx pgx.Tx) (err error) {
		var source string
		if err = tx.QueryRow(ctx, `SELECT outlet_id, source, day FROM ias_journals WHERE tenant_id = $1 AND id = $2 AND outlet_id = ANY($3)`,
			a.TenantID, id, outletIDs(a)).Scan(&j.outlet, &source, &j.day); err != nil {
			return err
		}
		i := slices.IndexFunc(dailySources, func(d dailySource) bool { return d.key == source })
		if i < 0 {
			return pgx.ErrNoRows
		}
		j.src = dailySources[i]
		return audit.Record(ctx, tx, audit.FromActor(a), audit.Entry{Action: audit.ActionIASSync, Entity: audit.EntityIAS, EntityID: id.String(),
			Details: map[string]any{"source": source, "day": j.day.Format(dateLayout)}})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	} else if err != nil {
		return "", err
	}
	return j.run(ctx, true)
}

// Penjadwal: tiap outlet sekali per hari pada jam pilihan tenant (waktu lokal outlet), untuk schedLookback hari terakhir yang
// sudah lewat. Jam mulai siang (≥ 12.00) dianggap "setelah toko tutup", jadi hari berjalan ikut dikirim; transaksi sesudahnya
// memperbarui draf itu keesokan harinya. Aman di beberapa instance: dikunci per tenant dan idempoten per ref di IAS.
const (
	schedInterval = time.Minute
	schedRetry    = 30 * time.Minute // jeda coba lagi saat IAS tidak terjangkau
	schedLookback = 7
)

type target struct {
	Tenant, Outlet uuid.UUID
	TZ, RunTime    string
}

// schedState = keadaan satu outlet di proses ini. Mengganti jam kirim membuatnya jalan lagi hari itu (aman, idempoten).
type schedState struct {
	done  string // tanggal lokal + jam kirim yang sudah selesai
	retry time.Time
}

// RunScheduler berjalan sampai ctx selesai.
func (s *Service) RunScheduler(ctx context.Context) {
	if s.api.base == "" {
		return
	}
	state := map[uuid.UUID]schedState{}
	t := time.NewTicker(schedInterval)
	defer t.Stop()
	for {
		s.tick(ctx, time.Now(), state)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) tick(ctx context.Context, now time.Time, state map[uuid.UUID]schedState) {
	rows, err := s.pool.Query(ctx, `SELECT tenant_id, outlet_id, timezone, run_time FROM ias_sync_targets()`)
	if err != nil {
		s.log.Warn("ias: gagal membaca daftar outlet", "err", err)
		return
	}
	targets, err := pgx.CollectRows(rows, pgx.RowToStructByPos[target])
	if err != nil {
		s.log.Warn("ias: gagal membaca daftar outlet", "err", err)
		return
	}
	for _, t := range targets {
		if ctx.Err() != nil {
			return
		}
		loc, err := time.LoadLocation(t.TZ)
		if err != nil {
			s.log.Warn("ias: zona waktu outlet tidak dikenal", "outlet", t.Outlet, "tz", t.TZ)
			continue
		}
		local := now.In(loc)
		key, st := local.Format(dateLayout)+" "+t.RunTime, state[t.Outlet]
		if st.done == key || now.Before(st.retry) || local.Format(timeLayout) < t.RunTime {
			continue
		}
		today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
		to := today.AddDate(0, 0, -1)
		if t.RunTime >= "12:00" {
			to = today
		}
		counts, err := s.Sync(ctx, t.Tenant, []uuid.UUID{t.Outlet}, sourcesOf(""), today.AddDate(0, 0, -schedLookback), to)
		if err != nil {
			s.log.Warn("ias: pengiriman terjadwal gagal", "tenant", t.Tenant, "outlet", t.Outlet, "err", err)
		} else if len(counts) > 0 {
			s.log.Info("ias: jurnal harian dikirim", "tenant", t.Tenant, "outlet", t.Outlet, "counts", counts)
		}
		switch {
		case errors.Is(err, ErrBusy): // dicoba lagi menit berikutnya
		case errors.Is(err, ErrUnreachable):
			state[t.Outlet] = schedState{retry: now.Add(schedRetry)}
		default: // selesai, atau perlu tindakan pengguna: tunggu jadwal besok
			state[t.Outlet] = schedState{done: key}
		}
	}
}
