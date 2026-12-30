package app

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"

	cmttypes "github.com/cometbft/cometbft/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
	"github.com/fluentum-chain/fluentum/x/pqbind"
)

const (
	// UpgradeNamePQStep2EnablePure is the Step 2a upgrade that admits scheme id 2
	// (pure_ml_dsa_65) alongside hybrid_ed25519_ml_dsa_65 in consensus Validator.PubKeyTypes.
	UpgradeNamePQStep2EnablePure = "pq-step2-enable-pure"

	// UpgradeNamePQStep2DeprecateHybrid is the Step 2b upgrade that removes
	// hybrid_ed25519_ml_dsa_65 from consensus Validator.PubKeyTypes after verifying
	// that 100% of validators have rotated off the hybrid consensus key type.
	UpgradeNamePQStep2DeprecateHybrid = "pq-step2-deprecate-hybrid"

	// UpgradeReleasePrePQStep2 registers no Step 2 handlers. Nodes must run a
	// binary without the pq-step2-enable-pure handler while that plan is
	// scheduled and pending; otherwise x/upgrade halts with
	// "BINARY UPDATED BEFORE TRIGGER".
	UpgradeReleasePrePQStep2 = "pre-pq-step2"

	// UpgradeReleasePQStep2a is the Step 2a binary. It registers only
	// pq-step2-enable-pure so pq-step2-deprecate-hybrid can be scheduled after
	// Step 2a without the x/upgrade future-handler halt.
	UpgradeReleasePQStep2a = "pq-step2a"

	// UpgradeReleasePQStep2b is the Step 2b binary. It registers both Step 2
	// handlers: pq-step2-enable-pure remains required until Step 2b is applied
	// (x/upgrade last-applied downgrade check), and pq-step2-deprecate-hybrid
	// is the handler this release is meant to execute.
	UpgradeReleasePQStep2b = "pq-step2b"
)

// UpgradeRelease selects which PQ Step 2 upgrade handlers this binary registers.
// Override at link time, for example:
//
//	-X github.com/fluentum-chain/fluentum/app.UpgradeRelease=pq-step2a
//	-X github.com/fluentum-chain/fluentum/app.UpgradeRelease=pq-step2b
//
// The default is the Step 2a release. See docs/pq-step2-upgrades.md.
var UpgradeRelease = UpgradeReleasePQStep2a

// pqBindEnabledForRelease reports whether release includes the x/pqbind KV
// store, keeper, msg server, and ante decorators. pre-pq-step2 excludes pqbind
// so nodes can roll out PQ Step 1 onto an existing pre-Step-2 database without
// an on-chain StoreUpgrades halt.
func pqBindEnabledForRelease(release string) bool {
	switch release {
	case UpgradeReleasePQStep2a, UpgradeReleasePQStep2b:
		return true
	case UpgradeReleasePrePQStep2:
		return false
	default:
		return false
	}
}

// purePQAccountKeysEnabledForRelease reports whether release admits scheme id 2
// (pure_ml_dsa_65) account keys in codec registration, ante checks, gas
// pricing, and simulation. pre-pq-step2 disables pure ML-DSA-65 account keys so
// rolling Step 1 nodes reject them identically to pre-Step-1 (4f937576) nodes
// (ErrTxDecode, code 2, 0 gas, no state mutation) and cannot diverge on
// AppHash/LastResultsHash or break rollback. Unknown release names fail closed.
func purePQAccountKeysEnabledForRelease(release string) bool {
	switch release {
	case UpgradeReleasePQStep2a, UpgradeReleasePQStep2b:
		return true
	case UpgradeReleasePrePQStep2:
		return false
	default:
		return false
	}
}

// setupUpgradeStoreLoaders configures StoreUpgrades for on-chain upgrades that
// introduce new KV stores. When transitioning from pre-pq-step2 to pq-step2a
// at the pq-step2-enable-pure height, the pqbind store must be added via
// StoreUpgrades so rootmulti.LoadLatestVersion initializes it at height+1.
func (app *FluentumApp) setupUpgradeStoreLoaders() {
	upgradeInfo, err := app.UpgradeKeeper.ReadUpgradeInfoFromDisk()
	if err != nil {
		panic(fmt.Errorf("failed to read upgrade info from disk: %w", err))
	}
	if app.UpgradeKeeper.IsSkipHeight(upgradeInfo.Height) {
		return
	}
	if upgradeInfo.Name == UpgradeNamePQStep2EnablePure && pqBindEnabledForRelease(UpgradeRelease) {
		storeUpgrades := storetypes.StoreUpgrades{
			Added: []string{pqbind.StoreKey},
		}
		app.SetStoreLoader(upgradetypes.UpgradeStoreLoader(upgradeInfo.Height, &storeUpgrades))
	}
}

// RegisterUpgradeHandlers registers Fluentum's on-chain upgrade handlers for
// the binary's UpgradeRelease. Step 2a and Step 2b ship in separate binaries
// because x/upgrade refuses to run a pending plan whose handler is already
// present in the current binary.
func (app *FluentumApp) RegisterUpgradeHandlers() {
	app.RegisterUpgradeHandlersForRelease(UpgradeRelease)
}

// RegisterUpgradeHandlersForRelease registers the upgrade handlers for release.
// Unknown release names panic so a mistyped ldflag cannot ship a silent
// no-handler binary.
func (app *FluentumApp) RegisterUpgradeHandlersForRelease(release string) {
	switch release {
	case UpgradeReleasePrePQStep2:
		return
	case UpgradeReleasePQStep2a:
		app.UpgradeKeeper.SetUpgradeHandler(
			UpgradeNamePQStep2EnablePure,
			app.pqStep2EnablePureUpgradeHandler,
		)
	case UpgradeReleasePQStep2b:
		app.UpgradeKeeper.SetUpgradeHandler(
			UpgradeNamePQStep2EnablePure,
			app.pqStep2EnablePureUpgradeHandler,
		)
		app.UpgradeKeeper.SetUpgradeHandler(
			UpgradeNamePQStep2DeprecateHybrid,
			app.pqStep2DeprecateHybridUpgradeHandler,
		)
	default:
		panic(fmt.Errorf("unknown UpgradeRelease %q: want %s, %s, or %s",
			release, UpgradeReleasePrePQStep2, UpgradeReleasePQStep2a, UpgradeReleasePQStep2b))
	}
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
	pendingAddrs := make([]string, 0, len(pendingRotations))
	for rawValAddr := range pendingRotations {
		pendingAddrs = append(pendingAddrs, rawValAddr)
	}
	sort.Strings(pendingAddrs)

	var pendingHybrid []string
	for _, rawValAddr := range pendingAddrs {
		rot := pendingRotations[rawValAddr]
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
