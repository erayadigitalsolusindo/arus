package ias

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	gen "aciraba/internal/gen"
	"aciraba/internal/platform/db"
)

// Jurnal harian ke IAS. Tiap sumber transaksi (sources.go) menghasilkan SATU jurnal per outlet per hari (hari menurut zona waktu
// outlet / tanggal dokumen). Akuntan yang memposting di IAS.
//   - belum pernah dikirim -> dibuat sebagai draf;
//   - masih draf dan transaksinya berubah -> draf diperbarui, atau dihapus bila transaksinya habis;
//   - sudah diposting -> hanya perubahannya yang dikirim sebagai jurnal selisih; jurnal terposting tidak pernah diubah;
//   - sudah dibalik di IAS -> hanya ditandai; dikirim lagi bila pengguna meminta (force).
//
// Transaksi yang tidak berubah tidak mengirim apa pun, jadi suntingan akuntan pada draf tidak tertimpa.
const (
	dateLayout = "2006-01-02"
	timeLayout = "15:04"
)

var (
	ErrReversalPending = errors.New("jurnal pembalik di IAS belum diposting")
	errRetry           = errors.New("status jurnal berubah, ulangi")
)

// dayWindow = jendela satu hari outlet: t0/t1 untuk kolom timestamptz, date untuk kolom tanggal dokumen.
type dayWindow struct {
	t0, t1 pgtype.Timestamptz
	date   pgtype.Date
}

type dailySource struct {
	key     string
	label   string
	unit    string // satuan jumlah dokumen di keterangan jurnal
	compute func(ctx context.Context, q *gen.Queries, tenant, outlet uuid.UUID, w dayWindow, b *jb) (n int64, err error)
}

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// row = catatan lokal satu jurnal terkirim.
type row struct {
	ID       uuid.UUID
	Seq      int
	Ref      string
	Status   string
	Reversal *string
	Closed   bool
	Number   *string
	Memo     string
	Total    decimal.Decimal
	DocCount int64
	Lines    []Line
	Hash     string
}

func scanRow(r pgx.CollectableRow) (x row, err error) {
	var lines []byte
	if err = r.Scan(&x.ID, &x.Seq, &x.Ref, &x.Status, &x.Reversal, &x.Closed, &x.Number, &x.Memo, &x.Total, &x.DocCount, &lines, &x.Hash); err == nil {
		err = json.Unmarshal(lines, &x.Lines)
	}
	return
}

func (x *row) apply(r remoteJournal) {
	x.Status, x.Number, x.Reversal = r.Status, r.Number, r.ReversalStatus
	if t, err := decimal.NewFromString(r.Total); err == nil {
		x.Total = t
	}
}

// job = satu sumber-outlet-hari; bagian bawah diisi load.
type job struct {
	s      *Service
	conns  map[uuid.UUID]conn // per perusahaan IAS
	tenant uuid.UUID
	outlet uuid.UUID
	src    dailySource
	day    time.Time

	company uuid.UUID // tujuan outlet ini pada hari itu
	cr      creds

	name   string
	today  time.Time
	n      int64
	target []Line
	odd    bool
	hash   string
	rows   []row
}

func (j *job) tx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return db.WithTenant(ctx, j.s.pool, j.tenant, fn)
}

