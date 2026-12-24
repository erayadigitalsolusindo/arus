package live

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"aciraba/internal/authz"
)

// Barang terlaris menjumlahkan baris nota hari ini, jadi biayanya naik bersama jumlah nota. Hasilnya dipakai ulang
// selama topTTL per outlet: banyak layar dan transaksi beruntun tetap satu hitungan.
const (
	topTTL       = 15 * time.Second
	topMaxCached = 5000
)

type TopItem struct {
	Name string `json:"name"`
	Unit string `json:"unit"`
	Qty  string `json:"qty"` // dalam satuan dasar barang
}

type MethodTotal struct {
	Name  string `json:"name"`
	Total string `json:"total"`
}

type topKey struct{ tenant, outlet uuid.UUID }

type topEntry struct {
	date  string
	at    time.Time // waktu data dihitung
	next  time.Time // sebelum ini tidak dihitung ulang
	items []TopItem // nil = belum pernah berhasil dihitung
}

type topCache struct {
	mu sync.Mutex
	m  map[topKey]topEntry
}

// claim mengembalikan data tersimpan, dan true bila pemanggil ini yang harus menghitung ulang. Pemanggil lain selama
// hitungan berjalan memakai data lama, bukan ikut menghitung.
func (c *topCache) claim(k topKey, date string, now time.Time) (topEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[k]
	if !ok || e.date != date || e.items == nil {
		return topEntry{}, true
	}
	if now.Before(e.next) {
		return e, false
	}
	e.next = now.Add(topTTL)
	c.m[k] = e
	return e, true
}

func (c *topCache) put(k topKey, e topEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.m) >= topMaxCached {
		for kk, v := range c.m {
			if e.at.After(v.next) {
				delete(c.m, kk)
			}
		}
	}
	c.m[k] = e
}

// Diringkas per barang dulu, baru nama dan satuan diambil untuk lima teratas.
// OFFSET 0 memaksa pencarian lewat indeks per nota hari ini. Dengan JOIN biasa, planner bisa memilih memindai seluruh
// sale_lines, sehingga biayanya ikut naik bersama riwayat bertahun-tahun.
const topSQL = `
SELECT i.name, u.name, trim_scale(round(t.qty, 3))::text
FROM (
    SELECT l.item_id, sum(l.qty * l.factor) AS qty
    FROM sales s
    CROSS JOIN LATERAL (
        SELECT x.item_id, x.qty, x.factor FROM sale_lines x WHERE x.tenant_id = s.tenant_id AND x.sale_id = s.id OFFSET 0
    ) l
    WHERE s.tenant_id = $1 AND s.outlet_id = $2 AND s.status = 'completed' AND s.created_at >= $3 AND s.created_at < $4
    GROUP BY l.item_id
    ORDER BY qty DESC, l.item_id
    LIMIT 5
) t
JOIN items i ON i.tenant_id = $1 AND i.id = t.item_id
JOIN units u ON u.tenant_id = i.tenant_id AND u.id = i.unit_id
ORDER BY t.qty DESC, t.item_id`

func (s *Service) topItems(ctx context.Context, tx pgx.Tx, a authz.Actor, date string, t0, t1, now time.Time) ([]TopItem, time.Time, error) {
	k := topKey{a.TenantID, a.OutletID}
	e, compute := s.top.claim(k, date, now)
	if !compute {
		return e.items, e.at, nil
	}
	rows, err := tx.Query(ctx, topSQL, a.TenantID, a.OutletID, t0, t1)
	if err != nil {
		return nil, time.Time{}, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[TopItem])
	if err != nil {
		return nil, time.Time{}, err
	}
	if items == nil {
		items = []TopItem{}
	}
	s.top.put(k, topEntry{date: date, at: now, next: now.Add(topTTL), items: items})
	return items, now, nil
}

// Metode bayar dibaca dari ringkasan harian (beberapa baris per outlet per hari), bukan dari nota.
const methodsSQL = `
SELECT pm.name, sum(m.amount_net)
FROM sales_daily_method_summary m
JOIN payment_methods pm ON pm.tenant_id = m.tenant_id AND pm.id = m.method_id
WHERE m.tenant_id = $1 AND m.outlet_id = $2 AND m.day = $3::text::date
GROUP BY pm.id, pm.name
HAVING sum(m.sale_count) > 0
ORDER BY 2 DESC, 1`

func (s *Service) methods(ctx context.Context, tx pgx.Tx, a authz.Actor, date string) ([]MethodTotal, string, error) {
	rows, err := tx.Query(ctx, methodsSQL, a.TenantID, a.OutletID, date)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	out := []MethodTotal{}
	for rows.Next() {
		var m MethodTotal
		var sum decimal.Decimal
		if err := rows.Scan(&m.Name, &sum); err != nil {
			return nil, "", err
		}
		m.Total = sum.StringFixed(2)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	var credit decimal.Decimal
	err = tx.QueryRow(ctx, `SELECT coalesce(sum(receivable), 0) FROM sales_daily_summary
		WHERE tenant_id = $1 AND outlet_id = $2 AND day = $3::text::date`, a.TenantID, a.OutletID, date).Scan(&credit)
	return out, credit.StringFixed(2), err
}
