package purepq

import (
	"github.com/cosmos/cosmos-sdk/crypto/hd"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"

	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

// Algo is the keyring algorithm for scheme id 2. Derivation reuses the
// SDK BIP-32 function so a mnemonic yields 32 bytes. Those bytes are the
// pure ML-DSA-65 master seed.
type Algo struct{}

func (Algo) Name() hd.PubKeyType { return hd.PubKeyType(purepq.KeyType) }

func (Algo) Derive() hd.DeriveFn { return hd.Secp256k1.Derive() }

func (Algo) Generate() hd.GenerateFn {
	return func(bz []byte) cryptotypes.PrivKey {
		switch len(bz) {
		case purepq.SeedSize:
			priv, err := NewFromSeed(bz)
			if err != nil {
				panic(err)
			}
			return priv
		case purepq.PrivateKeySize:
			priv, err := NewPrivateKey(bz)
			if err != nil {
				panic(err)
			}
			return priv
		default:
			panic("purepq: key material must be a 32-byte seed or a 36-byte encoded private key")
		}
	}
}
