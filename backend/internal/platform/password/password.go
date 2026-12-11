// Package password hashes passwords with argon2id, the current OWASP
// recommendation. A hash is slow and memory-hungry on purpose: if the users
// table ever leaks, guessing passwords from it costs an attacker real money.
//
// Hashes are stored in the standard "PHC" text format, which carries its own
// parameters and salt:
//
//	$argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>
//
// so the parameters can be raised later without breaking old hashes.
package password

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// OWASP's minimum argon2id configuration: 19 MiB memory, 2 passes, 1 thread.
const (
	memoryKiB = 19 * 1024
	passes    = 2
	threads   = 1
	saltLen   = 16
	hashLen   = 32
)

var b64 = base64.RawStdEncoding

// Every hash needs memoryKiB of RAM while it runs, so a burst of logins could
// use up the whole server. At most 4 run at once; the rest wait their turn.
var slots = make(chan struct{}, 4)

func idKey(plain string, salt []byte, time, memory uint32, par uint8, keyLen uint32) []byte {
	slots <- struct{}{}
	defer func() { <-slots }()
	return argon2.IDKey([]byte(plain), salt, time, memory, par, keyLen)
}

// Hash returns a PHC-formatted argon2id hash with a fresh random salt.
func Hash(plain string) string {
	salt := make([]byte, saltLen)
	rand.Read(salt) // never fails (crypto/rand panics instead on broken systems)
	sum := idKey(plain, salt, passes, memoryKiB, threads, hashLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memoryKiB, passes, threads, b64.EncodeToString(salt), b64.EncodeToString(sum))
}

var errMalformed = errors.New("password: malformed hash")

// Verify reports whether plain matches the stored hash. The comparison takes
// the same time however many bytes match, so timing leaks nothing.
func Verify(plain, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errMalformed
	}
	var version int
	var memory, time uint32
	var par uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errMalformed
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &par); err != nil {
		return false, errMalformed
	}
	salt, err1 := b64.DecodeString(parts[4])
	want, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false, errMalformed
	}
	got := idKey(plain, salt, time, memory, par, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
