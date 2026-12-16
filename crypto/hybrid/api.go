package hybrid

import (
	"crypto/ed25519"
	"io"

	"github.com/fluentum-chain/hybrid-pq/sig"
)

const (
	// HeaderSize is the version, scheme id, and flags prefix.
	HeaderSize = sig.HeaderSize

	// Version1 is the only encoding version this package produces.
	Version1 byte = sig.Version1

	// SchemeEd25519MLDSA65 is ML-DSA-65 combined with Ed25519.
	// A later scheme takes the next id and a new branch in verify.
	SchemeEd25519MLDSA65 byte = sig.SchemeEd25519MLDSA65

	// KeyType is the consensus and account algorithm name.
	// The value is not an API credential.
	KeyType = sig.KeyType

	// SeedSize is the master seed length. HKDF expands it into the two
	// scheme seeds. The encoded private key is the header plus this seed.
	SeedSize = sig.SeedSize

	// PublicKeySize is the encoded public key length for scheme 1.
	PublicKeySize = sig.PublicKeySize

	// SignatureSize is the encoded signature length for scheme 1.
	SignatureSize = sig.SignatureSize

	// PrivateKeySize is the encoded private key length for scheme 1.
	PrivateKeySize = sig.PrivateKeySize

	edPublicSize = ed25519.PublicKeySize
	edSigSize    = ed25519.SignatureSize
)

// ErrSize means a buffer is not the length of the encoded scheme.
var ErrSize = sig.ErrSize

// ErrScheme means the version, scheme id, or flags are not this scheme.
var ErrScheme = sig.ErrScheme

// ErrSignature means at least one half of the signature did not verify.
var ErrSignature = sig.ErrSignature

// ML-DSA context for this scheme. Stock CometBFT ML-DSA signs with an
// empty context, so those signatures are not valid halves of this scheme.
var mldsaContext = []byte("fluentum/hybrid/1")

// Ed25519 signs this prefix plus the caller message, so the half is not
// a standalone signature over the consensus or transaction bytes.
var ed25519Prefix = []byte("fluentum-hybrid-v1\x00")

func init() {
	if ed25519.PublicKeySize != 32 || ed25519.SignatureSize != 64 || ed25519.SeedSize != 32 {
		panic("crypto/ed25519 sizes changed")
	}
	// sig.PublicKeySize and sig.SignatureSize are the sizes this chain
	// already publishes. The layout helpers slice those encodings.
	if HeaderSize+edPublicSize+1952 != PublicKeySize || HeaderSize+edSigSize+3309 != SignatureSize || SeedSize != 32 {
		panic("github.com/fluentum-chain/hybrid-pq/sig sizes do not match this scheme")
	}
}

func header() []byte {
	return []byte{Version1, SchemeEd25519MLDSA65, 0, 0}
}

func edPublic(pub []byte) []byte {
	return pub[HeaderSize : HeaderSize+edPublicSize]
}

func edSig(signature []byte) []byte {
	return signature[HeaderSize : HeaderSize+edSigSize]
}

func edMessage(message []byte) []byte {
	out := make([]byte, len(ed25519Prefix)+len(message))
	copy(out, ed25519Prefix)
	copy(out[len(ed25519Prefix):], message)
	return out
}

// ParsePublicKey reports whether b is an encoded public key of this scheme.
func ParsePublicKey(b []byte) error {
	return sig.ParsePublicKey(b)
}

// ParseSignature reports whether b is an encoded signature of this scheme.
func ParseSignature(b []byte) error {
	return sig.ParseSignature(b)
}

// ParsePrivateKey reports whether b is an encoded private key of this scheme.
// The seed is not returned.
func ParsePrivateKey(b []byte) error {
	return sig.ParsePrivateKey(b)
}

// GenerateKey reads a fresh seed and returns the encoded public and
// private keys. randReader may be nil, in which case crypto/rand is used.
func GenerateKey(randReader io.Reader) (public, private []byte, err error) {
	return sig.GenerateKey(randReader)
}

// NewKeyFromSeed expands a SeedSize master seed.
func NewKeyFromSeed(seed []byte) (public, private []byte, err error) {
	return sig.NewKeyFromSeed(seed)
}

// Sign signs message with an encoded private key.
func Sign(private, message []byte) ([]byte, error) {
	return sig.Sign(private, message)
}

// PublicKey returns the encoded public key for an encoded private key.
func PublicKey(private []byte) ([]byte, error) {
	return sig.PublicKey(private)
}

// Verifier checks a hybrid signature. Account and consensus code call this
// interface instead of the underlying schemes.
type Verifier = sig.Verifier

// DefaultVerifier is the process-wide verifier. It starts as the sig
// module's verifier. Replacing this variable changes Verify in this process.
var DefaultVerifier Verifier = sig.DefaultVerifier

// Verify checks signature with DefaultVerifier.
func Verify(publicKey, message, signature []byte) error {
	return DefaultVerifier.Verify(publicKey, message, signature)
}
