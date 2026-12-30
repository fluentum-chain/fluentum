// Package pqbind implements the optional, dual-signed binding of a scheme
// id 2 pure ML-DSA-65 public key to an existing secp256k1 account.
//
// Binding does not replace the account's secp256k1 key. After a successful
// bind, the account can still sign with secp256k1 (Keplr-compatible) and
// can also sign with the bound pure key. secp256k1 has no sunset.
package pqbind

import (
	"encoding/binary"
	"fmt"

	sdk "github.com/cosmos/cosmos-sdk/types"

	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

const (
	// ModuleName is the store and module name.
	ModuleName = "pqbind"
	// StoreKey is the KV store key.
	StoreKey = ModuleName

	// Context is the distinct domain-separation string for the binding
	// message. It is not a FIPS 204 ML-DSA context; scheme id 2 already
	// signs under crypto/purepq.Context ("fluentum/pq/2"). This string
	// is mixed into the signed payload so a binding signature cannot be
	// replayed as a transaction signature or as another Fluentum context.
	Context = "fluentum/account-pq-bind/1"

	// SchemeID is Fluentum signing scheme id 2.
	SchemeID = purepq.SchemeMLDSA65

	// ClassicalSignatureLen is the secp256k1 signature length accepted on a bind.
	ClassicalSignatureLen = 64
	// MaxChainIDLen bounds the chain-id field on a binding message.
	MaxChainIDLen = 128

	msgProtoName         = "fluentum.pqbind.v1.MsgBindAccountPQKey"
	msgResponseProtoName = "fluentum.pqbind.v1.MsgBindAccountPQKeyResponse"
	protoFile            = "fluentum/pqbind/v1/tx.proto"
	protoPackage         = "fluentum.pqbind.v1"
)

// Binding is the stored association of a pure ML-DSA-65 public key with
// an existing account address.
type Binding struct {
	Account      string
	PQPubKey     []byte
	BoundAtSeq   uint64
	ClassicalKey []byte
}

func bindingKey(addr sdk.AccAddress) []byte {
	return append([]byte("bind/"), addr.Bytes()...)
}

// SignBytes returns the canonical payload that both the current account
// key and the new pure ML-DSA-65 key must sign.
//
// Layout, all integers big-endian:
//
//	bytes  context
//	bytes  chain_id
//	u64    account_number
//	u64    sequence
//	bytes  account_address
//	bytes  current_pubkey_type
//	bytes  current_pubkey
//	bytes  pq_pubkey_type
//	bytes  pq_pubkey
//	u8     scheme_id
//
// Each bytes field is uint32 length followed by the raw bytes.
func SignBytes(
	chainID string,
	accountNumber, sequence uint64,
	account sdk.AccAddress,
	currentType string,
	currentPubKey []byte,
	pqPubKey []byte,
) ([]byte, error) {
	if chainID == "" {
		return nil, fmt.Errorf("pqbind: chain id is empty")
	}
	if len(account) == 0 {
		return nil, fmt.Errorf("pqbind: account address is empty")
	}
	if currentType == "" || len(currentPubKey) == 0 {
		return nil, fmt.Errorf("pqbind: current account key is missing")
	}
	if err := purepq.ParsePublicKey(pqPubKey); err != nil {
		return nil, fmt.Errorf("pqbind: pq public key: %w", err)
	}
	var out []byte
	out = appendBytes(out, []byte(Context))
	out = appendBytes(out, []byte(chainID))
	out = appendUint64(out, accountNumber)
	out = appendUint64(out, sequence)
	out = appendBytes(out, account.Bytes())
	out = appendBytes(out, []byte(currentType))
	out = appendBytes(out, currentPubKey)
	out = appendBytes(out, []byte(purepq.KeyType))
	out = appendBytes(out, pqPubKey)
	out = append(out, SchemeID)
	return out, nil
}

func appendBytes(dst, bz []byte) []byte {
	var lenBuf [4]byte
	n := uint32(len(bz)) //nolint:gosec // G115: binding fields are far below 4GiB
	binary.BigEndian.PutUint32(lenBuf[:], n)
	dst = append(dst, lenBuf[:]...)
	return append(dst, bz...)
}

func appendUint64(dst []byte, v uint64) []byte {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], v)
	return append(dst, buf[:]...)
}

// ParsePQPubKey copies and validates a scheme id 2 public key.
func ParsePQPubKey(raw []byte) (*purepqkeys.PubKey, error) {
	return purepqkeys.NewPublicKey(raw)
}
