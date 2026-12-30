package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdked "github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	sdkmldsa "github.com/cosmos/cosmos-sdk/crypto/keys/mldsa65"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	stakingkeeper "github.com/cosmos/cosmos-sdk/x/staking/keeper"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

func setupAppWithFundedValidator(t *testing.T) (*FluentumApp, *hybridkeys.PrivKey, sdk.ValAddress, sdk.AccAddress) {
	t.Helper()
	application := newTestApp()
	valPriv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	valAcc := sdk.AccAddress(valPriv.PubKey().Address())
	valAddr := sdk.ValAddress(valAcc)

	state := application.DefaultGenesis()

	var authGen authtypes.GenesisState
	if err := application.AppCodec().UnmarshalJSON(state[authtypes.ModuleName], &authGen); err != nil {
		t.Fatal(err)
	}
	valAccount := authtypes.NewBaseAccount(valAcc, valPriv.PubKey(), 0, 0)
	packedAcc, err := codectypes.NewAnyWithValue(valAccount)
	if err != nil {
		t.Fatal(err)
	}
	authGen.Accounts = append(authGen.Accounts, packedAcc)
	raw, err := application.AppCodec().MarshalJSON(&authGen)
	if err != nil {
		t.Fatal(err)
	}
	state[authtypes.ModuleName] = raw

	tokens := sdk.TokensFromConsensusPower(10, sdk.DefaultPowerReduction)
	commission := stakingtypes.NewCommissionRates(
		math.LegacyNewDecWithPrec(5, 2),
		math.LegacyNewDecWithPrec(20, 2),
		math.LegacyNewDecWithPrec(1, 2),
	)
	validator, err := stakingtypes.NewValidator(valAddr.String(), valPriv.PubKey(), stakingtypes.NewDescription("val-1", "", "", "", ""))
	if err != nil {
		t.Fatal(err)
	}
	validator.Status = stakingtypes.Bonded
	validator.Tokens = tokens
	validator.DelegatorShares = math.LegacyNewDecFromInt(tokens)
	validator.Commission = stakingtypes.NewCommission(commission.Rate, commission.MaxRate, commission.MaxChangeRate)

	var stakingGen stakingtypes.GenesisState
	if err := application.AppCodec().UnmarshalJSON(state[stakingtypes.ModuleName], &stakingGen); err != nil {
		t.Fatal(err)
	}
	stakingGen.Validators = append(stakingGen.Validators, validator)
	stakingGen.Delegations = append(stakingGen.Delegations, stakingtypes.NewDelegation(valAcc.String(), valAddr.String(), validator.DelegatorShares))
	raw, err = application.AppCodec().MarshalJSON(&stakingGen)
	if err != nil {
		t.Fatal(err)
	}
	state[stakingtypes.ModuleName] = raw

	var bankGen banktypes.GenesisState
	if err := application.AppCodec().UnmarshalJSON(state[banktypes.ModuleName], &bankGen); err != nil {
		t.Fatal(err)
	}
	liquid := sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, 50_000_000))
	bonded := sdk.NewCoins(sdk.NewCoin(BaseDenom, tokens))
	bondedPool := authtypes.NewModuleAddress(stakingtypes.BondedPoolName)
	bankGen.Balances = append(bankGen.Balances,
		banktypes.Balance{Address: valAcc.String(), Coins: liquid},
		banktypes.Balance{Address: bondedPool.String(), Coins: bonded},
	)
	if !bankGen.Supply.IsZero() {
		bankGen.Supply = bankGen.Supply.Add(liquid...).Add(bonded...)
	}
	raw, err = application.AppCodec().MarshalJSON(&bankGen)
	if err != nil {
		t.Fatal(err)
	}
	state[banktypes.ModuleName] = raw

	appState, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	initAndCommit(t, application, appState)
	return application, valPriv, valAddr, valAcc
}

