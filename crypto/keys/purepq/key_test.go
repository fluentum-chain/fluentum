package purepq

import (
	"testing"

	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"

	purepqcrypto "github.com/fluentum-chain/fluentum/crypto/purepq"
)

func TestSDKKeyRoundTripAndVerify(t *testing.T) {
	priv, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()
	if pub == nil {
		t.Fatal("nil PubKey")
	}
	if pub.Type() != purepqcrypto.KeyType {
		t.Fatalf("Type = %q, want %q", pub.Type(), purepqcrypto.KeyType)
	}
	if len(pub.Address()) == 0 {
		t.Fatal("empty Address")
	}

	msg := []byte("sdk pure pq message")
	sig, err := priv.Sign(msg)
	if err != nil {
		t.Fatal(err)
	}
	if !pub.VerifySignature(msg, sig) {
		t.Fatal("valid signature rejected")
	}
	if pub.VerifySignature([]byte("other"), sig) {
		t.Fatal("tampered message accepted")
	}

	// Protobuf Any round-trip.
	reg := codectypes.NewInterfaceRegistry()
	RegisterInterfaces(reg)
	cdc := codec.NewProtoCodec(reg)

	anyVal, err := codectypes.NewAnyWithValue(pub)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := cdc.Marshal(anyVal)
	if err != nil {
		t.Fatal(err)
	}
	var unpackedAny codectypes.Any
	if err := cdc.Unmarshal(raw, &unpackedAny); err != nil {
		t.Fatal(err)
	}
	var unpacked cryptotypes.PubKey
	if err := reg.UnpackAny(&unpackedAny, &unpacked); err != nil {
		t.Fatal(err)
	}
	if !pub.Equals(unpacked) {
		t.Fatal("unpacked pubkey does not equal original")
	}

	// Amino round-trip.
	amino := codec.NewLegacyAmino()
	amino.RegisterInterface((*cryptotypes.PubKey)(nil), nil)
	RegisterLegacyAminoCodec(amino)
	aminoBz, err := amino.Marshal(pub)
	if err != nil {
		t.Fatal(err)
	}
	var aminoPub cryptotypes.PubKey
	if err := amino.Unmarshal(aminoBz, &aminoPub); err != nil {
		t.Fatal(err)
	}
	if !pub.Equals(aminoPub) {
		t.Fatal("amino pubkey does not equal original")
	}

	// Nil receiver safety (zero panic).
	var nilPub *PubKey
	if nilPub.VerifySignature(msg, sig) {
		t.Fatal("nil pub verified")
	}
	if nilPub.Address() != nil || nilPub.Bytes() != nil {
		t.Fatal("nil pub returned non-nil")
	}
	var nilPriv *PrivKey
	if _, err := nilPriv.Sign(msg); err == nil {
		t.Fatal("nil priv signed")
	}
}
