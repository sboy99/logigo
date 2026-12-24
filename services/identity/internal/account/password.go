package account

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// The argon2id cost, one of OWASP's recommended minimums. Every hash records the
// values it was made with, so they can be raised later.
const (
	argonMemoryKiB = 19 * 1024
	argonPasses    = 2
	argonThreads   = 1
	saltBytes      = 16
	keyBytes       = 32
)

// hashPassword returns a salted argon2id hash in the PHC string format:
// $argon2id$v=19$m=…,t=…,p=…$salt$key
func hashPassword(password string) string {
	salt := make([]byte, saltBytes)
	// Read never fails: it crashes the program instead.
	_, _ = rand.Read(salt)
	key := argon2.IDKey([]byte(password), salt, argonPasses, argonMemoryKiB, argonThreads, keyBytes)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonPasses, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key))
}

var errMalformedHash = errors.New("malformed password hash")

// verifyPassword reports whether password is the one hash was made from, doing
// the work the hash records.
func verifyPassword(password, hash string) (bool, error) {
	// The leading $ makes the first part empty.
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false, errMalformedHash
	}
	var memoryKiB, passes uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memoryKiB, &passes, &threads); err != nil {
		return false, errMalformedHash
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[4])
	want, keyErr := base64.RawStdEncoding.DecodeString(parts[5])
	// argon2 panics without a pass or a thread.
	if saltErr != nil || keyErr != nil || len(want) == 0 || passes == 0 || threads == 0 {
		return false, errMalformedHash
	}
	got := argon2.IDKey([]byte(password), salt, passes, memoryKiB, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