func TestPQStep2EnablePureAndRotateAndDeprecateHybrid(t *testing.T) {
	pinUpgradeRelease(t, UpgradeReleasePQStep2a)
	application, _, valAddr, valAcc := setupAppWithFundedValidator(t)

	// 1. Before Step 2a upgrade, only hybrid_ed25519_ml_dsa_65 is allowed.
	ctx := committedContext(application)
	params, err := application.ConsensusParamsKeeper.ParamsStore.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(params.Validator.PubKeyTypes, []string{hybrid.KeyType}) {
		t.Fatalf("initial PubKeyTypes = %v, want [%s]", params.Validator.PubKeyTypes, hybrid.KeyType)
	}

	// Rotating to pure_ml_dsa_65 BEFORE Step 2a must fail with ErrValidatorPubKeyTypeNotSupported.
	purePriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pureAny, err := codectypes.NewAnyWithValue(purePriv.PubKey())
	if err != nil {
		t.Fatal(err)
	}
	msgServer := stakingkeeper.NewMsgServerImpl(application.StakingKeeper)
	_, err = msgServer.RotateConsPubKey(ctx.WithConsensusParams(params), &stakingtypes.MsgRotateConsPubKey{
		ValidatorAddress: valAddr.String(),
		NewPubkey:        pureAny,
	})
	if !errors.Is(err, stakingtypes.ErrValidatorPubKeyTypeNotSupported) {
		t.Fatalf("pre-upgrade rotation to pure_ml_dsa_65: got %v, want ErrValidatorPubKeyTypeNotSupported", err)
	}

	// 2. Run Step 2a upgrade handler: pq-step2-enable-pure.
	if !application.UpgradeKeeper.HasHandler(UpgradeNamePQStep2EnablePure) {
		t.Fatalf("upgrade handler %q not registered", UpgradeNamePQStep2EnablePure)
	}
	fromVM := application.ModuleManager.GetVersionMap()
	_, err = application.pqStep2EnablePureUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2EnablePure, Height: 2}, fromVM)
	if err != nil {
		t.Fatalf("pq-step2-enable-pure failed: %v", err)
	}

	params, err = application.ConsensusParamsKeeper.ParamsStore.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantBoth := []string{hybrid.KeyType, purepq.KeyType}
	if !slices.Equal(params.Validator.PubKeyTypes, wantBoth) {
		t.Fatalf("post-2a PubKeyTypes = %v, want %v", params.Validator.PubKeyTypes, wantBoth)
	}

	// Calling pq-step2-enable-pure a second time must be idempotent (no duplicate).
	_, err = application.pqStep2EnablePureUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2EnablePure, Height: 2}, fromVM)
	if err != nil {
		t.Fatalf("idempotent pq-step2-enable-pure failed: %v", err)
	}
	params, err = application.ConsensusParamsKeeper.ParamsStore.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(params.Validator.PubKeyTypes, wantBoth) {
		t.Fatalf("post-idempotent PubKeyTypes = %v, want %v", params.Validator.PubKeyTypes, wantBoth)
	}

	// 3. Step 2b (pq-step2-deprecate-hybrid) MUST REFUSE while bonded hybrid validator still exists!
	// The default test binary is the Step 2a release, which does not register 2b.
	if application.UpgradeKeeper.HasHandler(UpgradeNamePQStep2DeprecateHybrid) {
		t.Fatalf("Step 2a binary must not register upgrade handler %q", UpgradeNamePQStep2DeprecateHybrid)
	}
	_, err = application.pqStep2DeprecateHybridUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2DeprecateHybrid, Height: 3}, fromVM)
	if err == nil || !strings.Contains(err.Error(), "refusing to remove") || !strings.Contains(err.Error(), valAddr.String()) {
		t.Fatalf("pq-step2-deprecate-hybrid with bonded hybrid validator: got %v, want refusal naming validator", err)
	}
	// Verify consensus params were NOT mutated on refusal.
	paramsAfterRefusal, err := application.ConsensusParamsKeeper.ParamsStore.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paramsAfterRefusal.Validator.PubKeyTypes, wantBoth) {
		t.Fatalf("PubKeyTypes mutated after refusal: %v", paramsAfterRefusal.Validator.PubKeyTypes)
	}

	// 4. Rotate the bonded validator from hybrid_ed25519_ml_dsa_65 to pure_ml_dsa_65 via MsgRotateConsPubKey.
	valBefore, err := application.StakingKeeper.GetValidator(ctx, valAddr)
	if err != nil {
		t.Fatal(err)
	}
	balBefore := application.BankKeeper.GetBalance(ctx, valAcc, BaseDenom)

	rotCtx := ctx.WithConsensusParams(params)
	if _, err := msgServer.RotateConsPubKey(rotCtx, &stakingtypes.MsgRotateConsPubKey{
		ValidatorAddress: valAddr.String(),
		NewPubkey:        pureAny,
	}); err != nil {
		t.Fatalf("RotateConsPubKey hybrid -> pure_ml_dsa_65 failed: %v", err)
	}

	// Verify fee was charged/burned and operator/delegation/commission preserved.
	balAfter := application.BankKeeper.GetBalance(ctx, valAcc, BaseDenom)
	if !balAfter.Amount.LT(balBefore.Amount) {
		t.Fatalf("expected rotation fee burn: before=%s after=%s", balBefore, balAfter)
	}
	valMid, err := application.StakingKeeper.GetValidator(ctx, valAddr)
	if err != nil {
		t.Fatal(err)
	}
	if valMid.OperatorAddress != valBefore.OperatorAddress ||
		!valMid.Tokens.Equal(valBefore.Tokens) ||
		!valMid.DelegatorShares.Equal(valBefore.DelegatorShares) ||
		!valMid.Commission.Rate.Equal(valBefore.Commission.Rate) {
		t.Fatalf("validator metadata changed during rotation: before=%+v after=%+v", valBefore, valMid)
	}

	// Second rotation inside the 21-day unbonding cooldown must be rejected.
	purePriv2, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pureAny2, err := codectypes.NewAnyWithValue(purePriv2.PubKey())
	if err != nil {
		t.Fatal(err)
	}
	_, err = msgServer.RotateConsPubKey(rotCtx, &stakingtypes.MsgRotateConsPubKey{
		ValidatorAddress: valAddr.String(),
		NewPubkey:        pureAny2,
	})
	if !errors.Is(err, stakingtypes.ErrExceedingMaxConsPubKeyRotations) {
		t.Fatalf("second rotation in cooldown: got %v, want ErrExceedingMaxConsPubKeyRotations", err)
	}

	// First EndBlocker at the rotation block queues the CometBFT validator update.
	updates, err := application.StakingKeeper.EndBlocker(rotCtx)
	if err != nil {
		t.Fatalf("staking EndBlocker after rotation: %v", err)
	}
	if len(updates) == 0 {
		t.Fatal("expected validator updates from EndBlocker after consensus key rotation")
	}

	// Advance by ConsensusUpdateDelay so ApplyConsKeyRotations swaps stored ConsensusPubkey.
	applyCtx := rotCtx.WithBlockHeight(rotCtx.BlockHeight() + stakingtypes.ConsensusUpdateDelay)
	if _, err := application.StakingKeeper.EndBlocker(applyCtx); err != nil {
		t.Fatalf("staking EndBlocker at apply height: %v", err)
	}

	valAfter, err := application.StakingKeeper.GetValidator(applyCtx, valAddr)
	if err != nil {
		t.Fatal(err)
	}
	consPubAfter, err := valAfter.ConsPubKey()
	if err != nil {
		t.Fatal(err)
	}
	if consPubAfter.Type() != purepq.KeyType {
		t.Fatalf("validator consensus pubkey type after rotation = %q, want %q", consPubAfter.Type(), purepq.KeyType)
	}

	// 5. Now that 100% of validators are on pure_ml_dsa_65, Step 2b (pq-step2-deprecate-hybrid) MUST SUCCEED.
	_, err = application.pqStep2DeprecateHybridUpgradeHandler(applyCtx, upgradetypes.Plan{Name: UpgradeNamePQStep2DeprecateHybrid, Height: 4}, fromVM)
	if err != nil {
		t.Fatalf("pq-step2-deprecate-hybrid after 100%% rotation failed: %v", err)
	}

	paramsFinal, err := application.ConsensusParamsKeeper.ParamsStore.Get(applyCtx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paramsFinal.Validator.PubKeyTypes, []string{purepq.KeyType}) {
		t.Fatalf("post-2b PubKeyTypes = %v, want [%s]", paramsFinal.Validator.PubKeyTypes, purepq.KeyType)
	}

	// Rotating back to hybrid_ed25519_ml_dsa_65 after Step 2b must be rejected.
	hybPriv2, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	hybAny2, err := codectypes.NewAnyWithValue(hybPriv2.PubKey())
	if err != nil {
		t.Fatal(err)
	}
	_, err = msgServer.RotateConsPubKey(applyCtx.WithConsensusParams(paramsFinal), &stakingtypes.MsgRotateConsPubKey{
		ValidatorAddress: valAddr.String(),
		NewPubkey:        hybAny2,
	})
	if !errors.Is(err, stakingtypes.ErrValidatorPubKeyTypeNotSupported) {
		t.Fatalf("post-2b rotation back to hybrid: got %v, want ErrValidatorPubKeyTypeNotSupported", err)
	}
}

