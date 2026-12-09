package cometkey

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	cmtjson "github.com/cometbft/cometbft/libs/json"
	"github.com/cometbft/cometbft/privval"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cometbft/cometbft/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

func TestVoteAndProposal(t *testing.T) {
	priv, err := Generate(bytes.Repeat([]byte{9}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	pub := priv.PubKey()
	if pub.Type() != hybrid.KeyType {
		t.Fatalf("type %s", pub.Type())
	}
	vote := &types.Vote{
		Type:             cmtproto.PrevoteType,
		Height:           1,
		Round:            0,
		ValidatorAddress: pub.Address(),
		ValidatorIndex:   0,
		Timestamp:        time.Unix(1, 0).UTC(),
	}
	msg := []byte("vote-bytes")
	sig, err := priv.Sign(msg)
	if err != nil {
		t.Fatal(err)
	}
	vote.Signature = sig
	if !pub.VerifySignature(msg, sig) {
		t.Fatal("vote signature did not verify")
	}
	vote.Signature = make([]byte, 64)
	if pub.VerifySignature(msg, vote.Signature) {
		t.Fatal("classical signature verified as a consensus signature")
	}
	_ = vote

	proposal := &types.Proposal{
		Type:      cmtproto.ProposalType,
		Height:    1,
		Round:     0,
		POLRound:  -1,
		Timestamp: time.Unix(1, 0).UTC(),
	}
	signBytes := types.ProposalSignBytes("fluentum-local-1", proposal.ToProto())
	proposalSig, err := priv.Sign(signBytes)
	if err != nil {
		t.Fatal(err)
	}
	if !pub.VerifySignature(signBytes, proposalSig) {
		t.Fatal("proposal signature did not verify")
	}
	proposalSig[hybrid.HeaderSize] ^= 1
	if pub.VerifySignature(signBytes, proposalSig) {
		t.Fatal("damaged proposal signature verified")
	}
}

func TestAddressEmptyWhenKeyDoesNotParse(t *testing.T) {
	priv, err := Generate(bytes.Repeat([]byte{4}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	raw := append([]byte(nil), priv.PubKey().Bytes()...)
	raw[0] = 9
	if len(PubKey{Key: raw}.Address()) != 0 {
		t.Fatal("address")
	}
	short := PubKey{Key: raw[:8]}
	if len(short.Address()) != 0 {
		t.Fatal("short address")
	}
}

func TestFileKeyRoundTrip(t *testing.T) {
	priv, err := Generate(bytes.Repeat([]byte{4}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	keyFile := filepath.Join(dir, "priv_validator_key.json")
	stateFile := filepath.Join(dir, "priv_validator_state.json")
	pv := privval.NewFilePV(priv, keyFile, stateFile)
	pv.Save()
	raw, err := os.ReadFile(keyFile) //nolint:gosec // G304: path is t.TempDir plus a fixed name
	if err != nil {
		t.Fatal(err)
	}
	var loaded privval.FilePVKey
	if err := cmtjson.Unmarshal(raw, &loaded); err != nil {
		t.Fatalf("unmarshal key file: %v\n%s", err, raw)
	}
	if !priv.PubKey().Equals(loaded.PubKey) {
		t.Fatal("loaded public key differs")
	}
	msg := []byte("file")
	sig, err := loaded.PrivKey.Sign(msg)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.PubKey.VerifySignature(msg, sig) {
		t.Fatal("loaded key did not verify")
	}
}
