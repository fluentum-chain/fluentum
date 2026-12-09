// Package hybrid is the Cosmos SDK account and consensus public key for
// the hybrid scheme. Verification goes through crypto/hybrid.
package hybrid

import (
	"bytes"
	"crypto/subtle"
	"fmt"

	"github.com/cometbft/cometbft/crypto"
	"github.com/cometbft/cometbft/crypto/tmhash"
	"github.com/cosmos/cosmos-sdk/codec"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

const (
	// PubKeyAminoName is the amino name of the account public key.
	PubKeyAminoName = "fluentum/PubKeyHybridEd25519MlDsa65"
	// PrivKeyAminoName is the amino name of the account private key.
	PrivKeyAminoName = "fluentum/PrivKeyHybridEd25519MlDsa65"
)

// PrivKey is an encoded hybrid private key.
type PrivKey struct {
	Key []byte `protobuf:"bytes,1,opt,name=key,proto3" json:"key,omitempty"`
}

// PubKey is an encoded hybrid public key.
type PubKey struct {
	Key []byte `protobuf:"bytes,1,opt,name=key,proto3" json:"key,omitempty"`
}

var (
	_ cryptotypes.PrivKey  = (*PrivKey)(nil)
	_ cryptotypes.PubKey   = (*PubKey)(nil)
	_ codec.AminoMarshaler = (*PrivKey)(nil)
	_ codec.AminoMarshaler = (*PubKey)(nil)
)

// NewPrivateKey copies an encoded private key after checking it.
func NewPrivateKey(encoded []byte) (*PrivKey, error) {
	if err := hybrid.ParsePrivateKey(encoded); err != nil {
		return nil, err
	}
	return &PrivKey{Key: append([]byte(nil), encoded...)}, nil
}

// Generate creates a new private key from the operating system's random source.
func Generate() (*PrivKey, error) {
	_, encoded, err := hybrid.GenerateKey(nil)
	if err != nil {
		return nil, err
	}
	return &PrivKey{Key: encoded}, nil
}

// NewFromSeed expands a 32-byte master seed.
func NewFromSeed(seed []byte) (*PrivKey, error) {
	_, encoded, err := hybrid.NewKeyFromSeed(seed)
	if err != nil {
		return nil, err
	}
	return &PrivKey{Key: encoded}, nil
}

func (privKey *PrivKey) Bytes() []byte {
	if privKey == nil {
		return nil
	}
	return privKey.Key
}

func (privKey *PrivKey) Sign(msg []byte) ([]byte, error) {
	if privKey == nil {
		return nil, fmt.Errorf("hybrid: nil private key")
	}
	return hybrid.Sign(privKey.Key, msg)
}

func (privKey *PrivKey) PubKey() cryptotypes.PubKey {
	if privKey == nil {
		return nil
	}
	pub, err := hybrid.PublicKey(privKey.Key)
	if err != nil {
		return nil
	}
	return &PubKey{Key: pub}
}

func (privKey *PrivKey) Equals(other cryptotypes.LedgerPrivKey) bool {
	otherKey, ok := other.(*PrivKey)
	if !ok || privKey == nil || otherKey == nil {
		return false
	}
	if len(privKey.Key) != len(otherKey.Key) {
		return false
	}
	return subtle.ConstantTimeCompare(privKey.Key, otherKey.Key) == 1
}

func (*PrivKey) Type() string { return hybrid.KeyType }

func (privKey *PrivKey) String() string { return "PrivKeyHybrid{redacted}" }

func (privKey PrivKey) MarshalAmino() ([]byte, error) { return privKey.Key, nil }

func (privKey *PrivKey) UnmarshalAmino(bz []byte) error {
	parsed, err := NewPrivateKey(bz)
	if err != nil {
		return err
	}
	privKey.Key = parsed.Key
	return nil
}

func (privKey PrivKey) MarshalAminoJSON() ([]byte, error) { return privKey.MarshalAmino() }

func (privKey *PrivKey) UnmarshalAminoJSON(bz []byte) error { return privKey.UnmarshalAmino(bz) }

func (pubKey *PubKey) Address() crypto.Address {
	if pubKey == nil || len(pubKey.Key) != hybrid.PublicKeySize {
		panic(fmt.Sprintf("hybrid public key length %d", keyLen(pubKey)))
	}
	return crypto.Address(tmhash.SumTruncated(pubKey.Key))
}

func (pubKey *PubKey) Bytes() []byte {
	if pubKey == nil {
		return nil
	}
	return pubKey.Key
}

func (pubKey *PubKey) VerifySignature(msg, sig []byte) bool {
	if pubKey == nil {
		return false
	}
	return hybrid.Verify(pubKey.Key, msg, sig) == nil
}

func (pubKey *PubKey) Equals(other cryptotypes.PubKey) bool {
	otherKey, ok := other.(*PubKey)
	if !ok || pubKey == nil || otherKey == nil {
		return false
	}
	return bytes.Equal(pubKey.Key, otherKey.Key)
}

func (*PubKey) Type() string { return hybrid.KeyType }

func (pubKey *PubKey) String() string {
	if pubKey == nil || len(pubKey.Key) < 8 {
		return "PubKeyHybrid{invalid}"
	}
	return fmt.Sprintf("PubKeyHybrid{%x len=%d}", pubKey.Key[:8], len(pubKey.Key))
}

func (pubKey PubKey) MarshalAmino() ([]byte, error) { return pubKey.Key, nil }

func (pubKey *PubKey) UnmarshalAmino(bz []byte) error {
	if err := hybrid.ParsePublicKey(bz); err != nil {
		return err
	}
	pubKey.Key = append([]byte(nil), bz...)
	return nil
}

func (pubKey PubKey) MarshalAminoJSON() ([]byte, error) { return pubKey.MarshalAmino() }

func (pubKey *PubKey) UnmarshalAminoJSON(bz []byte) error { return pubKey.UnmarshalAmino(bz) }

func keyLen(pubKey *PubKey) int {
	if pubKey == nil {
		return 0
	}
	return len(pubKey.Key)
}
