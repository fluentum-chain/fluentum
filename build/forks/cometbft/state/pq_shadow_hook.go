package state

import (
	"github.com/cometbft/cometbft/libs/log"
	"github.com/cometbft/cometbft/types"
)

// ShadowVerifyCommit, when set and enabled via ConsensusConfig.PQShadowVerify,
// runs an off-consensus-path post-quantum shadow check on each committed
// block's LastCommit. It never returns an error or alters consensus.
var ShadowVerifyCommit func(chainID string, vals *types.ValidatorSet, commit *types.Commit, logger log.Logger)
