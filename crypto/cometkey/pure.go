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

	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

const (
	// PurePubKeyName is the amino name stored in priv_validator_key.json for scheme id 2.
	PurePubKeyName = "cometbft/PubKeyPureMlDsa65"
	// PurePrivKeyName is the amino name of the scheme id 2 consensus private key.
	PurePrivKeyName = "cometbft/PrivKeyPureMlDsa65"
)

func init() {
	cmtjson.RegisterType(PurePubKey{}, PurePubKeyName)
	cmtjson.RegisterType(PurePrivKey{}, PurePrivKeyName)
	cmttypes.ABCIPubKeyTypesToNames[purepq.KeyType] = PurePubKeyName
	if purepq.SignatureSize > cmttypes.MaxSignatureSize {
		delta := purepq.SignatureSize - cmttypes.MaxSignatureSize
		cmttypes.MaxSignatureSize = purepq.SignatureSize
		cmttypes.MaxCommitSigBytes += int64(delta)
	}
}

// PurePrivKey is an encoded scheme id 2 pure ML-DSA-65 consensus private key.
type PurePrivKey struct {
	Key []byte
}

// PurePubKey is an encoded scheme id 2 pure ML-DSA-65 consensus public key.
type PurePubKey struct {
	Key []byte
}

var (
	_ crypto.PrivKey = PurePrivKey{}
	_ crypto.PubKey  = PurePubKey{}
)

// GeneratePure returns a scheme id 2 consensus private key. An empty seed uses
// crypto/rand; a non-empty seed must be purepq.SeedSize (32) bytes.
func GeneratePure(seed []byte) (PurePrivKey, error) {
	var encoded []byte
	var err error
	if len(seed) == 0 {
		_, encoded, err = purepq.GenerateKey(nil)
	} else {
		_, encoded, err = purepq.NewKeyFromSeed(seed)
	}
	if err != nil {
		return PurePrivKey{}, err
	}
	return PurePrivKey{Key: encoded}, nil
}

func (privKey PurePrivKey) Bytes() []byte { return privKey.Key }

func (privKey PurePrivKey) Sign(msg []byte) ([]byte, error) {
	return purepq.Sign(privKey.Key, msg)
}

func (privKey PurePrivKey) PubKey() crypto.PubKey {
	pub, err := purepq.PublicKey(privKey.Key)
	if err != nil {
		return PurePubKey{}
	}
	return PurePubKey{Key: pub}
}

func (privKey PurePrivKey) Equals(other crypto.PrivKey) bool {
	otherKey, ok := other.(PurePrivKey)
	if !ok || len(privKey.Key) != len(otherKey.Key) {
		return false
	}
	return subtle.ConstantTimeCompare(privKey.Key, otherKey.Key) == 1
}

func (PurePrivKey) Type() string { return purepq.KeyType }

func (PurePrivKey) String() string { return "PrivKeyPureMlDsa65{redacted}" }

func (privKey PurePrivKey) MarshalJSON() ([]byte, error) { return json.Marshal(privKey.Key) }

func (privKey *PurePrivKey) UnmarshalJSON(bz []byte) error {
	var raw []byte
	if err := json.Unmarshal(bz, &raw); err != nil {
		return err
	}
	if err := purepq.ParsePrivateKey(raw); err != nil {
		return err
	}
	privKey.Key = raw
	return nil
}

func (pubKey PurePubKey) Address() crypto.Address {
	if purepq.ParsePublicKey(pubKey.Key) != nil {
		return nil
	}
	return crypto.Address(tmhash.SumTruncated(pubKey.Key))
}

func (pubKey PurePubKey) Bytes() []byte { return pubKey.Key }

func (pubKey PurePubKey) VerifySignature(msg, sig []byte) bool {
	return purepq.Verify(pubKey.Key, msg, sig) == nil
}

func (pubKey PurePubKey) Equals(other crypto.PubKey) bool {
	otherKey, ok := other.(PurePubKey)
	if !ok {
		return false
	}
	return bytes.Equal(pubKey.Key, otherKey.Key)
}

func (PurePubKey) Type() string { return purepq.KeyType }

func (pubKey PurePubKey) String() string {
	if len(pubKey.Key) < 8 {
		return "PubKeyPureMlDsa65{invalid}"
	}
	return fmt.Sprintf("PubKeyPureMlDsa65{%X len=%d}", pubKey.Key[:8], len(pubKey.Key))
}

func (pubKey PurePubKey) MarshalJSON() ([]byte, error) { return json.Marshal(pubKey.Key) }

func (pubKey *PurePubKey) UnmarshalJSON(bz []byte) error {
	var raw []byte
	if err := json.Unmarshal(bz, &raw); err != nil {
		return err
	}
	if err := purepq.ParsePublicKey(raw); err != nil {
		return err
	}
	pubKey.Key = raw
	return nil
}
