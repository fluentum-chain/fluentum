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
	sdksecp "github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
)

type stubTx struct {
	keys []cryptotypes.PubKey
}

func (stubTx) GetMsgs() []sdk.Msg                          { return nil }
func (stubTx) GetMsgsV2() ([]protov2.Message, error)       { return nil, nil }
func (s stubTx) GetPubKeys() ([]cryptotypes.PubKey, error) { return s.keys, nil }

func TestAnteRejectsClassicalPublicKeys(t *testing.T) {
	application := NewFluentumApp(log.NewNopLogger(), dbm.NewMemDB(), false, memOptions{})
	secp := sdksecp.GenPrivKey().PubKey()
	ed := sdked.GenPrivKey().PubKey()
	ml, err := sdkmldsa.GenPrivKey()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []cryptotypes.PubKey{secp, ed, ml.PubKey()} {
		_, err := application.anteHandler(sdk.Context{}, stubTx{keys: []cryptotypes.PubKey{key}}, false)
		if err == nil || !strings.Contains(err.Error(), hybrid.KeyType) {
			t.Fatalf("classical key %T accepted: %v", key, err)
		}
	}
}

type signerTx struct {
	stubTx
	signers [][]byte
}

func (s signerTx) GetSigners() ([][]byte, error) { return s.signers, nil }

func TestAnteRejectsStoredClassicalKey(t *testing.T) {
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
	if err := acc.SetPubKey(sdksecp.GenPrivKey().PubKey()); err != nil {
		t.Fatal(err)
	}
	application.AccountKeeper.SetAccount(ctx, acc)
	_, err = (hybridPubKeyDecorator{ak: application.AccountKeeper}).AnteHandle(ctx, signerTx{
		stubTx:  stubTx{keys: []cryptotypes.PubKey{nil}},
		signers: [][]byte{addr},
	}, false, func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
		t.Fatal("next was called")
		return ctx, nil
	})
	if err == nil || !strings.Contains(err.Error(), hybrid.KeyType) {
		t.Fatalf("stored classical key accepted: %v", err)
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
	_, err = (hybridPubKeyDecorator{ak: application.AccountKeeper}).AnteHandle(ctx, signerTx{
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
	_, err := (hybridPubKeyDecorator{}).AnteHandle(sdk.Context{}, stubTx{keys: []cryptotypes.PubKey{nil}}, true,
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
	_, err = (hybridPubKeyDecorator{}).AnteHandle(sdk.Context{}, stubTx{keys: []cryptotypes.PubKey{priv.PubKey()}}, false,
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
