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

func unmarshalHybridNoPanic(t *testing.T, raw []byte) {
	t.Helper()
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("unmarshal panicked on %x: %v", raw, recovered)
		}
	}()
	var pub hybridkeys.PubKey
	if err := pub.Unmarshal(raw); err == nil {
		t.Fatalf("PubKey.Unmarshal accepted malformed input %x", raw)
	}
	var priv hybridkeys.PrivKey
	if err := priv.Unmarshal(raw); err == nil {
		t.Fatalf("PrivKey.Unmarshal accepted malformed input %x", raw)
	}
}

func TestUnmarshalRejectsMalformedVarintZeroPanic(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
	}{
		{
			// Exact reproducer: length == math.MaxInt causes i+length signed int overflow if unchecked.
			name: "max-int-length-overflow",
			raw:  []byte{0x0a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
		},
		{
			name: "max-int-plus-one-length",
			raw:  []byte{0x0a, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01},
		},
		{
			// 10-byte varint with b[9] > 1 overflows uint64 shift and must not silently decode as 0.
			name: "ten-byte-varint-uint64-overflow-zero-payload",
			raw:  []byte{0x0a, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x02},
		},
		{
			name: "ten-byte-varint-uint64-overflow-max",
			raw:  []byte{0x0a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02},
		},
		{
			name: "ten-byte-varint-high-bit-set",
			raw:  []byte{0x0a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
		},
		{
			name: "unterminated-varint",
			raw:  []byte{0x0a, 0x80, 0x80},
		},
		{
			name: "tag-only",
			raw:  []byte{0x0a},
		},
		{
			name: "truncated-payload",
			raw:  []byte{0x0a, 0x05, 0x01, 0x02},
		},
		{
			name: "huge-length-no-payload",
			raw:  []byte{0x0a, 0xff, 0xff, 0xff, 0x7f},
		},
		{
			name: "huge-length-short-payload",
			raw:  append([]byte{0x0a, 0xff, 0xff, 0xff, 0x7f}, make([]byte, 16)...),
		},
		{
			name: "overlong-eleven-byte-varint",
			raw:  []byte{0x0a, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x00},
		},
		{
			name: "empty",
			raw:  []byte{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			unmarshalHybridNoPanic(t, tc.raw)
		})
	}
}

func TestUnmarshalMalformedVarintFuzzStyle(t *testing.T) {
	seeds := [][]byte{
		{0x0a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f},
		{0x0a, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x02},
		{0x0a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02},
		{0x0a, 0x80, 0x80},
		{0x0a, 0x05, 0x01},
		{0x0a},
	}
	for _, seed := range seeds {
		for n := 0; n <= len(seed); n++ {
			unmarshalHybridNoPanic(t, seed[:n])
		}
		for i := range seed {
			mutated := append([]byte(nil), seed...)
			mutated[i] ^= 0xff
			unmarshalHybridNoPanic(t, mutated)
			mutated[i] = 0x00
			unmarshalHybridNoPanic(t, mutated)
			mutated[i] = 0x7f
			unmarshalHybridNoPanic(t, mutated)
			mutated[i] = 0x80
			unmarshalHybridNoPanic(t, mutated)
		}
	}
}
