package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKeysAddCoinTypeDefault(t *testing.T) {
	root := NewRootCmd()
	add, _, err := root.Find([]string{"keys", "add"})
	if err != nil {
		t.Fatal(err)
	}
	flag := add.Flags().Lookup("coin-type")
	if flag == nil {
		t.Fatal("coin-type flag missing on keys add")
	}
	if flag.DefValue != "118" {
		t.Fatalf("coin-type default %q", flag.DefValue)
	}
}

func TestKeysAddDefaultIsSecp256k1(t *testing.T) {
	home := t.TempDir()
	out, err := runKeys(home, "keys", "add", "wallet", "--keyring-backend", "test", "--output", "json", "--no-backup")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "/cosmos.crypto.secp256k1.PubKey") {
		t.Fatalf("default key is not secp256k1: %s", out)
	}
	if strings.Contains(out, "fluentum.crypto.hybrid") {
		t.Fatalf("default key is hybrid: %s", out)
	}
}

func TestKeysAddHybridFlag(t *testing.T) {
	home := t.TempDir()
	out, err := runKeys(home, "keys", "add", "pq", "--keyring-backend", "test", "--output", "json", "--no-backup", "--key-type", "hybrid_ed25519_ml_dsa_65") // gitleaks:allow
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "/fluentum.crypto.hybrid.v1.PubKey") {
		t.Fatalf("hybrid flag did not create a hybrid key: %s", out)
	}
}

func TestKeysAddPureMLDSA65Algo(t *testing.T) {
	home := t.TempDir()
	out, err := runKeys(home, "keys", "add", "pure", "--keyring-backend", "test", "--output", "json", "--no-backup", "--algo", "pure_ml_dsa_65")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "/fluentum.crypto.purepq.v1.PubKey") {
		t.Fatalf("pure algo did not create a scheme 2 key: %s", out)
	}
}

func TestKeysImportHexPureMLDSA65(t *testing.T) {
	home := t.TempDir()
	seed := "0909090909090909090909090909090909090909090909090909090909090909"
	out, err := runKeys(home, "keys", "import-hex", "imported", seed, "--keyring-backend", "test", "--algo", "pure_ml_dsa_65")
	if err != nil {
		t.Fatal(err)
	}
	_ = out
	shown, err := runKeys(home, "keys", "show", "imported", "--pubkey", "--keyring-backend", "test")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(shown, "pure") && !strings.Contains(shown, "purepq") && !strings.Contains(shown, "MlDsa65") {
		t.Fatalf("imported key pubkey output: %s", shown)
	}
}

func TestKeysAddRejectsOtherKeyTypes(t *testing.T) {
	for _, kind := range []string{"ed25519", "ml_dsa_65", "secp256r1", "secp256k1eth"} {
		home := t.TempDir()
		_, err := runKeys(home, "keys", "add", "nope", "--keyring-backend", "test", "--output", "json", "--no-backup", "--key-type", kind)
		if err == nil {
			t.Fatalf("key type %s was accepted", kind)
		}
	}
}

func TestCoinType4400KeyIsNotRewritten(t *testing.T) {
	home := t.TempDir()
	mnemonic := filepath.Join(home, "mnemonic.txt")
	phrase := "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	if err := os.WriteFile(mnemonic, []byte(phrase), 0o600); err != nil {
		t.Fatal(err)
	}
	oldOut, err := runKeys(home, "keys", "add", "old", "--recover", "--source", mnemonic, "--coin-type", "4400", "--keyring-backend", "test", "--output", "json", "--no-backup")
	if err != nil {
		t.Fatal(err)
	}
	freshOut, err := runKeys(home, "keys", "add", "fresh", "--recover", "--source", mnemonic, "--keyring-backend", "test", "--output", "json", "--no-backup")
	if err != nil {
		t.Fatal(err)
	}
	oldAddr := jsonAddress(t, oldOut)
	freshAddr := jsonAddress(t, freshOut)
	if oldAddr == freshAddr {
		t.Fatalf("coin type 4400 and 118 derived the same address %s", oldAddr)
	}
	shown, err := runKeys(home, "keys", "show", "old", "--address", "--keyring-backend", "test")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(shown) != oldAddr {
		t.Fatalf("stored 4400 key changed: stored %s show %s", oldAddr, strings.TrimSpace(shown))
	}
}

