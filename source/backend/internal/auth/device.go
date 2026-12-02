package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"aciraba/internal/platform/httpx"
)

// Header perangkat yang dikirim ARUS Mobile; dipakai untuk inventaris perangkat, pencabutan, dan versi minimum.
const (
	HeaderDeviceID    = "X-Device-Id"
	HeaderDeviceModel = "X-Device-Model"
	HeaderDeviceOS    = "X-Device-Os"
	HeaderAppVersion  = "X-App-Version"

	// SettingMobileMinVersion = key app_settings versi minimum klien native (string `a.b.c[+build]`).
	SettingMobileMinVersion = "mobile.min_version"
	minVersionTTL           = time.Minute
)

var deviceIDRe = regexp.MustCompile(`^[0-9A-Za-z-]{16,64}$`)

type deviceInfo struct {
	ID, Model, OS, Version string
	Build                  int
}

func clip(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// deviceOf membaca header perangkat; ID tak valid/kosong = perangkat tak dikenal (tidak dicatat).
func deviceOf(r *http.Request) deviceInfo {
	d := deviceInfo{
		ID: r.Header.Get(HeaderDeviceID), Model: clip(r.Header.Get(HeaderDeviceModel), 64),
		OS: clip(r.Header.Get(HeaderDeviceOS), 32), Version: clip(r.Header.Get(HeaderAppVersion), 32),
	}
	if !deviceIDRe.MatchString(d.ID) {
		d.ID = ""
	}
	if _, b, ok := strings.Cut(d.Version, "+"); ok {
		d.Build, _ = strconv.Atoi(b)
	}
	return d
}

// CompareVersions membandingkan `a.b.c[+build]`; >0 bila a lebih baru. Build hanya dibandingkan bila kedua sisi punya.
func CompareVersions(a, b string) int {
	nums := func(v string) []int {
		var out []int
		for _, p := range strings.FieldsFunc(strings.SplitN(v, "+", 2)[0], func(r rune) bool { return r == '.' || r == '-' }) {
			n, _ := strconv.Atoi(strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' {
					return r
				}
				return -1
			}, p))
			out = append(out, n)
		}
		return out
	}
	x, y := nums(a), nums(b)
	for i := 0; i < max(len(x), len(y)); i++ {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			return p - q
		}
	}
	if strings.Contains(a, "+") && strings.Contains(b, "+") {
		return atoiAfterPlus(a) - atoiAfterPlus(b)
	}
	return 0
}

func atoiAfterPlus(v string) int {
	_, b, _ := strings.Cut(v, "+")
	n, _ := strconv.Atoi(b)
	return n
}

// minVersion = versi minimum dengan cache singkat; gagal baca = tanpa batas (jangan mengunci semua orang karena DB sesaat).
type minVersion struct {
	mu   sync.Mutex
	val  string
	at   time.Time
	read func(ctx context.Context) ([]byte, error)
}

func (m *minVersion) get(ctx context.Context) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if time.Since(m.at) < minVersionTTL {
		return m.val
	}
	m.at = time.Now()
	var v string
	raw, err := m.read(ctx)
	switch {
	case err == nil && json.Unmarshal(raw, &v) == nil:
		m.val = v
	case err == nil || errors.Is(err, pgx.ErrNoRows):
		m.val = ""
	}
	return m.val
}

// deviceOK dipanggil sebelum sesi native dikirim: menolak versi di bawah minimum dan perangkat yang dicabut, lalu
// mencatat perangkat. shortcut: token akses yang sudah terbit tetap berlaku ≤15 menit setelah pencabutan; refresh
// berikutnya ditolak.
func (h *Handler) deviceOK(w http.ResponseWriter, r *http.Request, s *Session) bool {
	if !isNative(r) {
		return true
	}
	d := deviceOf(r)
	if min := h.minVer.get(r.Context()); min != "" && (d.Version == "" || CompareVersions(d.Version, min) < 0) {
		httpx.Error(w, http.StatusUpgradeRequired, "APP_UPDATE_REQUIRED", "Versi aplikasi terlalu lama. Perbarui ARUS Mobile ke versi "+min+" atau lebih baru.")
		return false
	}
	if d.ID == "" {
		return true
	}
	tid, e1 := uuid.Parse(s.Tenant.ID)
	uid, e2 := uuid.Parse(s.User.ID)
	if e1 != nil || e2 != nil {
		return true
	}
	var revoked bool
	err := h.svc.Pool.QueryRow(r.Context(), `SELECT app_device_touch($1, $2, $3, $4, $5, $6, $7, $8)`,
		tid, uid, d.ID, d.Model, d.OS, d.Version, d.Build, httpx.ClientIP(r)).Scan(&revoked)
	if err != nil {
		h.Log.Error("catat perangkat", "err", err) // pencatatan inventaris tidak boleh menghalangi login
		return true
	}
	if revoked {
		httpx.Error(w, http.StatusForbidden, "DEVICE_REVOKED", "Perangkat ini dicabut aksesnya. Hubungi administrator.")
		return false
	}
	return true
}
