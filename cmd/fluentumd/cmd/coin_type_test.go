package cmd

import (
	"testing"

	"github.com/cosmos/cosmos-sdk/client/keys"

	"github.com/fluentum-chain/fluentum/app"
)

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
