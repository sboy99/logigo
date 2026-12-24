package account

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"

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
