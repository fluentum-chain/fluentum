package purepq

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

func TestGenerateSignVerify(t *testing.T) {
	pub, priv, err := GenerateKey(nil)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	if len(pub) != PublicKeySize || PublicKeySize != 1956 {
		t.Fatalf("pub len = %d, want 1956", len(pub))
	}
	if len(priv) != PrivateKeySize || PrivateKeySize != 36 {
		t.Fatalf("priv len = %d, want 36", len(priv))
	}
	if pub[0] != Version1 || pub[1] != SchemeMLDSA65 || pub[2] != 0 || pub[3] != 0 {
		t.Fatalf("unexpected pub header: %v", pub[:HeaderSize])
	}

	derivedPub, err := PublicKey(priv)
	if err != nil {
		t.Fatalf("PublicKey: %v", err)
	}
	if !bytes.Equal(pub, derivedPub) {
		t.Fatal("derived public key mismatch")
	}

	msg := []byte("fluentum pure pq step 2 consensus vote")
	sig, err := Sign(priv, msg)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if len(sig) != SignatureSize || SignatureSize != 3313 {
		t.Fatalf("sig len = %d, want 3313", len(sig))
	}
	if err := Verify(pub, msg, sig); err != nil {
		t.Fatalf("Verify valid sig: %v", err)
	}

	// Deterministic signing check.
	sig2, err := Sign(priv, msg)
	if err != nil {
		t.Fatalf("Sign 2: %v", err)
	}
	if !bytes.Equal(sig, sig2) {
		t.Fatal("signatures for same key and message are not deterministic")
	}

	// Empty message must also sign and verify.
	emptySig, err := Sign(priv, nil)
	if err != nil {
		t.Fatalf("Sign empty: %v", err)
	}
	if err := Verify(pub, nil, emptySig); err != nil {
		t.Fatalf("Verify empty: %v", err)
	}
}

func TestTamperedInputsRejected(t *testing.T) {
	pub, priv, err := GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("block-commit-payload")
	sig, err := Sign(priv, msg)
	if err != nil {
		t.Fatal(err)
	}

	// Tampered message.
	if err := Verify(pub, []byte("block-commit-payloae"), sig); !errors.Is(err, ErrSignature) {
		t.Fatalf("tampered message: got %v, want ErrSignature", err)
	}

	// Tampered signature payload.
	badSig := append([]byte(nil), sig...)
	badSig[HeaderSize+10] ^= 0x01
	if err := Verify(pub, msg, badSig); !errors.Is(err, ErrSignature) {
		t.Fatalf("tampered sig: got %v, want ErrSignature", err)
	}

	// Different key pair.
	pub2, _, err := GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(pub2, msg, sig); !errors.Is(err, ErrSignature) {
		t.Fatalf("wrong pubkey: got %v, want ErrSignature", err)
	}

	// Bad header bytes on pubkey and signature.
	for _, tc := range []struct {
		name string
		idx  int
		val  byte
	}{
		{"wrong-version", 0, 2},
		{"wrong-scheme-hybrid", 1, hybrid.SchemeEd25519MLDSA65},
		{"wrong-scheme-zero", 1, 0},
		{"nonzero-flag2", 2, 1},
		{"nonzero-flag3", 3, 1},
	} {
		t.Run("pub-"+tc.name, func(t *testing.T) {
			p := append([]byte(nil), pub...)
			p[tc.idx] = tc.val
			if err := Verify(p, msg, sig); !errors.Is(err, ErrScheme) {
				t.Fatalf("got %v, want ErrScheme", err)
			}
		})
		t.Run("sig-"+tc.name, func(t *testing.T) {
			s := append([]byte(nil), sig...)
			s[tc.idx] = tc.val
			if err := Verify(pub, msg, s); !errors.Is(err, ErrScheme) {
				t.Fatalf("got %v, want ErrScheme", err)
			}
		})
	}
}

func TestContextSeparationRejectsStockEmptyContextMLDSA(t *testing.T) {
	// Generate a raw ML-DSA-65 key and sign with stock empty context (CometBFT default)
	// and with a foreign context. Re-wrap both with the scheme-2 header and confirm
	// scheme-2 Verify rejects them.
	var rawSeed [mldsa65.SeedSize]byte
	for i := range rawSeed {
		rawSeed[i] = byte(i + 1)
	}
	rawPub, rawPriv := mldsa65.NewKeyFromSeed(&rawSeed)
	rawPubBytes, err := rawPub.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}

	h := header()
	wrappedPub := make([]byte, PublicKeySize)
	copy(wrappedPub, h[:])
	copy(wrappedPub[HeaderSize:], rawPubBytes)

	msg := []byte("domain-separation-test")

	// Stock CometBFT empty context.
	emptyCtxSig := make([]byte, SignatureSize)
	copy(emptyCtxSig, h[:])
	if err := mldsa65.SignTo(rawPriv, msg, nil, false, emptyCtxSig[HeaderSize:]); err != nil {
		t.Fatal(err)
	}
	if err := Verify(wrappedPub, msg, emptyCtxSig); !errors.Is(err, ErrSignature) {
		t.Fatalf("empty-context ML-DSA-65 sig accepted: got %v, want ErrSignature", err)
	}

	// Scheme-1 hybrid context.
	hybridCtxSig := make([]byte, SignatureSize)
	copy(hybridCtxSig, h[:])
	if err := mldsa65.SignTo(rawPriv, msg, []byte("fluentum/hybrid/1"), false, hybridCtxSig[HeaderSize:]); err != nil {
		t.Fatal(err)
	}
	if err := Verify(wrappedPub, msg, hybridCtxSig); !errors.Is(err, ErrSignature) {
		t.Fatalf("hybrid-context ML-DSA-65 sig accepted: got %v, want ErrSignature", err)
	}

	// Positive control: signing with Context must verify.
	validSig := make([]byte, SignatureSize)
	copy(validSig, h[:])
	if err := mldsa65.SignTo(rawPriv, msg, []byte(Context), false, validSig[HeaderSize:]); err != nil {
		t.Fatal(err)
	}
	if err := Verify(wrappedPub, msg, validSig); err != nil {
		t.Fatalf("positive control failed: %v", err)
	}
}

