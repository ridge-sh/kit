package pwhash_test

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/ridge-sh/kit/pwhash"
	"golang.org/x/crypto/argon2"
)

func TestHashFormat(t *testing.T) {
	h, err := pwhash.Hash("s3cret")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("unexpected PHC prefix: %q", h)
	}
	if n := strings.Count(h, "$"); n != 5 {
		t.Fatalf("expected 5 %q separators, got %d in %q", "$", n, h)
	}
}

func TestVerify(t *testing.T) {
	h, err := pwhash.Hash("correct password")
	if err != nil {
		t.Fatal(err)
	}

	match, needsRehash, err := pwhash.Verify("correct password", h)
	if err != nil {
		t.Fatal(err)
	}
	if !match {
		t.Fatal("correct password should match")
	}
	if needsRehash {
		t.Fatal("a fresh hash should not need rehashing")
	}

	match, _, err = pwhash.Verify("wrong password", h)
	if err != nil {
		t.Fatal(err)
	}
	if match {
		t.Fatal("wrong password must not match")
	}
}

func TestHashSaltIsRandom(t *testing.T) {
	a, _ := pwhash.Hash("same")
	b, _ := pwhash.Hash("same")
	if a == b {
		t.Fatal("two hashes of the same password must differ (random salt)")
	}
}

var (
	salt16 = b64(16)
	key32  = b64(32)
)

func b64(n int) string {
	return base64.RawStdEncoding.EncodeToString(make([]byte, n))
}

func TestVerifyRejectsMalformed(t *testing.T) {
	cases := map[string]error{
		"":                                      pwhash.ErrInvalidHash,
		"not-a-phc-string":                      pwhash.ErrInvalidHash,
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdA": pwhash.ErrInvalidHash,
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA$":  pwhash.ErrInvalidHash,
		"$argon2i$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA":    pwhash.ErrIncompatibleVariant,
		"$argon2id$v=1$m=65536,t=3,p=2$c2FsdA$aGFzaA":    pwhash.ErrIncompatibleVersion,
		"$argon2id$v=abc$m=65536,t=3,p=2$c2FsdA$aGFzaA":  pwhash.ErrInvalidHash,
		"$argon2id$v=19$m=x,t=3,p=2$c2FsdA$aGFzaA":       pwhash.ErrInvalidHash,
		"$argon2id$v=19$t=3,m=65536,p=2$c2FsdA$aGFzaA":   pwhash.ErrInvalidHash,
		"$argon2id$v=19$m=65536,t=3,p=300$c2FsdA$aGFzaA": pwhash.ErrInvalidHash,
		"$argon2id$v=19$m=65536,t=3,p=2$!!!!$aGFzaA":     pwhash.ErrInvalidHash,
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$!!!!":     pwhash.ErrInvalidHash,
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdA==$aGFzaA": pwhash.ErrInvalidHash,
		"$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA==": pwhash.ErrInvalidHash,
		"$argon2id$v=19$m=65536,t=3,p=2$c2Fs dA$aGFzaA":  pwhash.ErrInvalidHash,
	}
	for _, params := range []string{
		"m=65536,t=0,p=2",
		"m=65536,t=3,p=0",
		"m=65536,t=11,p=2",
		"m=65536,t=3,p=17",
		"m=1048577,t=3,p=2",
		"m=4294967295,t=3,p=2",
	} {
		cases["$argon2id$v=19$"+params+"$"+salt16+"$"+key32] = pwhash.ErrInvalidHash
	}
	for _, sk := range [][2]string{
		{"", key32},
		{salt16, ""},
		{"", ""},
		{b64(7), key32},
		{salt16, b64(15)},
		{salt16, b64(1)},
	} {
		cases["$argon2id$v=19$m=65536,t=3,p=2$"+sk[0]+"$"+sk[1]] = pwhash.ErrInvalidHash
	}
	for hash, want := range cases {
		match, needsRehash, err := pwhash.Verify("x", hash)
		if !errors.Is(err, want) {
			t.Errorf("Verify(%q) error = %v, want %v", hash, err, want)
		}
		if match || needsRehash {
			t.Errorf("Verify(%q) = %v, %v, want false, false alongside an error",
				hash, match, needsRehash)
		}
	}
}

type argonParams struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	saltLength  int
	keyLength   int
}

var currentParams = argonParams{
	memory:      64 * 1024,
	iterations:  3,
	parallelism: 2,
	saltLength:  16,
	keyLength:   32,
}

func hashWith(t *testing.T, password string, p argonParams) string {
	t.Helper()

	salt := make([]byte, p.saltLength)
	if _, err := rand.Read(salt); err != nil {
		t.Fatal(err)
	}

	key := argon2.IDKey([]byte(password), salt, p.iterations, p.memory, p.parallelism, uint32(p.keyLength))

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.memory, p.iterations, p.parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
}

func TestVerifyNeedsRehash(t *testing.T) {
	const password = "correct password"

	older := func(change func(*argonParams)) argonParams {
		p := currentParams
		change(&p)
		return p
	}

	cases := map[string]argonParams{
		"lower memory":     older(func(p *argonParams) { p.memory = 32 * 1024 }),
		"fewer iterations": older(func(p *argonParams) { p.iterations = 1 }),
		"less parallelism": older(func(p *argonParams) { p.parallelism = 1 }),
		"shorter salt":     older(func(p *argonParams) { p.saltLength = 8 }),
		"shorter key":      older(func(p *argonParams) { p.keyLength = 16 }),
	}

	for name, params := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			hash := hashWith(t, password, params)

			match, needsRehash, err := pwhash.Verify(password, hash)
			if err != nil {
				t.Fatalf("Verify: %v", err)
			}
			if !match {
				t.Fatal("a hash with older parameters must still verify")
			}
			if !needsRehash {
				t.Error("a hash with older parameters should ask to be rehashed")
			}

			match, needsRehash, err = pwhash.Verify("wrong password", hash)
			if err != nil {
				t.Fatalf("Verify: %v", err)
			}
			if match || needsRehash {
				t.Errorf("wrong password = %v, %v, want false, false", match, needsRehash)
			}
		})
	}

	t.Run("current parameters", func(t *testing.T) {
		t.Parallel()

		hash := hashWith(t, password, currentParams)

		match, needsRehash, err := pwhash.Verify(password, hash)
		if err != nil || !match || needsRehash {
			t.Errorf("Verify = %v, %v, %v, want true, false, nil", match, needsRehash, err)
		}
	})
}

func TestVerifyEmpty(t *testing.T) {
	h, err := pwhash.Hash("")
	if err != nil {
		t.Fatal(err)
	}

	if match, _, err := pwhash.Verify("", h); err != nil || !match {
		t.Errorf("empty password against its own hash = %v, %v, want true, nil", match, err)
	}
	if match, _, err := pwhash.Verify("x", h); err != nil || match {
		t.Errorf("non-empty password against an empty hash = %v, %v, want false, nil", match, err)
	}
}

func TestVerifyDummy(t *testing.T) {
	h, err := pwhash.Hash("correct password")
	if err != nil {
		t.Fatal(err)
	}

	verify := fastest(func() { pwhash.Verify("wrong password", h) })
	dummy := fastest(func() { pwhash.VerifyDummy("wrong password") })

	if dummy < verify/2 {
		t.Fatalf("VerifyDummy took %v, Verify took %v: the dummy check must cost as much as a real one", dummy, verify)
	}
}

func fastest(fn func()) time.Duration {
	best := time.Duration(math.MaxInt64)
	for range 3 {
		start := time.Now()
		fn()
		best = min(best, time.Since(start))
	}
	return best
}
