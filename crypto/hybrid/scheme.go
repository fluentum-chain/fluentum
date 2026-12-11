package hybrid

import (
	"crypto/ed25519"
	"errors"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

const (
	// HeaderSize is the version, scheme id, and flags prefix.
	HeaderSize = 4

	// Version1 is the only encoding version this package produces.
	Version1 byte = 1

	// SchemeEd25519MLDSA65 is ML-DSA-65 combined with Ed25519.
	// A later scheme takes the next id and a new branch in verify.
	SchemeEd25519MLDSA65 byte = 1

	// algorithmName is the consensus and account algorithm name.
	// KeyType is that name. The value is not an API credential.
	algorithmName = "hybrid_ed25519_ml_dsa_65"
	KeyType       = algorithmName

	// SeedSize is the master seed length. HKDF expands it into the two
	// scheme seeds. The encoded private key is the header plus this seed.
	SeedSize = 32

	// PublicKeySize is the encoded public key length for scheme 1.
	PublicKeySize = HeaderSize + ed25519.PublicKeySize + mldsa65.PublicKeySize

	// SignatureSize is the encoded signature length for scheme 1.
	SignatureSize = HeaderSize + ed25519.SignatureSize + mldsa65.SignatureSize

	// PrivateKeySize is the encoded private key length for scheme 1.
	PrivateKeySize = HeaderSize + SeedSize
)

const (
	edPublicSize  = ed25519.PublicKeySize
	edSigSize     = ed25519.SignatureSize
	mlPublicSize  = mldsa65.PublicKeySize
	mlSigSize     = mldsa65.SignatureSize
	mlSeedSize    = mldsa65.SeedSize
	fipsPublic    = 1952
	fipsSignature = 3309
)

// ErrSize means a buffer is not the length of the encoded scheme.
var ErrSize = errors.New("hybrid: invalid size")

// ErrScheme means the version, scheme id, or flags are not this scheme.
var ErrScheme = errors.New("hybrid: unsupported scheme")

// ErrSignature means at least one half of the signature did not verify.
var ErrSignature = errors.New("hybrid: signature rejected")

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
	if mlPublicSize != fipsPublic || mlSigSize != fipsSignature || mlSeedSize != SeedSize {
		panic(fmt.Sprintf("circl ML-DSA-65 sizes public=%d signature=%d seed=%d", mlPublicSize, mlSigSize, mlSeedSize))
	}
}

func header() []byte {
	return []byte{Version1, SchemeEd25519MLDSA65, 0, 0}
}

func checkHeader(b []byte, size int) error {
	if len(b) != size {
		return fmt.Errorf("%w: got %d bytes, want %d", ErrSize, len(b), size)
	}
	if b[0] != Version1 || b[1] != SchemeEd25519MLDSA65 || b[2] != 0 || b[3] != 0 {
		return fmt.Errorf("%w: version %d scheme %d", ErrScheme, b[0], b[1])
	}
	return nil
}

// ParsePublicKey reports whether b is an encoded public key of this scheme.
func ParsePublicKey(b []byte) error {
	if err := checkHeader(b, PublicKeySize); err != nil {
		return err
	}
	var pk mldsa65.PublicKey
	if err := pk.UnmarshalBinary(mlPublic(b)); err != nil {
		return fmt.Errorf("%w: %v", ErrScheme, err)
	}
	return nil
}

// ParseSignature reports whether b is an encoded signature of this scheme.
func ParseSignature(b []byte) error {
	return checkHeader(b, SignatureSize)
}

// ParsePrivateKey reports whether b is an encoded private key of this scheme.
// The seed is not returned.
func ParsePrivateKey(b []byte) error {
	_, err := loadPrivate(b)
	return err
}

func edPublic(pub []byte) []byte {
	return pub[HeaderSize : HeaderSize+edPublicSize]
}

func mlPublic(pub []byte) []byte {
	return pub[HeaderSize+edPublicSize:]
}

func edSig(sig []byte) []byte {
	return sig[HeaderSize : HeaderSize+edSigSize]
}

func mlSig(sig []byte) []byte {
	return sig[HeaderSize+edSigSize:]
}
