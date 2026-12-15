// Command tenantfarmasi membuat tenant ARUS khusus farmasi rumah sakit: empat outlet depo, satuan, kategori,
// contoh obat, lalu satu kredensial API. Semua tulisan lewat API ARUS, jadi stok, audit, dan izin berlaku
// seperti data sungguhan. Aman dijalankan ulang: data yang sudah ada dilewati.
//
//	cd source/backend
//	go run ./cmd/tenantfarmasi -yes
//
// Env: MIGRATE_DATABASE_URL, JWT_SECRET, SEED_API_URL (bawaan http://127.0.0.1:8080),
// FARMASI_EMAIL (bawaan farmasi@eraya.local), FARMASI_PASSWORD (bawaan demolocal1234),
// FARMASI_NAMA (bawaan "Farmasi RSU Eraya"), KELUAR (bawaan farmasi_cred.json).
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"aciraba/internal/extapi"
)

type klien struct {
	base, origin, email, pass, tok string
	hc                             *http.Client
}

func (k *klien) raw(method, path string, body any) (int, []byte, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, k.base+path, rd)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", k.origin)
	req.Header.Set("X-Requested-With", "tenantfarmasi")
	if k.tok != "" {
		req.Header.Set("Authorization", "Bearer "+k.tok)
	}
	res, err := k.hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return res.StatusCode, b, err
}

