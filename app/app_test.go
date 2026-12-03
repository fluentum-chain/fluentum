package app

import (
	"testing"

	"cosmossdk.io/log/v2"
	dbm "github.com/cosmos/cosmos-db"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

type memOptions struct{}

func (memOptions) Get(string) interface{} { return nil }

func TestNewApp(t *testing.T) {
	application := NewFluentumApp(log.NewNopLogger(), dbm.NewMemDB(), false, memOptions{})
	if application.Name() != AppName {
		t.Fatalf("name %q", application.Name())
	}
	if sdk.GetConfig().GetBech32AccountAddrPrefix() != AccountAddrPrefix {
		t.Fatalf("sealed account prefix %q", sdk.GetConfig().GetBech32AccountAddrPrefix())
	}
	if sdk.DefaultBondDenom != BaseDenom {
		t.Fatalf("bond denom %q", sdk.DefaultBondDenom)
	}
	genesis := application.DefaultGenesis()
	if len(genesis) == 0 {
		t.Fatal("default genesis is empty")
	}
	for _, name := range []string{"auth", "bank", "staking", "gov", "mint"} {
		if _, ok := genesis[name]; !ok {
			t.Fatalf("default genesis missing %s", name)
		}
	}
}
