package cmd

import (
	"bytes"
	"testing"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	"github.com/fluentum-chain/hybrid-pq/sig"
)

func TestHybridModuleAgreesWithSigV010(t *testing.T) {
	seed := bytes.Repeat([]byte{9}, hybrid.SeedSize)
	pub, priv, err := hybrid.NewKeyFromSeed(seed)
	if err != nil {
		t.Fatal(err)
	}
	sigPub, sigPriv, err := sig.NewKeyFromSeed(seed)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pub, sigPub) || !bytes.Equal(priv, sigPriv) {
		t.Fatal("seed expansion does not match github.com/fluentum-chain/hybrid-pq/sig")
	}
	msg := []byte("module wire")
	got, err := hybrid.Sign(priv, msg)
	if err != nil {
		t.Fatal(err)
	}
	want, err := sig.Sign(sigPriv, msg)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("signature bytes do not match github.com/fluentum-chain/hybrid-pq/sig")
	}
	if err := sig.Verify(pub, msg, got); err != nil {
		t.Fatal(err)
	}
	if err := hybrid.Verify(sigPub, msg, want); err != nil {
		t.Fatal(err)
	}
	if hybrid.KeyType != sig.KeyType || hybrid.PublicKeySize != sig.PublicKeySize || hybrid.SignatureSize != sig.SignatureSize {
		t.Fatalf("scheme constants hybrid=%s %d %d sig=%s %d %d", hybrid.KeyType, hybrid.PublicKeySize, hybrid.SignatureSize, sig.KeyType, sig.PublicKeySize, sig.SignatureSize)
	}
}
