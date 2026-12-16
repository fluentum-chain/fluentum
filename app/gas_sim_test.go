package app

import (
	"strings"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

// --gas auto submits an unsigned transaction. When the signer account already
// holds a hybrid public key, the auth ante amino-encodes that key to price
// the signature. A fixed --gas value skips this path.
func TestGasAutoSimulatesStoredHybridKey(t *testing.T) {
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
	builder := application.TxConfig().NewTxBuilder()
	if err := builder.SetMsgs(msg); err != nil {
		t.Fatal(err)
	}
	builder.SetGasLimit(400000)
	// Empty signature, same shape as the client's --gas auto simulation tx.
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

	gas, result, err := application.Simulate(txBytes)
	if err != nil {
		if strings.Contains(err.Error(), "unregistered concrete type") {
			t.Fatalf("gas simulation could not amino-encode the hybrid public key: %v", err)
		}
		t.Fatal(err)
	}
	if gas.GasUsed == 0 || result == nil {
		t.Fatalf("gas %d result %v", gas.GasUsed, result)
	}
}
