package hybrid_test

import (
	"bytes"
	"testing"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

// canonicalHybridKeySeeds returns protobuf encodings built from the
// documented wire format (tag 0x0a, varint length, key bytes). The key
// material comes from NewKeyFromSeed, not from Marshal().
func canonicalHybridKeySeeds(t testing.TB) (pubWire, privWire, pubRaw, privRaw []byte) {
	t.Helper()
	pubRaw, privRaw, err := hybrid.NewKeyFromSeed(bytes.Repeat([]byte{0x42}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	if len(pubRaw) != hybrid.PublicKeySize {
		t.Fatalf("public key length %d, want %d", len(pubRaw), hybrid.PublicKeySize)
	}
	if len(privRaw) != hybrid.PrivateKeySize {
		t.Fatalf("private key length %d, want %d", len(privRaw), hybrid.PrivateKeySize)
	}
	pubWire = encodeKeyField(pubRaw)
	privWire = encodeKeyField(privRaw)
	// PublicKeySize is 1988, whose canonical varint is c4 0f.
	if len(pubWire) < 3 || pubWire[0] != 0x0a || pubWire[1] != 0xc4 || pubWire[2] != 0x0f {
		t.Fatalf("public wire prefix %x, want 0a c4 0f", pubWire[:min(3, len(pubWire))])
	}
	// PrivateKeySize is 36, whose canonical varint is 24.
	if len(privWire) < 2 || privWire[0] != 0x0a || privWire[1] != 0x24 {
		t.Fatalf("private wire prefix %x, want 0a 24", privWire[:min(2, len(privWire))])
	}
	return pubWire, privWire, pubRaw, privRaw
}

func TestCanonicalHybridKeyWireRoundTrip(t *testing.T) {
	pubWire, privWire, pubRaw, privRaw := canonicalHybridKeySeeds(t)

	var pub hybridkeys.PubKey
	if err := pub.Unmarshal(pubWire); err != nil {
		t.Fatalf("hand-encoded public key did not decode: %v", err)
	}
	if !bytes.Equal(pub.Bytes(), pubRaw) {
		t.Fatal("decoded public key bytes changed")
	}
	gotPub, err := pub.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotPub, pubWire) {
		t.Fatal("Marshal() of decoded public key did not reproduce the hand-encoded bytes")
	}

	var priv hybridkeys.PrivKey
	if err := priv.Unmarshal(privWire); err != nil {
		t.Fatalf("hand-encoded private key did not decode: %v", err)
	}
	if !bytes.Equal(priv.Bytes(), privRaw) {
		t.Fatal("decoded private key bytes changed")
	}
	gotPriv, err := priv.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotPriv, privWire) {
		t.Fatal("Marshal() of decoded private key did not reproduce the hand-encoded bytes")
	}
}

func FuzzHybridKeyUnmarshal(f *testing.F) {
	pubWire, privWire, _, _ := canonicalHybridKeySeeds(f)
	f.Add(pubWire)
	f.Add(privWire)
	f.Add([]byte(nil))
	f.Add([]byte{})
	f.Add([]byte{0x0a})
	f.Add([]byte{0x0a, 0x00})
	f.Add([]byte{0x0a, 0x80, 0x80})
	f.Add([]byte{0x0a, 0x05, 0x01, 0x02})
	f.Add([]byte{0x0a, 0xff, 0xff, 0xff, 0x7f})
	f.Add([]byte{0x0a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x7f})
	f.Add([]byte{0x0a, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x01})
	f.Add([]byte{0x0a, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x02})
	f.Add([]byte{0x0a, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02})
	f.Add([]byte{0x0a, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x00})
	f.Fuzz(func(t *testing.T, data []byte) {
		var pub hybridkeys.PubKey
		if err := pub.Unmarshal(data); err == nil {
			assertHybridKeyRoundTrip(t, data, pub.Bytes(), pub.Marshal, func(b []byte) ([]byte, error) {
				var again hybridkeys.PubKey
				if err := again.Unmarshal(b); err != nil {
					return nil, err
				}
				return again.Bytes(), nil
			})
		}
		var priv hybridkeys.PrivKey
		if err := priv.Unmarshal(data); err == nil {
			assertHybridKeyRoundTrip(t, data, priv.Bytes(), priv.Marshal, func(b []byte) ([]byte, error) {
				var again hybridkeys.PrivKey
				if err := again.Unmarshal(b); err != nil {
					return nil, err
				}
				return again.Bytes(), nil
			})
		}
	})
}

func assertHybridKeyRoundTrip(
	t *testing.T,
	input, key []byte,
	marshal func() ([]byte, error),
	remarshalKey func([]byte) ([]byte, error),
) {
	t.Helper()
	encoded, err := marshal()
	if err != nil {
		t.Fatalf("re-marshal after successful unmarshal: %v", err)
	}
	if bytes.Equal(encoded, input) {
		return
	}
	roundKey, err := remarshalKey(encoded)
	if err != nil {
		t.Fatalf("canonical re-marshal did not unmarshal: %v", err)
	}
	if !bytes.Equal(roundKey, key) {
		t.Fatalf("round-trip key changed")
	}
}
