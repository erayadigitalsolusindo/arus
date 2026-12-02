// Package push: notifikasi push ke ARUS Mobile lewat Firebase Cloud Messaging (HTTP v1). Autentikasi memakai kunci layanan
// Firebase (file JSON, rahasia, di luar repo): JWT RS256 ditukar dengan access token OAuth2 yang disimpan sampai hampir habis.
package push

import (
	"bytes"
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const fcmScope = "https://www.googleapis.com/auth/firebase.messaging"

// ErrTokenGone = token tidak lagi berlaku (aplikasi dicopot / token diganti): hapus dari DB.
var ErrTokenGone = errors.New("token push tidak berlaku lagi")

// Message = pesan ke satu perangkat. Notifikasi sistem + data (dibaca aplikasi saat diketuk).
type Message struct {
	Title, Body string
	Channel     string // saluran notifikasi Android; kosong = arus_payment
	Data        map[string]string
}

// FCM = klien FCM HTTP v1. Aman dipakai bersamaan.
type FCM struct {
	project  string
	email    string
	key      *rsa.PrivateKey
	tokenURI string
	sendURL  string
	http     *http.Client

	mu  sync.Mutex
	tok string
	exp time.Time
}

type serviceAccount struct {
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

// NewFCM membaca kunci layanan dari file. Mengembalikan (nil, nil) bila project atau file kosong (push mati).
func NewFCM(projectID, keyFile string) (*FCM, error) {
	projectID, keyFile = strings.TrimSpace(projectID), strings.TrimSpace(keyFile)
	if projectID == "" || keyFile == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, fmt.Errorf("push: baca kunci layanan: %w", err)
	}
	return newFCM(projectID, raw)
}

func newFCM(projectID string, raw []byte) (*FCM, error) {
	var sa serviceAccount
	if err := json.Unmarshal(raw, &sa); err != nil || sa.ClientEmail == "" || sa.PrivateKey == "" {
		return nil, errors.New("push: kunci layanan Firebase tidak valid")
	}
	block, _ := pem.Decode([]byte(sa.PrivateKey))
	if block == nil {
		return nil, errors.New("push: kunci pribadi tidak terbaca")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("push: kunci pribadi: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("push: kunci pribadi bukan RSA")
	}
	uri := sa.TokenURI
	if uri == "" {
		uri = "https://oauth2.googleapis.com/token"
	}
	return &FCM{
		project: projectID, email: sa.ClientEmail, key: key, tokenURI: uri,
		sendURL: "https://fcm.googleapis.com/v1/projects/" + url.PathEscape(projectID) + "/messages:send",
		http:    &http.Client{Timeout: 10 * time.Second},
	}, nil
}

// accessToken mengembalikan token OAuth2 yang masih berlaku (menukar JWT bila perlu).
func (f *FCM) accessToken(ctx context.Context) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tok != "" && time.Until(f.exp) > 2*time.Minute {
		return f.tok, nil
	}
	now := time.Now()
	assertion, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": f.email, "scope": fcmScope, "aud": f.tokenURI, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}).SignedString(f.key)
	if err != nil {
		return "", err
	}
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := f.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &out) != nil || out.AccessToken == "" {
		return "", fmt.Errorf("push: token OAuth ditolak (HTTP %d)", resp.StatusCode)
	}
	f.tok, f.exp = out.AccessToken, now.Add(time.Duration(out.ExpiresIn)*time.Second)
	return f.tok, nil
}

// Send mengirim satu pesan. ErrTokenGone bila FCM menyatakan token tidak dikenal/tidak berlaku.
func (f *FCM) Send(ctx context.Context, deviceToken string, m Message) error {
	at, err := f.accessToken(ctx)
	if err != nil {
		return err
	}
	ch := m.Channel
	if ch == "" {
		ch = "arus_payment"
	}
	body, _ := json.Marshal(map[string]any{"message": map[string]any{
		"token":        deviceToken,
		"notification": map[string]string{"title": m.Title, "body": m.Body},
		"data":         m.Data,
		"android": map[string]any{
			"priority":     "HIGH",
			"notification": map[string]string{"channel_id": ch, "sound": "default", "notification_priority": "PRIORITY_HIGH", "visibility": "PUBLIC"},
		},
	}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.sendURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+at)
	req.Header.Set("Content-Type", "application/json")
	resp, err := f.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	// UNREGISTERED (404) = token mati; INVALID_ARGUMENT pada field token = token rusak. Keduanya: buang token.
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode == http.StatusBadRequest && bytes.Contains(rb, []byte("registration token"))) {
		return ErrTokenGone
	}
	if len(rb) > 300 {
		rb = rb[:300]
	}
	return fmt.Errorf("push: FCM HTTP %d: %s", resp.StatusCode, rb)
}
