// NotifyHub: sinyal SSE kotak masuk resep (signal-only, sama pola dengan internal/live/hub.go). Server hanya
// memberi tahu "ada perubahan"; klien mengambil ulang GET /resep. Satu langganan Redis untuk semua klien proses ini.
package pharmext

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const resepChannel = "live:resep"

const (
	resepHeartbeat = 20 * time.Second
	resepMaxStream = 10 * time.Minute
)

type resepPesan struct {
	Tenant uuid.UUID `json:"t"`
	Outlet uuid.UUID `json:"o"`
}

type resepSub struct {
	tenant, outlet uuid.UUID
	ch             chan struct{}
}

// NotifyHub meneruskan pesan Redis Pub/Sub kotak masuk resep ke klien SSE di proses ini.
type NotifyHub struct {
	rdb  *redis.Client
	log  *slog.Logger
	mu   sync.Mutex
	set  map[*resepSub]struct{}
	done chan struct{}
}

func NewNotifyHub(rdb *redis.Client, log *slog.Logger) *NotifyHub {
	return &NotifyHub{rdb: rdb, log: log, set: map[*resepSub]struct{}{}, done: make(chan struct{})}
}

// Beri memberi tahu kotak masuk resep outlet ini berubah. Dipanggil SETELAH commit; kegagalan hanya dicatat.
func (h *NotifyHub) Beri(tenant, outlet uuid.UUID) {
	if h == nil || h.rdb == nil {
		return
	}
	b, _ := json.Marshal(resepPesan{Tenant: tenant, Outlet: outlet})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := h.rdb.Publish(ctx, resepChannel, b).Err(); err != nil {
		h.log.Warn("resep notify", "err", err)
	}
}

// Run berlangganan sampai ctx selesai; terputus → sambung ulang dengan jeda.
func (h *NotifyHub) Run(ctx context.Context) {
	defer close(h.done)
	for ctx.Err() == nil {
		ps := h.rdb.Subscribe(ctx, resepChannel)
		if _, err := ps.Receive(ctx); err != nil {
			_ = ps.Close()
			if ctx.Err() == nil {
				h.log.Warn("resep subscribe", "err", err)
				resepSleep(ctx, 3*time.Second)
			}
			continue
		}
		h.loop(ctx, ps)
		_ = ps.Close()
		h.broadcast(resepPesan{})
	}
}

func (h *NotifyHub) loop(ctx context.Context, ps *redis.PubSub) {
	ch := ps.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case m, ok := <-ch:
			if !ok {
				return
			}
			var msg resepPesan
			if json.Unmarshal([]byte(m.Payload), &msg) == nil {
				h.broadcast(msg)
			}
		}
	}
}

func (h *NotifyHub) broadcast(m resepPesan) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.set {
		if m.Tenant != uuid.Nil && (s.tenant != m.Tenant || s.outlet != m.Outlet) {
			continue
		}
		select {
		case s.ch <- struct{}{}:
		default:
		}
	}
}

func (h *NotifyHub) subscribe(tenant, outlet uuid.UUID) (<-chan struct{}, func()) {
	s := &resepSub{tenant: tenant, outlet: outlet, ch: make(chan struct{}, 1)}
	h.mu.Lock()
	h.set[s] = struct{}{}
	h.mu.Unlock()
	return s.ch, func() {
		h.mu.Lock()
		delete(h.set, s)
		h.mu.Unlock()
	}
}

// Layani = aliran SSE event `resep` (data kosong) untuk satu tenant+outlet. h == nil → 503 (hub belum disiapkan).
func (h *NotifyHub) Layani(w http.ResponseWriter, r *http.Request, tenant, outlet uuid.UUID) {
	if h == nil {
		http.Error(w, "kotak masuk resep belum tersedia", http.StatusServiceUnavailable)
		return
	}
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		http.Error(w, "Aliran tidak didukung.", http.StatusInternalServerError)
		return
	}
	hd := w.Header()
	hd.Set("Content-Type", "text/event-stream")
	hd.Set("Cache-Control", "no-cache, no-transform")
	hd.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	sig, stop := h.subscribe(tenant, outlet)
	defer stop()
	write := func(s string) bool {
		if _, err := fmt.Fprint(w, s); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if !write("retry: 3000\nevent: ready\ndata: {}\n\n") {
		return
	}
	hb := time.NewTicker(resepHeartbeat)
	defer hb.Stop()
	end := time.NewTimer(resepMaxStream)
	defer end.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-end.C:
			return
		case <-h.done:
			return
		case <-sig:
			if !write("event: resep\ndata: {}\n\n") {
				return
			}
		case <-hb.C:
			if !write(": ping\n\n") {
				return
			}
		}
	}
}

func resepSleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
