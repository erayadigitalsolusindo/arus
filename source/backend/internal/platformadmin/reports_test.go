package platformadmin

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Persen perubahan membandingkan hari penuh saja: hari ini tetap masuk omzet, tetapi tidak ikut dibandingkan.
func TestSalesReportComparesFullDays(t *testing.T) {
	e := newEnv(t, "")
	a := mustActor(t, e)
	f := e.newTenant(t)
	ctx := context.Background()
	t.Cleanup(func() { _, _ = e.admin.Exec(ctx, `DELETE FROM sales_daily_summary WHERE tenant_id = $1`, f.ID) })

	if _, err := e.svc.SalesReport(ctx, Actor{ID: uuid.New()}, time.Now().AddDate(0, 0, -7), time.Now()); err == nil {
		t.Fatal("bukan admin harus ditolak")
	}

	now := time.Now().In(time.FixedZone("WIB", 7*3600))
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	day := func(n int) time.Time { return today.AddDate(0, 0, n) }
	// Rata 10 juta per hari selama 20 hari terakhir; hari ini baru 2 juta.
	for i := -20; i <= 0; i++ {
		total := 10_000_000
		if i == 0 {
			total = 2_000_000
		}
		if _, err := e.admin.Exec(ctx, `INSERT INTO sales_daily_summary (tenant_id, outlet_id, day, sale_count, total) VALUES ($1, $2, $3::date, 1, $4)`,
			f.ID, f.Outlet1, day(i).Format("2006-01-02"), total); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range []struct {
		name           string
		from, to       time.Time // to eksklusif
		rev, cmp, prev string
		days           int
	}{
		{"7 hari termasuk hari ini", day(-6), day(1), "62000000.00", "60000000.00", "60000000.00", 6},
		{"7 hari yang sudah lewat", day(-7), day(0), "70000000.00", "70000000.00", "70000000.00", 7},
		{"hari ini saja", day(0), day(1), "2000000.00", "0.00", "0.00", 0},
		{"sampai hari mendatang", day(-2), day(3), "22000000.00", "20000000.00", "20000000.00", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows, err := e.svc.SalesReport(ctx, a, c.from, c.to)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rows {
				if r.TenantID != f.ID {
					continue
				}
				if r.Revenue != c.rev || r.CmpRevenue != c.cmp || r.PrevRevenue != c.prev || r.CmpDays != c.days {
					t.Fatalf("revenue=%s cmp=%s prev=%s days=%d, harap %s %s %s %d", r.Revenue, r.CmpRevenue, r.PrevRevenue, r.CmpDays, c.rev, c.cmp, c.prev, c.days)
				}
				return
			}
			t.Fatal("tenant uji tidak ada di laporan")
		})
	}
}
