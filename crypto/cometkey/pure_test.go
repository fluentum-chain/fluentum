package cometkey

import (
	"testing"

	cmtjson "github.com/cometbft/cometbft/libs/json"
	cmttypes "github.com/cometbft/cometbft/types"

	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

func TestPureCometKeySignVerifyAndJSON(t *testing.T) {
	if got := cmttypes.ABCIPubKeyTypesToNames[purepq.KeyType]; got != PurePubKeyName {
		t.Fatalf("ABCIPubKeyTypesToNames[%q] = %q, want %q", purepq.KeyType, got, PurePubKeyName)
	}
	priv, err := GeneratePure(nil)
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()
	if pub.Type() != purepq.KeyType {
		t.Fatalf("pub.Type() = %q, want %q", pub.Type(), purepq.KeyType)
	}
	msg := []byte("cometbft pure pq vote")
	sig, err := priv.Sign(msg)
	if err != nil {
		t.Fatal(err)
	}
	if !pub.VerifySignature(msg, sig) {
		t.Fatal("valid signature rejected")
	}

	// CometBFT JSON round-trip (used by priv_validator_key.json).
	bz, err := cmtjson.Marshal(pub)
	if err != nil {
		t.Fatal(err)
	}
	var decoded PurePubKey
	if err := cmtjson.Unmarshal(bz, &decoded); err != nil {
		t.Fatal(err)
	}
	if !pub.Equals(decoded) {
		t.Fatal("cmtjson round-trip mismatch")
	}
}
