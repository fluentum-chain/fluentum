package hybrid

import (
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"sync"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

// PrivateKey is an expanded hybrid key. The encoded form is a seed.
// Signatures are deterministic: ML-DSA uses the FIPS 204 zero random
// seed, and Ed25519 is deterministic.
type PrivateKey struct {
	encoded []byte
	ed      ed25519.PrivateKey
	ml      *mldsa65.PrivateKey
	pub     []byte
}

var privCache sync.Map

// GenerateKey reads a fresh seed and returns the encoded public and
// private keys. randReader may be nil, in which case crypto/rand is used.
func GenerateKey(randReader io.Reader) (public, private []byte, err error) {
	if randReader == nil {
		randReader = rand.Reader
	}
	var seed [SeedSize]byte
	if _, err = io.ReadFull(randReader, seed[:]); err != nil {
		return nil, nil, fmt.Errorf("hybrid: read seed: %w", err)
	}
	return NewKeyFromSeed(seed[:])
}

// NewKeyFromSeed expands a SeedSize master seed.
func NewKeyFromSeed(seed []byte) (public, private []byte, err error) {
	if len(seed) != SeedSize {
		return nil, nil, fmt.Errorf("%w: seed is %d bytes", ErrSize, len(seed))
	}
	priv := make([]byte, PrivateKeySize)
	copy(priv, header())
	copy(priv[HeaderSize:], seed)
	key, err := loadPrivate(priv)
	if err != nil {
		return nil, nil, err
	}
	return append([]byte(nil), key.pub...), append([]byte(nil), key.encoded...), nil
}

// Sign signs message with an encoded private key.
func Sign(private, message []byte) ([]byte, error) {
	key, err := loadPrivate(private)
	if err != nil {
		return nil, err
	}
	return key.sign(message)
}

// PublicKey returns the encoded public key for an encoded private key.
func PublicKey(private []byte) ([]byte, error) {
	key, err := loadPrivate(private)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), key.pub...), nil
}

func loadPrivate(encoded []byte) (*PrivateKey, error) {
	if err := checkHeader(encoded, PrivateKeySize); err != nil {
		return nil, err
	}
	if cached, ok := privCache.Load(string(encoded)); ok {
		return cached.(*PrivateKey), nil
	}
	key, err := expand(encoded)
	if err != nil {
		return nil, err
	}
	actual, _ := privCache.LoadOrStore(string(encoded), key)
	return actual.(*PrivateKey), nil
}

func expand(encoded []byte) (*PrivateKey, error) {
	seed := encoded[HeaderSize:]
	edSeed, err := hkdf.Key(sha256.New, seed, nil, "fluentum-hybrid-v1/ed25519", ed25519.SeedSize)
	if err != nil {
		return nil, fmt.Errorf("hybrid: ed25519 seed: %w", err)
	}
	mlSeed, err := hkdf.Key(sha256.New, seed, nil, "fluentum-hybrid-v1/ml-dsa-65", mlSeedSize)
	if err != nil {
		return nil, fmt.Errorf("hybrid: ml-dsa-65 seed: %w", err)
	}
	var mlSeedArr [mlSeedSize]byte
	copy(mlSeedArr[:], mlSeed)
	mlPub, mlPriv := mldsa65.NewKeyFromSeed(&mlSeedArr)
	edPriv := ed25519.NewKeyFromSeed(edSeed)
	pub := make([]byte, PublicKeySize)
	copy(pub, header())
	copy(pub[HeaderSize:], edPriv.Public().(ed25519.PublicKey))
	mlPacked, err := mlPub.MarshalBinary()
	if err != nil {
		return nil, fmt.Errorf("hybrid: pack ml-dsa-65 public key: %w", err)
	}
	if len(mlPacked) != mlPublicSize {
		return nil, fmt.Errorf("%w: packed ml-dsa-65 public key", ErrSize)
	}
	copy(pub[HeaderSize+edPublicSize:], mlPacked)
	return &PrivateKey{
		encoded: append([]byte(nil), encoded...),
		ed:      edPriv,
		ml:      mlPriv,
		pub:     pub,
	}, nil
}

func (k *PrivateKey) sign(message []byte) ([]byte, error) {
	out := make([]byte, SignatureSize)
	copy(out, header())
	copy(out[HeaderSize:], ed25519.Sign(k.ed, edMessage(message)))
	if err := mldsa65.SignTo(k.ml, message, mldsaContext, false, out[HeaderSize+edSigSize:]); err != nil {
		return nil, fmt.Errorf("hybrid: ml-dsa-65 sign: %w", err)
	}
	return out, nil
}

func edMessage(message []byte) []byte {
	out := make([]byte, len(ed25519Prefix)+len(message))
	copy(out, ed25519Prefix)
	copy(out[len(ed25519Prefix):], message)
	return out
}
