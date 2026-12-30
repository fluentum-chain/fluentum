package app

import (
	"bytes"
	"fmt"

	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/auth/ante"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"

	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
	"github.com/fluentum-chain/fluentum/x/pqbind"
)

// pqBindSetPubKeyDecorator is the SDK SetPubKeyDecorator with one extra
// admission: a scheme id 2 public key whose address is not the account
// address is accepted when that key is bound to the signer. Existing
// secp256k1 accounts keep the SDK address check.
type pqBindSetPubKeyDecorator struct {
	inner  ante.SetPubKeyDecorator
	ak     ante.AccountKeeper
	keeper pqbind.Keeper
}

func (d pqBindSetPubKeyDecorator) AnteHandle(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler) (sdk.Context, error) {
	sigTx, ok := tx.(authsigning.SigVerifiableTx)
	if !ok {
		return d.inner.AnteHandle(ctx, tx, simulate, next)
	}
	pubkeys, err := sigTx.GetPubKeys()
	if err != nil {
		return ctx, err
	}
	signers, err := sigTx.GetSigners()
	if err != nil {
		return ctx, err
	}
	bound := false
	for i, pk := range pubkeys {
		if pk == nil || i >= len(signers) {
			continue
		}
		if bytes.Equal(pk.Address(), signers[i]) {
			continue
		}
		ok, err := d.keeper.MatchesBoundKey(ctx, signers[i], pk)
		if err != nil {
			return ctx, err
		}
		if !ok {
			return ctx, fmt.Errorf("pubKey does not match signer address and is not a bound pure_ml_dsa_65 key")
		}
		bound = true
	}
	if !bound {
		return d.inner.AnteHandle(ctx, tx, simulate, next)
	}
	// Bound pure keys cannot pass the SDK address check. Re-implement the
	// remainder of SetPubKeyDecorator without that check for this tx only.
	return d.setBoundPubKeys(ctx, tx, simulate, next, pubkeys, signers)
}

func (d pqBindSetPubKeyDecorator) setBoundPubKeys(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler, pubkeys []cryptotypes.PubKey, signers [][]byte) (sdk.Context, error) {
	if len(pubkeys) != len(signers) {
		return ctx, fmt.Errorf("expected %d signer infos, got %d", len(signers), len(pubkeys))
	}
	for i, pk := range pubkeys {
		if pk == nil {
			if simulate {
				continue
			}
			acc := d.ak.GetAccount(ctx, signers[i])
			if acc == nil || acc.GetPubKey() == nil {
				return ctx, fmt.Errorf("signer %d has no public key", i)
			}
			pk = acc.GetPubKey()
		}
		if !bytes.Equal(pk.Address(), signers[i]) {
			ok, err := d.keeper.MatchesBoundKey(ctx, signers[i], pk)
			if err != nil {
				return ctx, err
			}
			if !ok {
				return ctx, fmt.Errorf("pubKey does not match signer address")
			}
		}
		acc := d.ak.GetAccount(ctx, signers[i])
		if acc == nil {
			return ctx, fmt.Errorf("account %s does not exist", sdk.AccAddress(signers[i]))
		}
		if acc.GetPubKey() != nil {
			continue
		}
		if err := acc.SetPubKey(pk); err != nil {
			return ctx, err
		}
		d.ak.SetAccount(ctx, acc)
	}
	return next(ctx, tx, simulate)
}

// pqBindSigVerifyDecorator swaps a bound account's stored secp256k1 key
// for the bound pure key for gas consumption and signature verification,
// then restores the secp256k1 key so the account record is unchanged.
type pqBindSigVerifyDecorator struct {
	ak     ante.AccountKeeper
	keeper pqbind.Keeper
	gas    sdk.AnteDecorator
	verify sdk.AnteDecorator
}

func (d pqBindSigVerifyDecorator) AnteHandle(ctx sdk.Context, tx sdk.Tx, simulate bool, next sdk.AnteHandler) (sdk.Context, error) {
	sigTx, ok := tx.(authsigning.SigVerifiableTx)
	if !ok {
		return d.gas.AnteHandle(ctx, tx, simulate, func(ctx sdk.Context, tx sdk.Tx, simulate bool) (sdk.Context, error) {
			return d.verify.AnteHandle(ctx, tx, simulate, next)
		})
	}
	pubkeys, err := sigTx.GetPubKeys()
	if err != nil {
		return ctx, err
	}
	signers, err := sigTx.GetSigners()
	if err != nil {
		return ctx, err
	}
	type restore struct {
		acc  sdk.AccountI
		orig cryptotypes.PubKey
	}
	var restores []restore
	for i, pk := range pubkeys {
		if i >= len(signers) || pk == nil {
			continue
		}
		matched, err := d.keeper.MatchesBoundKey(ctx, signers[i], pk)
		if err != nil {
			return ctx, err
		}
		if !matched {
			continue
		}
		if _, ok := pk.(*purepqkeys.PubKey); !ok || pk.Type() != purepq.KeyType {
			return ctx, fmt.Errorf("bound key is not pure_ml_dsa_65")
		}
		acc := d.ak.GetAccount(ctx, signers[i])
		if acc == nil {
			return ctx, fmt.Errorf("account missing for bound pure key")
		}
		orig := acc.GetPubKey()
		if err := acc.SetPubKey(pk); err != nil {
			return ctx, err
		}
		d.ak.SetAccount(ctx, acc)
		restores = append(restores, restore{acc: acc, orig: orig})
	}
	defer func() {
		for _, item := range restores {
			_ = item.acc.SetPubKey(item.orig)
			d.ak.SetAccount(ctx, item.acc)
		}
	}()
	return d.gas.AnteHandle(ctx, tx, simulate, func(ctx sdk.Context, tx sdk.Tx, simulate bool) (sdk.Context, error) {
		return d.verify.AnteHandle(ctx, tx, simulate, next)
	})
}
