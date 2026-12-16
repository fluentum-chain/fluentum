package app

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

func TestNamingConstants(t *testing.T) {
	if AccountAddrPrefix != "flu" {
		t.Fatalf("account prefix %q", AccountAddrPrefix)
	}
	if Bech32ValidatorAddr != "fluvaloper" || Bech32ConsensusAddr != "fluvalcons" {
		t.Fatalf("derived prefixes val=%q cons=%q", Bech32ValidatorAddr, Bech32ConsensusAddr)
	}
	if Bech32AccountPub != "flupub" || Bech32ValidatorPub != "fluvaloperpub" || Bech32ConsensusPub != "fluvalconspub" {
		t.Fatalf("pub prefixes %q %q %q", Bech32AccountPub, Bech32ValidatorPub, Bech32ConsensusPub)
	}
	if BaseDenom != "uflumx" || DisplayDenom != "flumx" || DenomDecimals != 6 {
		t.Fatalf("denom %s %s decimals %d", BaseDenom, DisplayDenom, DenomDecimals)
	}
	if ChainIDLocal != "fluentum-local-1" || ChainIDTestnet != "fluentum-testnet-1" {
		t.Fatalf("chain ids %s %s", ChainIDLocal, ChainIDTestnet)
	}
	if BIP44CoinType != 4400 {
		t.Fatalf("bip44 coin type %d", BIP44CoinType)
	}
	cfg := sdk.GetConfig()
	if cfg.GetCoinType() != BIP44CoinType {
		t.Fatalf("sealed coin type %d", cfg.GetCoinType())
	}
	if cfg.GetPurpose() != 44 {
		t.Fatalf("bip44 purpose %d", cfg.GetPurpose())
	}
	wantPath := "m/44'/4400'/0'/0/0"
	if cfg.GetFullBIP44Path() != wantPath {
		t.Fatalf("bip44 path %s", cfg.GetFullBIP44Path())
	}
	if cfg.GetFullFundraiserPath() != wantPath {
		t.Fatalf("fundraiser path %s", cfg.GetFullFundraiserPath())
	}
}
