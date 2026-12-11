package hybrid

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"math/big"
	"testing"
	"time"
)

func TestSignVerifyRoundTrip(t *testing.T) {
	pub, priv, err := GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if len(pub) != PublicKeySize || len(priv) != PrivateKeySize {
		t.Fatalf("sizes pub=%d priv=%d", len(pub), len(priv))
	}
	msg := []byte("fluentum hybrid")
	sig, err := Sign(priv, msg)
	if err != nil {
		t.Fatal(err)
	}
	if len(sig) != SignatureSize {
		t.Fatalf("signature size %d", len(sig))
	}
	if sig[0] != Version1 || sig[1] != SchemeEd25519MLDSA65 {
		t.Fatalf("scheme bytes %d %d", sig[0], sig[1])
	}
	if err := Verify(pub, msg, sig); err != nil {
		t.Fatal(err)
	}
	again, err := Sign(priv, msg)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sig, again) {
		t.Fatal("signing is not deterministic")
	}
}

func TestSeedRoundTrip(t *testing.T) {
	var seed [SeedSize]byte
	seed[0] = 7
	pub1, priv1, err := NewKeyFromSeed(seed[:])
	if err != nil {
		t.Fatal(err)
	}
	pub2, priv2, err := NewKeyFromSeed(seed[:])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pub1, pub2) || !bytes.Equal(priv1, priv2) {
		t.Fatal("seed was not deterministic")
	}
	if _, _, err := NewKeyFromSeed(seed[:SeedSize-1]); !errors.Is(err, ErrSize) {
		t.Fatalf("short seed: %v", err)
	}
}

func TestRejectsSingleHalf(t *testing.T) {
	pub, priv, err := GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("both halves")
	sig, err := Sign(priv, msg)
	if err != nil {
		t.Fatal(err)
	}

	mlBroken := bytes.Clone(sig)
	mlBroken[len(mlBroken)-1] ^= 0x01
	if err := Verify(pub, msg, mlBroken); !errors.Is(err, ErrSignature) {
		t.Fatalf("ml-dsa half flipped: %v", err)
	}

	edBroken := bytes.Clone(sig)
	edBroken[HeaderSize] ^= 0x01
	if err := Verify(pub, msg, edBroken); !errors.Is(err, ErrSignature) {
		t.Fatalf("ed25519 half flipped: %v", err)
	}

	other, err := Sign(priv, []byte("other message"))
	if err != nil {
		t.Fatal(err)
	}
	mixed := bytes.Clone(sig)
	copy(mixed[HeaderSize+edSigSize:], other[HeaderSize+edSigSize:])
	if err := Verify(pub, msg, mixed); !errors.Is(err, ErrSignature) {
		t.Fatalf("ml-dsa half from another message: %v", err)
	}
	mixed = bytes.Clone(sig)
	copy(mixed[HeaderSize:HeaderSize+edSigSize], other[HeaderSize:HeaderSize+edSigSize])
	if err := Verify(pub, msg, mixed); !errors.Is(err, ErrSignature) {
		t.Fatalf("ed25519 half from another message: %v", err)
	}
}

func TestRejectsSchemeIDVersionAndLength(t *testing.T) {
	pub, priv, err := GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("layout")
	sig, err := Sign(priv, msg)
	if err != nil {
		t.Fatal(err)
	}

	swapped := bytes.Clone(sig)
	swapped[1] = SchemeEd25519MLDSA65 + 1
	if err := Verify(pub, msg, swapped); !errors.Is(err, ErrScheme) {
		t.Fatalf("swapped scheme: %v", err)
	}

	version := bytes.Clone(sig)
	version[0] = Version1 + 1
	if err := Verify(pub, msg, version); !errors.Is(err, ErrScheme) {
		t.Fatalf("swapped version: %v", err)
	}

	flags := bytes.Clone(sig)
	flags[3] = 1
	if err := Verify(pub, msg, flags); !errors.Is(err, ErrScheme) {
		t.Fatalf("nonzero flags: %v", err)
	}

	if err := Verify(pub, msg, sig[:len(sig)-1]); !errors.Is(err, ErrSize) {
		t.Fatalf("truncated: %v", err)
	}
	if err := Verify(pub, msg, append(bytes.Clone(sig), 0)); !errors.Is(err, ErrSize) {
		t.Fatalf("trailing byte: %v", err)
	}

	pubSwapped := bytes.Clone(pub)
	pubSwapped[1] = SchemeEd25519MLDSA65 + 1
	if err := Verify(pubSwapped, msg, sig); !errors.Is(err, ErrScheme) {
		t.Fatalf("public key scheme: %v", err)
	}
	if err := ParsePublicKey(pub[:len(pub)-1]); !errors.Is(err, ErrSize) {
		t.Fatalf("truncated public key: %v", err)
	}
	if err := Verify(pub, []byte("nope"), sig); !errors.Is(err, ErrSignature) {
		t.Fatalf("wrong message: %v", err)
	}
}

