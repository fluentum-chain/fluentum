package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cometbft/cometbft/crypto/ed25519"
	"github.com/cometbft/cometbft/libs/log"
	"github.com/cometbft/cometbft/lp2p"
	"github.com/cometbft/cometbft/p2p"
	"github.com/cometbft/cometbft/privval"
	privvalproto "github.com/cometbft/cometbft/proto/tendermint/privval"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cometbft/cometbft/types"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/fluentum-chain/fluentum/crypto/cometkey"
	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

func newPinnedTCPListener(t *testing.T, listenerKey ed25519.PrivKey, logger log.Logger) (*privval.SignerListenerEndpoint, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	tcpLn := privval.NewTCPListener(ln, listenerKey)
	ep := privval.NewSignerListenerEndpoint(logger, tcpLn)
	if err := ep.Start(); err != nil {
		_ = ln.Close()
		t.Fatal(err)
	}
	return ep, "tcp://" + ln.Addr().String()
}

func TestRemoteSignerPinnedTCPHybridAndDoubleSignAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "priv_validator_key.json")
	statePath := filepath.Join(dir, "priv_validator_state.json")
	scKeyPath := filepath.Join(dir, "secret_conn_key.json")

	priv, err := cometkey.Generate(bytes.Repeat([]byte{7}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	pv := privval.NewFilePV(priv, keyPath, statePath)
	pv.Save()
	if err := os.Chmod(keyPath, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(statePath, 0o600); err != nil {
		t.Fatal(err)
	}

	chainID := "fluentum-localnet-test"
	logger := log.NewNopLogger()
	listenerKey := ed25519.GenPrivKey()
	listener, addr := newPinnedTCPListener(t, listenerKey, logger)
	defer func() { _ = listener.Stop() }()

	cfg := config{
		Addr:          addr,
		ChainID:       chainID,
		KeyFile:       keyPath,
		StateFile:     statePath,
		SecretConnKey: scKeyPath,
		PeerPubKey:    hex.EncodeToString(listenerKey.PubKey().Bytes()),
		DialTimeout:   5 * time.Second,
		RetryWait:     100 * time.Millisecond,
	}

	// B1: tcp:// without --peer-pubkey or --secret-conn-key must fail closed.
	noPinCfg := cfg
	noPinCfg.PeerPubKey = ""
	if err := run(context.Background(), noPinCfg, logger); err == nil || !strings.Contains(err.Error(), "--peer-pubkey") {
		t.Fatalf("expected missing --peer-pubkey to fail closed, got: %v", err)
	}
	noKeyCfg := cfg
	noKeyCfg.SecretConnKey = ""
	if err := run(context.Background(), noKeyCfg, logger); err == nil || !strings.Contains(err.Error(), "--secret-conn-key") {
		t.Fatalf("expected missing --secret-conn-key to fail closed, got: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- run(ctx, cfg, logger) }()

	rawClient, err := privval.NewSignerClient(listener, chainID)
	if err != nil {
		t.Fatal(err)
	}
	if err := rawClient.WaitForConnection(5 * time.Second); err != nil {
		t.Fatalf("WaitForConnection: %v", err)
	}
	client := privval.NewRetrySignerClient(rawClient, 50, 100*time.Millisecond)

	pub, err := client.GetPubKey()
	if err != nil {
		t.Fatalf("GetPubKey: %v", err)
	}
	if pub.Type() != hybrid.KeyType || !pub.Equals(priv.PubKey()) {
		t.Fatalf("unexpected pubkey type=%s", pub.Type())
	}

	// Sign vote at height 10, round 0, prevote.
	vote1 := &cmtproto.Vote{
		Type:             cmtproto.PrevoteType,
		Height:           10,
		Round:            0,
		BlockID:          cmtproto.BlockID{Hash: bytes.Repeat([]byte{0xaa}, 32), PartSetHeader: cmtproto.PartSetHeader{Total: 1, Hash: bytes.Repeat([]byte{0xbb}, 32)}},
		Timestamp:        time.Unix(1700000000, 0).UTC(),
		ValidatorAddress: pub.Address(),
		ValidatorIndex:   0,
	}
	if err := client.SignVote(chainID, vote1); err != nil {
		t.Fatalf("SignVote height 10: %v", err)
	}
	if !pub.VerifySignature(types.VoteSignBytes(chainID, vote1), vote1.Signature) {
		t.Fatal("hybrid vote signature failed verification")
	}

	// B4: second concurrent signer on same key and state (even via symlinked parent dir) MUST fail flock.
	if err := run(ctx, cfg, logger); err == nil || !strings.Contains(err.Error(), "already holds lock") {
		t.Fatalf("expected second concurrent signer to fail flock, got: %v", err)
	}
	aliasParent := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, aliasParent); err != nil {
		t.Fatal(err)
	}
	aliasCfg := cfg
	aliasCfg.StateFile = filepath.Join(aliasParent, "priv_validator_state.json")
	if err := run(ctx, aliasCfg, logger); err == nil || !strings.Contains(err.Error(), "already holds lock") {
		t.Fatalf("expected second signer via symlinked parent dir to fail canonical flock, got: %v", err)
	}

	// Restart signer cleanly and verify high-watermark double-sign protection persists.
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("first signer exit: %v", err)
	}

	// B3: --min-height above state height must fail closed.
	minHeightCfg := cfg
	minHeightCfg.MinHeight = 11
	if err := run(context.Background(), minHeightCfg, logger); err == nil || !strings.Contains(err.Error(), "below required --min-height") {
		t.Fatalf("expected --min-height > state height to fail closed, got: %v", err)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	errCh2 := make(chan error, 1)
	go func() { errCh2 <- run(ctx2, cfg, logger) }()

	if _, err := client.GetPubKey(); err != nil {
		t.Fatalf("GetPubKey after signer restart: %v", err)
	}

	conflictVote := &cmtproto.Vote{
		Type:             cmtproto.PrevoteType,
		Height:           10,
		Round:            0,
		BlockID:          cmtproto.BlockID{Hash: bytes.Repeat([]byte{0xcc}, 32), PartSetHeader: cmtproto.PartSetHeader{Total: 1, Hash: bytes.Repeat([]byte{0xdd}, 32)}},
		Timestamp:        time.Unix(1700000001, 0).UTC(),
		ValidatorAddress: pub.Address(),
		ValidatorIndex:   0,
	}
	if err := client.SignVote(chainID, conflictVote); err == nil || !strings.Contains(err.Error(), "conflicting data") {
		t.Fatalf("expected conflicting data error after signer restart, got: %v", err)
	}

	regressVote := &cmtproto.Vote{
		Type:             cmtproto.PrevoteType,
		Height:           9,
		Round:            0,
		BlockID:          cmtproto.BlockID{Hash: bytes.Repeat([]byte{0xee}, 32), PartSetHeader: cmtproto.PartSetHeader{Total: 1, Hash: bytes.Repeat([]byte{0xff}, 32)}},
		Timestamp:        time.Unix(1700000002, 0).UTC(),
		ValidatorAddress: pub.Address(),
		ValidatorIndex:   0,
	}
	if err := client.SignVote(chainID, regressVote); err == nil || !strings.Contains(err.Error(), "height regression") {
		t.Fatalf("expected height regression error, got: %v", err)
	}

	nextVote := &cmtproto.Vote{
		Type:             cmtproto.PrevoteType,
		Height:           11,
		Round:            0,
		BlockID:          cmtproto.BlockID{Hash: bytes.Repeat([]byte{0x11}, 32), PartSetHeader: cmtproto.PartSetHeader{Total: 1, Hash: bytes.Repeat([]byte{0x22}, 32)}},
		Timestamp:        time.Unix(1700000003, 0).UTC(),
		ValidatorAddress: pub.Address(),
		ValidatorIndex:   0,
	}
	if err := client.SignVote(chainID, nextVote); err != nil {
		t.Fatalf("SignVote height 11 failed: %v", err)
	}
	if !pub.VerifySignature(types.VoteSignBytes(chainID, nextVote), nextVote.Signature) {
		t.Fatal("height 11 signature failed verification")
	}

	cancel2()
	<-errCh2
}

// B1 Probe: rogue TCP listener with a random key MUST get no pubkey and no signature.
func TestRogueListenerRejectedByPeerPubKeyPin(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "priv_validator_key.json")
	statePath := filepath.Join(dir, "priv_validator_state.json")
	scKeyPath := filepath.Join(dir, "secret_conn_key.json")

	priv, err := cometkey.Generate(bytes.Repeat([]byte{3}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	pv := privval.NewFilePV(priv, keyPath, statePath)
	pv.Save()
	_ = os.Chmod(keyPath, 0o600)
	_ = os.Chmod(statePath, 0o600)

	chainID := "fluentum-probe-1"
	logger := log.NewNopLogger()
	expectedKey := ed25519.GenPrivKey()
	rogueKey := ed25519.GenPrivKey()

	rogueListener, addr := newPinnedTCPListener(t, rogueKey, logger)
	defer func() { _ = rogueListener.Stop() }()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx, config{
			Addr:          addr,
			ChainID:       chainID,
			KeyFile:       keyPath,
			StateFile:     statePath,
			SecretConnKey: scKeyPath,
			PeerPubKey:    hex.EncodeToString(expectedKey.PubKey().Bytes()),
			DialTimeout:   1 * time.Second,
			RetryWait:     100 * time.Millisecond,
		}, logger)
	}()

	rogueClient, err := privval.NewSignerClient(rogueListener, chainID)
	if err != nil {
		t.Fatal(err)
	}

	// Rogue listener attempts to obtain pubkey and sign a vote — MUST fail.
	if pk, err := rogueClient.GetPubKey(); err == nil {
		t.Fatalf("rogue listener unexpectedly obtained pubkey: %v", pk)
	}
	rogueVote := &cmtproto.Vote{
		Type:             cmtproto.PrevoteType,
		Height:           1,
		Round:            0,
		BlockID:          cmtproto.BlockID{Hash: bytes.Repeat([]byte{0xab}, 32), PartSetHeader: cmtproto.PartSetHeader{Total: 1, Hash: bytes.Repeat([]byte{0xcd}, 32)}},
		Timestamp:        time.Unix(1700000000, 0).UTC(),
		ValidatorAddress: priv.PubKey().Address(),
		ValidatorIndex:   0,
	}
	if err := rogueClient.SignVote(chainID, rogueVote); err == nil || len(rogueVote.Signature) > 0 {
		t.Fatalf("rogue listener unexpectedly got a signature: err=%v sigLen=%d", err, len(rogueVote.Signature))
	}

	cancel()
	<-errCh
}

// B2 Probe: untrusted malformed messages MUST return errors without panicking.
func TestValidatedRequestHandlerNoPanicOnMalformedInput(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "priv_validator_key.json")
	statePath := filepath.Join(dir, "priv_validator_state.json")

	priv, err := cometkey.Generate(bytes.Repeat([]byte{8}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	pv := privval.NewFilePV(priv, keyPath, statePath)
	pv.Save()

	chainID := "fluentum-probe-2"
	cases := []struct {
		name string
		msg  privvalproto.Message
	}{
		{
			name: "nil_vote",
			msg: privvalproto.Message{
				Sum: &privvalproto.Message_SignVoteRequest{
					SignVoteRequest: &privvalproto.SignVoteRequest{ChainId: chainID, Vote: nil},
				},
			},
		},
		{
			name: "nil_sign_vote_request",
			msg: privvalproto.Message{
				Sum: &privvalproto.Message_SignVoteRequest{SignVoteRequest: nil},
			},
		},
		{
			name: "unknown_vote_type_99",
			msg: privvalproto.Message{
				Sum: &privvalproto.Message_SignVoteRequest{
					SignVoteRequest: &privvalproto.SignVoteRequest{
						ChainId: chainID,
						Vote:    &cmtproto.Vote{Type: cmtproto.SignedMsgType(99), Height: 1, Round: 0},
					},
				},
			},
		},
		{
			name: "negative_vote_height",
			msg: privvalproto.Message{
				Sum: &privvalproto.Message_SignVoteRequest{
					SignVoteRequest: &privvalproto.SignVoteRequest{
						ChainId: chainID,
						Vote:    &cmtproto.Vote{Type: cmtproto.PrevoteType, Height: -1, Round: 0},
					},
				},
			},
		},
		{
			name: "nil_proposal",
			msg: privvalproto.Message{
				Sum: &privvalproto.Message_SignProposalRequest{
					SignProposalRequest: &privvalproto.SignProposalRequest{ChainId: chainID, Proposal: nil},
				},
			},
		},
		{
			name: "unknown_proposal_type_99",
			msg: privvalproto.Message{
				Sum: &privvalproto.Message_SignProposalRequest{
					SignProposalRequest: &privvalproto.SignProposalRequest{
						ChainId:  chainID,
						Proposal: &cmtproto.Proposal{Type: cmtproto.SignedMsgType(99), Height: 1, Round: 0},
					},
				},
			},
		},
		{
			name: "nil_sum",
			msg:  privvalproto.Message{Sum: nil},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("handler panicked on %s: %v", tc.name, r)
				}
			}()
			res, err := validatedRequestHandler(pv, tc.msg, chainID)
			if err == nil {
				t.Fatalf("expected error for %s, got nil (res=%+v)", tc.name, res)
			}
			if res.Sum == nil {
				t.Fatalf("expected non-nil error response message for %s", tc.name)
			}
		})
	}
}

