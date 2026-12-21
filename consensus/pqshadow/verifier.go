// Package pqshadow implements the non-consensus-breaking 14-day ML-DSA-65
// shadow commit verifier for Fluentum PQ Step 1.
//
// On every committed block, it independently verifies ONLY the ML-DSA-65 half
// of each hybrid commit signature (ignoring Ed25519), checks whether >2/3 of
// voting power carries a valid PQ signature, and exports metrics and
// structured mismatch alerts. It NEVER rejects a block or halts consensus.
package pqshadow

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cometbft/cometbft/libs/log"
	cmttypes "github.com/cometbft/cometbft/types"

	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

var (
	// ErrNonHybridPubKey means a validator public key is missing or not a
	// Fluentum hybrid Ed25519+ML-DSA-65 key.
	ErrNonHybridPubKey = errors.New("pqshadow: non-hybrid or invalid public key")

	// ErrInvalidHybridSig means a commit signature does not have a valid
	// Fluentum hybrid header/length.
	ErrInvalidHybridSig = errors.New("pqshadow: invalid hybrid signature encoding")

	// ErrMLDSA65VerifyFailed means the ML-DSA-65 component of the hybrid
	// commit signature failed independent verification.
	ErrMLDSA65VerifyFailed = errors.New("pqshadow: ML-DSA-65 signature verification failed")

	// mldsaHybridContext matches crypto/hybrid's ML-DSA-65 signing context.
	mldsaHybridContext = []byte("fluentum/hybrid/1")
)

// Mismatch describes a single discrepancy observed during shadow verification.
type Mismatch struct {
	ValidatorIndex   int
	ValidatorAddress string
	Reason           string
}

// Result is the structured outcome of shadow-verifying one block commit.
type Result struct {
	Checked             bool
	Height              int64
	TotalVotingPower    int64
	VotingPowerNeeded   int64
	PQSignedVotingPower int64
	HasPQSupermajority  bool
	SigsChecked         int
	SigsPassed          int
	SigsFailed          int
	AbsentSigs          int
	NonHybridPubKeys    int
	AddressMismatches   int
	Passed              bool
	Mismatches          []Mismatch
}

// VerifyMLDSA65Half independently verifies ONLY the ML-DSA-65 component of a
// Fluentum hybrid signature. The Ed25519 half is intentionally ignored so this
// check proves pure ML-DSA-65 finality on its own.
func VerifyMLDSA65Half(hybridPubKey, msg, hybridSig []byte) error {
	if err := hybrid.ParsePublicKey(hybridPubKey); err != nil {
		return fmt.Errorf("%w: %v", ErrNonHybridPubKey, err)
	}
	if err := hybrid.ParseSignature(hybridSig); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidHybridSig, err)
	}
	mlPubBytes := hybridPubKey[hybrid.HeaderSize+ed25519.PublicKeySize:]
	mlSigBytes := hybridSig[hybrid.HeaderSize+ed25519.SignatureSize:]

	var pk mldsa65.PublicKey
	if err := pk.UnmarshalBinary(mlPubBytes); err != nil {
		return fmt.Errorf("%w: unmarshal ml-dsa-65 pubkey: %v", ErrNonHybridPubKey, err)
	}
	if !mldsa65.Verify(&pk, msg, mldsaHybridContext, mlSigBytes) {
		return ErrMLDSA65VerifyFailed
	}
	return nil
}

// Verifier inspects committed blocks off the consensus path and records
// pure ML-DSA-65 verification metrics and structured logs.
type Verifier struct {
	enabled atomic.Bool
	metrics *Metrics
	logger  log.Logger
}

// NewVerifier creates a shadow commit verifier. If metrics is nil, standalone
// atomic metrics are allocated. If logger is nil, log.NewNopLogger() is used.
func NewVerifier(enabled bool, logger log.Logger, metrics *Metrics) *Verifier {
	if metrics == nil {
		metrics = NewMetrics()
	}
	if logger == nil {
		logger = log.NewNopLogger()
	}
	v := &Verifier{
		metrics: metrics,
		logger:  logger,
	}
	v.enabled.Store(enabled)
	return v
}

// SetEnabled toggles the feature flag at runtime.
func (v *Verifier) SetEnabled(enabled bool) {
	v.enabled.Store(enabled)
}

// Enabled reports whether shadow verification is currently active.
func (v *Verifier) Enabled() bool {
	return v.enabled.Load()
}

// Metrics returns the verifier's Metrics instance.
func (v *Verifier) Metrics() *Metrics {
	return v.metrics
}

// VerifyCommit verifies the ML-DSA-65 half of every non-absent signature in
// commit against vals. It logs and counts any failure or mismatch and NEVER
// halts consensus or panics.
func (v *Verifier) VerifyCommit(chainID string, vals *cmttypes.ValidatorSet, commit *cmttypes.Commit) (res Result) {
	return v.VerifyCommitWithLogger(chainID, vals, commit, v.logger)
}

