package app

import (
	"fmt"

	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	"github.com/cosmos/cosmos-sdk/x/auth/ante"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

type hasPublicKeys interface {
	GetPubKeys() ([]cryptotypes.PubKey, error)
}

// hybridPubKeyDecorator rejects a transaction whose signer public key is
// not the hybrid scheme. A nil key is left for the signature decorator,
// which allows simulation to estimate gas before a key is selected.
type hybridPubKeyDecorator struct{}

func (hybridPubKeyDecorator) AnteHandle(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler) (sdk.Context, error) {
	getter, ok := tx.(hasPublicKeys)
	if !ok {
		return ctx, fmt.Errorf("transaction does not carry public keys")
	}
	keys, err := getter.GetPubKeys()
	if err != nil {
		return ctx, err
	}
	for _, key := range keys {
		if key == nil {
			continue
		}
		if _, ok := key.(*hybridkeys.PubKey); !ok || key.Type() != hybrid.KeyType {
			return ctx, fmt.Errorf("transaction public key type %q is not %s", key.Type(), hybrid.KeyType)
		}
	}
	return next(ctx, tx, simulate)
}

func hybridSigGasConsumer(meter storetypes.GasMeter, sig signing.SignatureV2, params authtypes.Params) error {
	if _, ok := sig.PubKey.(*hybridkeys.PubKey); ok {
		meter.ConsumeGas(params.SigVerifyCostED25519+params.SigVerifyCostMlDsa65, "ante verify: "+hybrid.KeyType)
		return nil
	}
	return ante.DefaultSigVerificationGasConsumer(meter, sig, params)
}
