package app

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/cosmos/cosmos-sdk/crypto/hd"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/go-bip39"
)

// Public BIP-39 test mnemonic. It is not a Fluentum key.
const testMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

func TestDefaultHDPathUsesCoinType(t *testing.T) {
	if sdk.GetConfig().GetCoinType() != CoinType {
		t.Fatalf("sealed coin type %d", sdk.GetConfig().GetCoinType())
	}
	want := hd.CreateHDPath(CoinType, 0, 0).String()
	if DefaultHDPath() != want {
		t.Fatalf("DefaultHDPath %s, CreateHDPath %s", DefaultHDPath(), want)
	}
	if sdk.GetConfig().GetFullBIP44Path() != want {
		t.Fatalf("full BIP-44 path %s", sdk.GetConfig().GetFullBIP44Path())
	}
	if sdk.GetConfig().GetFullFundraiserPath() != want {
		t.Fatalf("fundraiser path %s", sdk.GetConfig().GetFullFundraiserPath())
	}
	if !strings.Contains(want, "/4400'/") {
		t.Fatalf("path %s does not use coin type 4400", want)
	}
}

func TestMnemonicAddress(t *testing.T) {
	const want = "flu17qd08nrfvc4mn48epcspp3r9fk30xunmkcuzy2"
	got := addressForCoinType(t, CoinType)
	if got != want {
		t.Fatalf("address %s, want %s", got, want)
	}
	legacy := addressForCoinType(t, 118)
	if legacy == got {
		t.Fatal("coin type 118 derived the same address as the Fluentum coin type")
	}
}

func TestShellCoinTypeMatchesConstant(t *testing.T) {
	data, err := os.ReadFile("../scripts/coin-type.sh")
	if err != nil {
		t.Fatal(err)
	}
	var found string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "FLUENTUM_COIN_TYPE=") {
			found = strings.TrimPrefix(line, "FLUENTUM_COIN_TYPE=")
		}
	}
	if found == "" {
		t.Fatal("scripts/coin-type.sh does not set FLUENTUM_COIN_TYPE")
	}
	n, err := strconv.ParseUint(found, 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	if uint32(n) != CoinType {
		t.Fatalf("shell coin type %s, app.CoinType %d", found, CoinType)
	}

	initNode, err := os.ReadFile("../scripts/gcp/init-node.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(initNode)
	if !strings.Contains(text, `source "$_coin_type_sh"`) {
		t.Fatal("init-node.sh does not source scripts/coin-type.sh")
	}
	if !strings.Contains(text, `--coin-type "$FLUENTUM_COIN_TYPE"`) {
		t.Fatal("init-node.sh does not pass --coin-type \"$FLUENTUM_COIN_TYPE\"")
	}
}

func addressForCoinType(t *testing.T, coinType uint32) string {
	t.Helper()
	if !bip39.IsMnemonicValid(testMnemonic) {
		t.Fatal("test mnemonic is not valid BIP-39")
	}
	seed := bip39.NewSeed(testMnemonic, "")
	master, chain := hd.ComputeMastersFromSeed(seed)
	priv, err := hd.DerivePrivateKeyForPath(master, chain, hd.CreateHDPath(coinType, 0, 0).String())
	if err != nil {
		t.Fatal(err)
	}
	key := &secp256k1.PrivKey{Key: priv}
	return sdk.AccAddress(key.PubKey().Address()).String()
}
