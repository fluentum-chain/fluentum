package cmd

import (
	"testing"

	"github.com/cosmos/cosmos-sdk/crypto/hd"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

func TestConsensusStaysHybridAndAccountsDefaultToSecp256k1(t *testing.T) {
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
	if err := initCmd.ParseFlags([]string{"--consensus-key-algo", "pure_ml_dsa_65"}); err != nil {
		t.Fatal(err)
	}
	if err := initCmd.PreRunE(initCmd, []string{"moniker"}); err != nil {
		t.Fatalf("pure_ml_dsa_65 consensus key rejected: %v", err)
	}

	add, _, err := root.Find([]string{"keys", "add"})
	if err != nil {
		t.Fatal(err)
	}
	keyType, err := add.Flags().GetString("key-type")
	if err != nil {
		t.Fatal(err)
	}
	if keyType != string(hd.Secp256k1Type) {
		t.Fatalf("account key default %q", keyType)
	}

	testnet, _, err := root.Find([]string{"testnet", "init-files"})
	if err != nil {
		t.Fatal(err)
	}
	consensus, err := testnet.Flags().GetString("consensus-key-algo")
	if err != nil {
		t.Fatal(err)
	}
	if consensus != hybrid.KeyType {
		t.Fatalf("testnet consensus default %q", consensus)
	}
	account, err := testnet.Flags().GetString("key-type")
	if err != nil {
		t.Fatal(err)
	}
	if account != string(hd.Secp256k1Type) {
		t.Fatalf("testnet account default %q", account)
	}
	if err := testnet.ParseFlags([]string{"--consensus-key-algo", "ed25519"}); err != nil {
		t.Fatal(err)
	}
	if err := testnet.PreRunE(testnet, nil); err == nil {
		t.Fatal("ed25519 testnet consensus key was accepted")
	}
	if err := testnet.ParseFlags([]string{"--consensus-key-algo", "pure_ml_dsa_65"}); err != nil {
		t.Fatal(err)
	}
	if err := testnet.PreRunE(testnet, nil); err != nil {
		t.Fatalf("pure_ml_dsa_65 testnet consensus key rejected: %v", err)
	}
}
