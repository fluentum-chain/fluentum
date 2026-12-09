package hybrid_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/cosmos/cosmos-sdk/codec/unknownproto"
	"github.com/cosmos/gogoproto/proto"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

func encodeKeyField(raw []byte) []byte {
	out := []byte{0x0a}
	n := len(raw)
	for n >= 0x80 {
		out = append(out, byte(n)|0x80)
		n >>= 7
	}
	out = append(out, byte(n))
	return append(out, raw...)
}

func badKeyCases(valid []byte) map[string][]byte {
	header := append([]byte(nil), valid...)
	header[0] = 9
	return map[string][]byte{
		"bad-header": header,
		"bad-length": valid[:len(valid)-1],
	}
}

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
	js, err := json.Marshal(pub)
	if err != nil {
		t.Fatal(err)
	}
	var fromJSON hybridkeys.PubKey
	if err := json.Unmarshal(js, &fromJSON); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pub.Bytes(), fromJSON.Bytes()) {
		t.Fatal("json public key bytes changed")
	}
	privJS, err := json.Marshal(priv)
	if err != nil {
		t.Fatal(err)
	}
	var privBack hybridkeys.PrivKey
	if err := json.Unmarshal(privJS, &privBack); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(priv.Bytes(), privBack.Bytes()) {
		t.Fatal("json private key bytes changed")
	}
	if len(pub.Address()) == 0 {
		t.Fatal("address of a parsed public key is empty")
	}
}

func TestProtoAndJSONRejectBadKeys(t *testing.T) {
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey().(*hybridkeys.PubKey)
	for name, raw := range badKeyCases(pub.Bytes()) {
		t.Run("public-"+name, func(t *testing.T) {
			var decoded hybridkeys.PubKey
			if err := proto.Unmarshal(encodeKeyField(raw), &decoded); err == nil {
				t.Fatal("proto public key accepted")
			}
			js, err := json.Marshal(struct {
				Key []byte `json:"key"`
			}{Key: raw})
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(js, &decoded); err == nil {
				t.Fatal("json public key accepted")
			}
			if err := decoded.UnmarshalAmino(raw); err == nil {
				t.Fatal("amino public key accepted")
			}
			if err := decoded.UnmarshalAminoJSON(raw); err == nil {
				t.Fatal("amino json public key accepted")
			}
			if len((&hybridkeys.PubKey{Key: raw}).Address()) != 0 {
				t.Fatal("address")
			}
			var merged hybridkeys.PubKey
			proto.Merge(&merged, &hybridkeys.PubKey{Key: raw})
			if len(merged.Bytes()) != 0 {
				t.Fatal("merge stored the key")
			}
		})
	}
	for name, raw := range badKeyCases(priv.Bytes()) {
		t.Run("private-"+name, func(t *testing.T) {
			var decoded hybridkeys.PrivKey
			if err := proto.Unmarshal(encodeKeyField(raw), &decoded); err == nil {
				t.Fatal("proto private key accepted")
			}
			js, err := json.Marshal(struct {
				Key []byte `json:"key"`
			}{Key: raw})
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(js, &decoded); err == nil {
				t.Fatal("json private key accepted")
			}
			if err := decoded.UnmarshalAmino(raw); err == nil {
				t.Fatal("amino private key accepted")
			}
			var merged hybridkeys.PrivKey
			proto.Merge(&merged, &hybridkeys.PrivKey{Key: raw})
			if len(merged.Bytes()) != 0 {
				t.Fatal("merge stored the key")
			}
		})
	}
}