func (k *klien) do(method, path string, body, out any) error {
	st, b, err := k.raw(method, path, body)
	if err != nil {
		return err
	}
	if st < 200 || st > 299 {
		return fmt.Errorf("%s %s: HTTP %d: %s", method, path, st, ringkas(b))
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

func (k *klien) login() error {
	var r struct {
		Token string `json:"access_token"`
	}
	if err := k.do("POST", "/auth/login", map[string]string{"email": k.email, "password": k.pass}, &r); err != nil {
		return err
	}
	if r.Token == "" {
		return errors.New("login tidak mengembalikan token")
	}
	k.tok = r.Token
	return nil
}

func ringkas(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

type depo struct {
	Kode, Nama, Alamat string
	ID                 string
}

func main() {
	yes := flag.Bool("yes", false, "eksekusi (tanpa ini hanya cek koneksi)")
	flag.Parse()
	_ = godotenv.Load()
	if err := run(*yes); err != nil {
		log.Fatal(err)
	}
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func run(yes bool) error {
	ctx := context.Background()
	k := &klien{
		base:   strings.TrimRight(env("SEED_API_URL", "http://127.0.0.1:8080"), "/"),
		origin: env("SEED_ORIGIN", strings.Split(env("CORS_ORIGINS", "http://localhost:5200"), ",")[0]),
		email:  strings.ToLower(env("FARMASI_EMAIL", "farmasi@eraya.local")),
		pass:   env("FARMASI_PASSWORD", "demolocal1234"),
		hc:     &http.Client{Timeout: 60 * time.Second},
	}
	if st, _, err := k.raw("GET", "/healthz", nil); err != nil || st != 200 {
		return fmt.Errorf("API ARUS tidak sehat di %s: %v", k.base, err)
	}
	if !yes {
		fmt.Println("DRY-RUN: API ARUS terjangkau. Jalankan lagi dengan -yes untuk membuat tenant.")
		return nil
	}
	pool, err := pgxpool.New(ctx, os.Getenv("MIGRATE_DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	fmt.Println("1/4 Menyiapkan tenant & outlet utama …")
	var tenant uuid.UUID
	err = k.do("POST", "/auth/register", map[string]any{
		"business_name": env("FARMASI_NAMA", "Farmasi RSU Eraya"), "owner_name": "Apoteker Penanggung Jawab",
		"email": k.email, "phone": "081200000001", "outlet_name": "Gudang Farmasi",
		"password": k.pass, "accept_terms": true,
	}, nil)
	if err != nil {
		fmt.Println("   email sudah terdaftar; melanjutkan tenant yang ada")
	}
	if e := pool.QueryRow(ctx, `SELECT t.id FROM tenants t JOIN users u ON u.tenant_id = t.id
		WHERE lower(u.email) = $1 AND t.active LIMIT 1`, k.email).Scan(&tenant); e != nil {
		if err != nil {
			return fmt.Errorf("daftar tenant: %w", err)
		}
		return fmt.Errorf("tenant tidak ditemukan setelah daftar: %w", e)
	}
	if err := k.login(); err != nil {
		return err
	}

	fmt.Println("2/4 Menyiapkan depo …")
	depoList := []depo{
		{Kode: "gudang", Nama: "Gudang Farmasi", Alamat: "Gedung Farmasi Lt. 1"},
		{Kode: "rawat_jalan", Nama: "Depo Rawat Jalan", Alamat: "Poliklinik Lt. 1"},
		{Kode: "rawat_inap", Nama: "Depo Rawat Inap", Alamat: "Rawat Inap Lt. 2"},
		{Kode: "igd", Nama: "Depo IGD", Alamat: "IGD Lt. 1"},
	}
	ada, err := daftarOutlet(k)
	if err != nil {
		return err
	}
	// Outlet bawaan pendaftaran berkode "main"; pakai sebagai gudang agar tidak ada depo kembar.
	if ada["gudang"] == "" && ada["main"] != "" {
		ada["gudang"] = ada["main"]
	}
	for i := range depoList {
		d := &depoList[i]
		if id := ada[d.Kode]; id != "" {
			d.ID = id
			continue
		}
		var m struct{ ID string }
		if err := k.do("POST", "/outlets", map[string]any{
			"code": d.Kode, "name": d.Nama, "timezone": "Asia/Jakarta",
			"tax_store_pct": 0, "tax_gov_pct": 0, "address": d.Alamat,
			"phone": "0293000222", "receipt_footer": "Semoga lekas sembuh",
		}, &m); err != nil {
			return fmt.Errorf("outlet %s: %w", d.Nama, err)
		}
		d.ID = m.ID
	}
	if err := k.do("PUT", "/outlets/"+depoList[0].ID, map[string]any{
		"code": "gudang", "name": "Gudang Farmasi", "timezone": "Asia/Jakarta", "active": true,
		"tax_store_pct": 0, "tax_gov_pct": 0, "address": depoList[0].Alamat,
		"phone": "0293000222", "receipt_footer": "Semoga lekas sembuh",
	}, nil); err != nil {
		return fmt.Errorf("ubah outlet gudang: %w", err)
	}

	fmt.Println("3/4 Menyiapkan satuan, kategori, dan contoh obat …")
	satuan, err := daftarKatalog(k, "/catalog/units")
	if err != nil {
		return err
	}
	for _, n := range []string{"Tablet", "Kapsul", "Botol", "Tube", "Sachet", "Ampul"} {
		if satuan[n] != "" {
			continue
		}
		var m struct{ ID string }
		if err := k.do("POST", "/catalog/units", map[string]any{"name": n}, &m); err != nil {
			return fmt.Errorf("satuan %s: %w", n, err)
		}
		satuan[n] = m.ID
	}
	kategori, err := daftarKatalog(k, "/catalog/categories")
	if err != nil {
		return err
	}
	for _, n := range []string{"Obat", "Alkes"} {
		if kategori[n] != "" {
			continue
		}
		var m struct{ ID string }
		if err := k.do("POST", "/catalog/categories", map[string]any{"name": n}, &m); err != nil {
			return fmt.Errorf("kategori %s: %w", n, err)
		}
		kategori[n] = m.ID
	}
	obat := []struct {
		SKU, Nama, Satuan string
		HPP, Jual         int
	}{
		{"PAR-500", "Paracetamol 500 mg", "Tablet", 120, 300},
		{"AMX-500", "Amoksisilin 500 mg", "Kapsul", 450, 900},
		{"CTM-4", "Klorfeniramin Maleat 4 mg", "Tablet", 90, 250},
		{"ORS-200", "Oralit 200 ml", "Sachet", 900, 1800},
		{"RL-500", "Ringer Laktat 500 ml", "Botol", 8500, 15000},
		{"HCT-1", "Salep Hidrokortison 1%", "Tube", 6000, 11000},
	}
	jumlah := 0
	for _, o := range obat {
		if err := k.do("POST", "/items", map[string]any{
			"sku": o.SKU, "name": o.Nama, "cost": o.HPP, "sell_price": o.Jual,
			"unit_id": satuan[o.Satuan], "category_id": kategori["Obat"], "min_stock": 10,
		}, nil); err != nil {
			if s := err.Error(); strings.Contains(s, "SKU") || strings.Contains(s, "sudah") || strings.Contains(s, "409") {
				continue // sudah ada dari jalan sebelumnya
			}
			return fmt.Errorf("obat %s: %w", o.Nama, err)
		}
		jumlah++
	}

	fmt.Println("4/4 Membuat kredensial API …")
	var admin, owner uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM platform_admins WHERE active ORDER BY created_at LIMIT 1`).Scan(&admin); err != nil {
		return fmt.Errorf("platform admin aktif tidak ditemukan: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT u.id FROM users u JOIN roles r ON r.tenant_id = u.tenant_id AND r.id = u.role_id
		WHERE u.tenant_id = $1 AND u.active AND r.is_system ORDER BY u.created_at LIMIT 1`, tenant).Scan(&owner); err != nil {
		return fmt.Errorf("pengguna pemilik tenant tidak ditemukan: %w", err)
	}
	store, err := extapi.NewStore(pool, os.Getenv("JWT_SECRET"))
	if err != nil {
		return err
	}
	// Satu tenant hanya boleh punya satu kredensial aktif untuk SIMRS; kredensial lama dinonaktifkan.
	if tag, err := pool.Exec(ctx, `UPDATE api_credentials SET active = false
		WHERE tenant_id = $1 AND label = 'SIMRS Farmasi' AND active`, tenant); err != nil {
		return fmt.Errorf("nonaktifkan kredensial lama: %w", err)
	} else if tag.RowsAffected() > 0 {
		fmt.Printf("   %d kredensial lama dinonaktifkan\n", tag.RowsAffected())
	}
	cred, err := store.CreateCredential(ctx, admin, extapi.CredentialInput{
		TenantID: tenant, UserID: owner, OutletID: uuid.MustParse(depoList[0].ID),
		Label: "SIMRS Farmasi", IPAllowlist: []string{"127.0.0.1", "::1"}, RateLimit: 600,
	})
	if err != nil {
		return fmt.Errorf("kredensial: %w", err)
	}

	keluar := env("KELUAR", "farmasi_cred.json")
	hasil := map[string]any{
		"tenant_id": tenant, "tenant": env("FARMASI_NAMA", "Farmasi RSU Eraya"),
		"obat": jumlah, "key_id": cred.KeyID, "secret": cred.Secret,
	}
	for _, d := range depoList {
		hasil["outlet_"+d.Kode] = d.ID
	}
	b, _ := json.MarshalIndent(hasil, "", "  ")
	if err := os.WriteFile(keluar, b, 0o600); err != nil {
		return err
	}
	fmt.Printf("Selesai. Tenant %s, %d obat baru, 4 depo. Kredensial ditulis ke %s (mode 600).\n", tenant, jumlah, keluar)
	return nil
}

// daftarOutlet membaca outlet yang sudah ada (kode -> id), supaya perintah aman dijalankan ulang.
func daftarOutlet(k *klien) (map[string]string, error) {
	var r struct {
		Outlets []struct{ ID, Code string } `json:"outlets"`
	}
	if err := k.do("GET", "/outlets", nil, &r); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, o := range r.Outlets {
		out[o.Code] = o.ID
	}
	return out, nil
}

// daftarKatalog membaca satuan/kategori (nama -> id).
func daftarKatalog(k *klien, path string) (map[string]string, error) {
	var r struct {
		Data []struct{ ID, Name string } `json:"data"`
	}
	if err := k.do("GET", path, nil, &r); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, x := range r.Data {
		out[x.Name] = x.ID
	}
	return out, nil
}
