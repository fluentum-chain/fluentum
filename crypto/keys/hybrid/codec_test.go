package hybrid_test

import (
	"strings"
	"testing"

	"github.com/cosmos/cosmos-sdk/codec/legacy"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	"github.com/cosmos/cosmos-sdk/x/auth/migrations/legacytx"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

// Gas estimation amino-encodes a stored account public key as a legacy
// StdSignature on the SDK global codec. That is a different codec from the
// one the application registers at startup.
func TestGlobalAminoEncodesHybridPublicKeyForGasSimulation(t *testing.T) {
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()
	// Gas simulation still amino-encodes this deprecated signature type.
	simSig := legacytx.StdSignature{ //nolint:staticcheck // SA1019: this is the type ConsumeTxSizeGasDecorator marshals
		PubKey:    pub,
		Signature: make([]byte, 64),
	}
	encoded, err := legacy.Cdc.Marshal(simSig)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) == 0 {
		t.Fatal("empty amino encoding")
	}
	var decoded legacytx.StdSignature //nolint:staticcheck // SA1019: same type as the simulation encoding
	if err := legacy.Cdc.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if !pub.Equals(decoded.PubKey) {
		t.Fatal("public key changed")
	}
	if decoded.Type() != hybrid.KeyType {
		t.Fatalf("type %q", decoded.Type())
	}

	js, err := legacy.Cdc.MarshalJSON(pub)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(js), hybridkeys.PubKeyAminoName) {
		t.Fatalf("amino name missing from %s", js)
	}
	var fromJSON cryptotypes.PubKey
	if err := legacy.Cdc.UnmarshalJSON(js, &fromJSON); err != nil {
		t.Fatal(err)
	}
	if !pub.Equals(fromJSON) {
		t.Fatal("json public key changed")
	}
}

func TestGlobalAminoRejectsBadHybridKey(t *testing.T) {
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey().(*hybridkeys.PubKey)
	var badPub cryptotypes.PubKey = &hybridkeys.PubKey{Key: append([]byte(nil), pub.Bytes()[:len(pub.Bytes())-1]...)}
	encoded, err := legacy.Cdc.Marshal(badPub)
	if err != nil {
		t.Fatal(err)
	}
	var decoded cryptotypes.PubKey
	if err := legacy.Cdc.Unmarshal(encoded, &decoded); err == nil {
		t.Fatal("truncated public key accepted")
	}

	var badPriv cryptotypes.PrivKey = &hybridkeys.PrivKey{Key: append([]byte(nil), priv.Bytes()[:len(priv.Bytes())-1]...)}
	encoded, err = legacy.Cdc.Marshal(badPriv)
	if err != nil {
		t.Fatal(err)
	}
	var decodedPriv cryptotypes.PrivKey
	if err := legacy.Cdc.Unmarshal(encoded, &decodedPriv); err == nil {
		t.Fatal("truncated private key accepted")
	}
}
