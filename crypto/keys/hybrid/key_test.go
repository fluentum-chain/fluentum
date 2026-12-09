package hybrid_test

import (
	"bytes"
	"testing"

	"github.com/cosmos/cosmos-sdk/codec/unknownproto"
	"github.com/cosmos/gogoproto/proto"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

func TestAccountKeyProtoAndSignature(t *testing.T) {
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub, ok := priv.PubKey().(*hybridkeys.PubKey)
	if !ok {
		t.Fatalf("public key %T", priv.PubKey())
	}
	bz, err := proto.Marshal(pub)
	if err != nil {
		t.Fatal(err)
	}
	var back hybridkeys.PubKey
	if err := proto.Unmarshal(bz, &back); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pub.Bytes(), back.Bytes()) {
		t.Fatal("public key bytes changed")
	}
	msg := []byte("account")
	sig, err := priv.Sign(msg)
	if err != nil {
		t.Fatal(err)
	}
	if !back.VerifySignature(msg, sig) {
		t.Fatal("signature did not verify")
	}
	if back.VerifySignature(msg, sig[:len(sig)-1]) {
		t.Fatal("truncated signature verified")
	}
	if pub.Type() != hybrid.KeyType || priv.Type() != hybrid.KeyType {
		t.Fatal("key type")
	}
	if priv.String() != "PrivKeyHybrid{redacted}" {
		t.Fatalf("private key string leaked material: %s", priv.String())
	}
	if err := unknownproto.RejectUnknownFieldsStrict(bz, &back, unknownproto.DefaultAnyResolver{}); err != nil {
		t.Fatal(err)
	}
}
