package app

import (
	"context"
	"fmt"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	"github.com/cosmos/cosmos-sdk/x/auth/ante"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

const (
	// secp256k1AccountKeyType is the Cosmos SDK account algorithm name.
	// The string is checked here so this file does not import the
	// classical signing package. Signature verification stays in the
	// SDK ante handler.
	secp256k1AccountKeyType = "secp256k1"
	// secp256k1AccountPubKeyTypeURL is the protobuf name of the SDK
	// compressed secp256k1 account key.
	secp256k1AccountPubKeyTypeURL = "/cosmos.crypto.secp256k1.PubKey"
	// secp256k1AccountPubKeySize is the compressed SEC1 public key size.
	secp256k1AccountPubKeySize = 33
)

func init() {
	// Gas simulation prices an incomplete signature by amino-encoding a
	// placeholder. The SDK placeholder is 64 bytes, and the default gas
	// adjustment is 1.0, so a stored hybrid or pure ML-DSA-65 key has to
	// be priced at the real signature length.
	ante.SimulationSignature = hybridSimulationSignature
}

func hybridSimulationSignature(pubkey cryptotypes.PubKey) []byte {
	switch key := pubkey.(type) {
	case *hybridkeys.PubKey:
		if key == nil || key.Type() != hybrid.KeyType {
			return nil
		}
		return make([]byte, hybrid.SignatureSize)
	case *purepqkeys.PubKey:
		if !purePQAccountKeysEnabledForRelease(UpgradeRelease) || key == nil || key.Type() != purepq.KeyType {
			return nil
		}
		return make([]byte, purepq.SignatureSize)
	default:
		return nil
	}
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

// accountPubKeyDecorator accepts a secp256k1 account key, a hybrid
// Ed25519 + ML-DSA-65 account key (scheme 1), or a pure ML-DSA-65 account
// key (scheme 2). Every other concrete type is rejected.
// A key attached to the transaction is checked directly. When the
// transaction omits the key, the account's stored key is checked instead.
//
// Simulation skips that stored-key check. Gas estimation runs before a key
// is selected, so a missing key is left for the inner ante handler.
type accountPubKeyDecorator struct {
	ak accountPubKeys
}

func (d accountPubKeyDecorator) AnteHandle(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler) (sdk.Context, error) {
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
				return ctx, fmt.Errorf("transaction signer %d has no public key", i)
			}
			key, err = d.ak.GetPubKey(ctx, signers[i])
			if err != nil {
				return ctx, err
			}
		}
		if err := requireAccountPubKey(key); err != nil {
			return ctx, err
		}
	}
	return next(ctx, tx, simulate)
}

// requireAccountPubKey admits secp256k1, hybrid (scheme 1), and pure ML-DSA-65
// (scheme 2) account keys. Hybrid and pure PQ keys are parsed before they are
// stored. A secp256k1 key must be the SDK account key, 33 bytes, and not
// another algorithm that reuses the name.
func requireAccountPubKey(key cryptotypes.PubKey) error {
	if key == nil {
		return fmt.Errorf("signer has no public key")
	}
	if _, ok := key.(*hybridkeys.PubKey); ok && key.Type() == hybrid.KeyType {
		if err := hybrid.ParsePublicKey(key.Bytes()); err != nil {
			return err
		}
		return nil
	}
	if purePQAccountKeysEnabledForRelease(UpgradeRelease) {
		if _, ok := key.(*purepqkeys.PubKey); ok && key.Type() == purepq.KeyType {
			if err := purepq.ParsePublicKey(key.Bytes()); err != nil {
				return err
			}
			return nil
		}
	}
	if isStandardSecp256k1AccountKey(key) {
		return nil
	}
	return fmt.Errorf("public key type %q is not an account key", key.Type())
}

func isStandardSecp256k1AccountKey(key cryptotypes.PubKey) bool {
	if key == nil || key.Type() != secp256k1AccountKeyType || len(key.Bytes()) != secp256k1AccountPubKeySize {
		return false
	}
	packed, err := codectypes.NewAnyWithValue(key)
	return err == nil && packed != nil && packed.TypeUrl == secp256k1AccountPubKeyTypeURL
}

func hybridSigGasConsumer(meter storetypes.GasMeter, sig signing.SignatureV2, params authtypes.Params) error {
	if _, ok := sig.PubKey.(*hybridkeys.PubKey); ok {
		meter.ConsumeGas(params.SigVerifyCostED25519+params.SigVerifyCostMlDsa65, "ante verify: "+hybrid.KeyType)
		return nil
	}
	if purePQAccountKeysEnabledForRelease(UpgradeRelease) {
		if _, ok := sig.PubKey.(*purepqkeys.PubKey); ok {
			meter.ConsumeGas(params.SigVerifyCostMlDsa65, "ante verify: "+purepq.KeyType)
			return nil
		}
	}
	return ante.DefaultSigVerificationGasConsumer(meter, sig, params)
}
