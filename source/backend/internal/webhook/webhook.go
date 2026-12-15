// Package webhook mengirim peristiwa stok ARUS ke URL milik tenant (dipakai modul Farmasi SIMRS).
// ARUS mencatat movement ke antrean lewat trigger DB, lalu pengirim di proses API mengirim POST bertanda
// tangan HMAC. Penerima tidak perlu polling, dan ARUS tidak menahan transaksi menunggu jaringan.
package webhook

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrTidakAda = tenant belum punya webhook.
var ErrTidakAda = errors.New("webhook belum didaftarkan")

// PeristiwaStok = nama peristiwa untuk setiap movement stok.
const PeristiwaStok = "stok.berubah"

// box menyegel secret webhook di DB. Kunci diturunkan dari JWT_SECRET dengan label tersendiri; AAD = tenant id,
// jadi salinan ciphertext tidak bisa dipindah ke tenant lain.
type box struct{ aead cipher.AEAD }

func newBox(rahasia string) (*box, error) {
	mac := hmac.New(sha256.New, []byte(rahasia))
	mac.Write([]byte("aciraba-webhook-secret-v1"))
	blok, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(blok)
	if err != nil {
		return nil, err
	}
	return &box{aead: aead}, nil
}

func (b *box) segel(isi, aad string) (string, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return base64.RawStdEncoding.EncodeToString(b.aead.Seal(nonce, nonce, []byte(isi), []byte(aad))), nil
}

func (b *box) buka(segel, aad string) (string, error) {
	mentah, err := base64.RawStdEncoding.DecodeString(segel)
	if err != nil {
		return "", err
	}
	if len(mentah) < b.aead.NonceSize() {
		return "", errors.New("ciphertext terlalu pendek")
	}
	isi, err := b.aead.Open(nil, mentah[:b.aead.NonceSize()], mentah[b.aead.NonceSize():], []byte(aad))
	if err != nil {
		return "", err
	}
	return string(isi), nil
}

// Pendaftaran = webhook satu tenant seperti yang boleh dibaca klien (tanpa secret).
type Pendaftaran struct {
	ID     uuid.UUID `json:"id"`
	URL    string    `json:"url"`
	Aktif  bool      `json:"aktif"`
	Dibuat time.Time `json:"dibuat_pada"`
}

// Store = akses tabel webhook lewat fungsi SECURITY DEFINER (RLS tidak membuka tabel ke role aplikasi).
type Store struct {
	pool *pgxpool.Pool
	box  *box
}

func NewStore(pool *pgxpool.Pool, jwtSecret string) (*Store, error) {
	b, err := newBox(jwtSecret)
	if err != nil {
		return nil, err
	}
	return &Store{pool: pool, box: b}, nil
}

