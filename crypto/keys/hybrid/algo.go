package hybrid

import (
	"github.com/cosmos/cosmos-sdk/crypto/hd"
	"github.com/cosmos/cosmos-sdk/crypto/keyring"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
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

// KeyringOption offers secp256k1, the default account algorithm, the
// hybrid algorithm, and scheme id 2 pure ML-DSA-65. Hybrid and pure keys
// are opt-in behind --key-type / --algo. Ed25519-only and stock
// empty-context ML-DSA-65 stay off the keyring. Ledger support is
// secp256k1 only.
func KeyringOption() keyring.Option {
	return func(options *keyring.Options) {
		options.SupportedAlgos = keyring.SigningAlgoList{hd.Secp256k1, Algo{}, purepqkeys.Algo{}}
		options.SupportedAlgosLedger = keyring.SigningAlgoList{hd.Secp256k1}
	}
}
