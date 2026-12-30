package pqshadow

import (
	"crypto/ed25519"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cometbft/cometbft/crypto"
	cmted25519 "github.com/cometbft/cometbft/crypto/ed25519"
	"github.com/cometbft/cometbft/libs/log"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	cmttypes "github.com/cometbft/cometbft/types"

	"github.com/fluentum-chain/fluentum/crypto/cometkey"
	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
)

type captureLogger struct {
	mu     sync.Mutex
	errors []string
	debugs []string
}

func (l *captureLogger) Debug(msg string, _ ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.debugs = append(l.debugs, msg)
}
func (l *captureLogger) Info(string, ...interface{}) {}
func (l *captureLogger) Warn(string, ...interface{}) {}
func (l *captureLogger) Error(msg string, _ ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errors = append(l.errors, msg)
}
func (l *captureLogger) With(...interface{}) log.Logger { return l }

type testVal struct {
	priv  crypto.PrivKey
	val   *cmttypes.Validator
	power int64
}

func makeHybridVal(t *testing.T, power int64) testVal {
	t.Helper()
	priv, err := cometkey.Generate(nil)
	if err != nil {
		t.Fatalf("cometkey.Generate: %v", err)
	}
	return testVal{
		priv:  priv,
		val:   cmttypes.NewValidator(priv.PubKey(), power),
		power: power,
	}
}

func makePureVal(t *testing.T, power int64) testVal {
	t.Helper()
	priv, err := cometkey.GeneratePure(nil)
	if err != nil {
		t.Fatalf("cometkey.GeneratePure: %v", err)
	}
	return testVal{
		priv:  priv,
		val:   cmttypes.NewValidator(priv.PubKey(), power),
		power: power,
	}
}

func makeCommit(t *testing.T, chainID string, height int64, vals []testVal, absentIdx map[int]bool) (*cmttypes.ValidatorSet, *cmttypes.Commit) {
	t.Helper()
	cmtVals := make([]*cmttypes.Validator, len(vals))
	for i, v := range vals {
		cmtVals[i] = v.val
	}
	valSet := cmttypes.NewValidatorSet(cmtVals)
	// ValidatorSet sorts validators by voting power / address; match priv keys to sorted order.
	privByAddr := make(map[string]crypto.PrivKey, len(vals))
	for _, v := range vals {
		privByAddr[string(v.val.Address)] = v.priv
	}

	blockID := cmttypes.BlockID{
		Hash: make([]byte, 32),
		PartSetHeader: cmttypes.PartSetHeader{
			Total: 1,
			Hash:  make([]byte, 32),
		},
	}
	blockID.Hash[0] = byte(height & 0xff)                     // #nosec G115 -- deterministic test fixture byte
	blockID.PartSetHeader.Hash[0] = byte((height + 1) & 0xff) // #nosec G115 -- deterministic test fixture byte

	now := time.Now().UTC()
	sigs := make([]cmttypes.CommitSig, len(valSet.Validators))
	for i, val := range valSet.Validators {
		if absentIdx[i] {
			sigs[i] = cmttypes.NewCommitSigAbsent()
			continue
		}
		priv := privByAddr[string(val.Address)]
		vote := &cmttypes.Vote{
			Type:             cmtproto.PrecommitType,
			Height:           height,
			Round:            0,
			BlockID:          blockID,
			Timestamp:        now,
			ValidatorAddress: val.Address,
			ValidatorIndex:   int32(i),
		}
		signBytes := cmttypes.VoteSignBytes(chainID, vote.ToProto())
		sig, err := priv.Sign(signBytes)
		if err != nil {
			t.Fatalf("sign vote %d: %v", i, err)
		}
		sigs[i] = cmttypes.CommitSig{
			BlockIDFlag:      cmttypes.BlockIDFlagCommit,
			ValidatorAddress: val.Address,
			Timestamp:        now,
			Signature:        sig,
		}
	}
	return valSet, &cmttypes.Commit{Height: height, Round: 0, BlockID: blockID, Signatures: sigs}
}

