package hybrid

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

type acvpKeyGenFile struct {
	Algorithm    string       `json:"algorithm"`
	Revision     string       `json:"revision"`
	ParameterSet string       `json:"parameter_set"`
	Mode         string       `json:"mode"`
	Vectors      []acvpKeyGen `json:"vectors"`
}

type acvpKeyGen struct {
	TcID int    `json:"tc_id"`
	Seed string `json:"seed"`
	Pk   string `json:"pk"`
	Sk   string `json:"sk"`
}

func TestACVPMLDSA65KeyGen(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(moduleRoot(t), "testdata", "pq-vectors", "ml-dsa-65-acvp-keygen.json")) //nolint:gosec // G304: path is the repo vector file
	if err != nil {
		t.Fatal(err)
	}
	var file acvpKeyGenFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if file.Algorithm != "ML-DSA" || file.Revision != "FIPS204" || file.ParameterSet != "ML-DSA-65" || file.Mode != "keyGen" {
		t.Fatalf("header %+v", file)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("no vectors")
	}
	for _, v := range file.Vectors {
		seed, err := hex.DecodeString(v.Seed)
		if err != nil {
			t.Fatal(err)
		}
		wantPK, err := hex.DecodeString(v.Pk)
		if err != nil {
			t.Fatal(err)
		}
		wantSK, err := hex.DecodeString(v.Sk)
		if err != nil {
			t.Fatal(err)
		}
		if len(seed) != mldsa65.SeedSize {
			t.Fatalf("tc %d seed %d", v.TcID, len(seed))
		}
		var seedArr [mldsa65.SeedSize]byte
		copy(seedArr[:], seed)
		pk, sk := mldsa65.NewKeyFromSeed(&seedArr)
		gotPK, err := pk.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		gotSK, err := sk.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gotPK, wantPK) || !bytes.Equal(gotSK, wantSK) {
			t.Fatalf("tc %d key mismatch", v.TcID)
		}
	}
}

func TestPlainEd25519SignatureRejected(t *testing.T) {
	pub, priv, err := NewKeyFromSeed(bytes.Repeat([]byte{7}, SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	key, err := loadPrivate(priv)
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("plain-ed25519")
	raw := ed25519.Sign(key.ed, msg)
	if Verify(pub, msg, raw) == nil {
		t.Fatal("plain ed25519 signature was accepted")
	}
}

func TestEmptyContextMLDSASignatureRejected(t *testing.T) {
	pub, priv, err := NewKeyFromSeed(bytes.Repeat([]byte{7}, SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	key, err := loadPrivate(priv)
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("empty-context")
	sig := make([]byte, SignatureSize)
	copy(sig, header())
	copy(sig[HeaderSize:], ed25519.Sign(key.ed, edMessage(msg)))
	if err := mldsa65.SignTo(key.ml, msg, nil, false, sig[HeaderSize+edSigSize:]); err != nil {
		t.Fatal(err)
	}
	if Verify(pub, msg, sig) == nil {
		t.Fatal("empty-context ML-DSA half was accepted")
	}
	good, err := Sign(priv, msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(pub, msg, good); err != nil {
		t.Fatal(err)
	}
}
