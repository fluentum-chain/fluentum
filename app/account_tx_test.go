package app

import (
	"context"
	"testing"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"

	"cosmossdk.io/math"

	sdksecp "github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

func TestSecp256k1BankSendLands(t *testing.T) {
	assertBankSend(t, sdksecp.GenPrivKey(), false)
}

func TestHybridBankSendLands(t *testing.T) {
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	assertBankSend(t, priv, false)
}

func TestSecp256k1BadSignatureRejected(t *testing.T) {
	assertBankSend(t, sdksecp.GenPrivKey(), true)
}

func TestGasAutoDeliversStoredSecp256k1Key(t *testing.T) {
	application := newTestApp()
	priv := sdksecp.GenPrivKey()
	pub := priv.PubKey()
	addr := sdk.AccAddress(pub.Address())
	initAndCommit(t, application, fundedGenesis(t, application, addr, pub))
	msg := banktypes.NewMsgSend(addr, sdk.AccAddress([]byte("recipient-address----")), sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, 1)))
	simBytes := unsignedSimTx(t, application, msg, pub, 0)
	gas, _, err := application.Simulate(simBytes)
	if err != nil {
		t.Fatal(err)
	}
	if gas.GasUsed == 0 {
		t.Fatal("simulation used no gas")
	}
	acc := application.AccountKeeper.GetAccount(committedContext(application), addr)
	delivered := signedAccountTx(t, application, priv, acc, msg, gas.GasUsed, 0, false)
	res, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 2,
		Time:   time.Date(2026, 12, 17, 0, 0, 2, 0, time.UTC),
		Hash:   []byte("block-2-hash-----------"),
		Txs:    [][]byte{delivered},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.TxResults) != 1 || res.TxResults[0].Code != 0 {
		t.Fatalf("secp256k1 gas auto delivery %+v", res.TxResults)
	}
}

func assertBankSend(t *testing.T, priv cryptotypes.PrivKey, corrupt bool) {
	t.Helper()
	application := newTestApp()
	from := sdk.AccAddress(priv.PubKey().Address())
	initAndCommit(t, application, fundedGenesis(t, application, from, nil))
	ctx := committedContext(application)
	acc := application.AccountKeeper.GetAccount(ctx, from)
	to := sdk.AccAddress([]byte("recipient-address----"))
	amount := sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, 1000))
	txBytes := signedAccountTx(t, application, priv, acc, banktypes.NewMsgSend(from, to, amount), 1_000_000, 1, corrupt)
	res, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: 2,
		Time:   time.Date(2026, 12, 17, 0, 0, 2, 0, time.UTC),
		Hash:   []byte("block-2-hash-----------"),
		Txs:    [][]byte{txBytes},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.TxResults) != 1 {
		t.Fatalf("results %d", len(res.TxResults))
	}
	result := res.TxResults[0]
	if corrupt {
		if result.Code == 0 {
			t.Fatalf("corrupt signature accepted: %s", result.Log)
		}
		return
	}
	if result.Code != 0 {
		t.Fatalf("bank send code %d log %s", result.Code, result.Log)
	}
	if _, err := application.Commit(); err != nil {
		t.Fatal(err)
	}
	readCtx := committedContext(application)
	got := application.BankKeeper.GetBalance(readCtx, to, BaseDenom)
	if !got.Amount.Equal(amount[0].Amount) {
		t.Fatalf("recipient balance %s", got)
	}
	left := application.BankKeeper.GetBalance(readCtx, from, BaseDenom)
	// 10_000_000 funded, minus 1000 sent and 1 fee.
	if !left.Amount.Equal(math.NewInt(10_000_000 - 1000 - 1)) {
		t.Fatalf("sender balance %s", left)
	}
}

func signedAccountTx(t *testing.T, application *FluentumApp, priv cryptotypes.PrivKey, acc sdk.AccountI, msg sdk.Msg, gasLimit uint64, fee int64, corrupt bool) []byte {
	t.Helper()
	builder := application.TxConfig().NewTxBuilder()
	if err := builder.SetMsgs(msg); err != nil {
		t.Fatal(err)
	}
	if fee > 0 {
		builder.SetFeeAmount(sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, fee)))
	} else {
		builder.SetFeeAmount(sdk.NewCoins())
	}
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
	if corrupt {
		sigBytes[len(sigBytes)-1] ^= 0xff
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
