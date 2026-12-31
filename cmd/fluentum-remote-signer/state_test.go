package main

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cometbft/cometbft/privval"
	privvalproto "github.com/cometbft/cometbft/proto/tendermint/privval"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"

	"github.com/fluentum-chain/fluentum/crypto/cometkey"
	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

func TestParseCanonicalInt64NegativeCases(t *testing.T) {
	bad := []string{
		"",
		"08",
		"010",
		"007",
		"00",
		"-1",
		"+1",
		" 10",
		"10 ",
		"10\n",
		"abc",
		"12.3",
		"9223372036854775808",  // MaxInt64 + 1
		"99999999999999999999", // huge overflow
	}
	for _, s := range bad {
		if v, err := parseCanonicalInt64(s); err == nil {
			t.Fatalf("parseCanonicalInt64(%q) unexpectedly succeeded with %d", s, v)
		}
	}

	good := map[string]int64{
		"0":                   0,
		"1":                   1,
		"20":                  20,
		"9223372036854775807": math.MaxInt64,
	}
	for s, want := range good {
		got, err := parseCanonicalInt64(s)
		if err != nil || got != want {
			t.Fatalf("parseCanonicalInt64(%q) = (%d, %v), want (%d, nil)", s, got, err, want)
		}
	}
}

func TestStateAdvanceAndRestoreGuards(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "priv_validator_state.json")
	if err := os.WriteFile(target, []byte(`{"height":"20","round":2,"step":1,"signbytes":"aabb"}` + "\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// R3-B1: leading zeros (08, 010, 007), overflow, negative, whitespace, non-numeric, empty, same height MUST all fail closed.
	badHeights := []string{"", "08", "010", "007", "-1", " 25", "25 ", "abc", "9223372036854775808", "20", "19"}
	for _, bh := range badHeights {
		if err := stateAdvance(target, "", bh); err == nil {
			t.Fatalf("stateAdvance(%q) unexpectedly succeeded", bh)
		}
	}
	// Verify state is completely untouched at (20,2,1).
	ps, err := parseStateFile(target)
	if err != nil || ps.Height != 20 || ps.Round != 2 || ps.Step != 1 {
		t.Fatalf("state mutated after rejected advances: ps=%+v err=%v", ps, err)
	}

	// Valid strictly greater height succeeds.
	if err := stateAdvance(target, "", "21"); err != nil {
		t.Fatalf("stateAdvance(21) failed: %v", err)
	}
	ps, err = parseStateFile(target)
	if err != nil || ps.Height != 21 || ps.Round != 0 || ps.Step != 3 {
		t.Fatalf("unexpected state after advance 21: ps=%+v err=%v", ps, err)
	}

	// Restore with bad --min-height values MUST fail closed.
	bak := filepath.Join(dir, "backup_state.json")
	if err := os.WriteFile(bak, []byte(`{"height":"25","round":0,"step":3,"signbytes":"ccdd"}` + "\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bh := range []string{"08", "010", "007", "-1", " 20", "abc", "9223372036854775808"} {
		if err := stateRestore(bak, target, "", bh); err == nil {
			t.Fatalf("stateRestore with bad --min-height %q unexpectedly succeeded", bh)
		}
	}

	// Restore higher backup succeeds.
	if err := stateRestore(bak, target, "", "25"); err != nil {
		t.Fatalf("stateRestore(25) failed: %v", err)
	}

	// Equal HRS with DIFFERENT signbytes MUST be refused.
	bakDiff := filepath.Join(dir, "backup_diff_sb.json")
	if err := os.WriteFile(bakDiff, []byte(`{"height":"25","round":0,"step":3,"signbytes":"eeff"}` + "\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := stateRestore(bakDiff, target, "", ""); err == nil || !strings.Contains(err.Error(), "differing signbytes") {
		t.Fatalf("expected equal-HRS differing signbytes to fail, got: %v", err)
	}

	// Equal HRS with IDENTICAL signbytes succeeds.
	if err := stateRestore(bak, target, "", ""); err != nil {
		t.Fatalf("equal-HRS identical signbytes restore failed: %v", err)
	}

	// Missing fields "{}" in existing target MUST fail closed for both restore and advance.
	emptyJSON := filepath.Join(dir, "empty_obj.json")
	if err := os.WriteFile(emptyJSON, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := stateRestore(bak, emptyJSON, "", ""); err == nil {
		t.Fatal("expected stateRestore on {} target to fail closed")
	}
	if err := stateAdvance(emptyJSON, "", "30"); err == nil {
		t.Fatal("expected stateAdvance on {} target to fail closed")
	}

	// Dangling symlink target MUST fail closed.
	dangling := filepath.Join(dir, "dangling_state.json")
	if err := os.Symlink(filepath.Join(dir, "nonexistent.json"), dangling); err != nil {
		t.Fatal(err)
	}
	if err := stateRestore(bak, dangling, "", ""); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected dangling symlink restore to fail, got: %v", err)
	}
	if err := stateAdvance(dangling, "", "30"); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("expected dangling symlink advance to fail, got: %v", err)
	}

	// Symlinked lock file MUST fail closed (O_NOFOLLOW).
	symLockTarget := filepath.Join(dir, "symlock_state.json")
	if err := os.Symlink(filepath.Join(dir, "victim.txt"), symLockTarget+".lock"); err != nil {
		t.Fatal(err)
	}
	if err := stateAdvance(symLockTarget, "", "30"); err == nil {
		t.Fatal("expected symlinked lock file to be rejected by O_NOFOLLOW")
	}

	// Lock contention: stateAdvance/stateRestore MUST fail while signer holds locks.
	keyPath := filepath.Join(dir, "priv_validator_key.json")
	priv, err := cometkey.Generate(bytes.Repeat([]byte{2}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	pv := privval.NewFilePV(priv, keyPath, target)
	pv.Save()
	_ = os.Chmod(keyPath, 0o600)
	_ = os.Chmod(target, 0o600)

	locks, err := acquireSignerLocks(keyPath, target)
	if err != nil {
		t.Fatal(err)
	}
	defer locks.Close()
	if err := stateAdvance(target, keyPath, "100"); err == nil || !strings.Contains(err.Error(), "already holds") {
		t.Fatalf("expected stateAdvance while signer holds lock to fail, got: %v", err)
	}
	if err := stateRestore(bak, target, keyPath, ""); err == nil || !strings.Contains(err.Error(), "already holds") {
		t.Fatalf("expected stateRestore while signer holds lock to fail, got: %v", err)
	}
}

func TestMaxHeightJumpRejectsMaxInt64(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "priv_validator_key.json")
	statePath := filepath.Join(dir, "priv_validator_state.json")
	priv, err := cometkey.Generate(bytes.Repeat([]byte{1}, hybrid.SeedSize))
	if err != nil {
		t.Fatal(err)
	}
	pv := privval.NewFilePV(priv, keyPath, statePath)
	pv.Save()

	handler := newValidatedRequestHandler(nil, nil, defaultMaxHeightJump, nil, nil)
	req := privvalproto.Message{
		Sum: &privvalproto.Message_SignVoteRequest{
			SignVoteRequest: &privvalproto.SignVoteRequest{
				ChainId: "fluentum-jump-test",
				Vote: &cmtproto.Vote{
					Type:   cmtproto.PrevoteType,
					Height: math.MaxInt64,
					Round:  0,
				},
			},
		},
	}
	res, err := handler(pv, req, "fluentum-jump-test")
	if err == nil || !strings.Contains(err.Error(), "--max-height-jump") {
		t.Fatalf("expected MaxInt64 height jump to be rejected, got res=%+v err=%v", res, err)
	}
	if pv.LastSignState.Height != 0 {
		t.Fatalf("watermark unexpectedly moved to %d", pv.LastSignState.Height)
	}
}
