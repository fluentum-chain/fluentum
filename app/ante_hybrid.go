package app

import (
	"context"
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

func init() {
	// Gas simulation prices an incomplete signature by amino-encoding a
	// placeholder. The SDK placeholder is 64 bytes, and the default gas
	// adjustment is 1.0, so a stored hybrid key has to be priced at the
	// real signature length.
	ante.SimulationSignature = hybridSimulationSignature
}

func hybridSimulationSignature(pubkey cryptotypes.PubKey) []byte {
	key, ok := pubkey.(*hybridkeys.PubKey)
	if !ok || key == nil || key.Type() != hybrid.KeyType {
		return nil
	}
	return make([]byte, hybrid.SignatureSize)
}

type hasPublicKeys interface {
	GetPubKeys() ([]cryptotypes.PubKey, error)
}

type hasSigners interface {
	GetSigners() ([][]byte, error)
}

type accountPubKeys interface {
	GetPubKey(ctx context.Context, addr sdk.AccAddress) (cryptotypes.PubKey, error)
}

// hybridPubKeyDecorator accepts only a hybrid signer key. A key attached to
// the transaction is checked directly. When the transaction omits the key,
// the account's stored key is checked instead.
//
// Simulation skips that stored-key check. Gas estimation runs before a key
// is selected, so a missing key is left for the inner ante handler.
type hybridPubKeyDecorator struct {
	ak accountPubKeys
}

func (d hybridPubKeyDecorator) AnteHandle(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler) (sdk.Context, error) {
	getter, ok := tx.(hasPublicKeys)
	if !ok {
		return ctx, fmt.Errorf("transaction does not carry public keys")
	}
	keys, err := getter.GetPubKeys()
	if err != nil {
		return ctx, err
	}
	var signers [][]byte
	for i, key := range keys {
		if key == nil {
			if simulate {
				continue
			}
			if signers == nil {
				source, ok := tx.(hasSigners)
				if !ok {
					return ctx, fmt.Errorf("transaction does not carry signers")
				}
				signers, err = source.GetSigners()
				if err != nil {
					return ctx, err
				}
			}
			if i >= len(signers) {
				return ctx, fmt.Errorf("transaction signer %d has no hybrid public key", i)
			}
			key, err = d.ak.GetPubKey(ctx, signers[i])
			if err != nil {
				return ctx, err
			}
		}
		if err := requireHybridPubKey(key); err != nil {
			return ctx, err
		}
	}
	return next(ctx, tx, simulate)
}

func requireHybridPubKey(key cryptotypes.PubKey) error {
	if key == nil {
		return fmt.Errorf("signer has no hybrid public key")
	}
	if _, ok := key.(*hybridkeys.PubKey); !ok || key.Type() != hybrid.KeyType {
		return fmt.Errorf("public key type %q is not %s", key.Type(), hybrid.KeyType)
	}
	if err := hybrid.ParsePublicKey(key.Bytes()); err != nil {
		return err
	}
	return nil
}

func hybridSigGasConsumer(meter storetypes.GasMeter, sig signing.SignatureV2, params authtypes.Params) error {
	if _, ok := sig.PubKey.(*hybridkeys.PubKey); ok {
		meter.ConsumeGas(params.SigVerifyCostED25519+params.SigVerifyCostMlDsa65, "ante verify: "+hybrid.KeyType)
		return nil
	}
	return ante.DefaultSigVerificationGasConsumer(meter, sig, params)
}
