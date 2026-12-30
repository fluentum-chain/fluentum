package app

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"

	"cosmossdk.io/math"
	abci "github.com/cometbft/cometbft/abci/types"
	sdkmldsa "github.com/cosmos/cosmos-sdk/crypto/keys/mldsa65"
	sdksecp "github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	hybridkeys "github.com/fluentum-chain/fluentum/crypto/keys/hybrid"
	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
	"github.com/fluentum-chain/fluentum/x/pqbind"
)

func TestPQBindHappyPathAndSecpStillWorks(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	deliverBind(t, application, secpPriv, pqPriv, ChainIDLocal, false)

	ctx := committedContext(application)
	binding, ok, err := application.PQBindKeeper.GetBinding(ctx, addr)
	if err != nil || !ok {
		t.Fatalf("binding missing: ok=%v err=%v", ok, err)
	}
	if !bytes.Equal(binding.PQPubKey, pqPriv.PubKey().Bytes()) {
		t.Fatal("stored pq key mismatch")
	}
	acc := application.AccountKeeper.GetAccount(ctx, addr)
	if acc.GetPubKey() == nil || acc.GetPubKey().Type() != "secp256k1" {
		t.Fatalf("secp256k1 key was replaced: %v", acc.GetPubKey())
	}

	// secp256k1 still signs after the bind.
	assertBankSendFrom(t, application, secpPriv, addr, application.LastBlockHeight()+1)

	// The bound pure key can also sign for the same account.
	assertBankSendWithPub(t, application, pqPriv, addr, application.LastBlockHeight()+1)
}

func TestBoundPureKeySequenceIncrementsAndReplayRejected(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	deliverBind(t, application, secpPriv, pqPriv, ChainIDLocal, false)

	beforeSeq := application.AccountKeeper.GetAccount(committedContext(application), addr).GetSequence()
	to := sdk.AccAddress([]byte("recipient-address----"))
	msg := banktypes.NewMsgSend(addr, to, sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, 25)))
	txBytes := signedMsgTx(t, application, pqPriv, addr, msg)

	checkRes, err := application.CheckTx(&abci.RequestCheckTx{Tx: txBytes})
	if err != nil {
		t.Fatal(err)
	}
	if checkRes.Code != 0 {
		t.Fatalf("CheckTx bound pure-key send: code=%d log=%s", checkRes.Code, checkRes.Log)
	}

	deliverTx(t, application, application.LastBlockHeight()+1, txBytes, true)
	acc := application.AccountKeeper.GetAccount(committedContext(application), addr)
	if acc.GetSequence() != beforeSeq+1 {
		t.Fatalf("DeliverTx sequence = %d, want %d", acc.GetSequence(), beforeSeq+1)
	}
	if acc.GetPubKey() == nil || acc.GetPubKey().Type() != "secp256k1" || len(acc.GetPubKey().Bytes()) != 33 {
		t.Fatalf("stored pubkey after bound pure-key tx: type=%v len=%d", acc.GetPubKey(), len(acc.GetPubKey().Bytes()))
	}
	afterFirst := application.BankKeeper.GetBalance(committedContext(application), to, BaseDenom)
	if !afterFirst.Amount.Equal(math.NewInt(25)) {
		t.Fatalf("recipient after first send %s", afterFirst)
	}

	replayCheck, err := application.CheckTx(&abci.RequestCheckTx{Tx: txBytes})
	if err != nil {
		t.Fatal(err)
	}
	if replayCheck.Code == 0 {
		t.Fatal("CheckTx accepted replay of bound pure-key tx")
	}
	replay := deliverTx(t, application, application.LastBlockHeight()+1, txBytes, false)
	if replay.Code == 0 {
		t.Fatal("DeliverTx accepted replay of bound pure-key tx")
	}
	afterReplay := application.BankKeeper.GetBalance(committedContext(application), to, BaseDenom)
	if !afterReplay.Amount.Equal(afterFirst.Amount) {
		t.Fatalf("recipient changed on replay: %s -> %s", afterFirst, afterReplay)
	}
}