func TestShadowVerifierValidHybridCommit(t *testing.T) {
	const chainID = "fluentum-testnet-1"
	vals := []testVal{
		makeHybridVal(t, 100),
		makeHybridVal(t, 100),
		makeHybridVal(t, 100),
		makeHybridVal(t, 100),
	}
	valSet, commit := makeCommit(t, chainID, 100, vals, nil)

	logger := &captureLogger{}
	v := NewVerifier(true, logger, NewMetrics())
	res := v.VerifyCommit(chainID, valSet, commit)

	if !res.Checked || !res.Passed || !res.HasPQSupermajority {
		t.Fatalf("expected valid commit to pass shadow check: %+v", res)
	}
	if res.SigsPassed != 4 || res.SigsFailed != 0 || res.NonHybridPubKeys != 0 {
		t.Fatalf("unexpected sig counts: %+v", res)
	}
	if len(logger.errors) != 0 {
		t.Fatalf("expected zero error logs, got %v", logger.errors)
	}
	stats := v.Metrics().Snapshot()
	if stats.BlocksChecked != 1 || stats.BlocksPassed != 1 || stats.BlocksFailed != 0 ||
		stats.SignaturesPassed != 4 || stats.ConsecutivePassedBlocks != 1 || stats.LastCheckedHeight != 100 {
		t.Fatalf("unexpected metrics snapshot: %+v", stats)
	}
}

func TestShadowVerifierIgnoresEd25519HalfAndChecksMLDSA65Independently(t *testing.T) {
	const chainID = "fluentum-testnet-1"
	vals := []testVal{makeHybridVal(t, 100), makeHybridVal(t, 100), makeHybridVal(t, 100)}
	valSet, commit := makeCommit(t, chainID, 101, vals, nil)

	// Corrupt ONLY the Ed25519 half of validator 0's signature.
	// Pure ML-DSA-65 shadow verification must still pass because ML-DSA-65 is valid.
	commit.Signatures[0].Signature[hybrid.HeaderSize] ^= 0xff

	v := NewVerifier(true, &captureLogger{}, NewMetrics())
	res := v.VerifyCommit(chainID, valSet, commit)
	if !res.Passed || res.SigsPassed != 3 || res.SigsFailed != 0 {
		t.Fatalf("expected pure ML-DSA-65 shadow check to ignore Ed25519 half: %+v", res)
	}
}

func TestShadowVerifierDetectsTamperedMLDSA65WithoutHalting(t *testing.T) {
	const chainID = "fluentum-testnet-1"
	vals := []testVal{
		makeHybridVal(t, 100),
		makeHybridVal(t, 100),
		makeHybridVal(t, 100),
		makeHybridVal(t, 100),
	}
	valSet, commit1 := makeCommit(t, chainID, 200, vals, nil)
	_, commit2 := makeCommit(t, chainID, 201, vals, nil)

	// Tamper with the ML-DSA-65 half of validator 1's signature in commit2.
	mlOffset := hybrid.HeaderSize + ed25519.SignatureSize
	commit2.Signatures[1].Signature[mlOffset+10] ^= 0x5a

	logger := &captureLogger{}
	v := NewVerifier(true, logger, NewMetrics())

	r1 := v.VerifyCommit(chainID, valSet, commit1)
	if !r1.Passed || v.Metrics().Snapshot().ConsecutivePassedBlocks != 1 {
		t.Fatalf("commit1 should pass: %+v", r1)
	}

	// Must NOT panic or halt; must log mismatch alert, count failure, and reset streak.
	r2 := v.VerifyCommit(chainID, valSet, commit2)
	if r2.Passed {
		t.Fatalf("expected tampered commit2 to fail shadow check")
	}
	if !r2.HasPQSupermajority {
		t.Fatalf("3 of 4 validators still have valid PQ sigs; expected HasPQSupermajority=true")
	}
	if r2.SigsPassed != 3 || r2.SigsFailed != 1 || len(r2.Mismatches) != 1 {
		t.Fatalf("unexpected tampered counts: %+v", r2)
	}
	if len(logger.errors) == 0 || !strings.Contains(logger.errors[0], "ML-DSA-65 signature mismatch") {
		t.Fatalf("expected structured ML-DSA-65 mismatch alert log, got %v", logger.errors)
	}
	stats := v.Metrics().Snapshot()
	if stats.BlocksChecked != 2 || stats.BlocksPassed != 1 || stats.BlocksFailed != 1 ||
		stats.SignaturesFailed != 1 || stats.MismatchAlerts != 1 || stats.ConsecutivePassedBlocks != 0 {
		t.Fatalf("unexpected metrics after tampered block: %+v", stats)
	}

	// Tamper with 2 of 4 validators so PQ voting power drops below >2/3.
	_, commit3 := makeCommit(t, chainID, 202, vals, nil)
	commit3.Signatures[0].Signature[mlOffset] ^= 0x01
	commit3.Signatures[1].Signature[mlOffset] ^= 0x01
	r3 := v.VerifyCommit(chainID, valSet, commit3)
	if r3.Passed || r3.HasPQSupermajority || r3.SigsFailed != 2 {
		t.Fatalf("expected loss of PQ supermajority: %+v", r3)
	}
}

