package hybrid

import (
	"github.com/cosmos/cosmos-sdk/crypto/hd"
	"github.com/cosmos/cosmos-sdk/crypto/keyring"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

// Algo is the keyring algorithm. Derivation reuses the SDK BIP-32 function
// so a mnemonic yields 32 bytes. Those bytes are the hybrid master seed.
type Algo struct{}

func (Algo) Name() hd.PubKeyType { return hd.PubKeyType(hybrid.KeyType) }

func (Algo) Derive() hd.DeriveFn { return hd.Secp256k1.Derive() }

func (Algo) Generate() hd.GenerateFn {
	return func(bz []byte) cryptotypes.PrivKey {
		priv, err := NewFromSeed(bz)
		if err != nil {
			panic(err)
		}
		return priv
	}
}

// KeyringOption limits the software keyring to the hybrid algorithm.
func KeyringOption() keyring.Option {
	return func(options *keyring.Options) {
		options.SupportedAlgos = keyring.SigningAlgoList{Algo{}}
		options.SupportedAlgosLedger = nil
	}
}