func TestBoundPureKeyCheckTxAnteIncrementsSequence(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	deliverBind(t, application, secpPriv, pqPriv, ChainIDLocal, false)

	before := application.AccountKeeper.GetAccount(committedContext(application), addr)
	msg := banktypes.NewMsgSend(addr, sdk.AccAddress([]byte("recipient-address----")), sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, 25)))
	txBytes := signedMsgTx(t, application, pqPriv, addr, msg)
	tx, err := application.TxConfig().TxDecoder()(txBytes)
	if err != nil {
		t.Fatal(err)
	}
	ctx := committedContext(application).WithExecMode(sdk.ExecModeCheck).WithGasMeter(storetypes.NewInfiniteGasMeter())
	newCtx, err := application.AnteHandler()(ctx, tx, false)
	if err != nil {
		t.Fatalf("CheckTx ante: %v", err)
	}
	acc := application.AccountKeeper.GetAccount(newCtx, addr)
	if acc.GetSequence() != before.GetSequence()+1 {
		t.Fatalf("CheckTx ante sequence = %d, want %d", acc.GetSequence(), before.GetSequence()+1)
	}
	if acc.GetPubKey() == nil || acc.GetPubKey().Type() != "secp256k1" || len(acc.GetPubKey().Bytes()) != 33 {
		t.Fatalf("CheckTx ante left stored pubkey as %v", acc.GetPubKey())
	}
}

func TestBoundPureKeyDuplicateSignerDoesNotPersistPureKey(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	deliverBind(t, application, secpPriv, pqPriv, ChainIDLocal, false)

	to := sdk.AccAddress([]byte("recipient-address----"))
	msg := banktypes.NewMsgSend(addr, to, sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, 5)))
	txBytes := signedMsgTx(t, application, pqPriv, addr, msg)
	decoded, err := application.TxConfig().TxDecoder()(txBytes)
	if err != nil {
		t.Fatal(err)
	}
	dup := duplicateSignerTx{Tx: decoded, copies: 2}
	ctx := committedContext(application).WithExecMode(sdk.ExecModeFinalize).WithGasMeter(storetypes.NewInfiniteGasMeter())
	dec := pqBindSigVerifyDecorator{
		ak:     application.AccountKeeper,
		keeper: application.PQBindKeeper,
		gas:    nopAnte{},
		verify: nopAnte{},
	}
	if _, err := dec.AnteHandle(ctx, dup, false, func(ctx sdk.Context, _ sdk.Tx, _ bool) (sdk.Context, error) {
		acc := application.AccountKeeper.GetAccount(ctx, addr)
		if err := acc.SetSequence(acc.GetSequence() + 1); err != nil {
			return ctx, err
		}
		application.AccountKeeper.SetAccount(ctx, acc)
		return ctx, nil
	}); err != nil {
		t.Fatalf("duplicate bound signer ante: %v", err)
	}
	acc := application.AccountKeeper.GetAccount(ctx, addr)
	if acc.GetPubKey() == nil || acc.GetPubKey().Type() != "secp256k1" || len(acc.GetPubKey().Bytes()) != 33 {
		t.Fatalf("duplicate signer persisted non-secp key: %v", acc.GetPubKey())
	}
	if !bytes.Equal(acc.GetPubKey().Bytes(), secpPriv.PubKey().Bytes()) {
		t.Fatal("duplicate signer changed the stored secp256k1 key")
	}
}

type nopAnte struct{}

func (nopAnte) AnteHandle(ctx sdk.Context, _ sdk.Tx, _ bool, next sdk.AnteHandler) (sdk.Context, error) {
	return next(ctx, nil, false)
}

type duplicateSignerTx struct {
	sdk.Tx
	copies int
}

func (tx duplicateSignerTx) GetSigners() ([][]byte, error) {
	signers, err := tx.Tx.(interface{ GetSigners() ([][]byte, error) }).GetSigners()
	if err != nil {
		return nil, err
	}
	if len(signers) == 0 {
		return signers, nil
	}
	out := make([][]byte, 0, tx.copies)
	for i := 0; i < tx.copies; i++ {
		out = append(out, append([]byte(nil), signers[0]...))
	}
	return out, nil
}

