// Package wire connects the hybrid key to CometBFT and the Cosmos SDK.
// Importing it installs the hooks. The hooks are nil until this init runs,
// so the stock key types keep their existing behaviour.
package wire

import (
	"crypto/sha256"

	cmtcrypto "github.com/cometbft/cometbft/crypto"
	cryptoenc "github.com/cometbft/cometbft/crypto/encoding"
	cmtprotocrypto "github.com/cometbft/cometbft/proto/tendermint/crypto"

	cryptocodec "github.com/cosmos/cosmos-sdk/crypto/codec"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	"github.com/cosmos/cosmos-sdk/x/genutil"

	"github.com/fluentum-chain/fluentum/crypto/cometkey"
	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

func init() {
	cryptoenc.HybridKeyType = hybrid.KeyType
	cryptoenc.HybridPubKeyToProto = toCometBytes
	cryptoenc.HybridPubKeyFromProto = fromCometBytes
	cryptocodec.ExtraToCmtProto = toSDKProto
	cryptocodec.ExtraFromCmtProto = fromSDKProto
	genutil.ExtraValidatorPrivKey = consensusPrivateKey
}

func toCometBytes(key cmtcrypto.PubKey) ([]byte, bool) {
	pub, ok := key.(cometkey.PubKey)
	if !ok {
		return nil, false
	}
	return append([]byte(nil), pub.Bytes()...), true
}

func fromCometBytes(raw []byte) (cmtcrypto.PubKey, error) {
	if err := hybrid.ParsePublicKey(raw); err != nil {
		return nil, err
	}
	return cometkey.PubKey{Key: append([]byte(nil), raw...)}, nil
}

func toSDKProto(key cryptotypes.PubKey) (cmtprotocrypto.PublicKey, bool, error) {
	pub, ok := key.(*hybridkeys.PubKey)
	if !ok {
		return cmtprotocrypto.PublicKey{}, false, nil
	}
	raw := pub.Bytes()
	if err := hybrid.ParsePublicKey(raw); err != nil {
		return cmtprotocrypto.PublicKey{}, true, err
	}
	return cmtprotocrypto.PublicKey{
		Sum: &cmtprotocrypto.PublicKey_HybridEd25519Mldsa65{
			HybridEd25519Mldsa65: append([]byte(nil), raw...),
		},
	}, true, nil
}

func fromSDKProto(key cmtprotocrypto.PublicKey) (cryptotypes.PubKey, bool, error) {
	raw, ok := key.Sum.(*cmtprotocrypto.PublicKey_HybridEd25519Mldsa65)
	if !ok {
		return nil, false, nil
	}
	if err := hybrid.ParsePublicKey(raw.HybridEd25519Mldsa65); err != nil {
		return nil, true, err
	}
	return &hybridkeys.PubKey{Key: append([]byte(nil), raw.HybridEd25519Mldsa65...)}, true, nil
}

func consensusPrivateKey(keyType, mnemonic string) (cmtcrypto.PrivKey, bool, error) {
	if keyType != hybrid.KeyType {
		return nil, false, nil
	}
	var seed []byte
	if mnemonic != "" {
		sum := sha256.Sum256([]byte(mnemonic))
		seed = sum[:]
	}
	key, err := cometkey.Generate(seed)
	if err != nil {
		return nil, true, err
	}
	return key, true, nil
}
