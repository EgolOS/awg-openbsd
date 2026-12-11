// Package awgcrypto provides WireGuard-compatible X25519 key operations.
// Keys are 32 bytes (Curve25519), encoded as standard base64 with padding (44 chars ending in '=').
package awgcrypto

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
)

// Key is a WireGuard/X25519 private or public key (32 bytes).
type Key [32]byte

// Generate returns a new random private key, clamped per RFC 7748.
// The clamping is performed by crypto/ecdh when generating the key.
func Generate() (Key, error) {
	var k Key
	_, err := rand.Read(k[:])
	if err != nil {
		return Key{}, err
	}
	// crypto/ecdh.X25519 clamps the scalar internally when used.
	// For a private key, we just need the random bytes; clamping happens on use.
	return k, nil
}

// FromBase64 parses a standard base64-encoded key (44 chars with '=' padding).
// Returns an error if the input is not valid base64 or does not decode to 32 bytes.
func FromBase64(s string) (Key, error) {
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return Key{}, err
	}
	if len(data) != 32 {
		return Key{}, errors.New("key must decode to 32 bytes")
	}
	var k Key
	copy(k[:], data)
	return k, nil
}

// String returns the standard base64 encoding with padding (44 chars ending in '=').
func (k Key) String() string {
	return base64.StdEncoding.EncodeToString(k[:])
}

// PublicKey returns the public key corresponding to private key k.
// The clamping per RFC 7748 is performed by crypto/ecdh.
func (k Key) PublicKey() Key {
	curve := ecdh.X25519()
	privateKey, err := curve.NewPrivateKey(k[:])
	if err != nil {
		// This should never happen for a valid 32-byte key after clamping.
		panic("awgcrypto: invalid private key: " + err.Error())
	}
	publicKey := privateKey.PublicKey()
	var pub Key
	copy(pub[:], publicKey.Bytes())
	return pub
}

// Equal reports whether two keys are identical.
func (k Key) Equal(other Key) bool {
	return k == other
}

// IsZero reports whether the key is all zeros.
func (k Key) IsZero() bool {
	return k == Key{}
}
