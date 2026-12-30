package app

import (
	"encoding/json"
	"fmt"

	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
)

// ValidateGenesisAccounts rejects an auth genesis account whose public key
// is present and is neither secp256k1 nor the hybrid scheme. An account
// with no key yet is left for the first transaction, which must carry one
// of those two keys. InitChain and genesis validation both call this.
// Existing hybrid genesis accounts stay valid. This check does not rewrite
// account state.
func ValidateGenesisAccounts(cdc codec.Codec, state map[string]json.RawMessage) error {
	raw, ok := state[authtypes.ModuleName]
	if !ok {
		return fmt.Errorf("genesis has no auth state")
	}
	var gs authtypes.GenesisState
	if err := cdc.UnmarshalJSON(raw, &gs); err != nil {
		return fmt.Errorf("auth genesis: %w", err)
	}
	for _, packed := range gs.Accounts {
		var acc sdk.AccountI
		if err := cdc.UnpackAny(packed, &acc); err != nil {
			return fmt.Errorf("genesis account: %w", err)
		}
		if acc == nil || acc.GetPubKey() == nil {
			continue
		}
		if err := requireAccountPubKey(acc.GetPubKey()); err != nil {
			return fmt.Errorf("genesis account %s: %w", acc.GetAddress(), err)
		}
	}
	return nil
}
