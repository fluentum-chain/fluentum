package cmd

import (
	"testing"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

func TestDefaultsRejectClassicalSigning(t *testing.T) {
	root := NewRootCmd()
	initCmd, _, err := root.Find([]string{"init"})
	if err != nil {
		t.Fatal(err)
	}
	algo, err := initCmd.Flags().GetString("consensus-key-algo")
	if err != nil {
		t.Fatal(err)
	}
	if algo != hybrid.KeyType {
		t.Fatalf("consensus default %q", algo)
	}
	if err := initCmd.ParseFlags([]string{"--consensus-key-algo", "ed25519"}); err != nil {
		t.Fatal(err)
	}
	if err := initCmd.PreRunE(initCmd, []string{"moniker"}); err == nil {
		t.Fatal("ed25519 consensus key was accepted")
	}

	add, _, err := root.Find([]string{"keys", "add"})
	if err != nil {
		t.Fatal(err)
	}
	keyType, err := add.Flags().GetString("key-type")
	if err != nil {
		t.Fatal(err)
	}
	if keyType != hybrid.KeyType {
		t.Fatalf("account key default %q", keyType)
	}
}
