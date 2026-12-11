package hybrid

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Vector file. Private keys are not stored. A vector is reproduced from
// the public label: seed = SHA-256("fluentum-pq-vector/" + label).
// Those labels are test inputs, not validator or account keys.

type vectorFile struct {
	Scheme           string   `json:"scheme"`
	Version          int      `json:"version"`
	SchemeID         int      `json:"scheme_id"`
	MLDSAContext     string   `json:"mldsa_context"`
	Ed25519PrefixHex string   `json:"ed25519_prefix_hex"`
	SeedRule         string   `json:"seed_rule"`
	Notes            string   `json:"notes"`
	Vectors          []vector `json:"vectors"`
}

type vector struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	MessageHex   string `json:"message_hex"`
	PublicKeyHex string `json:"public_key_hex"`
	SignatureHex string `json:"signature_hex"`
}

func TestPublishedVectors(t *testing.T) {
	path := filepath.Join(moduleRoot(t), "testdata", "pq-vectors", "hybrid-ed25519-ml-dsa-65.json")
	if os.Getenv("FLUENTUM_WRITE_VECTORS") == "1" {
		if err := os.WriteFile(path, mustVectorFile(t), 0o600); err != nil { //nolint:gosec // G304: path is the repo vector file
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(path) //nolint:gosec // G304: path is the repo vector file
	if err != nil {
		t.Fatal(err)
	}
	var file vectorFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if file.Scheme != KeyType || file.Version != int(Version1) || file.SchemeID != int(SchemeEd25519MLDSA65) {
		t.Fatalf("header %+v", file)
	}
	if file.MLDSAContext != string(mldsaContext) {
		t.Fatalf("context %q", file.MLDSAContext)
	}
	prefix, err := hex.DecodeString(file.Ed25519PrefixHex)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(prefix, ed25519Prefix) {
		t.Fatal("ed25519 prefix mismatch")
	}
	if len(file.Vectors) == 0 {
		t.Fatal("no vectors")
	}
	for _, v := range file.Vectors {
		msg, err := hex.DecodeString(v.MessageHex)
		if err != nil {
			t.Fatal(err)
		}
		wantPub, err := hex.DecodeString(v.PublicKeyHex)
		if err != nil {
			t.Fatal(err)
		}
		wantSig, err := hex.DecodeString(v.SignatureHex)
		if err != nil {
			t.Fatal(err)
		}
		pub, priv, err := NewKeyFromSeed(vectorSeed(v.Label))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(pub, wantPub) {
			t.Fatalf("%s public key mismatch", v.ID)
		}
		sig, err := Sign(priv, msg)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(sig, wantSig) {
			t.Fatalf("%s signature mismatch", v.ID)
		}
		if err := Verify(wantPub, msg, wantSig); err != nil {
			t.Fatalf("%s verify: %v", v.ID, err)
		}
	}
}

func vectorSeed(label string) []byte {
	sum := sha256.Sum256([]byte("fluentum-pq-vector/" + label))
	return sum[:]
}

func mustVectorFile(t *testing.T) []byte {
	t.Helper()
	labels := []struct {
		id  string
		msg string
	}{
		{id: "vector-1", msg: "fluentum-vector-1"},
		{id: "vector-empty", msg: ""},
		{id: "vector-binary", msg: "\x00fluentum\xff"},
	}
	file := vectorFile{
		Scheme:           KeyType,
		Version:          int(Version1),
		SchemeID:         int(SchemeEd25519MLDSA65),
		MLDSAContext:     string(mldsaContext),
		Ed25519PrefixHex: hex.EncodeToString(ed25519Prefix),
		SeedRule:         `seed = SHA-256("fluentum-pq-vector/" + label); label is a public test string, not a key`,
		Notes:            "Both halves must verify. ML-DSA-65 signing is deterministic (FIPS 204 zero randomness) with the context above. Ed25519 signs the prefix bytes plus the message. No private key is stored in this file.",
	}
	for _, item := range labels {
		msg := []byte(item.msg)
		pub, priv, err := NewKeyFromSeed(vectorSeed(item.id))
		if err != nil {
			t.Fatal(err)
		}
		sig, err := Sign(priv, msg)
		if err != nil {
			t.Fatal(err)
		}
		file.Vectors = append(file.Vectors, vector{
			ID:           item.id,
			Label:        item.id,
			MessageHex:   hex.EncodeToString(msg),
			PublicKeyHex: hex.EncodeToString(pub),
			SignatureHex: hex.EncodeToString(sig),
		})
	}
	out, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(out, '\n')
}

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}