func TestCrossSchemeRejectionAgainstHybridScheme1(t *testing.T) {
	// Even with the exact same 32-byte master seed, scheme 1 and scheme 2
	// must derive distinct ML-DSA-65 keys and reject each other's keys/sigs.
	seed := bytes.Repeat([]byte{0x42}, SeedSize)
	hybPub, hybPriv, err := hybrid.NewKeyFromSeed(seed)
	if err != nil {
		t.Fatal(err)
	}
	purePub, purePriv, err := NewKeyFromSeed(seed)
	if err != nil {
		t.Fatal(err)
	}

	// ML-DSA-65 public key payloads must differ due to HKDF domain separation.
	hybMLPub := hybPub[hybrid.HeaderSize+ed25519.PublicKeySize:]
	pureMLPub := purePub[HeaderSize:]
	if bytes.Equal(hybMLPub, pureMLPub) {
		t.Fatal("scheme 1 and scheme 2 derived identical ML-DSA-65 public keys from the same seed")
	}

	msg := []byte("cross-scheme-rejection")
	hybSig, err := hybrid.Sign(hybPriv, msg)
	if err != nil {
		t.Fatal(err)
	}
	pureSig, err := Sign(purePriv, msg)
	if err != nil {
		t.Fatal(err)
	}

	// Direct cross-scheme calls must fail.
	if err := Verify(hybPub, msg, hybSig); !errors.Is(err, ErrSize) {
		t.Fatalf("hybrid pub/sig in purepq.Verify: got %v, want ErrSize", err)
	}
	if err := Verify(purePub, msg, hybSig); !errors.Is(err, ErrSize) {
		t.Fatalf("hybrid sig with pure pub: got %v, want ErrSize", err)
	}
	if err := hybrid.Verify(purePub, msg, pureSig); err == nil {
		t.Fatal("pure pub/sig accepted by hybrid.Verify")
	}
	if err := hybrid.Verify(hybPub, msg, pureSig); err == nil {
		t.Fatal("pure sig accepted by hybrid.Verify")
	}

	// Re-wrapping the ML-DSA-65 half of a hybrid pubkey+sig with scheme-2 headers must still fail.
	h := header()
	rewrappedPub := make([]byte, PublicKeySize)
	copy(rewrappedPub, h[:])
	copy(rewrappedPub[HeaderSize:], hybMLPub)

	rewrappedSig := make([]byte, SignatureSize)
	copy(rewrappedSig, h[:])
	copy(rewrappedSig[HeaderSize:], hybSig[hybrid.HeaderSize+ed25519.SignatureSize:])

	if err := Verify(rewrappedPub, msg, rewrappedSig); !errors.Is(err, ErrSignature) {
		t.Fatalf("rewrapped hybrid ML-DSA-65 half accepted by purepq.Verify: got %v, want ErrSignature", err)
	}
}

func TestMalformedInputsZeroPanic(t *testing.T) {
	malformed := [][]byte{
		nil,
		{},
		{1},
		{1, 2, 0, 0},
		make([]byte, 35),
		make([]byte, 37),
		make([]byte, PublicKeySize-1),
		make([]byte, PublicKeySize+1),
		make([]byte, SignatureSize-1),
		make([]byte, SignatureSize+1),
	}

	for _, b := range malformed {
		_ = ParsePublicKey(b)
		_ = ParsePrivateKey(b)
		_ = ParseSignature(b)
		_, _ = PublicKey(b)
		_, _ = Sign(b, []byte("msg"))
		_ = Verify(b, []byte("msg"), b)
		_, _, _ = NewKeyFromSeed(b)
	}

	// Correct length + header but all-zero ML-DSA-65 payload: ParsePublicKey and Verify must not panic.
	h := header()
	zeroPub := make([]byte, PublicKeySize)
	copy(zeroPub, h[:])
	zeroSig := make([]byte, SignatureSize)
	copy(zeroSig, h[:])
	if err := Verify(zeroPub, []byte("msg"), zeroSig); err == nil {
		t.Fatal("all-zero pubkey/signature unexpectedly verified")
	}
}
