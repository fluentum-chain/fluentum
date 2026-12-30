package pqbind

import (
	"fmt"

	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

// MsgBindAccountPQKey binds a scheme id 2 public key to an existing
// secp256k1 account. The outer transaction is signed by the current
// account key. ClassicalSignature and PQSignature are additional
// signatures over SignBytes.
type MsgBindAccountPQKey struct {
	Account            string `protobuf:"bytes,1,opt,name=account,proto3" json:"account,omitempty"`
	ChainID            string `protobuf:"bytes,2,opt,name=chain_id,json=chainId,proto3" json:"chain_id,omitempty"`
	AccountNumber      uint64 `protobuf:"varint,3,opt,name=account_number,json=accountNumber,proto3" json:"account_number,omitempty"`
	Sequence           uint64 `protobuf:"varint,4,opt,name=sequence,proto3" json:"sequence,omitempty"`
	PQPubKey           []byte `protobuf:"bytes,5,opt,name=pq_pub_key,json=pqPubKey,proto3" json:"pq_pub_key,omitempty"`
	ClassicalSignature []byte `protobuf:"bytes,6,opt,name=classical_signature,json=classicalSignature,proto3" json:"classical_signature,omitempty"`
	PQSignature        []byte `protobuf:"bytes,7,opt,name=pq_signature,json=pqSignature,proto3" json:"pq_signature,omitempty"`
}

// MsgBindAccountPQKeyResponse is the empty success response.
type MsgBindAccountPQKeyResponse struct {
	Account string `protobuf:"bytes,1,opt,name=account,proto3" json:"account,omitempty"`
}

// ValidateBasic checks field presence and key/signature sizes. It does
// not verify signatures.
func (msg *MsgBindAccountPQKey) ValidateBasic() error {
	if msg == nil {
		return fmt.Errorf("pqbind: nil binding message")
	}
	if _, err := sdk.AccAddressFromBech32(msg.Account); err != nil {
		return fmt.Errorf("pqbind: account: %w", err)
	}
	if msg.ChainID == "" {
		return fmt.Errorf("pqbind: chain id is empty")
	}
	if len(msg.ChainID) > MaxChainIDLen {
		return fmt.Errorf("pqbind: chain id is longer than %d bytes", MaxChainIDLen)
	}
	if err := purepq.ParsePublicKey(msg.PQPubKey); err != nil {
		return fmt.Errorf("pqbind: pq public key: %w", err)
	}
	if len(msg.ClassicalSignature) != ClassicalSignatureLen {
		return fmt.Errorf("pqbind: classical signature must be %d bytes", ClassicalSignatureLen)
	}
	if err := purepq.ParseSignature(msg.PQSignature); err != nil {
		return fmt.Errorf("pqbind: pq signature: %w", err)
	}
	return nil
}

// GetSigners returns the account that must authorize the binding.
func GetSigners(account string) ([]sdk.AccAddress, error) {
	addr, err := sdk.AccAddressFromBech32(account)
	if err != nil {
		return nil, err
	}
	return []sdk.AccAddress{addr}, nil
}
