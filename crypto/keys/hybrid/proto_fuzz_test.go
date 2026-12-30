package hybrid_test

import (
	"bytes"
	"testing"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

func FuzzHybridKeyUnmarshal(f *testing.F) {
	priv, err := hybridkeys.NewFromSeed(bytes.Repeat([]byte{0x42}, hybrid.SeedSize))
	if err != nil {
		f.Fatal(err)
	}
	pub, ok := priv.PubKey().(*hybridkeys.PubKey)
	if !ok {
		f.Fatalf("public key %T", priv.PubKey())
	}
	pubBz, err := pub.Marshal()
	if err != nil {
		f.Fatal(err)
	}
	privBz, err := priv.Marshal()
	if err != nil {
		f.Fatal(err)
	}
	f.Add(pubBz)
	f.Add(privBz)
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