func TestPQStep2DeprecateHybridRefusesUnbondingAndJailedValidators(t *testing.T) {
	pinUpgradeRelease(t, UpgradeReleasePQStep2a)
	for _, tc := range []struct {
		name   string
		status stakingtypes.BondStatus
		jailed bool
	}{
		{"unbonding-hybrid", stakingtypes.Unbonding, false},
		{"jailed-unbonded-hybrid", stakingtypes.Unbonded, true},
		{"jailed-bonded-hybrid", stakingtypes.Bonded, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			application, _, valAddr, _ := setupAppWithFundedValidator(t)
			ctx := committedContext(application)
			fromVM := application.ModuleManager.GetVersionMap()

			// Enable pure_ml_dsa_65 first.
			if _, err := application.pqStep2EnablePureUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2EnablePure, Height: 2}, fromVM); err != nil {
				t.Fatal(err)
			}

			// Mutate the validator to the target status/jailed state while still on hybrid key.
			val, err := application.StakingKeeper.GetValidator(ctx, valAddr)
			if err != nil {
				t.Fatal(err)
			}
			val.Status = tc.status
			val.Jailed = tc.jailed
			if err := application.StakingKeeper.SetValidator(ctx, val); err != nil {
				t.Fatal(err)
			}

			// Deprecation MUST refuse and leave PubKeyTypes intact.
			_, err = application.pqStep2DeprecateHybridUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2DeprecateHybrid, Height: 3}, fromVM)
			if err == nil || !strings.Contains(err.Error(), "refusing to remove") {
				t.Fatalf("%s: got %v, want refusal", tc.name, err)
			}
			params, err := application.ConsensusParamsKeeper.ParamsStore.Get(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(params.Validator.PubKeyTypes, hybrid.KeyType) {
				t.Fatalf("%s: hybrid key type was stripped despite refusal", tc.name)
			}
		})
	}
}

func finalizeAndCommit(t *testing.T, application *FluentumApp, height int64, hash string) error {
	t.Helper()
	_, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: height,
		Time:   time.Date(2026, 12, 9, 0, 0, int(height), 0, time.UTC),
		Hash:   []byte(hash),
	})
	if err != nil {
		return err
	}
	_, err = application.Commit()
	return err
}

