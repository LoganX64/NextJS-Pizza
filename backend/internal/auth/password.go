// Package auth provides password and token primitives used by the API and
// seeding commands.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters required by plan.md T3.1: 19 MiB, 2 iterations, 1 thread,
// 16-byte salt, 32-byte derived key.
const (
	argonMemory      uint32 = 19 * 1024
	argonIterations  uint32 = 2
	argonParallelism uint8  = 1
	argonSaltLength         = 16
	argonKeyLength   uint32 = 32
)

var (
	b64 = base64.RawStdEncoding

	errInvalidHash = errors.New("invalid password hash")
)

// HashPassword derives an Argon2id PHC string from password using a fresh
// random salt. The format is:
//
//	$argon2id$v=19$m=19456,t=2,p=1$<salt>$<hash>
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonIterations, argonMemory, argonParallelism, argonKeyLength)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		argonMemory,
		argonIterations,
		argonParallelism,
		b64.EncodeToString(salt),
		b64.EncodeToString(key),
	), nil
}

// VerifyPassword reports whether password matches a PHC-encoded Argon2id hash
// in constant time. Malformed hashes return an error.
func VerifyPassword(password, encodedHash string) (bool, error) {
	memory, iterations, parallelism, salt, expected, err := decodeHash(encodedHash)
	if err != nil {
		return false, err
	}
	derived := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, uint32(len(expected)))
	return subtle.ConstantTimeCompare(derived, expected) == 1, nil
}

func decodeHash(encoded string) (memory uint32, iterations uint32, parallelism uint8, salt, key []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" {
		return 0, 0, 0, nil, nil, errInvalidHash
	}
	if parts[1] != "argon2id" {
		return 0, 0, 0, nil, nil, fmt.Errorf("%w: unsupported algorithm", errInvalidHash)
	}
	var version int
	if _, scanErr := fmt.Sscanf(parts[2], "v=%d", &version); scanErr != nil || version != argon2.Version {
		return 0, 0, 0, nil, nil, fmt.Errorf("%w: unsupported version", errInvalidHash)
	}
	var mem, iter, par int
	if n, scanErr := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &mem, &iter, &par); scanErr != nil || n != 3 {
		return 0, 0, 0, nil, nil, fmt.Errorf("%w: invalid parameters", errInvalidHash)
	}
	if mem < 8 || mem > 1<<20 || iter < 1 || iter > 16 || par < 1 || par > 16 {
		return 0, 0, 0, nil, nil, fmt.Errorf("%w: parameters out of range", errInvalidHash)
	}
	salt, err = b64.DecodeString(parts[4])
	if err != nil || len(salt) < 8 || len(salt) > 64 {
		return 0, 0, 0, nil, nil, fmt.Errorf("%w: invalid salt", errInvalidHash)
	}
	key, err = b64.DecodeString(parts[5])
	if err != nil || len(key) < 16 || len(key) > 64 {
		return 0, 0, 0, nil, nil, fmt.Errorf("%w: invalid key", errInvalidHash)
	}
	return uint32(mem), uint32(iter), uint8(par), salt, key, nil
}