func TestShadowVerifierMissingAndNonHybridPubKeys(t *testing.T) {
	const chainID = "fluentum-testnet-1"
	h1 := makeHybridVal(t, 100)
	h2 := makeHybridVal(t, 100)
	edPriv := cmted25519.GenPrivKey()
	edVal := testVal{
		priv:  edPriv,
		val:   cmttypes.NewValidator(edPriv.PubKey(), 100),
		power: 100,
	}

	valSet, commit := makeCommit(t, chainID, 300, []testVal{h1, h2, edVal}, nil)

	// Also test nil PubKey on one validator.
	h3 := makeHybridVal(t, 100)
	valSetNil, commitNil := makeCommit(t, chainID, 301, []testVal{h1, h2, h3}, nil)
	valSetNil.Validators[0].PubKey = nil

	logger := &captureLogger{}
	v := NewVerifier(true, logger, NewMetrics())

	rEd := v.VerifyCommit(chainID, valSet, commit)
	if rEd.Passed || rEd.NonHybridPubKeys != 1 || rEd.SigsPassed != 2 {
		t.Fatalf("expected non-hybrid ed25519 pubkey to be flagged: %+v", rEd)
	}

	rNil := v.VerifyCommit(chainID, valSetNil, commitNil)
	if rNil.Passed || rNil.NonHybridPubKeys != 1 {
		t.Fatalf("expected nil pubkey to be flagged: %+v", rNil)
	}

	stats := v.Metrics().Snapshot()
	if stats.NonHybridPubKeys != 2 || stats.BlocksFailed != 2 {
		t.Fatalf("unexpected non-hybrid metrics: %+v", stats)
	}
}

func TestShadowVerifierAbsentSigsAndFeatureFlag(t *testing.T) {
	const chainID = "fluentum-testnet-1"
	vals := []testVal{
		makeHybridVal(t, 100),
		makeHybridVal(t, 100),
		makeHybridVal(t, 100),
		makeHybridVal(t, 100),
	}
	// 1 absent, 3 valid hybrid (>2/3 voting power) -> passes.
	valSet, commit := makeCommit(t, chainID, 400, vals, map[int]bool{3: true})

	v := NewVerifier(false, &captureLogger{}, NewMetrics())
	disabledRes := v.VerifyCommit(chainID, valSet, commit)
	if disabledRes.Checked || v.Metrics().Snapshot().BlocksChecked != 0 {
		t.Fatalf("disabled verifier must be a no-op: %+v", disabledRes)
	}

	v.SetEnabled(true)
	res := v.VerifyCommit(chainID, valSet, commit)
	if !res.Passed || res.AbsentSigs != 1 || res.SigsPassed != 3 {
		t.Fatalf("expected 3/4 with 1 absent to pass: %+v", res)
	}
}

