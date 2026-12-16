package hybrid

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/sha256"
	"fmt"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/fluentum-chain/hybrid-pq/sig"
)

// PrivateKey is an expanded hybrid key. The encoded form passed to Sign
// is a seed. Signatures are deterministic: ML-DSA uses the FIPS 204 zero
// random seed, and Ed25519 is deterministic.
//
// Sign, Verify, and the parse functions use github.com/fluentum-chain/hybrid-pq/sig.
// This type exists so tests can build a signature half from the same
// HKDF expansion. loadPrivate checks the derived public key against sig.
type PrivateKey struct {
	ed  ed25519.PrivateKey
	ml  *mldsa65.PrivateKey
	pub []byte
}

const (
	mlPublicSize = mldsa65.PublicKeySize
	mlSeedSize   = mldsa65.SeedSize
)

func loadPrivate(encoded []byte) (*PrivateKey, error) {
	key, err := expand(encoded)
	if err != nil {
		return nil, err
	}
	want, err := sig.PublicKey(encoded)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(key.pub, want) {
		return nil, fmt.Errorf("hybrid: expanded public key does not match sig")
	}
	return key, nil
}

func expand(encoded []byte) (*PrivateKey, error) {
	if err := checkHeader(encoded, PrivateKeySize); err != nil {
		return nil, err
	}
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
		ed:  edPriv,
		ml:  mlPriv,
		pub: pub,
	}, nil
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
