// Package pwhash hashes and verifies passwords with argon2id.
package pwhash

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

var (
	// ErrInvalidHash is returned for a hash that is not a
	// valid argon2id PHC string or has unsafe parameters.
	ErrInvalidHash = errors.New("pwhash: invalid password hash")

	// ErrIncompatibleVariant is returned for a hash that is
	// not argon2id.
	ErrIncompatibleVariant = errors.New("pwhash: incompatible argon2 variant, expected argon2id")

	// ErrIncompatibleVersion is returned for a hash built
	// with a different argon2 version.
	ErrIncompatibleVersion = errors.New("pwhash: incompatible argon2 version")
)

const (
	memory      = 64 * 1024
	iterations  = 3
	parallelism = 2
	saltLength  = 16
	keyLength   = 32

	maxMemory      = 1024 * 1024
	maxIterations  = 10
	maxParallelism = 16
	minSaltLength  = 8
	minKeyLength   = 16
)

var dummyHash = encode(make([]byte, saltLength), make([]byte, keyLength))

// Hash returns password as an argon2id PHC string with a
// random salt:
//
//	$argon2id$v=19$m=65536,t=3,p=2$<salt>$<key>
func Hash(password string) (string, error) {
	salt := make([]byte, saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("pwhash: generate salt: %w", err)
	}

	key := argon2.IDKey([]byte(password), salt, iterations, memory, parallelism, keyLength)
	return encode(salt, key), nil
}

func encode(salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memory, iterations, parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
}

// Verify reports whether password matches hash, compared
// in constant time. needsRehash is true when the password
// matches but hash uses older parameters, so the caller
// should store a fresh Hash.
func Verify(password, hash string) (match, needsRehash bool, err error) {
	m, t, p, salt, key, err := decode(hash)
	if err != nil {
		return false, false, err
	}

	other := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(key)))
	if subtle.ConstantTimeCompare(key, other) != 1 {
		return false, false, nil
	}

	needsRehash = m != memory || t != iterations || p != parallelism ||
		len(salt) != saltLength || len(key) != keyLength
	return true, needsRehash, nil
}

// VerifyDummy takes as long as Verify, for a login whose
// user does not exist or has no password. The response
// time then does not reveal which usernames exist.
func VerifyDummy(password string) {
	_, _, _ = Verify(password, dummyHash)
}

func decode(hash string) (m, t uint32, p uint8, salt, key []byte, err error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	if parts[1] != "argon2id" {
		return 0, 0, 0, nil, nil, ErrIncompatibleVariant
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	if version != argon2.Version {
		return 0, 0, 0, nil, nil, ErrIncompatibleVersion
	}

	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	if m > maxMemory || t < 1 || t > maxIterations || p < 1 || p > maxParallelism {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}

	b64 := base64.RawStdEncoding.Strict()
	salt, err = b64.DecodeString(parts[4])
	if err != nil || len(salt) < minSaltLength {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	key, err = b64.DecodeString(parts[5])
	if err != nil || len(key) < minKeyLength {
		return 0, 0, 0, nil, nil, ErrInvalidHash
	}
	return m, t, p, salt, key, nil
}
