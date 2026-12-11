// SPDX-License-Identifier: ISC

package configgen

import (
	"crypto/rand"
	"crypto/sha256"

	"github.com/EgolOS/awg-openbsd/internal/awgcrypto"
)

// KeySource provides deterministic key material for a seed, OS entropy otherwise.
type KeySource struct {
	seeded             bool
	fixedServerPrivate *awgcrypto.Key
	base               []byte
	counter            int
}

// NewKeySource creates a new KeySource. If seed is non-empty, keys are deterministic.
func NewKeySource(seed string) *KeySource {
	ks := &KeySource{seeded: seed != ""}
	if ks.seeded {
		h := sha256.New()
		h.Write([]byte("awg-config-gen:" + seed))
		ks.base = h.Sum(nil)
	} else {
		ks.base = make([]byte, 32)
		rand.Read(ks.base)
	}
	return ks
}

// SetFixedServerPrivate sets a pre-existing server private key (used by peer subcommand).
func (ks *KeySource) SetFixedServerPrivate(key *awgcrypto.Key) {
	ks.fixedServerPrivate = key
}

func (ks *KeySource) bytes(label string) []byte {
	if ks.seeded {
		ks.counter++
		h := sha256.New()
		h.Write(ks.base)
		h.Write([]byte(label))
		var counterBytes [8]byte
		counter := ks.counter
		for i := 7; i >= 0; i-- {
			counterBytes[i] = byte(counter)
			counter >>= 8
		}
		h.Write(counterBytes[:])
		return h.Sum(nil)
	}
	buf := make([]byte, 32)
	rand.Read(buf)
	return buf
}

// PrivateKey returns a clamped private key for the given label.
func (ks *KeySource) PrivateKey(label string) *awgcrypto.Key {
	raw := ks.bytes(label + ":priv")
	var key awgcrypto.Key
	copy(key[:], raw)
	return &key
}

// RandomKey returns 32 random bytes (no clamping) for PSK/HPK.
func (ks *KeySource) RandomKey(label string) []byte {
	return ks.bytes(label + ":key")
}

// KeyPair holds a private/public key pair.
type KeyPair struct {
	Private *awgcrypto.Key
	Public  *awgcrypto.Key
}

// GenerateKeyPair creates a new random key pair.
func GenerateKeyPair() (*KeyPair, error) {
	priv, err := awgcrypto.Generate()
	if err != nil {
		return nil, err
	}
	pub := priv.PublicKey()
	return &KeyPair{Private: &priv, Public: &pub}, nil
}

// KeyPairFromPrivate derives the public key from a private key.
func KeyPairFromPrivate(priv *awgcrypto.Key) *KeyPair {
	pub := priv.PublicKey()
	return &KeyPair{Private: priv, Public: &pub}
}

// KeyToBase64 encodes a key to standard base64 with padding.
func KeyToBase64(k *awgcrypto.Key) string {
	return k.String()
}

// ParseKey parses a base64-encoded key.
func ParseKey(s string) (*awgcrypto.Key, error) {
	k, err := awgcrypto.FromBase64(s)
	if err != nil {
		return nil, err
	}
	return &k, nil
}