func TestPQStep2BothHandlersHaltWhenSchedulingFutureUpgrade(t *testing.T) {
	pinUpgradeRelease(t, UpgradeReleasePQStep2a)
	application, _, _, _ := setupAppWithFundedValidator(t)
	ctx := committedContext(application)

	// Reproduce the pre-fix binary: both Step 2a and Step 2b handlers registered.
	application.RegisterUpgradeHandlersForRelease(UpgradeReleasePQStep2b)
	if !application.UpgradeKeeper.HasHandler(UpgradeNamePQStep2EnablePure) {
		t.Fatalf("upgrade handler %q not registered", UpgradeNamePQStep2EnablePure)
	}
	if !application.UpgradeKeeper.HasHandler(UpgradeNamePQStep2DeprecateHybrid) {
		t.Fatalf("upgrade handler %q not registered", UpgradeNamePQStep2DeprecateHybrid)
	}

	// Apply Step 2a at height 2. Jumping straight to the upgrade height skips
	// the pending-plan check, so 2a itself can still run on this binary.
	if err := application.UpgradeKeeper.ScheduleUpgrade(ctx, upgradetypes.Plan{
		Name:   UpgradeNamePQStep2EnablePure,
		Height: 2,
	}); err != nil {
		t.Fatal(err)
	}
	if err := finalizeAndCommit(t, application, 2, "block-2-upgrade-hash---"); err != nil {
		t.Fatalf("FinalizeBlock at Step 2a height: %v", err)
	}

	post2a := committedContext(application)
	if err := application.UpgradeKeeper.ScheduleUpgrade(post2a, upgradetypes.Plan{
		Name:   UpgradeNamePQStep2DeprecateHybrid,
		Height: 4,
	}); err != nil {
		t.Fatal(err)
	}

	// Height 3 is before the Step 2b trigger. x/upgrade panics/halts when the
	// running binary already has a handler for that future plan.
	err := finalizeAndCommit(t, application, 3, "block-3-pending-2b-----")
	if err == nil || !strings.Contains(err.Error(), "BINARY UPDATED BEFORE TRIGGER") || !strings.Contains(err.Error(), UpgradeNamePQStep2DeprecateHybrid) {
		t.Fatalf("pending Step 2b with both handlers registered: got %v, want BINARY UPDATED BEFORE TRIGGER halt", err)
	}
}

func TestRegisterUpgradeHandlersForReleasePanicsOnUnknown(t *testing.T) {
	application := newTestApp()
	defer func() {
		recovered := recover()
		if recovered == nil {
			t.Fatal("unknown UpgradeRelease must panic")
		}
		msg := fmt.Sprint(recovered)
		if !strings.Contains(msg, "unknown UpgradeRelease") || !strings.Contains(msg, "not-a-release") {
			t.Fatalf("panic = %v, want unknown UpgradeRelease naming the bad value", recovered)
		}
	}()
	application.RegisterUpgradeHandlersForRelease("not-a-release")
}