func TestRemoteSignerNoiseMutualAuthAndUnixPureMlDsa65(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "priv_validator_key.json")
	statePath := filepath.Join(dir, "priv_validator_state.json")
	signerKeyPath := filepath.Join(dir, "signer_sc_key.json")
	valNodeKeyPath := filepath.Join(dir, "val_node_key.json")

	priv, err := cometkey.GeneratePure(bytes.Repeat([]byte{5}, purepq.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	pv := privval.NewFilePV(priv, keyPath, statePath)
	pv.Save()
	_ = os.Chmod(statePath, 0o600)

	// World-readable key must be rejected.
	_ = os.Chmod(keyPath, 0o644)
	if _, err := loadPrivVal(keyPath, statePath, 0); err == nil {
		t.Fatal("expected 0644 key file to be rejected")
	}
	_ = os.Chmod(keyPath, 0o600)

	// Symlinked key file must be rejected.
	symKey := filepath.Join(dir, "sym_key.json")
	if err := os.Symlink(keyPath, symKey); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPrivVal(symKey, statePath, 0); err == nil {
		t.Fatal("expected symlinked key file to be rejected")
	}

	// Missing state file must be rejected.
	if _, err := loadPrivVal(keyPath, filepath.Join(dir, "missing_state.json"), 0); err == nil {
		t.Fatal("expected missing state file to be rejected")
	}

	// Mutual Noise auth between validator nodeKey and signer secret_conn_key.
	valNK, err := p2p.LoadOrGenNodeKey(valNodeKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	signerNK, err := p2p.LoadOrGenNodeKey(signerKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(signerKeyPath, 0o600)

	valLPK, err := lp2p.PrivateKeyFromCosmosKey(valNK.PrivKey)
	if err != nil {
		t.Fatal(err)
	}
	valPeerID, err := peer.IDFromPrivateKey(valLPK)
	if err != nil {
		t.Fatal(err)
	}
	signerLPK, err := lp2p.PrivateKeyFromCosmosKey(signerNK.PrivKey)
	if err != nil {
		t.Fatal(err)
	}
	signerPeerID, err := peer.IDFromPrivateKey(signerLPK)
	if err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	logger := log.NewNopLogger()
	nl, err := privval.NewNoiseListener(ln, valNK.PrivKey, []peer.ID{signerPeerID}, privval.NoiseListenerLogger(logger))
	if err != nil {
		_ = ln.Close()
		t.Fatal(err)
	}
	ep := privval.NewSignerListenerEndpoint(logger, nl)
	if err := ep.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ep.Stop() }()

	chainID := "fluentum-noise-pure-test"
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx, config{
			Addr:          "noise://" + valPeerID.String() + "@" + ln.Addr().String(),
			ChainID:       chainID,
			KeyFile:       keyPath,
			StateFile:     statePath,
			SecretConnKey: signerKeyPath,
			DialTimeout:   3 * time.Second,
			RetryWait:     100 * time.Millisecond,
		}, logger)
	}()

	client, err := privval.NewSignerClient(ep, chainID)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.WaitForConnection(5 * time.Second); err != nil {
		t.Fatalf("Noise WaitForConnection: %v", err)
	}
	pub, err := client.GetPubKey()
	if err != nil {
		t.Fatalf("Noise GetPubKey: %v", err)
	}
	if pub.Type() != purepq.KeyType || !pub.Equals(priv.PubKey()) {
		t.Fatalf("unexpected pubkey type=%s", pub.Type())
	}
	cancel()
	<-errCh
}

