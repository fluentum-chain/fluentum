package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/log/v2"
	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttypes "github.com/cometbft/cometbft/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client/flags"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
	"github.com/fluentum-chain/fluentum/x/pqbind"
)

func newTestAppWithDBAndHome(db dbm.DB, home, chainID string) *FluentumApp {
	opts := simtestutil.AppOptionsMap{
		flags.FlagHome: home,
	}
	return NewFluentumApp(log.NewNopLogger(), db, true, opts, baseapp.SetChainID(chainID))
}

func initTestChainAtHeight1(t *testing.T, application *FluentumApp, chainID string) {
	t.Helper()
	valPriv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatalf("generate validator key: %v", err)
	}
	valAcc := sdk.AccAddress(valPriv.PubKey().Address())
	valAddr := sdk.ValAddress(valAcc)

	state := application.DefaultGenesis()

	var authGen authtypes.GenesisState
	if err := application.AppCodec().UnmarshalJSON(state[authtypes.ModuleName], &authGen); err != nil {
		t.Fatal(err)
	}
	packedAcc, err := codectypes.NewAnyWithValue(authtypes.NewBaseAccount(valAcc, valPriv.PubKey(), 0, 0))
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
	bondPoolAddr := authtypes.NewModuleAddress(stakingtypes.BondedPoolName)
	bondCoin := sdk.NewCoin(BaseDenom, tokens)
	bankGen.Balances = append(bankGen.Balances, banktypes.Balance{
		Address: bondPoolAddr.String(),
		Coins:   sdk.NewCoins(bondCoin),
	})
	bankGen.Supply = bankGen.Supply.Add(bondCoin)
	raw, err = application.AppCodec().MarshalJSON(&bankGen)
	if err != nil {
		t.Fatal(err)
	}
	state[banktypes.ModuleName] = raw

	stateBytes, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal genesis: %v", err)
	}
	_, err = application.InitChain(&abci.RequestInitChain{
		ChainId:       chainID,
		AppStateBytes: stateBytes,
		ConsensusParams: func() *cmtproto.ConsensusParams {
			cp := cmttypes.DefaultConsensusParams()
			cp.Validator.PubKeyTypes = []string{hybrid.KeyType}
			p := cp.ToProto()
			return &p
		}(),
	})
	if err != nil {
		t.Fatalf("InitChain: %v", err)
	}
	commitBlock(t, application, 1, time.Unix(1700000000, 0).UTC())
}

func commitBlock(t *testing.T, application *FluentumApp, height int64, blockTime time.Time) {
	t.Helper()
	_, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: height,
		Time:   blockTime,
	})
	if err != nil {
		t.Fatalf("FinalizeBlock(%d): %v", height, err)
	}
	if _, err := application.Commit(); err != nil {
		t.Fatalf("Commit(%d): %v", height, err)
	}
}

func TestPrePQStep2ExcludesPQBindStoreAndHandlers(t *testing.T) {
	pinUpgradeRelease(t, UpgradeReleasePrePQStep2)

	db := dbm.NewMemDB()
	home := t.TempDir()
	const chainID = "fluentum-pre-step2-test"
	application := newTestAppWithDBAndHome(db, home, chainID)

	if key := application.keys[pqbind.StoreKey]; key != nil {
		t.Fatalf("pre-pq-step2 must not mount %q store key, got %v", pqbind.StoreKey, key)
	}
	if h := application.MsgServiceRouter().Handler(&pqbind.MsgBindAccountPQKey{}); h != nil {
		t.Fatalf("pre-pq-step2 must not register %s msg handler", pqbind.ProtoMessageName())
	}

	initTestChainAtHeight1(t, application, chainID)
	commitBlock(t, application, 2, time.Unix(1700000005, 0).UTC())

	// Reopen the committed DB with pre-pq-step2 to verify LoadLatestVersion works cleanly.
	reopened := newTestAppWithDBAndHome(db, home, chainID)
	if key := reopened.keys[pqbind.StoreKey]; key != nil {
		t.Fatalf("reopened pre-pq-step2 must not mount %q store key", pqbind.StoreKey)
	}
	if reopened.LastBlockHeight() != 2 {
		t.Fatalf("reopened LastBlockHeight = %d, want 2", reopened.LastBlockHeight())
	}
}