// VerifyCommitWithLogger runs VerifyCommit using the provided logger (falling
// back to the verifier's default logger if nil).
func (v *Verifier) VerifyCommitWithLogger(
	chainID string,
	vals *cmttypes.ValidatorSet,
	commit *cmttypes.Commit,
	logger log.Logger,
) (res Result) {
	if logger == nil {
		logger = v.logger
	}
	if !v.Enabled() || commit == nil || commit.Height <= 0 || len(commit.Signatures) == 0 {
		return Result{}
	}

	// Never allow a bug in the shadow verifier to panic or halt consensus.
	defer func() {
		if r := recover(); r != nil {
			res.Checked = true
			res.Passed = false
			res.Mismatches = append(res.Mismatches, Mismatch{
				ValidatorIndex: -1,
				Reason:         fmt.Sprintf("shadow verifier panic recovered: %v", r),
			})
			v.metrics.record(res)
			logger.Error("pq shadow verifier: recovered panic (consensus unaffected)",
				"height", commit.Height,
				"panic", fmt.Sprintf("%v", r),
			)
		}
	}()

	res.Checked = true
	res.Height = commit.Height

	if vals == nil {
		res.Mismatches = append(res.Mismatches, Mismatch{
			ValidatorIndex: -1,
			Reason:         "nil validator set",
		})
		v.metrics.record(res)
		logger.Error("pq shadow verifier: mismatch alert (nil validator set)", "height", commit.Height)
		return res
	}

	res.TotalVotingPower = vals.TotalVotingPower()
	res.VotingPowerNeeded = res.TotalVotingPower * 2 / 3

	if len(vals.Validators) != len(commit.Signatures) {
		res.Mismatches = append(res.Mismatches, Mismatch{
			ValidatorIndex: -1,
			Reason: fmt.Sprintf("validator set size %d != commit signatures %d",
				len(vals.Validators), len(commit.Signatures)),
		})
		v.metrics.record(res)
		logger.Error("pq shadow verifier: mismatch alert (validator/commit size mismatch)",
			"height", commit.Height,
			"validators", len(vals.Validators),
			"commit_sigs", len(commit.Signatures),
		)
		return res
	}

	for idx, commitSig := range commit.Signatures {
		if commitSig.BlockIDFlag == cmttypes.BlockIDFlagAbsent {
			res.AbsentSigs++
			continue
		}

		val := vals.Validators[idx]
		valAddrHex := hex.EncodeToString(val.Address)

		if !bytes.Equal(val.Address, commitSig.ValidatorAddress) {
			res.AddressMismatches++
			reason := fmt.Sprintf("validator address mismatch: expected %X, got %X",
				val.Address, commitSig.ValidatorAddress)
			res.Mismatches = append(res.Mismatches, Mismatch{
				ValidatorIndex:   idx,
				ValidatorAddress: valAddrHex,
				Reason:           reason,
			})
			logger.Error("pq shadow verifier: mismatch alert",
				"height", commit.Height,
				"val_idx", idx,
				"val_addr", valAddrHex,
				"reason", reason,
			)
			continue
		}

		if val.PubKey == nil || val.PubKey.Type() != hybrid.KeyType {
			res.NonHybridPubKeys++
			keyType := "<nil>"
			if val.PubKey != nil {
				keyType = val.PubKey.Type()
			}
			reason := fmt.Sprintf("non-hybrid validator pubkey type %q", keyType)
			res.Mismatches = append(res.Mismatches, Mismatch{
				ValidatorIndex:   idx,
				ValidatorAddress: valAddrHex,
				Reason:           reason,
			})
			logger.Error("pq shadow verifier: non-hybrid pubkey mismatch alert",
				"height", commit.Height,
				"val_idx", idx,
				"val_addr", valAddrHex,
				"pubkey_type", keyType,
			)
			continue
		}

		res.SigsChecked++
		voteSignBytes := commit.VoteSignBytes(chainID, int32(idx))
		if err := VerifyMLDSA65Half(val.PubKey.Bytes(), voteSignBytes, commitSig.Signature); err != nil {
			res.SigsFailed++
			res.Mismatches = append(res.Mismatches, Mismatch{
				ValidatorIndex:   idx,
				ValidatorAddress: valAddrHex,
				Reason:           err.Error(),
			})
			logger.Error("pq shadow verifier: ML-DSA-65 signature mismatch alert",
				"height", commit.Height,
				"val_idx", idx,
				"val_addr", valAddrHex,
				"err", err,
			)
			continue
		}

		res.SigsPassed++
		if commitSig.BlockIDFlag == cmttypes.BlockIDFlagCommit {
			res.PQSignedVotingPower += val.VotingPower
		}
	}

	res.HasPQSupermajority = res.PQSignedVotingPower > res.VotingPowerNeeded
	if !res.HasPQSupermajority {
		res.Mismatches = append(res.Mismatches, Mismatch{
			ValidatorIndex: -1,
			Reason: fmt.Sprintf("insufficient pure ML-DSA-65 voting power: got %d, need > %d (total %d)",
				res.PQSignedVotingPower, res.VotingPowerNeeded, res.TotalVotingPower),
		})
	}

	res.Passed = res.HasPQSupermajority &&
		res.SigsFailed == 0 &&
		res.NonHybridPubKeys == 0 &&
		res.AddressMismatches == 0 &&
		len(res.Mismatches) == 0

	v.metrics.record(res)

	if !res.Passed {
		logger.Error("pq shadow verifier: block failed pure ML-DSA-65 shadow check (consensus unaffected)",
			"height", res.Height,
			"pq_voting_power", res.PQSignedVotingPower,
			"needed_gt", res.VotingPowerNeeded,
			"sigs_passed", res.SigsPassed,
			"sigs_failed", res.SigsFailed,
			"non_hybrid_pubkeys", res.NonHybridPubKeys,
			"mismatches", len(res.Mismatches),
		)
	} else {
		logger.Debug("pq shadow verifier: block passed pure ML-DSA-65 shadow check",
			"height", res.Height,
			"pq_voting_power", res.PQSignedVotingPower,
			"total_voting_power", res.TotalVotingPower,
			"sigs_passed", res.SigsPassed,
			"absent_sigs", res.AbsentSigs,
		)
	}

	return res
}
