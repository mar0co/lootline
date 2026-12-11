package keycrypt

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

func newBox(t *testing.T) *Box {
	t.Helper()
	key := make([]byte, 32)
	rand.Read(key)
	b, err := New(base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRoundTrip(t *testing.T) {
	b := newBox(t)
	sealed := b.Seal([]byte("ABCDE-FGHIJ-KLMNO"))
	if bytes.Contains(sealed, []byte("ABCDE")) {
		t.Fatal("plaintext visible in ciphertext")
	}
	got, err := b.Open(sealed)
	if err != nil || string(got) != "ABCDE-FGHIJ-KLMNO" {
		t.Fatalf("Open = %q, %v", got, err)
	}
	if bytes.Equal(sealed, b.Seal([]byte("ABCDE-FGHIJ-KLMNO"))) {
		t.Fatal("same plaintext must encrypt differently each time (random nonce)")
	}
}

func TestTamperingAndWrongKeyFail(t *testing.T) {
	b := newBox(t)
	sealed := b.Seal([]byte("secret"))
	sealed[len(sealed)-1] ^= 1
	if _, err := b.Open(sealed); err == nil {
		t.Fatal("tampered ciphertext must not decrypt")
	}
	if _, err := newBox(t).Open(b.Seal([]byte("secret"))); err == nil {
		t.Fatal("a different key must not decrypt")
	}
}

func TestRejectsBadKeys(t *testing.T) {
	for _, k := range []string{"", "not base64!", base64.StdEncoding.EncodeToString([]byte("too short"))} {
		if _, err := New(k); err == nil {
			t.Errorf("New(%q) should fail", k)
		}
	}
}
