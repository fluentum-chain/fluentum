package app

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	cmttypes "github.com/cometbft/cometbft/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

const (
	// UpgradeNamePQStep2EnablePure is the Step 2a upgrade that admits scheme id 2
	// (pure_ml_dsa_65) alongside hybrid_ed25519_ml_dsa_65 in consensus Validator.PubKeyTypes.
	UpgradeNamePQStep2EnablePure = "pq-step2-enable-pure"

	// UpgradeNamePQStep2DeprecateHybrid is the Step 2b upgrade that removes
	// hybrid_ed25519_ml_dsa_65 from consensus Validator.PubKeyTypes after verifying
	// that 100% of validators have rotated off the hybrid consensus key type.
	UpgradeNamePQStep2DeprecateHybrid = "pq-step2-deprecate-hybrid"
)

// RegisterUpgradeHandlers registers Fluentum's on-chain upgrade handlers.
func (app *FluentumApp) RegisterUpgradeHandlers() {
	app.UpgradeKeeper.SetUpgradeHandler(
		UpgradeNamePQStep2EnablePure,
		app.pqStep2EnablePureUpgradeHandler,
	)
	app.UpgradeKeeper.SetUpgradeHandler(
		UpgradeNamePQStep2DeprecateHybrid,
		app.pqStep2DeprecateHybridUpgradeHandler,
	)
}

// pqStep2EnablePureUpgradeHandler adds purepq.KeyType to consensus
// Validator.PubKeyTypes without removing or disrupting existing hybrid validators.
func (app *FluentumApp) pqStep2EnablePureUpgradeHandler(
	ctx context.Context,
	_ upgradetypes.Plan,
	fromVM module.VersionMap,
) (module.VersionMap, error) {
	paramsProto, err := app.ConsensusParamsKeeper.ParamsStore.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s: load consensus params: %w", UpgradeNamePQStep2EnablePure, err)
	}
	if paramsProto.Validator == nil {
		return nil, fmt.Errorf("%s: consensus validator params are nil", UpgradeNamePQStep2EnablePure)
	}

	if !slices.Contains(paramsProto.Validator.PubKeyTypes, purepq.KeyType) {
		paramsProto.Validator.PubKeyTypes = append(paramsProto.Validator.PubKeyTypes, purepq.KeyType)
	}

	if err := cmttypes.ConsensusParamsFromProto(paramsProto).ValidateBasic(); err != nil {
		return nil, fmt.Errorf("%s: invalid updated consensus params: %w", UpgradeNamePQStep2EnablePure, err)
	}
	if err := app.ConsensusParamsKeeper.ParamsStore.Set(ctx, paramsProto); err != nil {
		return nil, fmt.Errorf("%s: save consensus params: %w", UpgradeNamePQStep2EnablePure, err)
	}

	return app.ModuleManager.RunMigrations(ctx, app.configurator, fromVM)
}