func TestShadowVerifierValidPureMLDSA65Commit(t *testing.T) {
	const chainID = "fluentum-testnet-1"
	vals := []testVal{
		makePureVal(t, 100),
		makePureVal(t, 100),
		makePureVal(t, 100),
		makePureVal(t, 100),
	}
	valSet, commit := makeCommit(t, chainID, 500, vals, nil)

	logger := &captureLogger{}
	v := NewVerifier(true, logger, NewMetrics())
	res := v.VerifyCommit(chainID, valSet, commit)

	if !res.Checked || !res.Passed || !res.HasPQSupermajority {
		t.Fatalf("expected valid pure_ml_dsa_65 commit to pass shadow check: %+v", res)
	}
	if res.SigsPassed != 4 || res.SigsFailed != 0 || res.NonHybridPubKeys != 0 {
		t.Fatalf("unexpected pure sig counts: %+v", res)
	}
	if len(logger.errors) != 0 {
		t.Fatalf("expected zero error logs for pure_ml_dsa_65 validators, got %v", logger.errors)
	}
}

func TestShadowVerifierMixedHybridAndPureCommit(t *testing.T) {
	const chainID = "fluentum-testnet-1"
	vals := []testVal{
		makeHybridVal(t, 100),
		makePureVal(t, 100),
		makeHybridVal(t, 100),
		makePureVal(t, 100),
	}
	valSet, commit := makeCommit(t, chainID, 501, vals, nil)

	v := NewVerifier(true, &captureLogger{}, NewMetrics())
	res := v.VerifyCommit(chainID, valSet, commit)
	if !res.Passed || res.SigsPassed != 4 || res.NonHybridPubKeys != 0 {
		t.Fatalf("expected mixed hybrid and pure_ml_dsa_65 commit to pass: %+v", res)
	}
}

func TestShadowVerifierPureMLDSA65UsesScheme2Context(t *testing.T) {
	priv, err := cometkey.GeneratePure(nil)
	if err != nil {
		t.Fatal(err)
	}
	msg := []byte("scheme-2 shadow vote")
	sig, err := priv.Sign(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyPureMLDSA65(priv.PubKey().Bytes(), msg, sig); err != nil {
		t.Fatalf("scheme-2 signature rejected: %v", err)
	}

	var pk mldsa65.PublicKey
	if err := pk.UnmarshalBinary(priv.PubKey().Bytes()[purepq.HeaderSize:]); err != nil {
		t.Fatal(err)
	}
	mlSig := sig[purepq.HeaderSize:]
	if !mldsa65.Verify(&pk, msg, []byte(purepq.Context), mlSig) {
		t.Fatal("scheme-2 signature failed under fluentum/pq/2")
	}
	if mldsa65.Verify(&pk, msg, []byte("fluentum/hybrid/1"), mlSig) {
		t.Fatal("scheme-2 signature verified under the hybrid ML-DSA-65 context")
	}

	hybridPriv, err := cometkey.Generate(nil)
	if err != nil {
		t.Fatal(err)
	}
	hybridSig, err := hybridPriv.Sign(msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyPureMLDSA65(priv.PubKey().Bytes(), msg, hybridSig); err == nil {
		t.Fatal("hybrid signature accepted as pure_ml_dsa_65")
	}
}

func TestShadowVerifierDetectsTamperedPureMLDSA65WithoutHalting(t *testing.T) {
	const chainID = "fluentum-testnet-1"
	vals := []testVal{
		makePureVal(t, 100),
		makePureVal(t, 100),
		makePureVal(t, 100),
		makePureVal(t, 100),
	}
	valSet, commit := makeCommit(t, chainID, 502, vals, nil)
	commit.Signatures[1].Signature[purepq.HeaderSize+10] ^= 0x5a

	logger := &captureLogger{}
	v := NewVerifier(true, logger, NewMetrics())
	res := v.VerifyCommit(chainID, valSet, commit)
	if res.Passed {
		t.Fatalf("expected tampered pure_ml_dsa_65 commit to fail shadow check")
	}
	if res.SigsPassed != 3 || res.SigsFailed != 1 || res.NonHybridPubKeys != 0 {
		t.Fatalf("unexpected tampered pure counts: %+v", res)
	}
	if len(logger.errors) == 0 || !strings.Contains(logger.errors[0], "ML-DSA-65 signature mismatch") {
		t.Fatalf("expected structured ML-DSA-65 mismatch alert log, got %v", logger.errors)
	}
}
