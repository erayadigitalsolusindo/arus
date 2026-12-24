package auth

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

// Sesi yang terus dirotasi hidup lebih lama dari indeks usr:<uid> yang dibuat saat login. Rotasi harus memulihkan dan
// memperpanjang indeks itu, supaya RevokeUser (ganti/reset password, reset 2FA) tetap mencabut sesinya.
func TestRotateKeepsUserIndexForRevoke(t *testing.T) {
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL tidak di-set")
	}
	opt, err := redis.ParseURL(url)
	if err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(opt)
	t.Cleanup(func() { _ = rdb.Close() })
	ctx := context.Background()
	s := NewSessions(rdb)

	for name, age := range map[string]func(key string) error{
		"indeks habis":        func(key string) error { return rdb.Del(ctx, key).Err() },
		"indeks hampir habis": func(key string) error { return rdb.Expire(ctx, key, time.Minute).Err() },
	} {
		t.Run(name, func(t *testing.T) {
			uid := "uji-" + uuid.NewString()
			t.Cleanup(func() { _ = s.RevokeUser(ctx, uid) })
			tok, err := s.Create(ctx, uid, true)
			if err != nil {
				t.Fatal(err)
			}
			if err := age("usr:" + uid); err != nil {
				t.Fatal(err)
			}
			res, err := s.Rotate(ctx, tok)
			if err != nil || res.Status != RotateOK {
				t.Fatalf("rotasi: status = %v, err = %v", res.Status, err)
			}
			if ttl := rdb.TTL(ctx, "usr:"+uid).Val(); ttl < RefreshTTLRemember-time.Minute {
				t.Errorf("TTL usr: = %v, want ±%v", ttl, RefreshTTLRemember)
			}
			if err := s.RevokeUser(ctx, uid); err != nil {
				t.Fatal(err)
			}
			res, err = s.Rotate(ctx, res.Token)
			if err != nil || res.Status != RotateInvalid {
				t.Fatalf("refresh setelah RevokeUser: status = %v, err = %v, want RotateInvalid", res.Status, err)
			}
		})
	}
}
