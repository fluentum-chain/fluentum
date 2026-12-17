package app

import (
	"strings"
	"testing"

	"cosmossdk.io/log/v2"
	dbm "github.com/cosmos/cosmos-db"
	protov2 "google.golang.org/protobuf/proto"

	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdked "github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	sdkmldsa "github.com/cosmos/cosmos-sdk/crypto/keys/mldsa65"
	"github.com/cosmos/cosmos-sdk/crypto/keys/multisig"
	sdksecp "github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdksecpeth "github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1eth"
	sdksecpr1 "github.com/cosmos/cosmos-sdk/crypto/keys/secp256r1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"

	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

type stubTx struct {
	keys []cryptotypes.PubKey
}

func (stubTx) GetMsgs() []sdk.Msg                          { return nil }
func (stubTx) GetMsgsV2() ([]protov2.Message, error)       { return nil, nil }
func (s stubTx) GetPubKeys() ([]cryptotypes.PubKey, error) { return s.keys, nil }

func TestAnteAcceptsSecp256k1AndHybrid(t *testing.T) {
	hybridKey, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []cryptotypes.PubKey{sdksecp.GenPrivKey().PubKey(), hybridKey.PubKey()} {
		called := false
		_, err := (accountPubKeyDecorator{}).AnteHandle(sdk.Context{}, stubTx{keys: []cryptotypes.PubKey{key}}, false,
			func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
				called = true
				return ctx, nil
			})
		if err != nil || !called {
			t.Fatalf("account key %s rejected: %v called=%v", key.Type(), err, called)
		}
	}
}

func TestAnteRejectsOtherPublicKeys(t *testing.T) {
	application := NewFluentumApp(log.NewNopLogger(), dbm.NewMemDB(), false, memOptions{})
	ed := sdked.GenPrivKey().PubKey()
	ml, err := sdkmldsa.GenPrivKey()
	if err != nil {
		t.Fatal(err)
	}
	r1, err := sdksecpr1.GenPrivKey()
	if err != nil {
		t.Fatal(err)
	}
	short := &sdksecp.PubKey{Key: []byte{0x02, 0x01}}
	multi := multisig.NewLegacyAminoPubKey(1, []cryptotypes.PubKey{sdksecp.GenPrivKey().PubKey()})
	for _, key := range []cryptotypes.PubKey{
		ed,
		ml.PubKey(),
		r1.PubKey(),
		sdksecpeth.GenPrivKey().PubKey(),
		short,
		multi,
	} {
		_, err := application.anteHandler(sdk.Context{}, stubTx{keys: []cryptotypes.PubKey{key}}, false)
		if err == nil || !strings.Contains(err.Error(), "not an account key") {
			t.Fatalf("key %T type %q accepted: %v", key, key.Type(), err)
		}
	}
}

type signerTx struct {
	stubTx
	signers [][]byte
}

func (s signerTx) GetSigners() ([][]byte, error) { return s.signers, nil }

func TestAnteRejectsStoredEd25519Key(t *testing.T) {
	application := newTestApp()
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	addr := sdk.AccAddress(priv.PubKey().Address())
	state := fundedGenesis(t, application, addr, nil)
	initAndCommit(t, application, state)
	ctx := committedContext(application)
	acc := application.AccountKeeper.GetAccount(ctx, addr)
	if err := acc.SetPubKey(sdked.GenPrivKey().PubKey()); err != nil {
		t.Fatal(err)
	}
	application.AccountKeeper.SetAccount(ctx, acc)
	_, err = (accountPubKeyDecorator{ak: application.AccountKeeper}).AnteHandle(ctx, signerTx{
		stubTx:  stubTx{keys: []cryptotypes.PubKey{nil}},
		signers: [][]byte{addr},
	}, false, func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
		t.Fatal("next was called")
		return ctx, nil
	})
	if err == nil || !strings.Contains(err.Error(), "not an account key") {
		t.Fatalf("stored ed25519 key accepted: %v", err)
	}
}

func TestAnteAllowsStoredSecp256k1Key(t *testing.T) {
	application := newTestApp()
	priv := sdksecp.GenPrivKey()
	addr := sdk.AccAddress(priv.PubKey().Address())
	state := fundedGenesis(t, application, addr, priv.PubKey())
	initAndCommit(t, application, state)
	ctx := committedContext(application)
	called := false
	_, err := (accountPubKeyDecorator{ak: application.AccountKeeper}).AnteHandle(ctx, signerTx{
		stubTx:  stubTx{keys: []cryptotypes.PubKey{nil}},
		signers: [][]byte{addr},
	}, false, func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
		called = true
		return ctx, nil
	})
	if err != nil || !called {
		t.Fatalf("stored secp256k1 key rejected: %v called=%v", err, called)
	}
}

func TestAnteAllowsStoredHybridKey(t *testing.T) {
	application := newTestApp()
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	addr := sdk.AccAddress(priv.PubKey().Address())
	state := fundedGenesis(t, application, addr, priv.PubKey())
	initAndCommit(t, application, state)
	ctx := committedContext(application)
	called := false
	_, err = (accountPubKeyDecorator{ak: application.AccountKeeper}).AnteHandle(ctx, signerTx{
		stubTx:  stubTx{keys: []cryptotypes.PubKey{nil}},
		signers: [][]byte{addr},
	}, false, func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
		called = true
		return ctx, nil
	})
	if err != nil || !called {
		t.Fatalf("stored hybrid key rejected: %v called=%v", err, called)
	}
}

func TestSimulationSkipsStoredKeyCheck(t *testing.T) {
	called := false
	_, err := (accountPubKeyDecorator{}).AnteHandle(sdk.Context{}, stubTx{keys: []cryptotypes.PubKey{nil}}, true,
		func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
			called = true
			return ctx, nil
		})
	if err != nil || !called {
		t.Fatalf("simulation rejected a missing key: %v called=%v", err, called)
	}
}

func TestDecoratorAllowsHybridPublicKey(t *testing.T) {
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	called := false
	_, err = (accountPubKeyDecorator{}).AnteHandle(sdk.Context{}, stubTx{keys: []cryptotypes.PubKey{priv.PubKey()}}, false,
		func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
			called = true
			return ctx, nil
		})
	if err != nil || !called {
		t.Fatalf("hybrid key rejected: %v called=%v", err, called)
	}
}

func TestHybridPublicKeyAnyRoundTrip(t *testing.T) {
	application := NewFluentumApp(log.NewNopLogger(), dbm.NewMemDB(), false, memOptions{})
	priv, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()
	packed, err := codectypes.NewAnyWithValue(pub)
	if err != nil {
		t.Fatal(err)
	}
	var unpacked cryptotypes.PubKey
	if err := application.InterfaceRegistry().UnpackAny(packed, &unpacked); err != nil {
		t.Fatal(err)
	}
	if !pub.Equals(unpacked) {
		t.Fatal("any round trip")
	}
	raw, err := application.AppCodec().MarshalInterfaceJSON(pub)
	if err != nil {
		t.Fatal(err)
	}
	var fromJSON cryptotypes.PubKey
	if err := application.AppCodec().UnmarshalInterfaceJSON(raw, &fromJSON); err != nil {
		t.Fatal(err)
	}
	if !pub.Equals(fromJSON) {
		t.Fatal("json round trip")
	}
}
