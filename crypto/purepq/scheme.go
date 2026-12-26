// Package purepq implements Fluentum signing scheme id 2: pure ML-DSA-65
// (FIPS 204) with explicit Fluentum domain/context separation.
//
// Encoded keys and signatures carry a 4-byte header [Version1, SchemeMLDSA65, 0, 0]
// matching the scheme-tagged wire layout of scheme id 1 (hybrid Ed25519 + ML-DSA-65)
// while remaining strictly distinct from both scheme id 1 and stock empty-context
// CometBFT ML-DSA-65.
package purepq

import (
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

const (
	// HeaderSize is the version, scheme id, and flags prefix.
	HeaderSize = 4

	// Version1 is the only encoding version this package produces.
	Version1 byte = 1

	// SchemeMLDSA65 is scheme id 2: pure ML-DSA-65 with Fluentum context separation.
	SchemeMLDSA65 byte = 2

	// KeyType is the ABCI consensus and Cosmos SDK account algorithm name
	// for scheme id 2. It is distinct from both hybrid_ed25519_ml_dsa_65
	// and stock CometBFT ml_dsa_65.
	KeyType = "pure_ml_dsa_65"

	// Context is the FIPS 204 domain-separation context string for scheme id 2.
	// It prevents cross-protocol confusion with stock empty-context ML-DSA-65
	// and with the ML-DSA-65 half of scheme id 1 (hybrid).
	Context = "fluentum/pq/2"

	// seedHKDFInfo separates master-seed expansion for scheme id 2 from scheme id 1.
	seedHKDFInfo = "fluentum-pq-v2/ml-dsa-65"

	// SeedSize is the master seed length. HKDF expands it into the ML-DSA-65 seed.
	// The encoded private key is the 4-byte header plus this 32-byte seed.
	SeedSize = 32

	// PublicKeySize is the encoded public key length for scheme id 2 (4 + 1952 = 1956).
	PublicKeySize = HeaderSize + mldsa65.PublicKeySize

	// SignatureSize is the encoded signature length for scheme id 2 (4 + 3309 = 3313).
	SignatureSize = HeaderSize + mldsa65.SignatureSize

	// PrivateKeySize is the encoded private key length for scheme id 2 (4 + 32 = 36).
	PrivateKeySize = HeaderSize + SeedSize

	mlPublicSize = mldsa65.PublicKeySize
	mlSigSize    = mldsa65.SignatureSize
	mlSeedSize   = mldsa65.SeedSize
)

var (
	// ErrSize means a buffer is not the expected length for scheme id 2.
	ErrSize = errors.New("purepq: invalid size")

	// ErrScheme means the version, scheme id, or flags do not match scheme id 2.
	ErrScheme = errors.New("purepq: unsupported scheme")

	// ErrSignature means the ML-DSA-65 signature did not verify under Context.
	ErrSignature = errors.New("purepq: signature rejected")
)

var (
	mldsaContextBytes = []byte(Context)
	privCache         sync.Map
)

// Verifier checks a scheme id 2 pure ML-DSA-65 signature.
type Verifier interface {
	Verify(publicKey, message, signature []byte) error
}

type schemeVerifier struct{}

func (schemeVerifier) Verify(publicKey, message, signature []byte) error {
	return verify(publicKey, message, signature)
}

// DefaultVerifier is the process-wide verifier for scheme id 2.
var DefaultVerifier Verifier = schemeVerifier{}

// PrivateKey is an expanded scheme id 2 private key.
type PrivateKey struct {
	encoded []byte
	ml      *mldsa65.PrivateKey
	pub     []byte
}

func header() [HeaderSize]byte {
	return [HeaderSize]byte{Version1, SchemeMLDSA65, 0, 0}
}

func checkHeader(b []byte, size int) error {
	if len(b) != size {
		return fmt.Errorf("%w: got %d bytes, want %d", ErrSize, len(b), size)
	}
	if b[0] != Version1 || b[1] != SchemeMLDSA65 || b[2] != 0 || b[3] != 0 {
		return fmt.Errorf("%w: version %d scheme %d flags %d,%d", ErrScheme, b[0], b[1], b[2], b[3])
	}
	return nil
}

// ParsePublicKey validates an encoded scheme id 2 public key, including
// strict FIPS 204 ML-DSA-65 public key unmarshaling.
func ParsePublicKey(b []byte) error {
	if err := checkHeader(b, PublicKeySize); err != nil {
		return err
	}
	var ml mldsa65.PublicKey
	if err := ml.UnmarshalBinary(b[HeaderSize:]); err != nil {
		return fmt.Errorf("%w: %v", ErrScheme, err)
	}
	return nil
}

// ParsePrivateKey validates an encoded scheme id 2 private key.
func ParsePrivateKey(b []byte) error {
	return checkHeader(b, PrivateKeySize)
}

// ParseSignature validates an encoded scheme id 2 signature header and length.
func ParseSignature(b []byte) error {
	return checkHeader(b, SignatureSize)
}

// GenerateKey reads a fresh 32-byte seed and returns the encoded public and
// private keys. If randReader is nil, crypto/rand.Reader is used.
func GenerateKey(randReader io.Reader) (public, private []byte, err error) {
	if randReader == nil {
		randReader = rand.Reader
	}
	var seed [SeedSize]byte
	if _, err = io.ReadFull(randReader, seed[:]); err != nil {
		return nil, nil, fmt.Errorf("purepq: read seed: %w", err)
	}
	return NewKeyFromSeed(seed[:])
}

// NewKeyFromSeed deterministically expands a 32-byte master seed into a
// scheme id 2 key pair using HKDF-SHA256 with domain separation.
func NewKeyFromSeed(seed []byte) (public, private []byte, err error) {
	if len(seed) != SeedSize {
		return nil, nil, fmt.Errorf("%w: seed is %d bytes, want %d", ErrSize, len(seed), SeedSize)
	}
	h := header()
	priv := make([]byte, PrivateKeySize)
	copy(priv, h[:])
	copy(priv[HeaderSize:], seed)
	key, err := loadPrivate(priv)
	if err != nil {
		return nil, nil, err
	}
	return append([]byte(nil), key.pub...), append([]byte(nil), key.encoded...), nil
}

// PublicKey derives the encoded public key from an encoded private key.
func PublicKey(private []byte) ([]byte, error) {
	key, err := loadPrivate(private)
	if err != nil {
		return nil, err
	}
	return append([]byte(nil), key.pub...), nil
}

// Sign deterministically signs message using ML-DSA-65 with Context.
func Sign(private, message []byte) ([]byte, error) {
	key, err := loadPrivate(private)
	if err != nil {
		return nil, err
	}
	return key.sign(message)
}

// Verify checks signature against publicKey and message under Context.
func Verify(publicKey, message, signature []byte) error {
	return DefaultVerifier.Verify(publicKey, message, signature)
}

func verify(publicKey, message, signature []byte) error {
	if err := checkHeader(publicKey, PublicKeySize); err != nil {
		return err
	}
	if err := ParseSignature(signature); err != nil {
		return err
	}
	var ml mldsa65.PublicKey
	if err := ml.UnmarshalBinary(publicKey[HeaderSize:]); err != nil {
		return fmt.Errorf("%w: %v", ErrScheme, err)
	}
	if !mldsa65.Verify(&ml, message, mldsaContextBytes, signature[HeaderSize:]) {
		return ErrSignature
	}
	return nil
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
	mlSeed, err := hkdf.Key(sha256.New, seed, nil, seedHKDFInfo, mlSeedSize)
	if err != nil {
		return nil, fmt.Errorf("purepq: ml-dsa-65 seed: %w", err)
	}
	var mlSeedArr [mlSeedSize]byte
	copy(mlSeedArr[:], mlSeed)
	mlPub, mlPriv := mldsa65.NewKeyFromSeed(&mlSeedArr)
	mlPacked, err := mlPub.MarshalBinary()
	if err != nil {
		return nil, fmt.Errorf("purepq: pack ml-dsa-65 public key: %w", err)
	}
	if len(mlPacked) != mlPublicSize {
		return nil, fmt.Errorf("%w: packed ml-dsa-65 public key", ErrSize)
	}
	h := header()
	pub := make([]byte, PublicKeySize)
	copy(pub, h[:])
	copy(pub[HeaderSize:], mlPacked)
	return &PrivateKey{
		encoded: append([]byte(nil), encoded...),
		ml:      mlPriv,
		pub:     pub,
	}, nil
}

func (k *PrivateKey) sign(message []byte) ([]byte, error) {
	h := header()
	out := make([]byte, SignatureSize)
	copy(out, h[:])
	if err := mldsa65.SignTo(k.ml, message, mldsaContextBytes, false, out[HeaderSize:]); err != nil {
		return nil, fmt.Errorf("purepq: ml-dsa-65 sign: %w", err)
	}
	return out, nil
}