func TestPQStep2ReleaseBAtH2aRunsEnablePureHandler(t *testing.T) {
	prev := UpgradeRelease
	UpgradeRelease = UpgradeReleasePrePQStep2
	t.Cleanup(func() { UpgradeRelease = prev })

	origWD, wdErr := os.Getwd()
	if wdErr != nil {
		t.Fatal(wdErr)
	}
	if chdirErr := os.Chdir(t.TempDir()); chdirErr != nil {
		t.Fatal(chdirErr)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	application, _, _, _ := setupAppWithFundedValidator(t)
	ctx := committedContext(application)

	if application.UpgradeKeeper.HasHandler(UpgradeNamePQStep2EnablePure) {
		t.Fatal("pre-upgrade binary must not register the Step 2a handler")
	}
	if err := application.UpgradeKeeper.ScheduleUpgrade(ctx, upgradetypes.Plan{
		Name:   UpgradeNamePQStep2EnablePure,
		Height: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if err := finalizeAndCommit(t, application, 2, "block-2-pending-2a-----"); err != nil {
		t.Fatalf("pending Step 2a on pre-upgrade binary halted: %v", err)
	}

	_, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 3,
		Time:   time.Date(2026, 12, 9, 0, 0, 3, 0, time.UTC),
		Hash:   []byte("block-3-need-2a--------"),
	})
	if err == nil || !strings.Contains(err.Error(), "UPGRADE") || !strings.Contains(err.Error(), UpgradeNamePQStep2EnablePure) {
		t.Fatalf("pre-upgrade binary at Step 2a height: got %v, want UPGRADE NEEDED", err)
	}

	// Skipping the Step 2a binary and installing Release B at H2a must still
	// run pq-step2-enable-pure, because Release B keeps that handler registered.
	application.RegisterUpgradeHandlersForRelease(UpgradeReleasePQStep2b)
	if !application.UpgradeKeeper.HasHandler(UpgradeNamePQStep2EnablePure) {
		t.Fatalf("Release B must register %q", UpgradeNamePQStep2EnablePure)
	}
	if err := finalizeAndCommit(t, application, 3, "block-3-need-2a--------"); err != nil {
		t.Fatalf("Release B at H2a failed to apply pq-step2-enable-pure: %v", err)
	}

	post2a := committedContext(application)
	params, err := application.ConsensusParamsKeeper.ParamsStore.Get(post2a)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(params.Validator.PubKeyTypes, []string{hybrid.KeyType, purepq.KeyType}) {
		t.Fatalf("PubKeyTypes after Release B applied Step 2a = %v", params.Validator.PubKeyTypes)
	}
	if err := finalizeAndCommit(t, application, 4, "block-4-after-2a-------"); err != nil {
		t.Fatalf("block after Release B applied Step 2a halted: %v", err)
	}
}

func TestPQStep2ReleaseGatingRegistersHandlersByBinary(t *testing.T) {
	pre := newTestAppForRelease(UpgradeReleasePrePQStep2)
	if pre.UpgradeKeeper.HasHandler(UpgradeNamePQStep2EnablePure) || pre.UpgradeKeeper.HasHandler(UpgradeNamePQStep2DeprecateHybrid) {
		t.Fatal("pre-pq-step2 binary must register neither Step 2 handler")
	}

	step2a := newTestAppForRelease(UpgradeReleasePQStep2a)
	if !step2a.UpgradeKeeper.HasHandler(UpgradeNamePQStep2EnablePure) {
		t.Fatalf("pq-step2a binary must register %q", UpgradeNamePQStep2EnablePure)
	}
	if step2a.UpgradeKeeper.HasHandler(UpgradeNamePQStep2DeprecateHybrid) {
		t.Fatalf("pq-step2a binary must not register %q", UpgradeNamePQStep2DeprecateHybrid)
	}

	step2b := newTestAppForRelease(UpgradeReleasePQStep2b)
	if !step2b.UpgradeKeeper.HasHandler(UpgradeNamePQStep2EnablePure) {
		t.Fatalf("pq-step2b binary must keep %q for the last-applied downgrade check", UpgradeNamePQStep2EnablePure)
	}
	if !step2b.UpgradeKeeper.HasHandler(UpgradeNamePQStep2DeprecateHybrid) {
		t.Fatalf("pq-step2b binary must register %q", UpgradeNamePQStep2DeprecateHybrid)
	}
}

func TestPQStep2TwoReleaseUpgradeSequence(t *testing.T) {
	prev := UpgradeRelease
	UpgradeRelease = UpgradeReleasePrePQStep2
	t.Cleanup(func() { UpgradeRelease = prev })

	// x/upgrade writes upgrade-info.json under the app home when a binary is
	// missing the handler at the upgrade height. Keep that artifact out of the tree.
	origWD, wdErr := os.Getwd()
	if wdErr != nil {
		t.Fatal(wdErr)
	}
	if chdirErr := os.Chdir(t.TempDir()); chdirErr != nil {
		t.Fatal(chdirErr)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	application, _, valAddr, _ := setupAppWithFundedValidator(t)
	ctx := committedContext(application)

	if application.UpgradeKeeper.HasHandler(UpgradeNamePQStep2EnablePure) {
		t.Fatal("pre-upgrade binary must not register the Step 2a handler")
	}

	// Schedule Step 2a while the running binary has no 2a handler.
	if err := application.UpgradeKeeper.ScheduleUpgrade(ctx, upgradetypes.Plan{
		Name:   UpgradeNamePQStep2EnablePure,
		Height: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if err := finalizeAndCommit(t, application, 2, "block-2-pending-2a-----"); err != nil {
		t.Fatalf("pending Step 2a on pre-upgrade binary halted: %v", err)
	}

	// At the Step 2a height the old binary must halt with UPGRADE NEEDED.
	_, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 3,
		Time:   time.Date(2026, 12, 9, 0, 0, 3, 0, time.UTC),
		Hash:   []byte("block-3-need-2a--------"),
	})
	if err == nil || !strings.Contains(err.Error(), "UPGRADE") || !strings.Contains(err.Error(), UpgradeNamePQStep2EnablePure) {
		t.Fatalf("pre-upgrade binary at Step 2a height: got %v, want UPGRADE NEEDED", err)
	}

	// Switch to the Step 2a binary and apply pq-step2-enable-pure.
	UpgradeRelease = UpgradeReleasePQStep2a
	purepqkeys.RegisterLegacyAminoCodec(application.legacyAmino)
	purepqkeys.RegisterInterfaces(application.interfaceRegistry)
	application.RegisterUpgradeHandlersForRelease(UpgradeReleasePQStep2a)
	if err := finalizeAndCommit(t, application, 3, "block-3-need-2a--------"); err != nil {
		t.Fatalf("Step 2a binary failed to apply pq-step2-enable-pure: %v", err)
	}

	post2a := committedContext(application)
	params, err := application.ConsensusParamsKeeper.ParamsStore.Get(post2a)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(params.Validator.PubKeyTypes, []string{hybrid.KeyType, purepq.KeyType}) {
		t.Fatalf("PubKeyTypes after scheduled Step 2a = %v", params.Validator.PubKeyTypes)
	}
	if application.UpgradeKeeper.HasHandler(UpgradeNamePQStep2DeprecateHybrid) {
		t.Fatal("Step 2a binary must not register the Step 2b handler")
	}

	// After Step 2a, Step 2b can be scheduled on the same Step 2a binary.
	if err := application.UpgradeKeeper.ScheduleUpgrade(post2a, upgradetypes.Plan{
		Name:   UpgradeNamePQStep2DeprecateHybrid,
		Height: 6,
	}); err != nil {
		t.Fatal(err)
	}
	if err := finalizeAndCommit(t, application, 4, "block-4-pending-2b-----"); err != nil {
		t.Fatalf("pending Step 2b on Step 2a binary halted: %v", err)
	}

	// Rotate the bonded validator onto pure_ml_dsa_65 and wait for the apply delay.
	purePriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pureAny, err := codectypes.NewAnyWithValue(purePriv.PubKey())
	if err != nil {
		t.Fatal(err)
	}
	rotCtx := committedContext(application)
	params, err = application.ConsensusParamsKeeper.ParamsStore.Get(rotCtx)
	if err != nil {
		t.Fatal(err)
	}
	msgServer := stakingkeeper.NewMsgServerImpl(application.StakingKeeper)
	if _, err := msgServer.RotateConsPubKey(rotCtx.WithConsensusParams(params), &stakingtypes.MsgRotateConsPubKey{
		ValidatorAddress: valAddr.String(),
		NewPubkey:        pureAny,
	}); err != nil {
		t.Fatalf("RotateConsPubKey hybrid -> pure_ml_dsa_65 failed: %v", err)
	}
	if err := application.StakingKeeper.ApplyConsKeyRotation(rotCtx, valAddr, purePriv.PubKey()); err != nil {
		t.Fatal(err)
	}

	if err := finalizeAndCommit(t, application, 5, "block-5-pending-2b-----"); err != nil {
		t.Fatalf("pending Step 2b after rotation halted: %v", err)
	}

	// At the Step 2b height the Step 2a binary must halt with UPGRADE NEEDED.
	_, err = application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 6,
		Time:   time.Date(2026, 12, 9, 0, 0, 6, 0, time.UTC),
		Hash:   []byte("block-6-need-2b--------"),
	})
	if err == nil || !strings.Contains(err.Error(), "UPGRADE") || !strings.Contains(err.Error(), UpgradeNamePQStep2DeprecateHybrid) {
		t.Fatalf("Step 2a binary at Step 2b height: got %v, want UPGRADE NEEDED", err)
	}

	// Switch to the Step 2b binary and apply pq-step2-deprecate-hybrid.
	application.RegisterUpgradeHandlersForRelease(UpgradeReleasePQStep2b)
	if err := finalizeAndCommit(t, application, 6, "block-6-need-2b--------"); err != nil {
		t.Fatalf("Step 2b binary failed to apply pq-step2-deprecate-hybrid: %v", err)
	}

	post2b := committedContext(application)
	paramsFinal, err := application.ConsensusParamsKeeper.ParamsStore.Get(post2b)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paramsFinal.Validator.PubKeyTypes, []string{purepq.KeyType}) {
		t.Fatalf("PubKeyTypes after scheduled Step 2b = %v, want [%s]", paramsFinal.Validator.PubKeyTypes, purepq.KeyType)
	}

	// A subsequent block on the Step 2b binary must not halt: last applied is 2b
	// and that handler remains registered.
	if err := finalizeAndCommit(t, application, 7, "block-7-after-2b-------"); err != nil {
		t.Fatalf("block after Step 2b halted: %v", err)
	}
}

