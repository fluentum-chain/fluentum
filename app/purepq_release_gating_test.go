package app

import (
	"strings"
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"

	"cosmossdk.io/math"

	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

func buildPurePQSignedMsgSend(t *testing.T, priv *purepqkeys.PrivKey, to sdk.AccAddress, sendAmount, fee int64) []byte {
	t.Helper()
	// Encode using a pq-step2a app so the wire tx carries /fluentum.crypto.purepq.v1.PubKey,
	// matching an external user broadcasting a pure ML-DSA-65 tx over RPC or P2P.
	prev := UpgradeRelease
	UpgradeRelease = UpgradeReleasePQStep2a
	encoderApp := newTestApp()
	UpgradeRelease = prev

	from := sdk.AccAddress(priv.PubKey().Address())
	initAndCommit(t, encoderApp, fundedGenesis(t, encoderApp, from, nil))
	acc := encoderApp.AccountKeeper.GetAccount(committedContext(encoderApp), from)
	msg := banktypes.NewMsgSend(from, to, sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, sendAmount)))
	return signedAccountTx(t, encoderApp, priv, acc, msg, 1_000_000, fee, false)
}

func TestPurePQAccountKeyRejectedInPrePQStep2(t *testing.T) {
	priv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()
	from := sdk.AccAddress(pub.Address())
	to := sdk.AccAddress([]byte("recipient-address----"))
	txBytes := buildPurePQSignedMsgSend(t, priv, to, 1000, 1)

	pinUpgradeRelease(t, UpgradeReleasePrePQStep2)
	application := newTestApp()
	initAndCommit(t, application, fundedGenesis(t, application, from, nil))

	// CheckTx must reject identically to 4f937576 (ErrTxDecode, code 2, 0 gas).
	checkRes, err := application.CheckTx(&abci.RequestCheckTx{
		Tx:   txBytes,
		Type: abci.CheckTxType_New,
	})
	if err != nil {
		t.Fatalf("CheckTx returned unexpected error: %v", err)
	}
	if checkRes.Code != sdkerrors.ErrTxDecode.ABCICode() {
		t.Fatalf("CheckTx code = %d (log: %s), want ErrTxDecode (%d)", checkRes.Code, checkRes.Log, sdkerrors.ErrTxDecode.ABCICode())
	}
	t.Logf("CheckTx ErrTxDecode: code=%d gasWanted=%d gasUsed=%d", checkRes.Code, checkRes.GasWanted, checkRes.GasUsed)
	if checkRes.GasWanted != 0 {
		t.Fatalf("CheckTx GasWanted = %d, want 0", checkRes.GasWanted)
	}
	if !strings.Contains(checkRes.Log, "/fluentum.crypto.purepq.v1.PubKey") {
		t.Fatalf("CheckTx log = %q, want mention of /fluentum.crypto.purepq.v1.PubKey", checkRes.Log)
	}

	// DeliverTx (FinalizeBlock) must also reject identically to 4f937576 with no state mutation.
	finRes, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 2,
		Time:   time.Date(2026, 12, 30, 0, 0, 2, 0, time.UTC),
		Hash:   []byte("block-2-pre-pq-step2---"),
		Txs:    [][]byte{txBytes},
	})
	if err != nil {
		t.Fatalf("FinalizeBlock returned unexpected error: %v", err)
	}
	if len(finRes.TxResults) != 1 {
		t.Fatalf("FinalizeBlock TxResults len = %d, want 1", len(finRes.TxResults))
	}
	deliverRes := finRes.TxResults[0]
	if deliverRes.Code != sdkerrors.ErrTxDecode.ABCICode() {
		t.Fatalf("DeliverTx code = %d (log: %s), want ErrTxDecode (%d)", deliverRes.Code, deliverRes.Log, sdkerrors.ErrTxDecode.ABCICode())
	}
	t.Logf("DeliverTx ErrTxDecode: code=%d gasWanted=%d gasUsed=%d", deliverRes.Code, deliverRes.GasWanted, deliverRes.GasUsed)
	if deliverRes.GasWanted != 0 || deliverRes.GasUsed != 0 {
		t.Fatalf("DeliverTx gas = (wanted=%d, used=%d), want (0, 0)", deliverRes.GasWanted, deliverRes.GasUsed)
	}
	if _, err := application.Commit(); err != nil {
		t.Fatal(err)
	}

	// Verify state is completely untouched (no fee deducted, no transfer, no pubkey stored, sequence 0).
	readCtx := committedContext(application)
	if got := application.BankKeeper.GetBalance(readCtx, to, BaseDenom); !got.Amount.IsZero() {
		t.Fatalf("recipient balance = %s, want 0", got)
	}
	if got := application.BankKeeper.GetBalance(readCtx, from, BaseDenom); !got.Amount.Equal(math.NewInt(10_000_000)) {
		t.Fatalf("sender balance = %s, want 10000000", got)
	}
	acc := application.AccountKeeper.GetAccount(readCtx, from)
	if acc.GetPubKey() != nil || acc.GetSequence() != 0 {
		t.Fatalf("sender account mutated: pubkey=%v seq=%d", acc.GetPubKey(), acc.GetSequence())
	}

	// Defense-in-depth: ante decorator, simulation signature, and sig gas consumer also reject pure_ml_dsa_65.
	if err := requireAccountPubKey(pub); err == nil || !strings.Contains(err.Error(), "not an account key") {
		t.Fatalf("requireAccountPubKey(pure_ml_dsa_65) in pre-pq-step2 = %v, want not an account key", err)
	}
	_, err = (accountPubKeyDecorator{ak: application.AccountKeeper}).AnteHandle(readCtx, stubTx{
		keys: []cryptotypes.PubKey{pub},
	}, false, func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
		t.Fatal("next ante handler must not be called for pure_ml_dsa_65 in pre-pq-step2")
		return ctx, nil
	})
	if err == nil || !strings.Contains(err.Error(), "not an account key") {
		t.Fatalf("accountPubKeyDecorator in pre-pq-step2 = %v, want not an account key", err)
	}
	if simSig := hybridSimulationSignature(pub); simSig != nil {
		t.Fatalf("hybridSimulationSignature(pure_ml_dsa_65) in pre-pq-step2 len = %d, want nil", len(simSig))
	}
	meter := storetypes.NewInfiniteGasMeter()
	if err := hybridSigGasConsumer(meter, signing.SignatureV2{PubKey: pub}, authtypes.DefaultParams()); err == nil {
		t.Fatal("hybridSigGasConsumer accepted pure_ml_dsa_65 in pre-pq-step2")
	}
	if meter.GasConsumed() != 0 {
		t.Fatalf("hybridSigGasConsumer consumed %d gas on rejected pure_ml_dsa_65 key, want 0", meter.GasConsumed())
	}
}

