package pqbind

import (
	"context"
	"encoding/binary"
	"fmt"

	"cosmossdk.io/core/store"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
)

// AccountKeeper is the subset of x/auth used by the binding handler.
type AccountKeeper interface {
	GetAccount(ctx context.Context, addr sdk.AccAddress) sdk.AccountI
	SetAccount(ctx context.Context, acc sdk.AccountI)
	GetParams(ctx context.Context) authtypes.Params
}

// Keeper stores PQ key bindings.
type Keeper struct {
	cdc        codec.BinaryCodec
	store      store.KVStoreService
	accountKee AccountKeeper
}

// NewKeeper constructs a binding keeper.
func NewKeeper(cdc codec.BinaryCodec, storeService store.KVStoreService, ak AccountKeeper) Keeper {
	return Keeper{cdc: cdc, store: storeService, accountKee: ak}
}

// GetBinding returns the stored binding for addr.
func (k Keeper) GetBinding(ctx context.Context, addr sdk.AccAddress) (Binding, bool, error) {
	if k.store == nil {
		return Binding{}, false, fmt.Errorf("pqbind: store is nil")
	}
	bz, err := k.store.OpenKVStore(ctx).Get(bindingKey(addr))
	if err != nil {
		return Binding{}, false, err
	}
	if len(bz) == 0 {
		return Binding{}, false, nil
	}
	binding, err := unmarshalBinding(bz)
	if err != nil {
		return Binding{}, false, err
	}
	return binding, true, nil
}

// SetBinding writes a binding.
func (k Keeper) SetBinding(ctx context.Context, addr sdk.AccAddress, binding Binding) error {
	bz, err := marshalBinding(binding)
	if err != nil {
		return err
	}
	return k.store.OpenKVStore(ctx).Set(bindingKey(addr), bz)
}

// BoundPQKey returns the bound scheme id 2 public key bytes, if any.
func (k Keeper) BoundPQKey(ctx context.Context, addr sdk.AccAddress) ([]byte, bool, error) {
	binding, ok, err := k.GetBinding(ctx, addr)
	if err != nil || !ok {
		return nil, ok, err
	}
	return append([]byte(nil), binding.PQPubKey...), true, nil
}

func marshalBinding(b Binding) ([]byte, error) {
	if b.Account == "" || len(b.PQPubKey) == 0 {
		return nil, fmt.Errorf("pqbind: incomplete binding")
	}
	var out []byte
	out = appendBytes(out, []byte(b.Account))
	out = appendBytes(out, b.PQPubKey)
	out = appendUint64(out, b.BoundAtSeq)
	out = appendBytes(out, b.ClassicalKey)
	return out, nil
}

func unmarshalBinding(bz []byte) (Binding, error) {
	account, rest, err := readBytes(bz)
	if err != nil {
		return Binding{}, err
	}
	pq, rest, err := readBytes(rest)
	if err != nil {
		return Binding{}, err
	}
	if len(rest) < 8 {
		return Binding{}, fmt.Errorf("pqbind: truncated binding")
	}
	seq := binary.BigEndian.Uint64(rest[:8])
	classical, rest, err := readBytes(rest[8:])
	if err != nil {
		return Binding{}, err
	}
	if len(rest) != 0 {
		return Binding{}, fmt.Errorf("pqbind: trailing binding bytes")
	}
	return Binding{
		Account:      string(account),
		PQPubKey:     pq,
		BoundAtSeq:   seq,
		ClassicalKey: classical,
	}, nil
}

func readBytes(bz []byte) (value, rest []byte, err error) {
	if len(bz) < 4 {
		return nil, nil, fmt.Errorf("pqbind: truncated length")
	}
	n := int(binary.BigEndian.Uint32(bz[:4]))
	if n < 0 || 4+n > len(bz) {
		return nil, nil, fmt.Errorf("pqbind: truncated bytes")
	}
	return append([]byte(nil), bz[4:4+n]...), bz[4+n:], nil
}
