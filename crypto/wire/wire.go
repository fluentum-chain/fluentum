// Package wire connects the hybrid (scheme 1) and pure ML-DSA-65 (scheme 2)
// keys to CometBFT and the Cosmos SDK.
// Importing it installs the hooks. The hooks are nil until this init runs,
// so the stock key types keep their existing behaviour.
package wire

import (
	"crypto/sha256"
	"fmt"

	cmtcrypto "github.com/cometbft/cometbft/crypto"
	cryptoenc "github.com/cometbft/cometbft/crypto/encoding"
	cmtprotocrypto "github.com/cometbft/cometbft/proto/tendermint/crypto"

	cryptocodec "github.com/cosmos/cosmos-sdk/crypto/codec"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	"github.com/cosmos/cosmos-sdk/x/genutil"

	"github.com/fluentum-chain/fluentum/crypto/cometkey"
	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

func init() {
	cryptoenc.HybridKeyType = hybrid.KeyType
	cryptoenc.HybridPubKeyToProto = toCometBytes
	cryptoenc.HybridPubKeyFromProto = fromCometBytes
	cryptoenc.ExtraPubKeyFromTypeAndBytes = extraPubKeyFromTypeAndBytes
	cryptocodec.ExtraToCmtProto = toSDKProto
	cryptocodec.ExtraFromCmtProto = fromSDKProto
	genutil.ExtraValidatorPrivKey = consensusPrivateKey
}

func toCometBytes(key cmtcrypto.PubKey) ([]byte, bool) {
	switch pub := key.(type) {
	case cometkey.PubKey:
		return append([]byte(nil), pub.Bytes()...), true
	case cometkey.PurePubKey:
		return append([]byte(nil), pub.Bytes()...), true
	default:
		return nil, false
	}
}

func extraPubKeyFromTypeAndBytes(pkType string, raw []byte) (cmtcrypto.PubKey, bool, error) {
	if pkType != purepq.KeyType {
		return nil, false, nil
	}
	pub, err := fromCometBytes(raw)
	if err != nil {
		return nil, true, err
	}
	if pub.Type() != purepq.KeyType {
		return nil, true, fmt.Errorf("wire: type %s does not match scheme-tagged key type %s", pkType, pub.Type())
	}
	return pub, true, nil
}

func fromCometBytes(raw []byte) (cmtcrypto.PubKey, error) {
	if len(raw) < hybrid.HeaderSize {
		return nil, fmt.Errorf("wire: scheme-tagged public key too short (%d bytes)", len(raw))
	}
	switch raw[1] {
	case hybrid.SchemeEd25519MLDSA65:
		if err := hybrid.ParsePublicKey(raw); err != nil {
			return nil, err
		}
		return cometkey.PubKey{Key: append([]byte(nil), raw...)}, nil
	case purepq.SchemeMLDSA65:
		if err := purepq.ParsePublicKey(raw); err != nil {
			return nil, err
		}
		return cometkey.PurePubKey{Key: append([]byte(nil), raw...)}, nil
	default:
		return nil, fmt.Errorf("wire: unsupported consensus public key scheme %d", raw[1])
	}
}

func toSDKProto(key cryptotypes.PubKey) (cmtprotocrypto.PublicKey, bool, error) {
	switch pub := key.(type) {
	case *hybridkeys.PubKey:
		raw := pub.Bytes()
		if err := hybrid.ParsePublicKey(raw); err != nil {
			return cmtprotocrypto.PublicKey{}, true, err
		}
		return cmtprotocrypto.PublicKey{
			Sum: &cmtprotocrypto.PublicKey_HybridEd25519Mldsa65{
				HybridEd25519Mldsa65: append([]byte(nil), raw...),
			},
		}, true, nil
	case *purepqkeys.PubKey:
		raw := pub.Bytes()
		if err := purepq.ParsePublicKey(raw); err != nil {
			return cmtprotocrypto.PublicKey{}, true, err
		}
		return cmtprotocrypto.PublicKey{
			Sum: &cmtprotocrypto.PublicKey_HybridEd25519Mldsa65{
				HybridEd25519Mldsa65: append([]byte(nil), raw...),
			},
		}, true, nil
	default:
		return cmtprotocrypto.PublicKey{}, false, nil
	}
}

func fromSDKProto(key cmtprotocrypto.PublicKey) (cryptotypes.PubKey, bool, error) {
	raw, ok := key.Sum.(*cmtprotocrypto.PublicKey_HybridEd25519Mldsa65)
	if !ok {
		return nil, false, nil
	}
	bz := raw.HybridEd25519Mldsa65
	if len(bz) < hybrid.HeaderSize {
		return nil, true, fmt.Errorf("wire: scheme-tagged public key too short (%d bytes)", len(bz))
	}
	switch bz[1] {
	case hybrid.SchemeEd25519MLDSA65:
		if err := hybrid.ParsePublicKey(bz); err != nil {
			return nil, true, err
		}
		return &hybridkeys.PubKey{Key: append([]byte(nil), bz...)}, true, nil
	case purepq.SchemeMLDSA65:
		if err := purepq.ParsePublicKey(bz); err != nil {
			return nil, true, err
		}
		return &purepqkeys.PubKey{Key: append([]byte(nil), bz...)}, true, nil
	default:
		return nil, true, fmt.Errorf("wire: unsupported consensus public key scheme %d", bz[1])
	}
}

func consensusPrivateKey(keyType, mnemonic string) (cmtcrypto.PrivKey, bool, error) {
	var seed []byte
	if mnemonic != "" {
		sum := sha256.Sum256([]byte(mnemonic))
		seed = sum[:]
	}
	switch keyType {
	case hybrid.KeyType:
		key, err := cometkey.Generate(seed)
		if err != nil {
			return nil, true, err
		}
		return key, true, nil
	case purepq.KeyType:
		key, err := cometkey.GeneratePure(seed)
		if err != nil {
			return nil, true, err
		}
		return key, true, nil
	default:
		return nil, false, nil
	}
}