func (tx duplicateSignerTx) GetPubKeys() ([]cryptotypes.PubKey, error) {
	keys, err := tx.Tx.(interface {
		GetPubKeys() ([]cryptotypes.PubKey, error)
	}).GetPubKeys()
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return keys, nil
	}
	out := make([]cryptotypes.PubKey, tx.copies)
	for i := 0; i < tx.copies; i++ {
		out[i] = keys[0]
	}
	return out, nil
}

func (tx duplicateSignerTx) GetSignaturesV2() ([]signing.SignatureV2, error) {
	sigs, err := tx.Tx.(authsigning.SigVerifiableTx).GetSignaturesV2()
	if err != nil {
		return nil, err
	}
	if len(sigs) == 0 {
		return sigs, nil
	}
	out := make([]signing.SignatureV2, tx.copies)
	for i := 0; i < tx.copies; i++ {
		out[i] = sigs[0]
	}
	return out, nil
}

func TestPQBindReplayRejected(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	txBytes := signedBindTx(t, application, secpPriv, pqPriv, addr, ChainIDLocal, nil)
	deliverTx(t, application, application.LastBlockHeight()+1, txBytes, true)

	// Replay the same bytes after the sequence moved.
	res := deliverTx(t, application, application.LastBlockHeight()+1, txBytes, false)
	if res.Code == 0 {
		t.Fatal("replayed binding tx was accepted")
	}
}

func TestBindInvalidSignatureConsumesVerifyGas(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	msg := bindMsg(t, application, secpPriv, pqPriv, addr, ChainIDLocal)
	msg.ClassicalSignature[0] ^= 0xff

	meter := &pqBindVerifyGasMeter{GasMeter: storetypes.NewInfiniteGasMeter()}
	ctx := committedContext(application).WithGasMeter(meter)
	_, err = pqbind.NewMsgServer(application.PQBindKeeper).BindAccountPQKey(ctx, msg)
	if err == nil {
		t.Fatal("invalid classical signature accepted")
	}
	want := []pqBindVerifyGasCharge{
		{descriptor: "pqbind verify: secp256k1", amount: authtypes.DefaultSigVerifyCostSecp256k1},
		{descriptor: "pqbind verify: pure_ml_dsa_65", amount: authtypes.DefaultSigVerifyCostMlDsa65},
	}
	if !reflect.DeepEqual(meter.charges, want) {
		t.Fatalf("invalid bind verification gas charges = %+v, want %+v", meter.charges, want)
	}
}

type pqBindVerifyGasCharge struct {
	descriptor string
	amount     storetypes.Gas
}

// pqBindVerifyGasMeter records binding verification charges separately from storage costs.
type pqBindVerifyGasMeter struct {
	storetypes.GasMeter
	charges []pqBindVerifyGasCharge
}

func (m *pqBindVerifyGasMeter) ConsumeGas(amount storetypes.Gas, descriptor string) {
	m.GasMeter.ConsumeGas(amount, descriptor)
	if strings.HasPrefix(descriptor, "pqbind verify:") {
		m.charges = append(m.charges, pqBindVerifyGasCharge{descriptor: descriptor, amount: amount})
	}
}