func TestPurePQAccountKeyAcceptedInPQStep2a(t *testing.T) {
	priv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()
	from := sdk.AccAddress(pub.Address())
	to := sdk.AccAddress([]byte("recipient-address----"))
	txBytes := buildPurePQSignedMsgSend(t, priv, to, 1000, 1)

	pinUpgradeRelease(t, UpgradeReleasePQStep2a)
	application := newTestApp()
	initAndCommit(t, application, fundedGenesis(t, application, from, nil))

	checkRes, err := application.CheckTx(&abci.RequestCheckTx{
		Tx:   txBytes,
		Type: abci.CheckTxType_New,
	})
	if err != nil {
		t.Fatalf("CheckTx returned unexpected error: %v", err)
	}
	if checkRes.Code != 0 {
		t.Fatalf("CheckTx code = %d (log: %s), want 0", checkRes.Code, checkRes.Log)
	}

	finRes, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 2,
		Time:   time.Date(2026, 12, 30, 0, 0, 2, 0, time.UTC),
		Hash:   []byte("block-2-pq-step2a------"),
		Txs:    [][]byte{txBytes},
	})
	if err != nil {
		t.Fatalf("FinalizeBlock returned unexpected error: %v", err)
	}
	if len(finRes.TxResults) != 1 || finRes.TxResults[0].Code != 0 {
		t.Fatalf("DeliverTx failed in pq-step2a: %+v", finRes.TxResults)
	}
	if _, err := application.Commit(); err != nil {
		t.Fatal(err)
	}

	readCtx := committedContext(application)
	if got := application.BankKeeper.GetBalance(readCtx, to, BaseDenom); !got.Amount.Equal(math.NewInt(1000)) {
		t.Fatalf("recipient balance = %s, want 1000", got)
	}
	if got := application.BankKeeper.GetBalance(readCtx, from, BaseDenom); !got.Amount.Equal(math.NewInt(10_000_000 - 1000 - 1)) {
		t.Fatalf("sender balance = %s, want 9998999", got)
	}
	acc := application.AccountKeeper.GetAccount(readCtx, from)
	if acc.GetPubKey() == nil || acc.GetPubKey().Type() != purepq.KeyType {
		t.Fatalf("stored pubkey = %v, want %s", acc.GetPubKey(), purepq.KeyType)
	}
}

func TestPurePQAccountKeysEnabledForReleaseFailsClosed(t *testing.T) {
	if purePQAccountKeysEnabledForRelease(UpgradeReleasePrePQStep2) {
		t.Fatal("pre-pq-step2 must disable pure PQ account keys")
	}
	if !purePQAccountKeysEnabledForRelease(UpgradeReleasePQStep2a) {
		t.Fatal("pq-step2a must enable pure PQ account keys")
	}
	if !purePQAccountKeysEnabledForRelease(UpgradeReleasePQStep2b) {
		t.Fatal("pq-step2b must enable pure PQ account keys")
	}
	for _, bad := range []string{"", "pre-pq-step1", "pq-step2c", "PQ-STEP2A"} {
		if purePQAccountKeysEnabledForRelease(bad) {
			t.Fatalf("unknown release %q must fail closed", bad)
		}
	}
}