// pqStep2DeprecateHybridUpgradeHandler verifies that zero validators (bonded,
// unbonding, jailed, or unbonded) still carry a hybrid_ed25519_ml_dsa_65
// consensus key before removing hybrid_ed25519_ml_dsa_65 from consensus
// Validator.PubKeyTypes. Refusing to strip the key type while any hybrid
// validator remains prevents the chain-halt failure mode documented in docs/ml-dsa.md.
func (app *FluentumApp) pqStep2DeprecateHybridUpgradeHandler(
	ctx context.Context,
	_ upgradetypes.Plan,
	fromVM module.VersionMap,
) (module.VersionMap, error) {
	validators, err := app.StakingKeeper.GetAllValidators(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s: list validators: %w", UpgradeNamePQStep2DeprecateHybrid, err)
	}

	var remaining []string
	for _, val := range validators {
		consPub, err := val.ConsPubKey()
		if err != nil || consPub == nil {
			return nil, fmt.Errorf(
				"%s: validator %s has unreadable consensus pubkey: %w",
				UpgradeNamePQStep2DeprecateHybrid,
				val.OperatorAddress,
				err,
			)
		}
		if consPub.Type() == hybrid.KeyType {
			remaining = append(remaining, fmt.Sprintf("%s(status=%s,jailed=%t)", val.OperatorAddress, val.Status.String(), val.Jailed))
		}
	}
	if len(remaining) > 0 {
		return nil, fmt.Errorf(
			"%s: refusing to remove %s from consensus pub_key_types: %d validator(s) still on hybrid key: %s",
			UpgradeNamePQStep2DeprecateHybrid,
			hybrid.KeyType,
			len(remaining),
			strings.Join(remaining, ", "),
		)
	}

	// Defense-in-depth: also refuse if any pending consensus key rotation in the
	// apply queue targets hybrid_ed25519_ml_dsa_65.
	pendingRotations, err := app.StakingKeeper.PendingConsKeyRotations(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s: list pending consensus key rotations: %w", UpgradeNamePQStep2DeprecateHybrid, err)
	}
	var pendingHybrid []string
	for rawValAddr, rot := range pendingRotations {
		if rot.NewPubKey == nil {
			return nil, fmt.Errorf(
				"%s: pending rotation for %s has nil pubkey",
				UpgradeNamePQStep2DeprecateHybrid,
				sdk.ValAddress([]byte(rawValAddr)).String(),
			)
		}
		if rot.NewPubKey.Type() == hybrid.KeyType {
			pendingHybrid = append(pendingHybrid, fmt.Sprintf("%s(apply_height=%d)", sdk.ValAddress([]byte(rawValAddr)).String(), rot.ApplyHeight))
		}
	}
	if len(pendingHybrid) > 0 {
		sort.Strings(pendingHybrid)
		return nil, fmt.Errorf(
			"%s: refusing to remove %s from consensus pub_key_types: %d pending rotation(s) target hybrid key: %s",
			UpgradeNamePQStep2DeprecateHybrid,
			hybrid.KeyType,
			len(pendingHybrid),
			strings.Join(pendingHybrid, ", "),
		)
	}

	paramsProto, err := app.ConsensusParamsKeeper.ParamsStore.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("%s: load consensus params: %w", UpgradeNamePQStep2DeprecateHybrid, err)
	}
	if paramsProto.Validator == nil {
		return nil, fmt.Errorf("%s: consensus validator params are nil", UpgradeNamePQStep2DeprecateHybrid)
	}
	if !slices.Contains(paramsProto.Validator.PubKeyTypes, purepq.KeyType) {
		return nil, fmt.Errorf(
			"%s: refusing to remove %s: %s is not yet enabled in consensus pub_key_types",
			UpgradeNamePQStep2DeprecateHybrid,
			hybrid.KeyType,
			purepq.KeyType,
		)
	}

	filtered := make([]string, 0, len(paramsProto.Validator.PubKeyTypes))
	for _, kt := range paramsProto.Validator.PubKeyTypes {
		if kt == hybrid.KeyType {
			continue
		}
		filtered = append(filtered, kt)
	}
	if len(filtered) == 0 {
		return nil, fmt.Errorf("%s: refusing to leave consensus pub_key_types empty", UpgradeNamePQStep2DeprecateHybrid)
	}
	paramsProto.Validator.PubKeyTypes = filtered

	if err := cmttypes.ConsensusParamsFromProto(paramsProto).ValidateBasic(); err != nil {
		return nil, fmt.Errorf("%s: invalid updated consensus params: %w", UpgradeNamePQStep2DeprecateHybrid, err)
	}
	if err := app.ConsensusParamsKeeper.ParamsStore.Set(ctx, paramsProto); err != nil {
		return nil, fmt.Errorf("%s: save consensus params: %w", UpgradeNamePQStep2DeprecateHybrid, err)
	}

	return app.ModuleManager.RunMigrations(ctx, app.configurator, fromVM)
}