func TestPQStep2ScheduledUpgradeViaFinalizeBlock(t *testing.T) {
	pinUpgradeRelease(t, UpgradeReleasePQStep2a)
	application, _, _, _ := setupAppWithFundedValidator(t)
	ctx := committedContext(application)

	// Schedule pq-step2-enable-pure for height 2 via UpgradeKeeper.
	if err := application.UpgradeKeeper.ScheduleUpgrade(ctx, upgradetypes.Plan{
		Name:   UpgradeNamePQStep2EnablePure,
		Height: 2,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 2,
		Time:   time.Date(2026, 12, 9, 0, 0, 5, 0, time.UTC),
		Hash:   []byte("block-2-upgrade-hash---"),
	}); err != nil {
		t.Fatalf("FinalizeBlock at upgrade height 2: %v", err)
	}
	if _, err := application.Commit(); err != nil {
		t.Fatal(err)
	}

	postCtx := committedContext(application)
	params, err := application.ConsensusParamsKeeper.ParamsStore.Get(postCtx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(params.Validator.PubKeyTypes, []string{hybrid.KeyType, purepq.KeyType}) {
		t.Fatalf("PubKeyTypes after scheduled height-2 upgrade = %v", params.Validator.PubKeyTypes)
	}
}

func TestAnteAndGasSimulationSupportPurePQAccountKey(t *testing.T) {
	priv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()

	// Ante pubkey policy admits scheme 2 pure ML-DSA-65, still rejects ed25519 and stock ml_dsa_65.
	if err := requireAccountPubKey(pub); err != nil {
		t.Fatalf("valid pure_ml_dsa_65 key rejected: %v", err)
	}
	if err := requireAccountPubKey(&purepqkeys.PubKey{Key: []byte{1, 2, 0, 0}}); err == nil {
		t.Fatal("malformed pure_ml_dsa_65 key accepted")
	}
	if err := requireAccountPubKey(sdked.GenPrivKey().PubKey()); err == nil {
		t.Fatal("ed25519 key accepted")
	}
	stockML, err := sdkmldsa.GenPrivKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := requireAccountPubKey(stockML.PubKey()); err == nil {
		t.Fatal("stock empty-context ml_dsa_65 key accepted")
	}

	// Simulation signature length matches purepq.SignatureSize (3313 bytes).
	simSig := hybridSimulationSignature(pub)
	if len(simSig) != purepq.SignatureSize {
		t.Fatalf("simulation sig len = %d, want %d", len(simSig), purepq.SignatureSize)
	}

	// Gas consumer charges SigVerifyCostMlDsa65.
	meter := storetypes.NewInfiniteGasMeter()
	authParams := authtypes.DefaultParams()
	if err := hybridSigGasConsumer(meter, signing.SignatureV2{PubKey: pub}, authParams); err != nil {
		t.Fatalf("hybridSigGasConsumer: %v", err)
	}
	if meter.GasConsumed() != authParams.SigVerifyCostMlDsa65 {
		t.Fatalf("gas consumed = %d, want %d", meter.GasConsumed(), authParams.SigVerifyCostMlDsa65)
	}
}

func TestMsgRotateConsPubKeyHybridToPureAfterEnable(t *testing.T) {
	application, _, valAddr, _ := setupAppWithFundedValidator(t)
	ctx := committedContext(application)
	fromVM := application.ModuleManager.GetVersionMap()
	if _, err := application.pqStep2EnablePureUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2EnablePure, Height: 2}, fromVM); err != nil {
		t.Fatal(err)
	}
	params, err := application.ConsensusParamsKeeper.ParamsStore.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	purePriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pureAny, err := codectypes.NewAnyWithValue(purePriv.PubKey())
	if err != nil {
		t.Fatal(err)
	}
	msgServer := stakingkeeper.NewMsgServerImpl(application.StakingKeeper)
	if _, err := msgServer.RotateConsPubKey(ctx.WithConsensusParams(params), &stakingtypes.MsgRotateConsPubKey{
		ValidatorAddress: valAddr.String(),
		NewPubkey:        pureAny,
	}); err != nil {
		t.Fatalf("hybrid -> pure rotation: %v", err)
	}
}

