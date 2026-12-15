package ias

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"
)

// Error = penolakan dari IAS; Code = isi `error`-nya (mis. JOURNAL_POSTED, PERIOD_CLOSED, invalid_credentials).
type Error struct {
	Status int
	Code   string
}

func (e *Error) Error() string { return fmt.Sprintf("IAS menjawab %d %s", e.Status, e.Code) }

func hasCode(err error, code string) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == code
}

func hasStatus(err error, status int) bool {
	var e *Error
	return errors.As(err, &e) && e.Status == status
}

// ErrUnreachable = IAS tidak bisa dihubungi, sedang galat, atau jawabannya tidak dikenal (dicoba lagi nanti).
var ErrUnreachable = errors.New("IAS tidak bisa dihubungi")

type creds struct{ KeyID, Secret string }

type client struct {
	base string // origin IAS tanpa garis miring akhir
	http *http.Client
}

// sign: hex(HMAC-SHA256(secret, ts \n METHOD \n RequestURI \n sha256hex(body))), sesuai dokumentasi API IAS.
func sign(secret, ts, method, uri string, body []byte) string {
	h := sha256.Sum256(body)
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "\n" + method + "\n" + uri + "\n" + hex.EncodeToString(h[:])))
	return hex.EncodeToString(m.Sum(nil))
}

// call menandatangani dan mengirim satu permintaan. Batas laju (429) ditunggu sesuai Retry-After, maks 3 kali.
func (c *client) call(ctx context.Context, cr creds, method, path string, in, out any) (int, error) {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return 0, err
		}
	}
	for try := 0; ; try++ {
		req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
		if err != nil {
			return 0, err
		}
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		req.Header.Set("X-Siak-Key", cr.KeyID)
		req.Header.Set("X-Siak-Timestamp", ts)
		req.Header.Set("X-Siak-Signature", sign(cr.Secret, ts, method, req.URL.RequestURI(), body))
		req.Header.Set("Content-Type", "application/json")
		res, err := c.http.Do(req)
		if err != nil {
			return 0, fmt.Errorf("%w: %v", ErrUnreachable, err)
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		res.Body.Close()
		if err != nil {
			return 0, fmt.Errorf("%w: %v", ErrUnreachable, err)
		}
		if res.StatusCode == http.StatusTooManyRequests && try < 3 {
			wait, _ := strconv.Atoi(res.Header.Get("Retry-After"))
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			case <-time.After(time.Duration(min(max(wait, 1), 60)) * time.Second):
			}
			continue
		}
		if res.StatusCode >= 300 {
			var e struct {
				Error string `json:"error"`
			}
			if res.StatusCode >= 500 || res.StatusCode == http.StatusTooManyRequests || json.Unmarshal(raw, &e) != nil || e.Error == "" {
				return res.StatusCode, fmt.Errorf("%w: HTTP %d", ErrUnreachable, res.StatusCode)
			}
			return res.StatusCode, &Error{Status: res.StatusCode, Code: e.Error}
		}
		if out != nil {
			if err := json.Unmarshal(raw, out); err != nil {
				return res.StatusCode, fmt.Errorf("%w: jawaban tidak dikenal: %v", ErrUnreachable, err)
			}
		}
		return res.StatusCode, nil
	}
}

// Account = akun IAS yang bisa dipilih pada pemetaan (aktif, bukan induk).
type Account struct {
	Code  string `json:"code"`
	Name  string `json:"name"`
	Class string `json:"class"`
}

func (c *client) accounts(ctx context.Context, cr creds) ([]Account, error) {
	var res struct {
		Accounts []struct {
			Account
			IsGroup bool `json:"is_group"`
			Active  bool `json:"active"`
		} `json:"accounts"`
	}
	if _, err := c.call(ctx, cr, http.MethodGet, "/api/v1/accounts", nil, &res); err != nil {
		return nil, err
	}
	out := []Account{}
	for _, a := range res.Accounts {
		if a.Active && !a.IsGroup {
			out = append(out, a.Account)
		}
	}
	return out, nil
}

// remoteCompany = perusahaan IAS pemilik kunci API.
type remoteCompany struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func (c *client) company(ctx context.Context, cr creds) (x remoteCompany, err error) {
	_, err = c.call(ctx, cr, http.MethodGet, "/api/v1/company", nil, &x)
	return
}

// remoteJournal = jurnal menurut IAS.
type remoteJournal struct {
	Number         *string `json:"number"`
	Status         string  `json:"status"`
	Total          string  `json:"total"`
	ReversalStatus *string `json:"reversal_status"`
	Lines          []Line  `json:"lines"`
}

type journalBody struct {
	Source string `json:"source,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Date   string `json:"date"`
	Memo   string `json:"memo"`
	Lines  []Line `json:"lines"`
}

const apiSource = "arus"

func journalPath(ref string) string {
	return "/api/v1/journals/" + apiSource + "/" + url.PathEscape(ref)
}

func (c *client) get(ctx context.Context, cr creds, ref string) (j remoteJournal, err error) {
	_, err = c.call(ctx, cr, http.MethodGet, journalPath(ref), nil, &j)
	return
}

// create: created=false bila ref sudah pernah masuk (isi lama dikembalikan, tidak ditimpa).
func (c *client) create(ctx context.Context, cr creds, ref string, b journalBody) (j remoteJournal, created bool, err error) {
	b.Source, b.Ref = apiSource, ref
	status, err := c.call(ctx, cr, http.MethodPost, "/api/v1/journals", b, &j)
	return j, status == http.StatusCreated, err
}

func (c *client) update(ctx context.Context, cr creds, ref string, b journalBody) (j remoteJournal, err error) {
	_, err = c.call(ctx, cr, http.MethodPut, journalPath(ref), b, &j)
	return
}

func (c *client) remove(ctx context.Context, cr creds, ref string) error {
	_, err := c.call(ctx, cr, http.MethodDelete, journalPath(ref), nil, nil)
	return err
}

// check memastikan kunci benar dan punya ketiga scope (master:read, journal:read, journal:write) tanpa menulis apa pun.
func (c *client) check(ctx context.Context, cr creds) error {
	if _, err := c.accounts(ctx, cr); err != nil {
		return err
	}
	const none = "cek-koneksi"
	if _, err := c.get(ctx, cr, none); err != nil && !hasStatus(err, http.StatusNotFound) {
		return err
	}
	if _, err := c.update(ctx, cr, none, journalBody{Date: "2000-01-01", Lines: []Line{}}); err != nil && !hasStatus(err, http.StatusNotFound) {
		return err
	}
	return nil
}
