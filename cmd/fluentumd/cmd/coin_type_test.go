package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/keys"

	"github.com/fluentum-chain/fluentum/app"
)

// Public BIP-39 test mnemonic. It is not a Fluentum key.
const publicTestMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

func TestCoinTypeFlagDefaultsAndAccepts118(t *testing.T) {
	cmd := keys.AddKeyCommand()
	got, err := cmd.Flags().GetUint32("coin-type")
	if err != nil {
		t.Fatal(err)
	}
	if got != app.CoinType {
		t.Fatalf("default --coin-type %d, app.CoinType %d", got, app.CoinType)
	}
	if err := cmd.Flags().Set("coin-type", "118"); err != nil {
		t.Fatal(err)
	}
	got, err = cmd.Flags().GetUint32("coin-type")
	if err != nil {
		t.Fatal(err)
	}
	if got != 118 {
		t.Fatalf("--coin-type 118 was read as %d", got)
	}
}

func TestKeysAddRecoverCoinTypes(t *testing.T) {
	legacy := recoverWithKeysAdd(t, "118")
	const wantLegacy = "flu19rl4cm2hmr8afy4kldpxz3fka4jguq0a5djqyj"
	if legacy != wantLegacy {
		t.Fatalf("coin type 118 address %s, want %s", legacy, wantLegacy)
	}
	def := recoverWithKeysAdd(t, "")
	const wantDefault = "flu17qd08nrfvc4mn48epcspp3r9fk30xunmkcuzy2"
	if def != wantDefault {
		t.Fatalf("default coin type address %s, want %s", def, wantDefault)
	}
	if def == legacy {
		t.Fatal("default coin type and 118 produced the same address")
	}
}

func recoverWithKeysAdd(t *testing.T, coinType string) string {
	t.Helper()
	home := t.TempDir()
	src := filepath.Join(home, "mnemonic.txt")
	if err := os.WriteFile(src, []byte(publicTestMnemonic), 0o600); err != nil {
		t.Fatal(err)
	}
	root := NewRootCmd()
	if root.PersistentFlags().Lookup(flags.FlagHome) == nil {
		root.PersistentFlags().String(flags.FlagHome, home, "node home")
	}
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	args := []string{
		"keys", "add", "recovered",
		"--recover",
		"--source", src,
		"--keyring-backend", "test",
		"--keyring-dir", home,
		"--home", home,
		"--output", "json",
	}
	if coinType != "" {
		args = append(args, "--coin-type", coinType)
	}
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		t.Fatalf("keys add --coin-type %q: %v\nstderr: %s\nstdout: %s", coinType, err, stderr.String(), stdout.String())
	}
	raw := stdout.String()
	start := strings.Index(raw, "{")
	if start < 0 {
		t.Fatalf("keys add produced no JSON\nstdout: %s\nstderr: %s", raw, stderr.String())
	}
	var parsed struct {
		Address string `json:"address"`
	}
	if err := json.Unmarshal([]byte(raw[start:]), &parsed); err != nil {
		t.Fatalf("parse keys add output: %v\n%s", err, raw[start:])
	}
	if parsed.Address == "" {
		t.Fatalf("keys add JSON has no address: %s", raw[start:])
	}
	return parsed.Address
}
