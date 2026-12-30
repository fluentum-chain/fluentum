package app

import (
	"context"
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

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdked "github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	sdksecp "github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

func committedContext(application *FluentumApp) sdk.Context {
	return application.NewNextBlockContext(cmtproto.Header{ChainID: ChainIDLocal})
}

func newTestApp() *FluentumApp {
	return NewFluentumApp(log.NewNopLogger(), dbm.NewMemDB(), true, memOptions{}, baseapp.SetChainID(ChainIDLocal))
}

func newTestAppForRelease(release string) *FluentumApp {
	prev := UpgradeRelease
	UpgradeRelease = release
	defer func() { UpgradeRelease = prev }()
	return newTestApp()
}

func pinUpgradeRelease(t *testing.T, release string) {
	t.Helper()
	prev := UpgradeRelease
	UpgradeRelease = release
	t.Cleanup(func() { UpgradeRelease = prev })
}

func fundedGenesis(t *testing.T, application *FluentumApp, addr sdk.AccAddress, pub cryptotypes.PubKey) []byte {
	t.Helper()
	state := application.DefaultGenesis()
	var authGen authtypes.GenesisState
	if err := application.AppCodec().UnmarshalJSON(state[authtypes.ModuleName], &authGen); err != nil {
		t.Fatal(err)
	}
	acc := authtypes.NewBaseAccount(addr, pub, 0, 0)
	packed, err := codectypes.NewAnyWithValue(acc)
	if err != nil {
		t.Fatal(err)
	}
	authGen.Accounts = append(authGen.Accounts, packed)

	valPriv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	valAcc := sdk.AccAddress(valPriv.PubKey().Address())
	valAddr := sdk.ValAddress(valAcc)
	valAccount := authtypes.NewBaseAccount(valAcc, valPriv.PubKey(), 1, 0)
	valPacked, err := codectypes.NewAnyWithValue(valAccount)
	if err != nil {
		t.Fatal(err)
	}
	authGen.Accounts = append(authGen.Accounts, valPacked)
	raw, err := application.AppCodec().MarshalJSON(&authGen)
	if err != nil {
		t.Fatal(err)
	}
	state[authtypes.ModuleName] = raw

	tokens := sdk.TokensFromConsensusPower(1, sdk.DefaultPowerReduction)
	validator, err := stakingtypes.NewValidator(valAddr.String(), valPriv.PubKey(), stakingtypes.NewDescription("genesis", "", "", "", ""))
	if err != nil {
		t.Fatal(err)
	}
	validator.Status = stakingtypes.Bonded
	validator.Tokens = tokens
	validator.DelegatorShares = math.LegacyNewDecFromInt(tokens)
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
	liquid := sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, 10_000_000))
	bonded := sdk.NewCoins(sdk.NewCoin(BaseDenom, tokens))
	bondedPool := authtypes.NewModuleAddress(stakingtypes.BondedPoolName)
	bankGen.Balances = append(bankGen.Balances,
		banktypes.Balance{Address: addr.String(), Coins: liquid},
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
	out, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func initAndCommit(t *testing.T, application *FluentumApp, appState []byte) {
	t.Helper()
	params := cmttypes.DefaultConsensusParams()
	params.Validator.PubKeyTypes = []string{hybrid.KeyType}
	consensus := params.ToProto()
	genesisTime := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	if _, err := application.InitChain(&abci.RequestInitChain{
		Time:            genesisTime,
		ChainId:         ChainIDLocal,
		ConsensusParams: &consensus,
		AppStateBytes:   appState,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 1,
		Time:   genesisTime.Add(time.Second),
		Hash:   []byte("block-1-hash-----------"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := application.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateGenesisAcceptsSecp256k1AndHybrid(t *testing.T) {
	application := newTestApp()
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	addr := sdk.AccAddress(priv.PubKey().Address())
	for _, pub := range []cryptotypes.PubKey{sdksecp.GenPrivKey().PubKey(), priv.PubKey()} {
		var state map[string]json.RawMessage
		if err := json.Unmarshal(fundedGenesis(t, application, addr, pub), &state); err != nil {
			t.Fatal(err)
		}
		if err := ValidateGenesisAccounts(application.AppCodec(), state); err != nil {
			t.Fatalf("account key %s rejected: %v", pub.Type(), err)
		}
	}
	var rejected map[string]json.RawMessage
	ed := sdked.GenPrivKey().PubKey()
	if err := json.Unmarshal(fundedGenesis(t, application, sdk.AccAddress(ed.Address()), ed), &rejected); err != nil {
		t.Fatal(err)
	}
	err = ValidateGenesisAccounts(application.AppCodec(), rejected)
	if err == nil || !strings.Contains(err.Error(), "not an account key") {
		t.Fatalf("ed25519 genesis account accepted: %v", err)
	}
}

func TestGenesisAcceptsSecp256k1Account(t *testing.T) {
	application := newTestApp()
	priv := sdksecp.GenPrivKey()
	addr := sdk.AccAddress(priv.PubKey().Address())
	state := fundedGenesis(t, application, addr, priv.PubKey())
	params := cmttypes.DefaultConsensusParams()
	params.Validator.PubKeyTypes = []string{hybrid.KeyType}
	consensus := params.ToProto()
	if _, err := application.InitChain(&abci.RequestInitChain{
		Time:            time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC),
		ChainId:         ChainIDLocal,
		ConsensusParams: &consensus,
		AppStateBytes:   state,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestGenesisRejectsEd25519Account(t *testing.T) {
	application := newTestApp()
	priv := sdked.GenPrivKey()
	addr := sdk.AccAddress(priv.PubKey().Address())
	state := fundedGenesis(t, application, addr, priv.PubKey())
	params := cmttypes.DefaultConsensusParams()
	params.Validator.PubKeyTypes = []string{hybrid.KeyType}
	consensus := params.ToProto()
	_, err := application.InitChain(&abci.RequestInitChain{
		Time:            time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC),
		ChainId:         ChainIDLocal,
		ConsensusParams: &consensus,
		AppStateBytes:   state,
	})
	if err == nil || !strings.Contains(err.Error(), "not an account key") {
		t.Fatalf("ed25519 genesis account accepted: %v", err)
	}
}

func TestBadConsensusKeysAreRejectedAndBlocksContinue(t *testing.T) {
	application := newTestApp()
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	addr := sdk.AccAddress(priv.PubKey().Address())
	initAndCommit(t, application, fundedGenesis(t, application, addr, priv.PubKey()))

	ctx := committedContext(application)
	acc := application.AccountKeeper.GetAccount(ctx, addr)
	validAny, err := codectypes.NewAnyWithValue(priv.PubKey())
	if err != nil {
		t.Fatal(err)
	}
	valid := append([]byte(nil), priv.PubKey().Bytes()...)
	header := append([]byte(nil), valid...)
	header[0] = 9
	cases := []struct {
		name string
		raw  []byte
	}{
		{name: "bad-header", raw: header},
		{name: "bad-length", raw: valid[:len(valid)-1]},
	}
	var txs [][]byte
	for _, tc := range cases {
		txs = append(txs,
			signedStakingTx(t, application, priv, acc, createValidatorMsg(t, addr, tc.raw, validAny.TypeUrl)),
			signedStakingTx(t, application, priv, acc, rotateConsKeyMsg(addr, tc.raw, validAny.TypeUrl)),
		)
	}
	res, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 2,
		Time:   time.Date(2026, 12, 9, 0, 0, 2, 0, time.UTC),
		Hash:   []byte("block-2-hash-----------"),
		Txs:    txs,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.TxResults) != len(txs) {
		t.Fatalf("results %d", len(res.TxResults))
	}
	for i, result := range res.TxResults {
		if result.Code == 0 {
			t.Fatalf("tx %d accepted code=%d log=%s", i, result.Code, result.Log)
		}
		_, decErr := application.TxConfig().TxDecoder()(txs[i])
		if decErr == nil || !strings.Contains(decErr.Error(), "hybrid") {
			t.Fatalf("tx %d code=%d log=%s decode=%v", i, result.Code, result.Log, decErr)
		}
	}
	if _, err := application.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 3,
		Time:   time.Date(2026, 12, 9, 0, 0, 3, 0, time.UTC),
		Hash:   []byte("block-3-hash-----------"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := application.Commit(); err != nil {
		t.Fatal(err)
	}
	if application.LastBlockHeight() != 3 {
		t.Fatalf("height %d", application.LastBlockHeight())
	}
}

func createValidatorMsg(t *testing.T, addr sdk.AccAddress, raw []byte, typeURL string) sdk.Msg {
	t.Helper()
	msg, err := stakingtypes.NewMsgCreateValidator(
		sdk.ValAddress(addr).String(),
		nil,
		sdk.NewInt64Coin(BaseDenom, 1),
		stakingtypes.NewDescription("node", "", "", "", ""),
		stakingtypes.NewCommissionRates(math.LegacyZeroDec(), math.LegacyZeroDec(), math.LegacyZeroDec()),
		math.NewInt(1),
	)
	if err != nil {
		t.Fatal(err)
	}
	msg.Pubkey = &codectypes.Any{TypeUrl: typeURL, Value: encodeKeyField(raw)}
	return msg
}

func rotateConsKeyMsg(addr sdk.AccAddress, raw []byte, typeURL string) sdk.Msg {
	return &stakingtypes.MsgRotateConsPubKey{
		ValidatorAddress: sdk.ValAddress(addr).String(),
		NewPubkey:        &codectypes.Any{TypeUrl: typeURL, Value: encodeKeyField(raw)},
	}
}

func encodeKeyField(raw []byte) []byte {
	out := []byte{0x0a}
	n := len(raw)
	for n >= 0x80 {
		out = append(out, byte(n)|0x80)
		n >>= 7
	}
	out = append(out, byte(n))
	return append(out, raw...)
}

func signedStakingTx(t *testing.T, application *FluentumApp, priv *hybridkeys.PrivKey, acc sdk.AccountI, msg sdk.Msg) []byte {
	t.Helper()
	builder := application.TxConfig().NewTxBuilder()
	if err := builder.SetMsgs(msg); err != nil {
		t.Fatal(err)
	}
	builder.SetFeeAmount(sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, 1)))
	builder.SetGasLimit(400000)
	sig := signing.SignatureV2{
		PubKey: priv.PubKey(),
		Data: &signing.SingleSignatureData{
			SignMode: signing.SignMode_SIGN_MODE_DIRECT,
		},
		Sequence: acc.GetSequence(),
	}
	if err := builder.SetSignatures(sig); err != nil {
		t.Fatal(err)
	}
	bytesToSign, err := authsigning.GetSignBytesAdapter(
		context.Background(),
		application.TxConfig().SignModeHandler(),
		signing.SignMode_SIGN_MODE_DIRECT,
		authsigning.SignerData{
			Address:       sdk.AccAddress(acc.GetAddress()).String(),
			ChainID:       ChainIDLocal,
			AccountNumber: acc.GetAccountNumber(),
			Sequence:      acc.GetSequence(),
			PubKey:        priv.PubKey(),
		},
		builder.GetTx(),
	)
	if err != nil {
		t.Fatal(err)
	}
	sigBytes, err := priv.Sign(bytesToSign)
	if err != nil {
		t.Fatal(err)
	}
	sig.Data.(*signing.SingleSignatureData).Signature = sigBytes
	if err := builder.SetSignatures(sig); err != nil {
		t.Fatal(err)
	}
	txBytes, err := application.TxConfig().TxEncoder()(builder.GetTx())
	if err != nil {
		t.Fatal(err)
	}
	return txBytes
}
