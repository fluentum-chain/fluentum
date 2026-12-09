package app

import (
	"fmt"

	clienthelpers "cosmossdk.io/client/v2/helpers"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

const (
	// AppName is the application name recorded in version output.
	AppName = "fluentum"
	// BinaryName is the command name.
	BinaryName = "fluentumd"
	// NodeHomeName is the directory name under the user's home.
	NodeHomeName = ".fluentum"
	// EnvPrefix is the environment-variable prefix for CLI flags.
	EnvPrefix = "FLUENTUM"

	// AccountAddrPrefix is the bech32 human-readable prefix for accounts.
	AccountAddrPrefix = "flu"
	// BaseDenom is the integer base denomination. 1 flumx = 10^6 uflumx.
	BaseDenom = "uflumx"
	// DisplayDenom is the display denomination.
	DisplayDenom = "flumx"
	// DenomDecimals is the number of decimal places between DisplayDenom and BaseDenom.
	DenomDecimals = 6

	// ChainIDLocal is the chain id for a local node or local testnet.
	ChainIDLocal = "fluentum-local-1"
	// ChainIDTestnet is the chain id of the live private testnet.
	ChainIDTestnet = "fluentum-testnet-1"

	// CoinType is the BIP-44 coin type for new Fluentum account keys.
	// It is not in SLIP-0044 until that registration is accepted.
	// keys add --coin-type 118 still derives the previous Cosmos path.
	CoinType uint32 = 4400

	// Bech32 prefixes derived from AccountAddrPrefix with the SDK parts
	// pub, val, oper, and cons.
	Bech32AccountAddr   = AccountAddrPrefix
	Bech32AccountPub    = AccountAddrPrefix + sdk.PrefixPublic
	Bech32ValidatorAddr = AccountAddrPrefix + sdk.PrefixValidator + sdk.PrefixOperator
	Bech32ValidatorPub  = AccountAddrPrefix + sdk.PrefixValidator + sdk.PrefixOperator + sdk.PrefixPublic
	Bech32ConsensusAddr = AccountAddrPrefix + sdk.PrefixValidator + sdk.PrefixConsensus
	Bech32ConsensusPub  = AccountAddrPrefix + sdk.PrefixValidator + sdk.PrefixConsensus + sdk.PrefixPublic
)

// DefaultHDPath is the account path m/44'/<CoinType>'/0'/0/0.
func DefaultHDPath() string {
	return fmt.Sprintf("m/44'/%d'/0'/0/0", CoinType)
}

// DefaultNodeHome is the default node home directory.
var DefaultNodeHome string

func init() {
	clienthelpers.EnvPrefix = EnvPrefix
	// DefaultParams in staking and mint read this variable when genesis is created.
	sdk.DefaultBondDenom = BaseDenom

	cfg := sdk.GetConfig()
	cfg.SetBech32PrefixForAccount(Bech32AccountAddr, Bech32AccountPub)
	cfg.SetBech32PrefixForValidator(Bech32ValidatorAddr, Bech32ValidatorPub)
	cfg.SetBech32PrefixForConsensusNode(Bech32ConsensusAddr, Bech32ConsensusPub)
	cfg.SetCoinType(CoinType)
	// SetCoinType updates GetFullBIP44Path. The older getter is a stored
	// string, so set that too. Otherwise it stays on the SDK path for 118.
	cfg.SetFullFundraiserPath(DefaultHDPath()) //nolint:staticcheck // SA1019: keep the stored path equal to CoinType
	cfg.Seal()

	home, err := clienthelpers.GetNodeHomeDirectory(NodeHomeName)
	if err != nil || home == "" {
		// A missing home directory is not fatal. Commands that need a home
		// report their own error. Do not abort process startup here.
		DefaultNodeHome = NodeHomeName
		return
	}
	DefaultNodeHome = home
}
