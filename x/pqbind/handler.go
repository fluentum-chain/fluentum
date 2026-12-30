package pqbind

import (
	"bytes"
	"context"
	"fmt"

	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"

	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

const secp256k1AccountKeyType = "secp256k1"

// MsgServer is the binding message server.
type MsgServer struct {
	keeper Keeper
}

// NewMsgServer returns a binding message server.
func NewMsgServer(k Keeper) MsgServer { return MsgServer{keeper: k} }

// BindAccountPQKey verifies the dual signatures and stores the binding.
func (s MsgServer) BindAccountPQKey(goCtx context.Context, msg *MsgBindAccountPQKey) (*MsgBindAccountPQKeyResponse, error) {
	if err := msg.ValidateBasic(); err != nil {
		return nil, err
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	if msg.ChainID != ctx.ChainID() {
		return nil, fmt.Errorf("pqbind: chain id %q does not match %q", msg.ChainID, ctx.ChainID())
	}
	addr, err := sdk.AccAddressFromBech32(msg.Account)
	if err != nil {
		return nil, err
	}
	acc := s.keeper.accountKee.GetAccount(ctx, addr)
	if acc == nil {
		return nil, fmt.Errorf("pqbind: account %s does not exist", msg.Account)
	}
	if acc.GetAccountNumber() != msg.AccountNumber {
		return nil, fmt.Errorf("pqbind: account number mismatch, expected %d, got %d", acc.GetAccountNumber(), msg.AccountNumber)
	}
	// The ante handler increments sequence after signature verification, so
	// the message sequence is the pre-increment value carried by the tx.
	if acc.GetSequence() != msg.Sequence && acc.GetSequence() != msg.Sequence+1 {
		return nil, fmt.Errorf("pqbind: sequence mismatch, account %d message %d", acc.GetSequence(), msg.Sequence)
	}
	current := acc.GetPubKey()
	if current == nil {
		return nil, fmt.Errorf("pqbind: account %s has no public key", msg.Account)
	}
	if err := requireSecp256k1AccountKey(current); err != nil {
		return nil, err
	}
	if _, exists, err := s.keeper.GetBinding(ctx, addr); err != nil {
		return nil, err
	} else if exists {
		return nil, fmt.Errorf("pqbind: account %s already has a bound pure ML-DSA-65 key", msg.Account)
	}
	pqPub, err := ParsePQPubKey(msg.PQPubKey)
	if err != nil {
		return nil, err
	}
	signBytes, err := SignBytes(msg.ChainID, msg.AccountNumber, msg.Sequence, addr, current.Type(), current.Bytes(), pqPub.Bytes())
	if err != nil {
		return nil, err
	}
	params := s.keeper.accountKee.GetParams(ctx)
	ctx.GasMeter().ConsumeGas(params.SigVerifyCostSecp256k1, "pqbind verify: secp256k1")
	ctx.GasMeter().ConsumeGas(params.SigVerifyCostMlDsa65, "pqbind verify: pure_ml_dsa_65")
	if !current.VerifySignature(signBytes, msg.ClassicalSignature) {
		return nil, fmt.Errorf("pqbind: classical signature rejected")
	}
	if !pqPub.VerifySignature(signBytes, msg.PQSignature) {
		return nil, fmt.Errorf("pqbind: pure ML-DSA-65 signature rejected")
	}
	if err := s.keeper.SetBinding(ctx, addr, Binding{
		Account:      msg.Account,
		PQPubKey:     append([]byte(nil), pqPub.Bytes()...),
		BoundAtSeq:   msg.Sequence,
		ClassicalKey: append([]byte(nil), current.Bytes()...),
	}); err != nil {
		return nil, err
	}
	return &MsgBindAccountPQKeyResponse{Account: msg.Account}, nil
}

func requireSecp256k1AccountKey(key cryptotypes.PubKey) error {
	if key == nil || key.Type() != secp256k1AccountKeyType || len(key.Bytes()) != 33 {
		got := ""
		if key != nil {
			got = key.Type()
		}
		return fmt.Errorf("pqbind: current account key type %q is not secp256k1", got)
	}
	return nil
}

// MatchesBoundKey reports whether pub is the bound pure key for addr.
func (k Keeper) MatchesBoundKey(ctx context.Context, addr sdk.AccAddress, pub cryptotypes.PubKey) (bool, error) {
	if pub == nil {
		return false, nil
	}
	bound, ok, err := k.BoundPQKey(ctx, addr)
	if err != nil || !ok {
		return false, err
	}
	pure, ok := pub.(*purepqkeys.PubKey)
	if !ok || pub.Type() != purepq.KeyType {
		return false, nil
	}
	if err := purepq.ParsePublicKey(pure.Bytes()); err != nil {
		return false, nil
	}
	return bytes.Equal(bound, pure.Bytes()), nil
}