func TestPendingPureRotationBlocksHybridDeprecationUntilApplied(t *testing.T) {
	application, _, valAddr, _ := setupAppWithFundedValidator(t)
	ctx := committedContext(application)
	fromVM := application.ModuleManager.GetVersionMap()
	if _, err := application.pqStep2EnablePureUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2EnablePure, Height: 2}, fromVM); err != nil {
		t.Fatal(err)
	}
	params, err := application.ConsensusParamsKeeper.ParamsStore.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	purePriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pureAny, err := codectypes.NewAnyWithValue(purePriv.PubKey())
	if err != nil {
		t.Fatal(err)
	}
	msgServer := stakingkeeper.NewMsgServerImpl(application.StakingKeeper)
	if _, err := msgServer.RotateConsPubKey(ctx.WithConsensusParams(params), &stakingtypes.MsgRotateConsPubKey{
		ValidatorAddress: valAddr.String(),
		NewPubkey:        pureAny,
	}); err != nil {
		t.Fatal(err)
	}
	// Current key is still hybrid until ConsensusUpdateDelay applies.
	_, err = application.pqStep2DeprecateHybridUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2DeprecateHybrid, Height: 3}, fromVM)
	if err == nil || !strings.Contains(err.Error(), "refusing to remove") {
		t.Fatalf("deprecate while hybrid key still current: %v", err)
	}

	if _, err := application.StakingKeeper.EndBlocker(ctx.WithConsensusParams(params)); err != nil {
		t.Fatal(err)
	}
	applyCtx := ctx.WithBlockHeight(ctx.BlockHeight() + stakingtypes.ConsensusUpdateDelay)
	if _, err := application.StakingKeeper.EndBlocker(applyCtx); err != nil {
		t.Fatal(err)
	}
	if _, err := application.pqStep2DeprecateHybridUpgradeHandler(applyCtx, upgradetypes.Plan{Name: UpgradeNamePQStep2DeprecateHybrid, Height: 4}, fromVM); err != nil {
		t.Fatalf("deprecate after pending pure rotation applied: %v", err)
	}
}

func TestPQStep2DeprecateHybridRefusesPendingRotationToHybrid(t *testing.T) {
	pinUpgradeRelease(t, UpgradeReleasePQStep2a)
	application, _, valAddr, _ := setupAppWithFundedValidator(t)
	ctx := committedContext(application)
	fromVM := application.ModuleManager.GetVersionMap()

	// Enable pure_ml_dsa_65.
	if _, err := application.pqStep2EnablePureUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2EnablePure, Height: 2}, fromVM); err != nil {
		t.Fatal(err)
	}

	// Place the validator on pure_ml_dsa_65 in state, then enqueue a pending rotation back to hybrid.
	purePriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := application.StakingKeeper.ApplyConsKeyRotation(ctx, valAddr, purePriv.PubKey()); err != nil {
		t.Fatal(err)
	}
	hybPriv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := application.StakingKeeper.SetConsKeyRotation(ctx, valAddr, purePriv.PubKey(), hybPriv.PubKey()); err != nil {
		t.Fatal(err)
	}

	// Step 2b MUST refuse because a pending rotation targets hybrid_ed25519_ml_dsa_65.
	_, err = application.pqStep2DeprecateHybridUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2DeprecateHybrid, Height: 3}, fromVM)
	if err == nil || !strings.Contains(err.Error(), "pending rotation") || !strings.Contains(err.Error(), valAddr.String()) {
		t.Fatalf("deprecate-hybrid with pending rotation to hybrid: got %v, want refusal naming validator", err)
	}
	params, err := application.ConsensusParamsKeeper.ParamsStore.Get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(params.Validator.PubKeyTypes, hybrid.KeyType) {
		t.Fatal("hybrid key type was stripped despite pending rotation refusal")
	}
}

