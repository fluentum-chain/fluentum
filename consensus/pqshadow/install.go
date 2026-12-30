package pqshadow

import (
	"github.com/cometbft/cometbft/libs/log"
	cmtstate "github.com/cometbft/cometbft/state"
	cmttypes "github.com/cometbft/cometbft/types"
)

var defaultVerifier = NewVerifier(true, log.NewNopLogger(), DefaultMetrics())

// DefaultVerifier returns the process-wide shadow commit verifier registered
// with CometBFT's state.ShadowVerifyCommit hook.
func DefaultVerifier() *Verifier {
	return defaultVerifier
}

func init() {
	cmtstate.ShadowVerifyCommit = func(chainID string, vals *cmttypes.ValidatorSet, commit *cmttypes.Commit, logger log.Logger) {
		defaultVerifier.VerifyCommitWithLogger(chainID, vals, commit, logger)
	}
}
