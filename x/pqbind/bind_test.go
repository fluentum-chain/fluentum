package pqbind

import (
	"bytes"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"

	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

func TestSignBytesRejectsMalformedPQKeys(t *testing.T) {
	addr := sdk.AccAddress(bytes.Repeat([]byte{1}, 20))
	current := bytes.Repeat([]byte{2}, 33)
	cases := [][]byte{
		nil,
		{},
		{1, 2, 0, 0},
		bytes.Repeat([]byte{1}, purepq.PublicKeySize-1),
		append([]byte{1, 1, 0, 0}, bytes.Repeat([]byte{9}, purepq.PublicKeySize-4)...),
	}
	hyb, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	cases = append(cases, hyb.PubKey().Bytes())
	for i, raw := range cases {
		if _, err := SignBytes("chain", 1, 0, addr, "secp256k1", current, raw); err == nil {
			t.Fatalf("case %d accepted malformed pq key", i)
		}
	}
}

func TestMsgUnmarshalRejectsTruncatedInputWithoutPanic(t *testing.T) {
	msg := &MsgBindAccountPQKey{
		Account:            "flu1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqnrql8a",
		ChainID:            "chain",
		AccountNumber:      7,
		Sequence:           3,
		PQPubKey:           bytes.Repeat([]byte{3}, 16),
		ClassicalSignature: []byte{1, 2, 3},
		PQSignature:        []byte{4, 5},
	}
	raw, err := msg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < len(raw); n++ {
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("unmarshal panicked on prefix %d: %v", n, rec)
				}
			}()
			var decoded MsgBindAccountPQKey
			_ = decoded.Unmarshal(raw[:n])
		}()
	}
}

func TestMsgRoundTrip(t *testing.T) {
	priv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	msg := &MsgBindAccountPQKey{
		Account:            "flu1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqnrql8a",
		ChainID:            "fluentum-local-1",
		AccountNumber:      4,
		Sequence:           2,
		PQPubKey:           priv.PubKey().Bytes(),
		ClassicalSignature: bytes.Repeat([]byte{7}, 64),
		PQSignature:        bytes.Repeat([]byte{8}, purepq.SignatureSize),
	}
	// Signature parse requires a scheme header; use a real signature.
	sig, err := priv.Sign([]byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	msg.PQSignature = sig
	raw, err := msg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	var decoded MsgBindAccountPQKey
	if err := decoded.Unmarshal(raw); err != nil {
		t.Fatal(err)
	}
	if decoded.Account != msg.Account || decoded.Sequence != msg.Sequence || !bytes.Equal(decoded.PQPubKey, msg.PQPubKey) {
		t.Fatalf("round trip mismatch: %+v", decoded)
	}
}

func TestValidateBasicBoundsChainIDAndClassicalSignature(t *testing.T) {
	priv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	sig, err := priv.Sign([]byte("payload"))
	if err != nil {
		t.Fatal(err)
	}
	msg := &MsgBindAccountPQKey{
		Account:            sdk.AccAddress(bytes.Repeat([]byte{1}, 20)).String(),
		ChainID:            "chain",
		PQPubKey:           priv.PubKey().Bytes(),
		ClassicalSignature: bytes.Repeat([]byte{1}, ClassicalSignatureLen),
		PQSignature:        sig,
	}
	if err := msg.ValidateBasic(); err != nil {
		t.Fatal(err)
	}
	msg.ClassicalSignature = bytes.Repeat([]byte{1}, ClassicalSignatureLen-1)
	if err := msg.ValidateBasic(); err == nil {
		t.Fatal("short classical signature accepted")
	}
	msg.ClassicalSignature = bytes.Repeat([]byte{1}, ClassicalSignatureLen)
	msg.ChainID = string(bytes.Repeat([]byte{'a'}, MaxChainIDLen+1))
	if err := msg.ValidateBasic(); err == nil {
		t.Fatal("overlong chain id accepted")
	}
}

func TestBindingStoreRoundTripAndTruncation(t *testing.T) {
	raw, err := marshalBinding(Binding{
		Account:      "flu1abc",
		PQPubKey:     []byte{1, 2, 3},
		BoundAtSeq:   9,
		ClassicalKey: []byte{4, 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := unmarshalBinding(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Account != "flu1abc" || got.BoundAtSeq != 9 {
		t.Fatalf("got %+v", got)
	}
	for n := 0; n < len(raw); n++ {
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("unmarshalBinding panicked on prefix %d: %v", n, rec)
				}
			}()
			_, _ = unmarshalBinding(raw[:n])
		}()
	}
}