func (s *Store) Ambil(ctx context.Context, tenant uuid.UUID) (*Pendaftaran, error) {
	var mentah []byte
	if err := s.pool.QueryRow(ctx, `SELECT simrs_webhook_ambil($1)`, tenant).Scan(&mentah); err != nil {
		return nil, err
	}
	if len(mentah) == 0 {
		return nil, ErrTidakAda
	}
	var p Pendaftaran
	if err := json.Unmarshal(mentah, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// Simpan membuat webhook baru (secret hanya dikembalikan sekali) atau hanya mengganti URL bila sudah ada.
// URL berubah tidak perlu secret baru, jadi kiriman yang sedang berjalan tidak terputus.
func (s *Store) Simpan(ctx context.Context, tenant uuid.UUID, url string) (secret string, dibuat bool, err error) {
	url = strings.TrimSpace(url)
	if len(url) < 10 || len(url) > 500 || !(strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://")) {
		return "", false, fmt.Errorf("url webhook harus http(s) dan panjang 10-500 karakter")
	}
	if p, e := s.Ambil(ctx, tenant); e == nil && p != nil {
		if _, e := s.pool.Exec(ctx, `SELECT simrs_webhook_ubah_url($1,$2)`, tenant, url); e != nil {
			return "", false, e
		}
		return "", false, nil
	}
	secret, err = secretBaru()
	if err != nil {
		return "", false, err
	}
	segel, err := s.box.segel(secret, tenant.String())
	if err != nil {
		return "", false, err
	}
	if _, err := s.pool.Exec(ctx, `SELECT simrs_webhook_simpan($1,$2,$3)`, tenant, url, segel); err != nil {
		return "", false, err
	}
	return secret, true, nil
}

// Rotasi menyiapkan secret baru tanpa memakainya. Pengiriman tetap memakai secret lama sampai Aktifkan dipanggil.
func (s *Store) Rotasi(ctx context.Context, tenant uuid.UUID) (string, error) {
	secret, err := secretBaru()
	if err != nil {
		return "", err
	}
	segel, err := s.box.segel(secret, tenant.String())
	if err != nil {
		return "", err
	}
	var ok bool
	if err := s.pool.QueryRow(ctx, `SELECT simrs_webhook_rotasi($1,$2)`, tenant, segel).Scan(&ok); err != nil {
		return "", err
	}
	if !ok {
		return "", ErrTidakAda
	}
	return secret, nil
}

// Aktifkan memakai secret calon. Panggil setelah penerima menyimpan secret baru.
func (s *Store) Aktifkan(ctx context.Context, tenant uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT simrs_webhook_aktifkan($1)`, tenant).Scan(&ok)
	return ok, err
}

func (s *Store) Hapus(ctx context.Context, tenant uuid.UUID) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT simrs_webhook_hapus($1)`, tenant).Scan(&ok)
	return ok, err
}

func secretBaru() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "whsec_" + base64.RawURLEncoding.EncodeToString(b), nil
}

// Kirim = satu baris antrean yang sudah diklaim pengirim.
type Kirim struct {
	ID        int64
	TenantID  uuid.UUID
	URL       string
	Secret    string
	Peristiwa string
	Isi       json.RawMessage
	Percobaan int
}

func (s *Store) Klaim(ctx context.Context, batas int) ([]Kirim, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, tenant_id, url, secret_enc, peristiwa, isi, percobaan FROM simrs_webhook_klaim($1)`, batas)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Kirim{}
	for rows.Next() {
		var k Kirim
		var segel string
		if err := rows.Scan(&k.ID, &k.TenantID, &k.URL, &segel, &k.Peristiwa, &k.Isi, &k.Percobaan); err != nil {
			return nil, err
		}
		if k.Secret, err = s.box.buka(segel, k.TenantID.String()); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) Tandai(ctx context.Context, id int64, status, galat string, berikut *time.Time) error {
	_, err := s.pool.Exec(ctx, `SELECT simrs_webhook_tandai($1,$2,$3,$4)`, id, status, galat, berikut)
	return err
}

// TandaTangan: HMAC-SHA256(secret, "<unix>.<body>"), dikirim sebagai `t=<unix>,v1=<hex>`.
func TandaTangan(secret string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(fmt.Sprintf("%d.", ts)))
	mac.Write(body)
	return fmt.Sprintf("t=%d,v1=%x", ts, mac.Sum(nil))
}

// kirimKe mengirim satu peristiwa; galat berarti percobaan gagal dan harus diulang.
func kirimKe(hc *http.Client, k Kirim) error {
	isi := k.Isi
	if len(isi) == 0 {
		isi = []byte("{}")
	}
	bungkus, err := json.Marshal(map[string]any{
		"id": k.ID, "peristiwa": k.Peristiwa, "data": json.RawMessage(isi),
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, k.URL, strings.NewReader(string(bungkus)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "aciraba-webhook/1")
	req.Header.Set("X-AruS-Event", k.Peristiwa)
	req.Header.Set("X-AruS-Delivery", fmt.Sprint(k.ID))
	req.Header.Set("X-AruS-Signature", TandaTangan(k.Secret, time.Now().Unix(), bungkus))
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("penerima menjawab %d", resp.StatusCode)
	}
	return nil
}
