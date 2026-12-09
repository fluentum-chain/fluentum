package wire

import (
	"bytes"
	"testing"

	cryptoenc "github.com/cometbft/cometbft/crypto/encoding"
	cmtprotocrypto "github.com/cometbft/cometbft/proto/tendermint/crypto"

	cryptocodec "github.com/cosmos/cosmos-sdk/crypto/codec"
	"github.com/cosmos/cosmos-sdk/x/genutil"

	"github.com/fluentum-chain/fluentum/crypto/cometkey"
	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

func TestConsensusKeyCrossesTheHooks(t *testing.T) {
	priv, err := cometkey.Generate(bytes.Repeat([]byte{5}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()
	encoded, err := cryptoenc.PubKeyToProto(pub)
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded.GetHybridEd25519Mldsa65()) != hybrid.PublicKeySize {
		t.Fatalf("proto field %d", len(encoded.GetHybridEd25519Mldsa65()))
	}
	raw, err := encoded.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	var decoded cmtprotocrypto.PublicKey
	if err := decoded.Unmarshal(raw); err != nil {
		t.Fatal(err)
	}
	back, err := cryptoenc.PubKeyFromProto(decoded)
	if err != nil {
		t.Fatal(err)
	}
	if !pub.Equals(back) {
		t.Fatal("comet public key did not round-trip")
	}

	sdkKey := &hybridkeys.PubKey{Key: append([]byte(nil), pub.Bytes()...)}
	sdkProto, err := cryptocodec.ToCmtProtoPublicKey(sdkKey)
	if err != nil {
		t.Fatal(err)
	}
	sdkBack, err := cryptocodec.FromCmtProtoPublicKey(sdkProto)
	if err != nil {
		t.Fatal(err)
	}
	if !sdkKey.Equals(sdkBack) {
		t.Fatal("sdk public key did not round-trip")
	}

	generated, ok, err := genutil.ExtraValidatorPrivKey(hybrid.KeyType, "")
	if err != nil || !ok || generated == nil || generated.Type() != hybrid.KeyType {
		t.Fatalf("consensus generator ok=%v err=%v key=%v", ok, err, generated)
	}
	if _, ok, err := genutil.ExtraValidatorPrivKey("ed25519", ""); ok || err != nil {
		t.Fatalf("stock algorithm was claimed ok=%v err=%v", ok, err)
	}
}

func TestToSDKProtoRejectsBadPublicKeys(t *testing.T) {
	priv, err := cometkey.Generate(bytes.Repeat([]byte{5}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	valid := priv.PubKey().Bytes()
	header := append([]byte(nil), valid...)
	header[0] = 9
	for name, raw := range map[string][]byte{
		"bad-header": header,
		"bad-length": valid[:len(valid)-1],
	} {
		t.Run(name, func(t *testing.T) {
			_, err := cryptocodec.ToCmtProtoPublicKey(&hybridkeys.PubKey{Key: raw})
			if err == nil {
				t.Fatal("public key accepted")
			}
		})
	}
}
