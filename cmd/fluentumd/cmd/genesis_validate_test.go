package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cosmossdk.io/log/v2"
	dbm "github.com/cosmos/cosmos-db"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdked "github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	sdksecp "github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"github.com/fluentum-chain/fluentum/app"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

func TestGenesisValidateCommand(t *testing.T) {
	home := t.TempDir()
	run(t, "init", "node", "--chain-id", "t-1", "--home", home)
	genesis := filepath.Join(home, "config", "genesis.json")

	if err := validateGenesis(home, genesis); err != nil {
		t.Fatalf("fresh genesis: %v", err)
	}

	hybridKey, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	writeAccount(t, genesis, hybridKey.PubKey())
	if err := validateGenesis(home, genesis); err != nil {
		t.Fatalf("hybrid account: %v", err)
	}

	writeAccount(t, genesis, sdksecp.GenPrivKey().PubKey())
	if err := validateGenesis(home, genesis); err != nil {
		t.Fatalf("secp256k1 account: %v", err)
	}

	writeAccount(t, genesis, sdked.GenPrivKey().PubKey())
	err = validateGenesis(home, genesis)
	if err == nil || !strings.Contains(err.Error(), "not an account key") {
		t.Fatalf("ed25519 account accepted: %v", err)
	}
}

func validateGenesis(home, genesis string) error {
	root := NewRootCmd()
	if root.PersistentFlags().Lookup("home") == nil {
		root.PersistentFlags().String("home", home, "home")
	}
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs([]string{"genesis", "validate", genesis, "--home", home})
	return root.Execute()
}

func run(t *testing.T, args ...string) {
	t.Helper()
	devNull, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = devNull
	t.Cleanup(func() {
		os.Stdout = old
		_ = devNull.Close()
	})
	root := NewRootCmd()
	root.SetOut(&bytes.Buffer{})
	root.SetErr(&bytes.Buffer{})
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
}

func writeAccount(t *testing.T, genesis string, pub cryptotypes.PubKey) {
	t.Helper()
	raw, err := os.ReadFile(genesis) //nolint:gosec // genesis is a file this test wrote under t.TempDir
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var state map[string]json.RawMessage
	if err := json.Unmarshal(doc["app_state"], &state); err != nil {
		t.Fatal(err)
	}
	application := app.NewFluentumApp(log.NewNopLogger(), dbm.NewMemDB(), false, nopOptions{})
	var authGen authtypes.GenesisState
	if err := application.AppCodec().UnmarshalJSON(state[authtypes.ModuleName], &authGen); err != nil {
		t.Fatal(err)
	}
	acc := authtypes.NewBaseAccount(sdk.AccAddress(pub.Address()), pub, 0, 0)
	packed, err := codectypes.NewAnyWithValue(acc)
	if err != nil {
		t.Fatal(err)
	}
	authGen.Accounts = []*codectypes.Any{packed}
	encoded, err := application.AppCodec().MarshalJSON(&authGen)
	if err != nil {
		t.Fatal(err)
	}
	state[authtypes.ModuleName] = encoded
	appState, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	doc["app_state"] = appState
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(genesis, out, 0o600); err != nil {
		t.Fatal(err)
	}
}
