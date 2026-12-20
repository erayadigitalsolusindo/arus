package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const erayaProviderID = "eraya"

var (
	ErrErayaDisabled       = errors.New("login eraya tidak dikonfigurasi")
	ErrErayaProvisiMati    = errors.New("pembuatan akun SSO belum diaktifkan")
	ErrErayaProvisiDitolak = errors.New("SSO menolak pembuatan akun")
	ErrErayaJauh           = errors.New("SSO tidak menjawab")
)

// Eraya = klien OIDC untuk SSO Eraya (Authorization Code + PKCE). SPA mengarahkan pengguna ke Issuer, lalu
// menukar `code` lewat server (Exchange) dan memakai id_token-nya seperti token Google (Verifier).
type Eraya struct {
	Issuer, ClientID, ClientSecret string
	Verifier                       GoogleVerifier
	http                           *http.Client
	provisi                        string // token mesin-ke-mesin untuk membuat akun SSO dari profil pengguna
}

// WithProvisi memasang token provisioning (kosong = tombol "Jadikan Login SSO" mati). Nil-safe.
func (e *Eraya) WithProvisi(token string) *Eraya {
	if e != nil {
		e.provisi = strings.TrimSpace(token)
	}
	return e
}

// SiapProvisi: akun SSO bisa dibuat dari aplikasi ini.
func (e *Eraya) SiapProvisi() bool { return e != nil && e.provisi != "" }

// AlamatIssuer = issuer yang dipakai sebagai bagian identitas ikatan (provider, subject).
func (e *Eraya) AlamatIssuer() string {
	if e == nil {
		return ""
	}
	return e.Issuer
}

// BuatPengguna meminta issuer membuat akun SSO bernama `nama` dengan surel `surel`; `ref` = ID pengguna di ARUS,
// dicatat SSO sebagai asal akun.
// Akun yang surelnya sudah ada tidak dibuat ulang; sandi sementara hanya kembali untuk akun baru.
func (e *Eraya) BuatPengguna(ctx context.Context, nama, surel, ref string) (sub, sandi string, baru bool, err error) {
	if !e.SiapProvisi() {
		return "", "", false, ErrErayaProvisiMati
	}
	badan, _ := json.Marshal(map[string]string{"nama": nama, "surel": surel, "aplikasi": "arus", "ref": ref})
	ctx, batal := context.WithTimeout(ctx, 10*time.Second)
	defer batal()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.Issuer+"/api/v1/provisioning/pengguna", bytes.NewReader(badan))
	if err != nil {
		return "", "", false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.provisi)
	res, err := e.http.Do(req)
	if err != nil {
		return "", "", false, ErrErayaJauh
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		var g struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&g)
		return "", "", false, fmt.Errorf("%w: %s", ErrErayaProvisiDitolak, g.Error)
	}
	var out struct {
		Sub            string `json:"sub"`
		SandiSementara string `json:"sandi_sementara"`
		Baru           bool   `json:"baru"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out); err != nil || out.Sub == "" {
		return "", "", false, ErrGoogleInvalidToken
	}
	return out.Sub, out.SandiSementara, out.Baru, nil
}

// NewEraya mengembalikan nil (fitur mati) bila issuer atau client ID kosong. ClientSecret kosong = client publik.
func NewEraya(issuer, clientID, clientSecret string) *Eraya {
	issuer, clientID = strings.TrimRight(strings.TrimSpace(issuer), "/"), strings.TrimSpace(clientID)
	if issuer == "" || clientID == "" {
		return nil
	}
	v := &googleVerifier{
		audiences: []string{clientID}, issuers: []string{issuer},
		client: &http.Client{Timeout: 10 * time.Second}, url: issuer + "/.well-known/jwks.json", now: time.Now,
	}
	return &Eraya{Issuer: issuer, ClientID: clientID, ClientSecret: strings.TrimSpace(clientSecret), Verifier: v, http: v.client}
}

// Exchange menukar authorization code dengan id_token. Galat penolakan dari Eraya (code salah/kedaluwarsa) = ErrGoogleInvalidToken.
func (e *Eraya) Exchange(ctx context.Context, code, verifier, redirectURI string) (string, error) {
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier},
		"redirect_uri": {redirectURI}, "client_id": {e.ClientID},
	}
	if e.ClientSecret != "" {
		form.Set("client_secret", e.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.Issuer+"/oauth/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := e.http.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 {
		return "", errors.New("eraya token: status " + res.Status)
	}
	var out struct {
		IDToken string `json:"id_token"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out) != nil || out.IDToken == "" {
		return "", ErrGoogleInvalidToken
	}
	return out.IDToken, nil
}