func TestPQStep2aUpgradeStoreLoaderAddsPQBindStore(t *testing.T) {
	db := dbm.NewMemDB()
	home := t.TempDir()
	const chainID = "fluentum-upgrade-pqbind-test"

	// 1. Initialize and commit height 1..2 on pre-pq-step2 (no pqbind store).
	pinUpgradeRelease(t, UpgradeReleasePrePQStep2)
	preApp := newTestAppWithDBAndHome(db, home, chainID)
	initTestChainAtHeight1(t, preApp, chainID)

	// Schedule pq-step2-enable-pure for height 3.
	const upgradeHeight int64 = 3
	plan := upgradetypes.Plan{
		Name:   UpgradeNamePQStep2EnablePure,
		Height: upgradeHeight,
	}
	ctx := preApp.NewNextBlockContext(cmtproto.Header{Height: 2, Time: time.Unix(1700000005, 0).UTC()})
	if err := preApp.UpgradeKeeper.ScheduleUpgrade(ctx, plan); err != nil {
		t.Fatalf("ScheduleUpgrade: %v", err)
	}
	commitBlock(t, preApp, 2, time.Unix(1700000005, 0).UTC())

	// 2. Verify that booting pq-step2a WITHOUT upgrade-info.json fails on LoadLatestVersion
	// because pqbind is not yet in the pre-pq-step2 multistore.
	UpgradeRelease = UpgradeReleasePQStep2a
	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("expected pq-step2a without upgrade-info.json to panic on missing pqbind store")
			}
			if !strings.Contains(toString(r), "pqbind") {
				t.Fatalf("panic = %v, want mention of pqbind store mismatch", r)
			}
		}()
		_ = newTestAppWithDBAndHome(db, home, chainID)
	}()

	// 3. Simulate the x/upgrade halt at height 3 by writing upgrade-info.json to disk,
	// then boot the pq-step2a binary against the same DB and home directory.
	if err := preApp.UpgradeKeeper.DumpUpgradeInfoToDisk(upgradeHeight, plan); err != nil {
		t.Fatalf("DumpUpgradeInfoToDisk: %v", err)
	}

	step2aApp := newTestAppWithDBAndHome(db, home, chainID)
	if key := step2aApp.keys[pqbind.StoreKey]; key == nil {
		t.Fatalf("pq-step2a must mount %q store key", pqbind.StoreKey)
	}
	if h := step2aApp.MsgServiceRouter().Handler(&pqbind.MsgBindAccountPQKey{}); h == nil {
		t.Fatalf("pq-step2a must register %s msg handler", pqbind.ProtoMessageName())
	}

	// Execute height 3 (triggers pq-step2-enable-pure upgrade handler) and commit.
	commitBlock(t, step2aApp, upgradeHeight, time.Unix(1700000010, 0).UTC())

	// Confirm the pq-step2-enable-pure handler ran and added pure_ml_dsa_65.
	postCtx := step2aApp.NewNextBlockContext(cmtproto.Header{Height: upgradeHeight, Time: time.Unix(1700000010, 0).UTC()})
	params, err := step2aApp.ConsensusParamsKeeper.ParamsStore.Get(postCtx)
	if err != nil {
		t.Fatalf("load consensus params after upgrade: %v", err)
	}
	foundPure := false
	for _, kt := range params.Validator.PubKeyTypes {
		if kt == purepq.KeyType {
			foundPure = true
		}
	}
	if !foundPure {
		t.Fatalf("consensus Validator.PubKeyTypes = %v, want %q added by %s",
			params.Validator.PubKeyTypes, purepq.KeyType, UpgradeNamePQStep2EnablePure)
	}

	// Confirm the newly added pqbind store is writable and readable.
	addr := sdk.AccAddress([]byte("12345678901234567890"))
	wantPub := make([]byte, purepq.PublicKeySize)
	wantPub[0] = 0x42
	if err := step2aApp.PQBindKeeper.SetBinding(postCtx, addr, pqbind.Binding{
		Account:    addr.String(),
		PQPubKey:   wantPub,
		BoundAtSeq: 1,
	}); err != nil {
		t.Fatalf("SetBinding on newly added pqbind store: %v", err)
	}
	got, found, err := step2aApp.PQBindKeeper.GetBinding(postCtx, addr)
	if err != nil || !found {
		t.Fatalf("GetBinding = (%+v, %v, %v), want found=true err=nil", got, found, err)
	}
	if got.BoundAtSeq != 1 || len(got.PQPubKey) != purepq.PublicKeySize || got.PQPubKey[0] != 0x42 {
		t.Fatalf("unexpected binding round-trip: %+v", got)
	}
}

func toString(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case error:
		return s.Error()
	default:
		return ""
	}
}

func TestPQBindEnabledForReleaseFailsClosed(t *testing.T) {
	if pqBindEnabledForRelease(UpgradeReleasePrePQStep2) {
		t.Fatal("pre-pq-step2 must disable pqbind")
	}
	if !pqBindEnabledForRelease(UpgradeReleasePQStep2a) {
		t.Fatal("pq-step2a must enable pqbind")
	}
	if !pqBindEnabledForRelease(UpgradeReleasePQStep2b) {
		t.Fatal("pq-step2b must enable pqbind")
	}
	for _, bad := range []string{"", "pre-pq-step1", "pq-step2c", "PQ-STEP2A"} {
		if pqBindEnabledForRelease(bad) {
			t.Fatalf("unknown release %q must fail closed", bad)
		}
	}
}
