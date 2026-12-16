package app

import (
	"context"
	"strings"
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"

	"github.com/cosmos/cosmos-sdk/client/flags"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

// --gas auto simulates an unsigned transaction, then multiplies the
// reported gas by the default adjustment of 1.0. The account in this test
// already stores a hybrid public key, so simulation must price the
// 3377-byte hybrid signature or delivery of that exact limit runs out of gas.
func TestGasAutoDeliversStoredHybridKey(t *testing.T) {
	application := newTestApp()
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()
	addr := sdk.AccAddress(pub.Address())
	initAndCommit(t, application, fundedGenesis(t, application, addr, pub))

	recipientPriv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	msg := banktypes.NewMsgSend(addr, sdk.AccAddress(recipientPriv.PubKey().Address()), sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, 1)))
	// --gas auto builds the simulation tx with a zero gas limit.
	simBytes := unsignedSimTx(t, application, msg, pub, 0)
	gas, result, err := application.Simulate(simBytes)
	if err != nil {
		if strings.Contains(err.Error(), "unregistered concrete type") {
			t.Fatalf("gas simulation could not amino-encode the hybrid public key: %v", err)
		}
		t.Fatal(err)
	}
	if gas.GasUsed == 0 || result == nil {
		t.Fatalf("gas %d result %v", gas.GasUsed, result)
	}
	if flags.DefaultGasAdjustment != 1.0 {
		t.Fatalf("default gas adjustment %v", flags.DefaultGasAdjustment)
	}
	limit := uint64(flags.DefaultGasAdjustment * float64(gas.GasUsed))

	acc := application.AccountKeeper.GetAccount(committedContext(application), addr)
	delivered := signedTx(t, application, priv, acc, msg, limit)
	res, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 2,
		Time:   time.Date(2026, 12, 9, 0, 0, 2, 0, time.UTC),
		Hash:   []byte("block-2-hash-----------"),
		Txs:    [][]byte{delivered},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.TxResults) != 1 {
		t.Fatalf("results %d", len(res.TxResults))
	}
	got := res.TxResults[0]
	if got.Code != 0 {
		t.Fatalf("delivery code %d gas wanted %d used %d log %s (hybrid signature %d)",
			got.Code, got.GasWanted, got.GasUsed, got.Log, hybrid.SignatureSize)
	}
}

func unsignedSimTx(t *testing.T, application *FluentumApp, msg sdk.Msg, pub cryptotypes.PubKey, gasLimit uint64) []byte {
	t.Helper()
	builder := application.TxConfig().NewTxBuilder()
	if err := builder.SetMsgs(msg); err != nil {
		t.Fatal(err)
	}
	builder.SetFeeAmount(sdk.NewCoins())
	builder.SetGasLimit(gasLimit)
	if err := builder.SetSignatures(signing.SignatureV2{
		PubKey: pub,
		Data: &signing.SingleSignatureData{
			SignMode: signing.SignMode_SIGN_MODE_DIRECT,
		},
		Sequence: 0,
	}); err != nil {
		t.Fatal(err)
	}
	txBytes, err := application.TxConfig().TxEncoder()(builder.GetTx())
	if err != nil {
		t.Fatal(err)
	}
	return txBytes
}

func signedTx(t *testing.T, application *FluentumApp, priv *hybridkeys.PrivKey, acc sdk.AccountI, msg sdk.Msg, gasLimit uint64) []byte {
	t.Helper()
	builder := application.TxConfig().NewTxBuilder()
	if err := builder.SetMsgs(msg); err != nil {
		t.Fatal(err)
	}
	builder.SetFeeAmount(sdk.NewCoins())
	builder.SetGasLimit(gasLimit)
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
