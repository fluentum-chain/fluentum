// Package cometkey is the CometBFT consensus key for the hybrid scheme.
// Signing and verification go through crypto/hybrid.
package cometkey

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"fmt"

	"github.com/cometbft/cometbft/crypto"
	"github.com/cometbft/cometbft/crypto/tmhash"
	cmtjson "github.com/cometbft/cometbft/libs/json"
	cmttypes "github.com/cometbft/cometbft/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

const (
	// PubKeyName is the amino name stored in priv_validator_key.json.
	PubKeyName = "cometbft/PubKeyHybridEd25519MlDsa65"
	// PrivKeyName is the amino name of the consensus private key.
	PrivKeyName = "cometbft/PrivKeyHybridEd25519MlDsa65"
)

func init() {
	cmtjson.RegisterType(PubKey{}, PubKeyName)
	cmtjson.RegisterType(PrivKey{}, PrivKeyName)
	cmttypes.ABCIPubKeyTypesToNames[hybrid.KeyType] = PubKeyName
	if hybrid.SignatureSize > cmttypes.MaxSignatureSize {
		delta := hybrid.SignatureSize - cmttypes.MaxSignatureSize
		cmttypes.MaxSignatureSize = hybrid.SignatureSize
		cmttypes.MaxCommitSigBytes += int64(delta)
	}
}

// PrivKey is an encoded hybrid consensus private key.
type PrivKey struct {
	Key []byte
}

// PubKey is an encoded hybrid consensus public key.
type PubKey struct {
	Key []byte
}

var (
	_ crypto.PrivKey = PrivKey{}
	_ crypto.PubKey  = PubKey{}
)

// Generate returns a consensus private key. An empty seed uses the
// operating system's random source. A seed must be hybrid.SeedSize bytes.
func Generate(seed []byte) (PrivKey, error) {
	var encoded []byte
	var err error
	if len(seed) == 0 {
		_, encoded, err = hybrid.GenerateKey(nil)
	} else {
		_, encoded, err = hybrid.NewKeyFromSeed(seed)
	}
	if err != nil {
		return PrivKey{}, err
	}
	return PrivKey{Key: encoded}, nil
}

func (privKey PrivKey) Bytes() []byte { return privKey.Key }

func (privKey PrivKey) Sign(msg []byte) ([]byte, error) {
	return hybrid.Sign(privKey.Key, msg)
}

func (privKey PrivKey) PubKey() crypto.PubKey {
	pub, err := hybrid.PublicKey(privKey.Key)
	if err != nil {
		return PubKey{}
	}
	return PubKey{Key: pub}
}

func (privKey PrivKey) Equals(other crypto.PrivKey) bool {
	otherKey, ok := other.(PrivKey)
	if !ok || len(privKey.Key) != len(otherKey.Key) {
		return false
	}
	return subtle.ConstantTimeCompare(privKey.Key, otherKey.Key) == 1
}

func (PrivKey) Type() string { return hybrid.KeyType }

func (PrivKey) String() string { return "PrivKeyHybrid{redacted}" }

func (privKey PrivKey) MarshalJSON() ([]byte, error) { return json.Marshal(privKey.Key) }

func (privKey *PrivKey) UnmarshalJSON(bz []byte) error {
	var raw []byte
	if err := json.Unmarshal(bz, &raw); err != nil {
		return err
	}
	if err := hybrid.ParsePrivateKey(raw); err != nil {
		return err
	}
	privKey.Key = raw
	return nil
}

func (pubKey PubKey) Address() crypto.Address {
	if len(pubKey.Key) != hybrid.PublicKeySize {
		panic(fmt.Sprintf("hybrid consensus public key length %d", len(pubKey.Key)))
	}
	return crypto.Address(tmhash.SumTruncated(pubKey.Key))
}

func (pubKey PubKey) Bytes() []byte { return pubKey.Key }

func (pubKey PubKey) VerifySignature(msg, sig []byte) bool {
	return hybrid.Verify(pubKey.Key, msg, sig) == nil
}

func (pubKey PubKey) Equals(other crypto.PubKey) bool {
	otherKey, ok := other.(PubKey)
	if !ok {
		return false
	}
	return bytes.Equal(pubKey.Key, otherKey.Key)
}

func (PubKey) Type() string { return hybrid.KeyType }

func (pubKey PubKey) String() string {
	if len(pubKey.Key) < 8 {
		return "PubKeyHybrid{invalid}"
	}
	return fmt.Sprintf("PubKeyHybrid{%X len=%d}", pubKey.Key[:8], len(pubKey.Key))
}

func (pubKey PubKey) MarshalJSON() ([]byte, error) { return json.Marshal(pubKey.Key) }

func (pubKey *PubKey) UnmarshalJSON(bz []byte) error {
	var raw []byte
	if err := json.Unmarshal(bz, &raw); err != nil {
		return err
	}
	if err := hybrid.ParsePublicKey(raw); err != nil {
		return err
	}
	pubKey.Key = raw
	return nil
}