// load menghitung isi jurnal hari itu dan membaca jurnal yang sudah dikirim.
func (j *job) load(ctx context.Context) error {
	return j.tx(ctx, func(tx pgx.Tx) error {
		q := gen.New(tx)
		w, err := q.IasOutletWindow(ctx, gen.IasOutletWindowParams{Day: pgDate(j.day), TenantID: j.tenant, OutletID: j.outlet})
		if err != nil {
			return err
		}
		j.name, j.today = w.Name, w.Today.Time
		if err := tx.QueryRow(ctx, `SELECT ias_outlet_company($1, $2, $3)`, j.tenant, j.outlet, pgDate(j.day)).Scan(&j.company); err != nil {
			return err
		}
		c := j.conns[j.company]
		j.cr = c.creds
		b := &jb{acc: c.acc, company: j.company}
		if j.n, err = j.src.compute(ctx, q, j.tenant, j.outlet, dayWindow{t0: w.T0, t1: w.T1, date: pgDate(j.day)}, b); err != nil {
			return err
		}
		j.target, j.odd = nil, false
		if j.n > 0 {
			if j.target, j.odd, err = b.finish(); err != nil {
				return err
			}
		}
		j.hash = hashTarget(j.n, j.target)
		rows, err := tx.Query(ctx, `SELECT id, seq, ref, status, reversal_status, closed, number, memo, total, doc_count, lines, target_hash
			FROM ias_journals WHERE tenant_id = $1 AND outlet_id = $2 AND source = $3 AND day = $4 ORDER BY seq`, j.tenant, j.outlet, j.src.key, pgDate(j.day))
		if err != nil {
			return err
		}
		j.rows, err = pgx.CollectRows(rows, scanRow)
		return err
	})
}

func (j *job) save(ctx context.Context, x *row) error {
	lines, err := json.Marshal(x.Lines)
	if err != nil {
		return err
	}
	return j.tx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO ias_journals (tenant_id, outlet_id, source, day, seq, ref, status, reversal_status, closed, number, memo, total, doc_count, lines, target_hash)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
			ON CONFLICT (tenant_id, outlet_id, source, day, seq) DO UPDATE SET status = EXCLUDED.status, reversal_status = EXCLUDED.reversal_status,
				closed = EXCLUDED.closed, number = EXCLUDED.number, memo = EXCLUDED.memo, total = EXCLUDED.total, doc_count = EXCLUDED.doc_count,
				lines = EXCLUDED.lines, target_hash = EXCLUDED.target_hash, updated_at = now() RETURNING id`,
			j.tenant, j.outlet, j.src.key, pgDate(j.day), x.Seq, x.Ref, x.Status, x.Reversal, x.Closed, x.Number, x.Memo, x.Total, x.DocCount, lines, x.Hash).Scan(&x.ID)
	})
}

// settle menandai semua jurnal hari itu sudah sesuai dengan isi transaksi saat ini.
func (j *job) settle(ctx context.Context) error {
	return j.tx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE ias_journals SET target_hash = $5 WHERE tenant_id = $1 AND outlet_id = $2 AND source = $3 AND day = $4 AND target_hash <> $5`,
			j.tenant, j.outlet, j.src.key, pgDate(j.day), j.hash)
		return err
	})
}

// refresh menyamakan status semua jurnal hari itu dengan IAS.
func (j *job) refresh(ctx context.Context) error {
	for i := range j.rows {
		x := &j.rows[i]
		if x.Closed || x.Status == "removed" {
			continue
		}
		state := func() string { return fmt.Sprint(x.Status, deref(x.Number), deref(x.Reversal), x.Total.StringFixed(2)) }
		before := state()
		r, err := j.s.api.get(ctx, j.cr, x.Ref)
		switch {
		case hasStatus(err, http.StatusNotFound):
			x.Status = "removed" // drafnya dihapus di IAS
		case err != nil:
			return err
		default:
			x.apply(r)
		}
		if state() != before {
			if err := j.save(ctx, x); err != nil {
				return err
			}
		}
	}
	return nil
}

// run mengembalikan aksi: "" (tidak ada transaksi) | created | updated | deleted | adjusted | unchanged | reversed.
func (j *job) run(ctx context.Context, force bool) (string, error) {
	for try := 0; ; try++ {
		if err := j.load(ctx); err != nil {
			return "", err
		}
		if j.n == 0 && len(j.rows) == 0 {
			return "", nil
		}
		if j.cr.KeyID == "" {
			return "", ErrNotConnected
		}
		if err := j.refresh(ctx); err != nil {
			return "", err
		}
		action, err := j.push(ctx, force)
		// Diposting akuntan tepat di antara baca status dan kirim: ulangi dengan status terbaru.
		if try < 2 && (errors.Is(err, errRetry) || hasCode(err, "JOURNAL_POSTED")) {
			continue
		}
		return action, err
	}
}