// B2 Wire Probe: send malformed privvalproto messages over a real socket to a
// running signer daemon and prove it returns errors without crashing and keeps signing.
func TestDaemonSurvivesMalformedWireRequestsAndKeepsSigning(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "priv_validator_key.json")
	statePath := filepath.Join(dir, "priv_validator_state.json")
	scKeyPath := filepath.Join(dir, "secret_conn_key.json")

	priv, err := cometkey.Generate(bytes.Repeat([]byte{9}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	pv := privval.NewFilePV(priv, keyPath, statePath)
	pv.Save()
	_ = os.Chmod(keyPath, 0o600)
	_ = os.Chmod(statePath, 0o600)

	chainID := "fluentum-wire-probe"
	logger := log.NewNopLogger()
	listenerKey := ed25519.GenPrivKey()
	listener, addr := newPinnedTCPListener(t, listenerKey, logger)
	defer func() { _ = listener.Stop() }()

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- run(ctx, config{
			Addr:          addr,
			ChainID:       chainID,
			KeyFile:       keyPath,
			StateFile:     statePath,
			SecretConnKey: scKeyPath,
			PeerPubKey:    hex.EncodeToString(listenerKey.PubKey().Bytes()),
			DialTimeout:   5 * time.Second,
			RetryWait:     100 * time.Millisecond,
		}, logger)
	}()

	client, err := privval.NewSignerClient(listener, chainID)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.WaitForConnection(5 * time.Second); err != nil {
		t.Fatalf("WaitForConnection: %v", err)
	}

	malformed := []privvalproto.Message{
		{Sum: &privvalproto.Message_SignVoteRequest{SignVoteRequest: &privvalproto.SignVoteRequest{ChainId: chainID, Vote: nil}}},
		{Sum: &privvalproto.Message_SignVoteRequest{SignVoteRequest: &privvalproto.SignVoteRequest{ChainId: chainID, Vote: &cmtproto.Vote{Type: cmtproto.SignedMsgType(99), Height: 1, Round: 0}}}},
		{Sum: &privvalproto.Message_SignProposalRequest{SignProposalRequest: &privvalproto.SignProposalRequest{ChainId: chainID, Proposal: nil}}},
		{Sum: nil},
	}
	for i, msg := range malformed {
		resp, err := listener.SendRequest(msg)
		if err != nil {
			t.Fatalf("malformed msg #%d broke connection: %v", i, err)
		}
		if resp.Sum == nil {
			t.Fatalf("malformed msg #%d returned empty response", i)
		}
	}

	// Signer MUST still be alive and sign a valid vote right after malformed inputs.
	pub, err := client.GetPubKey()
	if err != nil {
		t.Fatalf("GetPubKey after malformed msgs: %v", err)
	}
	goodVote := &cmtproto.Vote{
		Type:             cmtproto.PrevoteType,
		Height:           1,
		Round:            0,
		BlockID:          cmtproto.BlockID{Hash: bytes.Repeat([]byte{0x12}, 32), PartSetHeader: cmtproto.PartSetHeader{Total: 1, Hash: bytes.Repeat([]byte{0x34}, 32)}},
		Timestamp:        time.Unix(1700000000, 0).UTC(),
		ValidatorAddress: pub.Address(),
		ValidatorIndex:   0,
	}
	if err := client.SignVote(chainID, goodVote); err != nil {
		t.Fatalf("SignVote after malformed msgs failed: %v", err)
	}
	if !pub.VerifySignature(types.VoteSignBytes(chainID, goodVote), goodVote.Signature) {
		t.Fatal("signature after malformed msgs failed verification")
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("signer exit error: %v", err)
	}
}
