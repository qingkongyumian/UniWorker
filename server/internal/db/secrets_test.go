package db

import (
	"context"
	"strings"
	"testing"
)

func TestSecretRoundTrip(t *testing.T) {
	s := &Store{}
	s.SetSecretKey("k1")
	enc, err := s.encryptSecret("sk-live-123")
	if err != nil || strings.Contains(enc, "sk-live") || !strings.HasPrefix(enc, secretPrefix) {
		t.Fatalf("bad ciphertext %q %v", enc, err)
	}
	if got, err := s.decryptSecret(enc); err != nil || got != "sk-live-123" {
		t.Fatalf("roundtrip %q %v", got, err)
	}
	s.SetSecretKey("other")
	if _, err := s.decryptSecret(enc); err == nil {
		t.Fatal("wrong key must fail")
	}
	if got, _ := s.decryptSecret("legacy"); got != "legacy" {
		t.Fatal("legacy plaintext passthrough")
	}
	s2 := &Store{}
	if _, err := s2.encryptSecret("x"); err == nil {
		t.Fatal("must refuse plaintext storage without key")
	}
	_ = context.Background()
}