func TestPQStep2DeprecateHybridPendingRotationErrorOrderIsDeterministic(t *testing.T) {
	pinUpgradeRelease(t, UpgradeReleasePQStep2a)
	application, _, valAddr1, _ := setupAppWithFundedValidator(t)
	ctx := committedContext(application)
	fromVM := application.ModuleManager.GetVersionMap()

	if _, err := application.pqStep2EnablePureUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2EnablePure, Height: 2}, fromVM); err != nil {
		t.Fatal(err)
	}

	valAddr2 := addBondedHybridValidator(t, application, ctx, "val-2")
	placePureWithPendingHybridRotation(t, application, ctx, valAddr1)
	placePureWithPendingHybridRotation(t, application, ctx, valAddr2)

	want := []string{valAddr1.String(), valAddr2.String()}
	sort.Strings(want)

	var first string
	for i := 0; i < 8; i++ {
		_, err := application.pqStep2DeprecateHybridUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2DeprecateHybrid, Height: 3}, fromVM)
		if err == nil || !strings.Contains(err.Error(), "pending rotation") {
			t.Fatalf("iteration %d: got %v, want pending-rotation refusal", i, err)
		}
		got := err.Error()
		idx0 := strings.Index(got, want[0])
		idx1 := strings.Index(got, want[1])
		if idx0 < 0 || idx1 < 0 || idx0 > idx1 {
			t.Fatalf("pending rotation error order is not sorted: %s", got)
		}
		if i == 0 {
			first = got
			continue
		}
		if got != first {
			t.Fatalf("pending rotation error changed across runs:\n%s\n%s", first, got)
		}
	}
}

func TestPQStep2DeprecateHybridNilPendingPubkeyErrorIsDeterministic(t *testing.T) {
	pinUpgradeRelease(t, UpgradeReleasePQStep2a)
	application, _, valAddr1, _ := setupAppWithFundedValidator(t)
	ctx := committedContext(application)
	fromVM := application.ModuleManager.GetVersionMap()

	if _, err := application.pqStep2EnablePureUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2EnablePure, Height: 2}, fromVM); err != nil {
		t.Fatal(err)
	}

	valAddr2 := addBondedHybridValidator(t, application, ctx, "val-2")
	valAddr3 := addBondedHybridValidator(t, application, ctx, "val-3")
	for _, valAddr := range []sdk.ValAddress{valAddr1, valAddr2, valAddr3} {
		placePureWithNilPendingRotation(t, application, ctx, valAddr)
	}

	rawKeys := []string{string(valAddr1), string(valAddr2), string(valAddr3)}
	sort.Strings(rawKeys)
	want := sdk.ValAddress([]byte(rawKeys[0])).String()

	var first string
	for i := 0; i < 30; i++ {
		_, err := application.pqStep2DeprecateHybridUpgradeHandler(ctx, upgradetypes.Plan{Name: UpgradeNamePQStep2DeprecateHybrid, Height: 3}, fromVM)
		if err == nil || !strings.Contains(err.Error(), "nil pubkey") {
			t.Fatalf("iteration %d: got %v, want nil-pubkey refusal", i, err)
		}
		got := err.Error()
		if !strings.Contains(got, want) {
			t.Fatalf("iteration %d: nil-pubkey error %q does not name lowest-sorted validator %s", i, got, want)
		}
		if i == 0 {
			first = got
			continue
		}
		if got != first {
			t.Fatalf("nil-pubkey error changed across runs:\n%s\n%s", first, got)
		}
	}
}

func placePureWithNilPendingRotation(t *testing.T, application *FluentumApp, ctx sdk.Context, valAddr sdk.ValAddress) {
	t.Helper()
	purePriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := application.StakingKeeper.ApplyConsKeyRotation(ctx, valAddr, purePriv.PubKey()); err != nil {
		t.Fatal(err)
	}
	emptyAny, err := application.AppCodec().Marshal(&codectypes.Any{})
	if err != nil {
		t.Fatal(err)
	}
	store := ctx.KVStore(application.keys[stakingtypes.StoreKey])
	store.Set(stakingtypes.GetConsKeyRotationApplyQueueKey(ctx.BlockHeight()+2, valAddr), emptyAny)
}

func addBondedHybridValidator(t *testing.T, application *FluentumApp, ctx sdk.Context, moniker string) sdk.ValAddress {
	t.Helper()
	valPriv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	valAddr := sdk.ValAddress(valPriv.PubKey().Address())
	tokens := sdk.TokensFromConsensusPower(10, sdk.DefaultPowerReduction)
	commission := stakingtypes.NewCommissionRates(
		math.LegacyNewDecWithPrec(5, 2),
		math.LegacyNewDecWithPrec(20, 2),
		math.LegacyNewDecWithPrec(1, 2),
	)
	validator, err := stakingtypes.NewValidator(valAddr.String(), valPriv.PubKey(), stakingtypes.NewDescription(moniker, "", "", "", ""))
	if err != nil {
		t.Fatal(err)
	}
	validator.Status = stakingtypes.Bonded
	validator.Tokens = tokens
	validator.DelegatorShares = math.LegacyNewDecFromInt(tokens)
	validator.Commission = stakingtypes.NewCommission(commission.Rate, commission.MaxRate, commission.MaxChangeRate)
	if err := application.StakingKeeper.SetValidator(ctx, validator); err != nil {
		t.Fatal(err)
	}
	if err := application.StakingKeeper.SetValidatorByConsAddr(ctx, validator); err != nil {
		t.Fatal(err)
	}
	return valAddr
}

func placePureWithPendingHybridRotation(t *testing.T, application *FluentumApp, ctx sdk.Context, valAddr sdk.ValAddress) {
	t.Helper()
	purePriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := application.StakingKeeper.ApplyConsKeyRotation(ctx, valAddr, purePriv.PubKey()); err != nil {
		t.Fatal(err)
	}
	hybPriv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := application.StakingKeeper.SetConsKeyRotation(ctx, valAddr, purePriv.PubKey(), hybPriv.PubKey()); err != nil {
		t.Fatal(err)
	}
}
