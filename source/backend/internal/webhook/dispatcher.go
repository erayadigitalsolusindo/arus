package webhook

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// jedaUlang = jarak percobaan berikutnya menurut jumlah percobaan yang sudah dilakukan.
var jedaUlang = []time.Duration{5 * time.Second, 15 * time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute}

const (
	batasSekaliKirim = 20
	maksPercobaan    = 6
)

// Dispatcher mengambil antrean dan mengirimnya. Satu goroutine per proses API cukup: pengiriman berjalan
// di luar transaksi stok, jadi transaksi kasir tidak pernah menunggu jaringan.
type Dispatcher struct {
	store *Store
	log   *slog.Logger
	klien *http.Client
	jeda  time.Duration
}

func NewDispatcher(store *Store, log *slog.Logger) *Dispatcher {
	return &Dispatcher{store: store, log: log, klien: &http.Client{Timeout: 10 * time.Second}, jeda: 2 * time.Second}
}

func (d *Dispatcher) Run(ctx context.Context) {
	t := time.NewTicker(d.jeda)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			d.sekali(ctx)
		}
	}
}

func (d *Dispatcher) sekali(ctx context.Context) {
	daftar, err := d.store.Klaim(ctx, batasSekaliKirim)
	if err != nil {
		d.log.Error("webhook: klaim antrean gagal", "err", err)
		return
	}
	for _, k := range daftar {
		err := kirimKe(d.klien, k)
		if err == nil {
			if e := d.store.Tandai(ctx, k.ID, "terkirim", "", nil); e != nil {
				d.log.Error("webhook: tandai terkirim gagal", "id", k.ID, "err", e)
			}
			continue
		}
		galat := err.Error()
		if len(galat) > 500 {
			galat = galat[:500]
		}
		status := "menunggu"
		var berikut *time.Time
		if k.Percobaan >= maksPercobaan {
			status = "gagal"
		} else if i := k.Percobaan - 1; i >= 0 && i < len(jedaUlang) {
			jam := time.Now().Add(jedaUlang[i])
			berikut = &jam
		}
		if e := d.store.Tandai(ctx, k.ID, status, galat, berikut); e != nil {
			d.log.Error("webhook: tandai gagal gagal", "id", k.ID, "err", e)
		}
		d.log.Warn("webhook: kirim gagal", "id", k.ID, "url", k.URL, "percobaan", k.Percobaan, "err", galat)
	}
}

// Ringkas untuk log saat start.
func (d *Dispatcher) String() string { return fmt.Sprintf("webhook dispatcher tiap %s", d.jeda) }
