package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	if flag.DefValue != "4400" {
		t.Fatalf("coin-type default %q", flag.DefValue)
	}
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
	out, err := addKeyResult(home, "os", name)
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