func TestPQBindWrongSignerRejected(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	other := sdksecp.GenPrivKey()
	msg := bindMsg(t, application, secpPriv, pqPriv, addr, ChainIDLocal)
	// Classical signature from a different secp256k1 key.
	signBytes := mustSignBytes(t, application, secpPriv, pqPriv, addr, ChainIDLocal)
	badClassical, err := other.Sign(signBytes)
	if err != nil {
		t.Fatal(err)
	}
	msg.ClassicalSignature = badClassical
	txBytes := signedMsgTx(t, application, secpPriv, addr, msg)
	res := deliverTx(t, application, application.LastBlockHeight()+1, txBytes, false)
	if res.Code == 0 {
		t.Fatal("wrong classical signer accepted")
	}

	otherPQ, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	msg = bindMsg(t, application, secpPriv, pqPriv, addr, ChainIDLocal)
	badPQ, err := otherPQ.Sign(signBytes)
	if err != nil {
		t.Fatal(err)
	}
	msg.PQSignature = badPQ
	txBytes = signedMsgTx(t, application, secpPriv, addr, msg)
	res = deliverTx(t, application, application.LastBlockHeight()+1, txBytes, false)
	if res.Code == 0 {
		t.Fatal("wrong pq signer accepted")
	}
}

func TestPQBindCrossChainRejected(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	msg := bindMsg(t, application, secpPriv, pqPriv, addr, "other-chain")
	txBytes := signedMsgTx(t, application, secpPriv, addr, msg)
	res := deliverTx(t, application, application.LastBlockHeight()+1, txBytes, false)
	if res.Code == 0 {
		t.Fatal("cross-chain binding accepted")
	}
}

func TestPQBindCrossSchemeRejected(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	hyb, err := hybridkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	msg := &pqbind.MsgBindAccountPQKey{
		Account:            addr.String(),
		ChainID:            ChainIDLocal,
		AccountNumber:      0,
		Sequence:           0,
		PQPubKey:           hyb.PubKey().Bytes(),
		ClassicalSignature: bytes.Repeat([]byte{1}, 64),
		PQSignature:        bytes.Repeat([]byte{2}, purepq.SignatureSize),
	}
	if err := msg.ValidateBasic(); err == nil {
		t.Fatal("hybrid scheme 1 key accepted as pq pubkey")
	}

	stock, err := sdkmldsa.GenPrivKey()
	if err != nil {
		t.Fatal(err)
	}
	msg.PQPubKey = stock.PubKey().Bytes()
	if err := msg.ValidateBasic(); err == nil {
		t.Fatal("stock empty-context ml_dsa_65 key accepted")
	}

	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	good := bindMsg(t, application, secpPriv, pqPriv, addr, ChainIDLocal)
	good.PQPubKey = hyb.PubKey().Bytes()
	txBytes := signedMsgTx(t, application, secpPriv, addr, good)
	res := deliverTx(t, application, application.LastBlockHeight()+1, txBytes, false)
	if res.Code == 0 {
		t.Fatal("hybrid pq pubkey landed on chain")
	}
}

func TestPQBindMalformedInputsDoNotPanic(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	base := bindMsg(t, application, secpPriv, pqPriv, addr, ChainIDLocal)
	mutators := []func(*pqbind.MsgBindAccountPQKey){
		func(m *pqbind.MsgBindAccountPQKey) { m.PQPubKey = m.PQPubKey[:10] },
		func(m *pqbind.MsgBindAccountPQKey) { m.PQSignature = m.PQSignature[:10] },
		func(m *pqbind.MsgBindAccountPQKey) { m.ClassicalSignature = nil },
		func(m *pqbind.MsgBindAccountPQKey) { m.PQPubKey = nil },
		func(m *pqbind.MsgBindAccountPQKey) { m.Account = "not-an-address" },
		func(m *pqbind.MsgBindAccountPQKey) {
			m.PQPubKey = append([]byte(nil), m.PQPubKey...)
			m.PQPubKey[1] = 1
		},
	}
	for i, mutate := range mutators {
		msg := *base
		msg.PQPubKey = append([]byte(nil), base.PQPubKey...)
		msg.PQSignature = append([]byte(nil), base.PQSignature...)
		msg.ClassicalSignature = append([]byte(nil), base.ClassicalSignature...)
		mutate(&msg)
		func() {
			defer func() {
				if rec := recover(); rec != nil {
					t.Fatalf("case %d panicked: %v", i, rec)
				}
			}()
			_ = msg.ValidateBasic()
			txBytes := signedMsgTx(t, application, secpPriv, addr, &msg)
			res := deliverTx(t, application, application.LastBlockHeight()+1, txBytes, false)
			if res.Code == 0 {
				t.Fatalf("case %d accepted malformed binding", i)
			}
		}()
	}
}