func jsonAddress(t *testing.T, out string) string {
	t.Helper()
	var doc struct {
		Address string `json:"address"`
	}
	start := strings.Index(out, "{")
	end := strings.LastIndex(out, "}")
	if start < 0 || end < start {
		t.Fatalf("json missing from %s", out)
	}
	if err := json.Unmarshal([]byte(out[start:end+1]), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Address == "" {
		t.Fatalf("address missing from %s", out)
	}
	return doc.Address
}

func runKeys(home string, args ...string) (string, error) {
	var buf bytes.Buffer
	root := NewRootCmd()
	root.SetOut(&buf)
	root.SetErr(&buf)
	if root.PersistentFlags().Lookup("home") == nil {
		root.PersistentFlags().String("home", home, "home")
	}
	root.SetArgs(append(append([]string{}, args...), "--home", home, "--keyring-dir", home))
	err := root.Execute()
	return buf.String(), err
}

func TestKeysAddFileBackend(t *testing.T) {
	home := t.TempDir()
	out := addKey(t, home, "file", "operator")
	if !strings.Contains(out, "operator") {
		t.Fatalf("key name missing from output: %s", out)
	}
	dir := filepath.Join(home, "keyring-file")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var sawKey bool
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode %o", entry.Name(), info.Mode().Perm())
		}
		if entry.Name() != "keyhash" {
			sawKey = true
		}
	}
	if !sawKey {
		t.Fatal("file backend wrote no key")
	}
}

func TestKeysAddOSBackend(t *testing.T) {
	home := t.TempDir()
	const name = "fluentum-os-check"
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := addKeyResult(home, "os", name)
		done <- result{out: out, err: err}
	}()
	var out string
	var err error
	select {
	case got := <-done:
		out, err = got.out, got.err
	case <-time.After(8 * time.Second):
		t.Log("os keyring backend timed out")
		return
	}
	if err != nil {
		if osKeyringUnavailable(err) {
			t.Logf("os keyring backend is not available: %v", err)
			return
		}
		t.Fatal(err)
	}
	if !strings.Contains(out, name) {
		t.Fatalf("key name missing from output: %s", out)
	}
	t.Cleanup(func() {
		root := NewRootCmd()
		root.SetOut(&bytes.Buffer{})
		root.SetErr(&bytes.Buffer{})
		if root.PersistentFlags().Lookup("home") == nil {
			root.PersistentFlags().String("home", home, "home")
		}
		root.SetArgs([]string{
			"keys", "delete", name, "--yes",
			"--home", home,
			"--keyring-dir", home,
			"--keyring-backend", "os",
		})
		_ = root.Execute()
	})
}

func addKey(t *testing.T, home, backend, name string) string {
	t.Helper()
	out, err := addKeyResult(home, backend, name)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func addKeyResult(home, backend, name string) (string, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return "", err
	}
	old := os.Stdin
	os.Stdin = reader
	defer func() { os.Stdin = old }()
	go func() {
		_, _ = writer.Write([]byte("testpass\ntestpass\n"))
		_ = writer.Close()
	}()

	var buf bytes.Buffer
	root := NewRootCmd()
	root.SetOut(&buf)
	root.SetErr(&buf)
	if root.PersistentFlags().Lookup("home") == nil {
		root.PersistentFlags().String("home", home, "home")
	}
	root.SetArgs([]string{
		"keys", "add", name,
		"--home", home,
		"--keyring-dir", home,
		"--keyring-backend", backend,
		"--output", "json",
	})
	err = root.Execute()
	return buf.String(), err
}

func osKeyringUnavailable(err error) bool {
	text := strings.ToLower(err.Error())
	for _, part := range []string{
		"not available",
		"no backend",
		"dbus",
		"secret service",
		"gnome-keyring",
		"no such file",
	} {
		if strings.Contains(text, part) {
			return true
		}
	}
	return false
}