func TestRejectsNonCanonicalEd25519Scalar(t *testing.T) {
	pub, priv, err := GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("canonical S")
	sig, err := Sign(priv, msg)
	if err != nil {
		t.Fatal(err)
	}
	malleable := addEd25519Order(sig)
	if bytes.Equal(sig, malleable) {
		t.Fatal("order addition did not change the scalar")
	}
	if err := Verify(pub, msg, malleable); !errors.Is(err, ErrSignature) {
		t.Fatalf("non-canonical scalar: %v", err)
	}
	// The same scalar change is rejected by the standard library on the raw half.
	rawPub := edPublic(pub)
	rawSig := edSig(malleable)
	if ed25519.Verify(rawPub, edMessage(msg), rawSig) {
		t.Fatal("standard library accepted a non-canonical scalar")
	}
}

func TestClassicalSignatureIsNotHybrid(t *testing.T) {
	pub, _, err := GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	classical := make([]byte, ed25519.SignatureSize)
	if err := Verify(pub, []byte("classical"), classical); err == nil {
		t.Fatal("a classical-length signature verified")
	}
}

func TestMeasuredSizesAndTime(t *testing.T) {
	const n = 16
	start := time.Now()
	var pub, priv []byte
	for i := 0; i < n; i++ {
		var err error
		pub, priv, err = GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
	}
	keygen := time.Since(start) / n

	msg := []byte("measure")
	if _, err := Sign(priv, msg); err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	var sig []byte
	for i := 0; i < n; i++ {
		var err error
		sig, err = Sign(priv, msg)
		if err != nil {
			t.Fatal(err)
		}
	}
	sign := time.Since(start) / n

	start = time.Now()
	for i := 0; i < n; i++ {
		if err := Verify(pub, msg, sig); err != nil {
			t.Fatal(err)
		}
	}
	verify := time.Since(start) / n

	if len(pub) != PublicKeySize || len(sig) != SignatureSize || len(priv) != PrivateKeySize {
		t.Fatalf("pub=%d sig=%d priv=%d", len(pub), len(sig), len(priv))
	}
	t.Logf("pub_bytes=%d sig_bytes=%d priv_bytes=%d keygen=%s sign=%s verify=%s iterations=%d",
		len(pub), len(sig), len(priv), keygen, sign, verify, n)
}

// addEd25519Order adds the Ed25519 group order to S, which is a
// non-canonical encoding of the same scalar.
func addEd25519Order(sig []byte) []byte {
	out := bytes.Clone(sig)
	s := out[HeaderSize+32 : HeaderSize+64]
	n := littleEndian(s)
	n.Add(n, ed25519Order())
	putLittleEndian(s, n)
	return out
}

func ed25519Order() *big.Int {
	l, ok := new(big.Int).SetString("1000000000000000000000000000000014def9dea2f79cd65812631a5cf5d3ed", 16)
	if !ok {
		panic("ed25519 order")
	}
	return l
}

func littleEndian(b []byte) *big.Int {
	rev := make([]byte, len(b))
	for i := range b {
		rev[len(b)-1-i] = b[i]
	}
	return new(big.Int).SetBytes(rev)
}

func putLittleEndian(dst []byte, n *big.Int) {
	be := n.FillBytes(make([]byte, len(dst)))
	for i := range dst {
		dst[i] = be[len(be)-1-i]
	}
}
