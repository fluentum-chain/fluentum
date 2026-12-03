package app

import "testing"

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
}