func (j *job) push(ctx context.Context, force bool) (string, error) {
	var posted [][]Line
	var draft *row
	next, reversed := 0, false
	for i := range j.rows {
		x := &j.rows[i]
		if x.Status == "removed" {
			continue // ref-nya bebas dipakai lagi
		}
		next = x.Seq + 1
		switch {
		case x.Closed:
		case x.Reversal != nil && !force:
			reversed = true
		case x.Reversal != nil:
			if *x.Reversal != "posted" {
				return "", ErrReversalPending
			}
			x.Closed = true
			if err := j.save(ctx, x); err != nil {
				return "", err
			}
		case x.Status == "draft":
			draft = x
		default:
			posted = append(posted, x.Lines)
		}
	}
	if reversed {
		return "reversed", nil
	}
	if !force && len(j.rows) > 0 && !slices.ContainsFunc(j.rows, func(x row) bool { return x.Hash != j.hash }) {
		return "unchanged", nil
	}

	day := j.day.Format(dateLayout)
	content, action := j.target, "created"
	memo := fmt.Sprintf("%s %s · %s (%d %s)", j.src.label, day, j.name, j.n, j.src.unit)
	if len(posted) > 0 {
		action = "adjusted"
		content = delta(j.target, posted, "Selisih "+j.src.label+" "+day)
		memo = fmt.Sprintf("Selisih %s %s · %s (kini %d %s; diubah/dibatalkan setelah diposting)", j.src.label, day, j.name, j.n, j.src.unit)
	}
	if j.odd {
		memo += " [perlu ditinjau]"
	}

	if len(content) == 0 {
		action = "unchanged"
		if draft != nil {
			if err := j.s.api.remove(ctx, j.cr, draft.Ref); err != nil && !hasStatus(err, http.StatusNotFound) {
				return "", err
			}
			if err := j.tx(ctx, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `DELETE FROM ias_journals WHERE tenant_id = $1 AND id = $2`, j.tenant, draft.ID)
				return err
			}); err != nil {
				return "", err
			}
			action = "deleted"
		}
		return action, j.settle(ctx)
	}

	x := row{Seq: next, Ref: j.outlet.String() + ":" + j.src.key + ":" + day}
	if next > 0 {
		x.Ref = fmt.Sprintf("%s:adj:%d", x.Ref, next)
	}
	if draft != nil {
		x = *draft
		if action == "created" {
			action = "updated"
		}
	}
	x.Memo, x.DocCount, x.Lines, x.Hash = memo, j.n, content, j.hash
	send := func(date time.Time) (remoteJournal, error) {
		b := journalBody{Date: date.Format(dateLayout), Memo: memo, Lines: content}
		if draft != nil {
			return j.s.api.update(ctx, j.cr, x.Ref, b)
		}
		r, created, err := j.s.api.create(ctx, j.cr, x.Ref, b)
		if err != nil || created {
			return r, err
		}
		// Sudah ada di IAS tetapi belum tercatat di sini (proses terputus): catat apa adanya lalu proses ulang.
		x.Lines, x.Hash = r.Lines, ""
		x.apply(r)
		if err := j.save(ctx, &x); err != nil {
			return r, err
		}
		return r, errRetry
	}
	r, err := send(j.day)
	if hasCode(err, "PERIOD_CLOSED") && j.today.After(j.day) {
		r, err = send(j.today) // periodenya sudah ditutup: catat di hari ini agar masih bisa diposting
	}
	if err != nil {
		return "", err
	}
	x.apply(r)
	if err := j.save(ctx, &x); err != nil {
		return "", err
	}
	return action, j.settle(ctx)
}