func TestPQBindSequenceHandling(t *testing.T) {
	application, secpPriv, addr := fundedSecpApp(t)
	pqPriv, err := purepqkeys.Generate()
	if err != nil {
		t.Fatal(err)
	}
	msg := bindMsg(t, application, secpPriv, pqPriv, addr, ChainIDLocal)
	msg.Sequence = 9
	// Resign over the wrong sequence so the tx sequence can still be 0.
	signBytes, err := pqbind.SignBytes(ChainIDLocal, msg.AccountNumber, msg.Sequence, addr, secpPriv.PubKey().Type(), secpPriv.PubKey().Bytes(), pqPriv.PubKey().Bytes())
	if err != nil {
		t.Fatal(err)
	}
	msg.ClassicalSignature, err = secpPriv.Sign(signBytes)
	if err != nil {
		t.Fatal(err)
	}
	msg.PQSignature, err = pqPriv.Sign(signBytes)
	if err != nil {
		t.Fatal(err)
	}
	txBytes := signedMsgTx(t, application, secpPriv, addr, msg)
	res := deliverTx(t, application, application.LastBlockHeight()+1, txBytes, false)
	if res.Code == 0 {
		t.Fatal("binding with the wrong sequence was accepted")
	}

	// After a successful bank send, sequence 0 binding must fail.
	assertBankSendFrom(t, application, secpPriv, addr, application.LastBlockHeight()+1)
	stale := bindMsgAt(t, application, secpPriv, pqPriv, addr, ChainIDLocal, 0, 0)
	txBytes = signedMsgTx(t, application, secpPriv, addr, stale)
	res = deliverTx(t, application, application.LastBlockHeight()+1, txBytes, false)
	if res.Code == 0 {
		t.Fatal("stale sequence binding was accepted")
	}
}

func fundedSecpApp(t *testing.T) (*FluentumApp, *sdksecp.PrivKey, sdk.AccAddress) {
	t.Helper()
	application := newTestApp()
	priv := sdksecp.GenPrivKey()
	addr := sdk.AccAddress(priv.PubKey().Address())
	initAndCommit(t, application, fundedGenesis(t, application, addr, priv.PubKey()))
	return application, priv, addr
}

func deliverBind(t *testing.T, application *FluentumApp, secpPriv *sdksecp.PrivKey, pqPriv *purepqkeys.PrivKey, chainID string, wantFail bool) {
	t.Helper()
	addr := sdk.AccAddress(secpPriv.PubKey().Address())
	txBytes := signedBindTx(t, application, secpPriv, pqPriv, addr, chainID, nil)
	res := deliverTx(t, application, application.LastBlockHeight()+1, txBytes, !wantFail)
	if wantFail && res.Code == 0 {
		t.Fatal("expected bind failure")
	}
}

func signedBindTx(t *testing.T, application *FluentumApp, secpPriv *sdksecp.PrivKey, pqPriv *purepqkeys.PrivKey, addr sdk.AccAddress, chainID string, mutate func(*pqbind.MsgBindAccountPQKey)) []byte {
	t.Helper()
	msg := bindMsg(t, application, secpPriv, pqPriv, addr, chainID)
	if mutate != nil {
		mutate(msg)
	}
	return signedMsgTx(t, application, secpPriv, addr, msg)
}

func bindMsg(t *testing.T, application *FluentumApp, secpPriv *sdksecp.PrivKey, pqPriv *purepqkeys.PrivKey, addr sdk.AccAddress, chainID string) *pqbind.MsgBindAccountPQKey {
	t.Helper()
	acc := application.AccountKeeper.GetAccount(committedContext(application), addr)
	return bindMsgAt(t, application, secpPriv, pqPriv, addr, chainID, acc.GetAccountNumber(), acc.GetSequence())
}

