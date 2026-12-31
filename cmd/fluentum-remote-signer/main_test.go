package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cometbft/cometbft/libs/log"
	"github.com/cometbft/cometbft/privval"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cometbft/cometbft/types"

	"github.com/fluentum-chain/fluentum/crypto/cometkey"
	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

func TestRemoteSignerTCPSecretConnectionHybridAndDoubleSignAcrossRestart(t *testing.T) {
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

	chainID := "fluentum-localnet-test"
	addr := "tcp://" + privval.GetFreeLocalhostAddrPort()
	logger := log.NewNopLogger()

	listener, err := privval.NewSignerListener(addr, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := listener.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Stop() }()

	cfg := config{
		Addr:          addr,
		ChainID:       chainID,
		KeyFile:       keyPath,
		StateFile:     statePath,
		SecretConnKey: scKeyPath,
		DialTimeout:   5 * time.Second,
		RetryWait:     100 * time.Millisecond,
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

	// Verify second concurrent signer is blocked by flock.
	if err := run(ctx, cfg, logger); err == nil || !strings.Contains(err.Error(), "already holds lock") {
		t.Fatalf("expected second concurrent signer to fail flock, got: %v", err)
	}

	// Restart signer cleanly and verify high-watermark double-sign protection persists.
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("first signer exit: %v", err)
	}

	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	errCh2 := make(chan error, 1)
	go func() { errCh2 <- run(ctx2, cfg, logger) }()

	// Wait until the new signer is connected by calling GetPubKey via RetrySignerClient.
	if _, err := client.GetPubKey(); err != nil {
		t.Fatalf("GetPubKey after signer restart: %v", err)
	}

	// Conflicting vote at same height 10, round 0, prevote MUST be rejected with conflicting data error.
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

	// Regression height 9 MUST be rejected with height regression error.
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

	// Height 11 MUST succeed.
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

func TestRemoteSignerUnixPureMlDsa65AndPermsCheck(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "priv_validator_key.json")
	statePath := filepath.Join(dir, "priv_validator_state.json")

	priv, err := cometkey.GeneratePure(bytes.Repeat([]byte{5}, purepq.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	pv := privval.NewFilePV(priv, keyPath, statePath)
	pv.Save()

	// World-readable key must be rejected.
	if err := os.Chmod(keyPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPrivVal(keyPath, statePath); err == nil {
		t.Fatal("expected 0644 key file to be rejected")
	}
	if err := os.Chmod(keyPath, 0o600); err != nil {
		t.Fatal(err)
	}

	// Missing state file must be rejected (no silent reset to H=0).
	if _, err := loadPrivVal(keyPath, filepath.Join(dir, "missing_state.json")); err == nil {
		t.Fatal("expected missing state file to be rejected")
	}

	sock := filepath.Join(dir, "privval.sock")
	addr := "unix://" + sock
	chainID := "fluentum-pure-test"
	logger := log.NewNopLogger()

	listener, err := privval.NewSignerListener(addr, logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := listener.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Stop() }()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = run(ctx, config{
			Addr:        addr,
			ChainID:     chainID,
			KeyFile:     keyPath,
			StateFile:   statePath,
			DialTimeout:   5 * time.Second,
			RetryWait:   100 * time.Millisecond,
		}, logger)
	}()

	client, err := privval.NewSignerClient(listener, chainID)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.WaitForConnection(5 * time.Second); err != nil {
		t.Fatalf("WaitForConnection: %v", err)
	}
	pub, err := client.GetPubKey()
	if err != nil {
		t.Fatalf("GetPubKey: %v", err)
	}
	if pub.Type() != purepq.KeyType || !pub.Equals(priv.PubKey()) {
		t.Fatalf("unexpected pubkey type=%s", pub.Type())
	}
}
