package password

import (
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	h := Hash("correct horse battery staple")
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected format: %s", h)
	}
	if strings.Contains(h, "horse") {
		t.Fatal("hash contains the password")
	}
	if ok, err := Verify("correct horse battery staple", h); !ok || err != nil {
		t.Fatalf("right password rejected: %v %v", ok, err)
	}
	if ok, _ := Verify("correct horse battery stapler", h); ok {
		t.Fatal("wrong password accepted")
	}
}

func TestSamePasswordGetsDifferentHashes(t *testing.T) {
	if Hash("hunter22") == Hash("hunter22") {
		t.Fatal("salt is not random: equal passwords would be visible in a leaked table")
	}
}

func TestVerifyRejectsMalformedHashes(t *testing.T) {
	for _, h := range []string{"", "plain", "$argon2id$v=19$m=1,t=1,p=1$$", "$bcrypt$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA"} {
		if ok, err := Verify("x", h); ok || err == nil {
			t.Errorf("%q: expected an error", h)
		}
	}
}