func bindMsgAt(t *testing.T, application *FluentumApp, secpPriv *sdksecp.PrivKey, pqPriv *purepqkeys.PrivKey, addr sdk.AccAddress, chainID string, accNum, seq uint64) *pqbind.MsgBindAccountPQKey {
	t.Helper()
	signBytes, err := pqbind.SignBytes(chainID, accNum, seq, addr, secpPriv.PubKey().Type(), secpPriv.PubKey().Bytes(), pqPriv.PubKey().Bytes())
	if err != nil {
		t.Fatal(err)
	}
	classicalSig, err := secpPriv.Sign(signBytes)
	if err != nil {
		t.Fatal(err)
	}
	pqSig, err := pqPriv.Sign(signBytes)
	if err != nil {
		t.Fatal(err)
	}
	return &pqbind.MsgBindAccountPQKey{
		Account:            addr.String(),
		ChainID:            chainID,
		AccountNumber:      accNum,
		Sequence:           seq,
		PQPubKey:           append([]byte(nil), pqPriv.PubKey().Bytes()...),
		ClassicalSignature: classicalSig,
		PQSignature:        pqSig,
	}
}

func mustSignBytes(t *testing.T, application *FluentumApp, secpPriv *sdksecp.PrivKey, pqPriv *purepqkeys.PrivKey, addr sdk.AccAddress, chainID string) []byte {
	t.Helper()
	acc := application.AccountKeeper.GetAccount(committedContext(application), addr)
	signBytes, err := pqbind.SignBytes(chainID, acc.GetAccountNumber(), acc.GetSequence(), addr, secpPriv.PubKey().Type(), secpPriv.PubKey().Bytes(), pqPriv.PubKey().Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return signBytes
}

func signedMsgTx(t *testing.T, application *FluentumApp, priv cryptotypes.PrivKey, addr sdk.AccAddress, msg sdk.Msg) []byte {
	t.Helper()
	acc := application.AccountKeeper.GetAccount(committedContext(application), addr)
	return signedAccountTx(t, application, priv, acc, msg, 1_000_000, 1, false)
}

func deliverTx(t *testing.T, application *FluentumApp, height int64, txBytes []byte, commitOnSuccess bool) *abci.ExecTxResult {
	t.Helper()
	res, err := application.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: height,
		Time:   time.Date(2026, 12, 30, 0, 0, int(height), 0, time.UTC),
		Hash:   []byte("pqbind-block-hash------"),
		Txs:    [][]byte{txBytes},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.TxResults) != 1 {
		t.Fatalf("results %d", len(res.TxResults))
	}
	if commitOnSuccess {
		if res.TxResults[0].Code != 0 {
			t.Fatalf("tx failed: code=%d log=%s", res.TxResults[0].Code, res.TxResults[0].Log)
		}
		if _, err := application.Commit(); err != nil {
			t.Fatal(err)
		}
	} else if _, err := application.Commit(); err != nil {
		t.Fatal(err)
	}
	return res.TxResults[0]
}

func assertBankSendFrom(t *testing.T, application *FluentumApp, priv cryptotypes.PrivKey, from sdk.AccAddress, height int64) {
	t.Helper()
	assertBankSendWithPub(t, application, priv, from, height)
}

func assertBankSendWithPub(t *testing.T, application *FluentumApp, priv cryptotypes.PrivKey, from sdk.AccAddress, height int64) {
	t.Helper()
	to := sdk.AccAddress([]byte("recipient-address----"))
	before := application.BankKeeper.GetBalance(committedContext(application), to, BaseDenom)
	msg := banktypes.NewMsgSend(from, to, sdk.NewCoins(sdk.NewInt64Coin(BaseDenom, 10)))
	txBytes := signedMsgTx(t, application, priv, from, msg)
	deliverTx(t, application, height, txBytes, true)
	after := application.BankKeeper.GetBalance(committedContext(application), to, BaseDenom)
	if !after.Amount.Equal(before.Amount.AddRaw(10)) {
		t.Fatalf("recipient balance %s -> %s", before, after)
	}
}
