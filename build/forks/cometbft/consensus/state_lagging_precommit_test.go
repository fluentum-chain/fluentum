package consensus

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/cometbft/cometbft/abci/example/kvstore"
	cstypes "github.com/cometbft/cometbft/consensus/types"
	"github.com/cometbft/cometbft/internal/test"
	"github.com/cometbft/cometbft/privval"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cometbft/cometbft/types"
)

// Remote validators on the private testnet precommit nil on about 10% of
// round-0 blocks. Each miss has the same shape: the node already holds the
// proposal block, fewer than +2/3 prevotes have arrived, and +2/3 precommits
// for that block then arrive. The seed has already advanced a height, and
// pickVoteToSend relays only LastCommit to a peer one height behind, so the
// missing prevotes never show up. addVote calls enterPrecommit before
// enterCommit, and enterPrecommit used to sign nil. The tests below build
// that pattern. The precommit is for the block, and a real FilePV refuses a
// second, conflicting one.

func TestEnterPrecommitSignsBlockFromPrecommitMajorityWithoutPolka(t *testing.T) {
	cs, vss, block, parts := newLaggingPrecommitFixture(t)
	pv := installFilePV(t, cs)
	blockID := types.BlockID{Hash: block.Hash(), PartSetHeader: parts.Header()}

	_, hasPolka := cs.Votes.Prevotes(cs.Round).TwoThirdsMajority()
	require.False(t, hasPolka, "no prevote polka yet; this is the nil-precommit pattern")
	addPrecommits(t, cs, vss[1:], blockID)

	cs.mtx.Lock()
	cs.ProposalBlock = block
	cs.ProposalBlockParts = parts
	cs.enterPrecommit(cs.Height, cs.Round)
	// A second entry is past RoundStepPrecommit and must not sign again.
	cs.enterPrecommit(cs.Height, cs.Round)
	cs.mtx.Unlock()

	require.Len(t, cs.internalMsgQueue, 1)
	vote := takeQueuedVote(t, cs)
	require.Equal(t, cmtproto.PrecommitType, vote.Type)
	require.True(t, bytes.Equal(vote.BlockID.Hash, block.Hash()))
	require.Equal(t, cs.Round, vote.Round)
	require.True(t, cs.LockedBlock.HashesTo(block.Hash()))
	require.Equal(t, cs.Round, cs.LockedRound)

	require.Equal(t, cs.Height, pv.LastSignState.Height)
	require.Equal(t, cs.Round, pv.LastSignState.Round)
	require.Equal(t, int8(3), pv.LastSignState.Step) // privval stepPrecommit

	// Crash recovery reuses the signature for the same canonical vote.
	again := vote.ToProto()
	signature := append([]byte(nil), again.Signature...)
	again.Signature = nil
	require.NoError(t, pv.SignVote(test.DefaultTestChainID, again))
	require.Equal(t, signature, []byte(again.Signature))

	requireConflictingPrecommitRejected(t, pv, vote)
}

func TestEnterPrecommitRelocksOnPrecommitMajorityForLockedBlock(t *testing.T) {
	cs, vss, block, parts := newLaggingPrecommitFixture(t)
	blockID := types.BlockID{Hash: block.Hash(), PartSetHeader: parts.Header()}
	addPrecommits(t, cs, vss[1:], blockID)

	cs.mtx.Lock()
	cs.ProposalBlock = nil
	cs.ProposalBlockParts = nil
	cs.LockedBlock = block
	cs.LockedBlockParts = parts
	cs.LockedRound = 0
	cs.enterPrecommit(cs.Height, cs.Round)
	cs.mtx.Unlock()

	vote := takeQueuedVote(t, cs)
	require.True(t, bytes.Equal(vote.BlockID.Hash, block.Hash()))
	require.Equal(t, cs.Round, cs.LockedRound)
	require.True(t, cs.LockedBlock.HashesTo(block.Hash()))
}

func TestEnterPrecommitDoesNotUnlockForADifferentPrecommitMajority(t *testing.T) {
	cs, vss, block, parts := newLaggingPrecommitFixture(t)
	blockID := types.BlockID{Hash: block.Hash(), PartSetHeader: parts.Header()}
	addPrecommits(t, cs, vss[1:], blockID)

	// ValidatorsHash is empty, so Hash() is nil. That cannot match the
	// committed block, and the old lock must stay where it is.
	locked := &types.Block{Header: types.Header{Height: block.Height + 1}}
	cs.mtx.Lock()
	cs.ProposalBlock = block
	cs.ProposalBlockParts = parts
	cs.LockedBlock = locked
	cs.LockedRound = 0
	cs.enterPrecommit(cs.Height, cs.Round)
	cs.mtx.Unlock()

	vote := takeQueuedVote(t, cs)
	require.Nil(t, vote.BlockID.Hash)
	require.Same(t, locked, cs.LockedBlock)
	require.Equal(t, int32(0), cs.LockedRound)
}

func TestEnterPrecommitNilWhenPrecommitMajorityBlockIsMissing(t *testing.T) {
	cs, vss, block, parts := newLaggingPrecommitFixture(t)
	blockID := types.BlockID{Hash: block.Hash(), PartSetHeader: parts.Header()}
	addPrecommits(t, cs, vss[1:], blockID)

	cs.mtx.Lock()
	require.Nil(t, cs.ProposalBlock)
	cs.enterPrecommit(cs.Height, cs.Round)
	cs.mtx.Unlock()

	vote := takeQueuedVote(t, cs)
	require.Nil(t, vote.BlockID.Hash)
	require.Nil(t, cs.LockedBlock)
	require.Equal(t, int32(-1), cs.LockedRound)
}

func TestEnterPrecommitNilMajorityDoesNotBorrowTheProposalBlock(t *testing.T) {
	cs, vss, block, parts := newLaggingPrecommitFixture(t)
	addPrecommits(t, cs, vss[1:], types.BlockID{})

	cs.mtx.Lock()
	cs.ProposalBlock = block
	cs.ProposalBlockParts = parts
	cs.enterPrecommit(cs.Height, cs.Round)
	cs.mtx.Unlock()

	vote := takeQueuedVote(t, cs)
	require.Nil(t, vote.BlockID.Hash)
	require.Nil(t, cs.LockedBlock)
}

// The node proposes, prevotes, and sees one other prevote. That is not a
// polka (2*10 < 27). +2/3 precommits for the same block then arrive, which is
// what the seed relays after it has moved on. The node's precommit is for the
// block and is added to LastCommit while the height is still open.
func TestLaggingValidatorPrecommitCountedWithoutPrevotePolka(t *testing.T) {
	cs, vss := randState(4)
	pv := installFilePV(t, cs)
	keepHeightOpen(cs)
	height, round := cs.Height, cs.Round

	newRoundCh := subscribe(cs.eventBus, types.EventQueryNewRound)
	proposalCh := subscribe(cs.eventBus, types.EventQueryCompleteProposal)
	blockCh := subscribe(cs.eventBus, types.EventQueryNewBlockHeader)
	pubKey, err := pv.GetPubKey()
	require.NoError(t, err)
	addr := pubKey.Address()
	voteCh := subscribeToVoter(cs, addr)

	startTestRound(cs, height, round)
	t.Cleanup(func() { cs.Stop() })

	ensureNewRound(newRoundCh, height, round)
	proposer := cs.GetRoundState().Validators.GetProposer().Address
	require.True(t, bytes.Equal(proposer, addr), "round 0 proposer should be this validator")

	blockID := ensureNewProposal(proposalCh, height, round)
	ensurePrevoteMatch(t, voteCh, height, round, blockID.Hash)

	// One of the four team prevotes. Still short of a polka.
	signAddVotes(cs, cmtproto.PrevoteType, blockID.Hash, blockID.PartSetHeader, false, vss[1])
	require.Eventually(t, func() bool {
		prevotes := cs.GetRoundState().Votes.Prevotes(round)
		if prevotes.GetByAddress(addr) == nil || prevotes.GetByIndex(vss[1].Index) == nil {
			return false
		}
		_, ok := prevotes.TwoThirdsMajority()
		return !ok && !prevotes.HasTwoThirdsAny()
	}, time.Second, 5*time.Millisecond)

	// The fast majority's precommits. Before the fix this signed nil.
	signAddVotes(cs, cmtproto.PrecommitType, blockID.Hash, blockID.PartSetHeader, true, vss[1], vss[2], vss[3])

	ensurePrecommitMatch(t, voteCh, height, round, blockID.Hash)
	ensureNewBlockHeader(blockCh, height, blockID.Hash)

	rs := cs.GetRoundState()
	require.Equal(t, height+1, rs.Height)
	require.Equal(t, cstypes.RoundStepNewHeight, rs.Step)
	own := rs.LastCommit.GetByAddress(addr)
	require.NotNil(t, own)
	require.True(t, bytes.Equal(own.BlockID.Hash, blockID.Hash))
	require.Equal(t, int8(3), pv.LastSignState.Step)

	requireConflictingPrecommitRejected(t, pv, own)
}

// +2/3 precommits for a block this node does not hold still produce a nil
// precommit, and the privval will not later upgrade that nil into the block.
func TestLaggingValidatorNilPrecommitWhenBlockIsMissing(t *testing.T) {
	cs, vss := randState(4)
	pv := installFilePV(t, cs)
	keepHeightOpen(cs)
	// Give the propose timeout no chance to prevote before the precommits.
	cs.config.TimeoutPropose = 30 * time.Second
	height := cs.Height
	round := int32(1)
	incrementRound(vss[1:]...)

	newRoundCh := subscribe(cs.eventBus, types.EventQueryNewRound)
	pubKey, err := pv.GetPubKey()
	require.NoError(t, err)
	addr := pubKey.Address()
	voteCh := subscribeToVoter(cs, addr)

	startTestRound(cs, height, round)
	t.Cleanup(func() { cs.Stop() })
	ensureNewRound(newRoundCh, height, round)

	proposer := cs.GetRoundState().Validators.GetProposer().Address
	require.False(t, bytes.Equal(proposer, addr), "this validator must not hold a proposal yet")

	_, block := decideProposal(t.Context(), t, cs, vss[1], height, round)
	parts, err := block.MakePartSet(types.BlockPartSizeBytes)
	require.NoError(t, err)
	require.Nil(t, cs.GetRoundState().ProposalBlock)

	signAddVotes(cs, cmtproto.PrecommitType, block.Hash(), parts.Header(), true, vss[1], vss[2], vss[3])
	ensurePrecommitMatch(t, voteCh, height, round, nil)

	rs := cs.GetRoundState()
	require.Equal(t, height, rs.Height)
	require.Equal(t, cstypes.RoundStepCommit, rs.Step)
	require.Nil(t, rs.LockedBlock)
	require.Equal(t, int8(3), pv.LastSignState.Step)

	upgradeID := types.BlockID{Hash: block.Hash(), PartSetHeader: parts.Header()}
	upgrade := &cmtproto.Vote{
		Type:      cmtproto.PrecommitType,
		Height:    height,
		Round:     round,
		BlockID:   upgradeID.ToProto(),
		Timestamp: rs.StartTime,
	}
	err = pv.SignVote(test.DefaultTestChainID, upgrade)
	require.Error(t, err)
	require.Contains(t, err.Error(), "conflicting data")
}

// Locked on A, then a later round has +2/3 precommits for B and no prevote
// polka. The node commits B with everyone else, but its own precommit stays
// nil and the lock is not moved by the inferred polka.
func TestLaggingValidatorKeepsLockAgainstOtherPrecommitMajority(t *testing.T) {
	cs, vss := randState(4)
	installFilePV(t, cs)
	keepHeightOpen(cs)
	vs2, vs3, vs4 := vss[1], vss[2], vss[3]
	height, round := cs.Height, cs.Round

	proposalCh := subscribe(cs.eventBus, types.EventQueryCompleteProposal)
	timeoutWaitCh := subscribe(cs.eventBus, types.EventQueryTimeoutWait)
	newRoundCh := subscribe(cs.eventBus, types.EventQueryNewRound)
	blockCh := subscribe(cs.eventBus, types.EventQueryNewBlockHeader)
	pubKey, err := cs.privValidator.GetPubKey()
	require.NoError(t, err)
	addr := pubKey.Address()
	voteCh := subscribeToVoter(cs, addr)

	startTestRound(cs, height, round)
	t.Cleanup(func() { cs.Stop() })
	ensureNewRound(newRoundCh, height, round)

	blockID := ensureNewProposal(proposalCh, height, round)
	ensurePrevote(voteCh, height, round)
	signAddVotes(cs, cmtproto.PrevoteType, blockID.Hash, blockID.PartSetHeader, false, vs2, vs3, vs4)
	ensurePrecommit(voteCh, height, round)
	validatePrecommit(t, cs, round, round, vss[0], blockID.Hash, blockID.Hash)

	// Not enough precommits to commit A. +2/3 of any precommit moves the round on.
	signAddVotes(cs, cmtproto.PrecommitType, nil, types.PartSetHeader{}, true, vs2, vs3)

	cs2 := newState(cs.state, vs2, kvstore.NewInMemoryApplication())
	prop, propBlock := decideProposal(t.Context(), t, cs2, vs2, vs2.Height, vs2.Round+1)
	propParts, err := propBlock.MakePartSet(types.BlockPartSizeBytes)
	require.NoError(t, err)
	require.False(t, bytes.Equal(propBlock.Hash(), blockID.Hash))

	ensureNewTimeout(timeoutWaitCh, height, round, cs.config.Precommit(round).Nanoseconds())
	incrementRound(vs2, vs3, vs4)
	round++
	ensureNewRound(newRoundCh, height, round)

	require.NoError(t, cs.SetProposalAndBlock(prop, propBlock, propParts, "peer"))
	ensureNewProposal(proposalCh, height, round)
	ensurePrevoteMatch(t, voteCh, height, round, blockID.Hash)

	// No prevote polka for B. +2/3 precommits for B must not make us sign B.
	signAddVotes(cs, cmtproto.PrecommitType, propBlock.Hash(), propParts.Header(), true, vs2, vs3, vs4)
	ensurePrecommitMatch(t, voteCh, height, round, nil)
	ensureNewBlockHeader(blockCh, height, propBlock.Hash())

	rs := cs.GetRoundState()
	require.Equal(t, height+1, rs.Height)
	own := rs.LastCommit.GetByAddress(addr)
	require.NotNil(t, own)
	require.Nil(t, own.BlockID.Hash)
}

func newLaggingPrecommitFixture(t *testing.T) (*State, []*validatorStub, *types.Block, *types.PartSet) {
	t.Helper()
	cs, vss := randState(4)
	cs.mtx.Lock()
	block, err := cs.createProposalBlock(t.Context())
	cs.mtx.Unlock()
	require.NoError(t, err)
	parts, err := block.MakePartSet(types.BlockPartSizeBytes)
	require.NoError(t, err)
	require.NotNil(t, block.Hash())
	return cs, vss, block, parts
}

func addPrecommits(t *testing.T, cs *State, vss []*validatorStub, blockID types.BlockID) {
	t.Helper()
	ext := cs.state.ConsensusParams.ABCI.VoteExtensionsEnabled(cs.Height)
	for _, vs := range vss {
		vote := signVote(vs, cmtproto.PrecommitType, blockID.Hash, blockID.PartSetHeader, ext)
		added, err := cs.Votes.AddVote(vote, "peer", ext)
		require.NoError(t, err)
		require.True(t, added, "precommit from validator %d was not added", vs.Index)
	}
	got, ok := cs.Votes.Precommits(cs.Round).TwoThirdsMajority()
	require.True(t, ok)
	require.True(t, bytes.Equal(got.Hash, blockID.Hash))
}

func installFilePV(t *testing.T, cs *State) *privval.FilePV {
	t.Helper()
	mock, ok := cs.privValidator.(types.MockPV)
	require.True(t, ok)
	dir := t.TempDir()
	pv := privval.NewFilePV(
		mock.PrivKey,
		filepath.Join(dir, "priv_validator_key.json"),
		filepath.Join(dir, "priv_validator_state.json"),
	)
	cs.SetPrivValidator(pv)
	return pv
}

func keepHeightOpen(cs *State) {
	// Stay in NewHeight long enough to observe LastCommit, and don't skip it.
	cs.config.TimeoutPropose = time.Second
	cs.config.TimeoutCommit = time.Second
	cs.config.SkipTimeoutCommit = false
}

func takeQueuedVote(t *testing.T, cs *State) *types.Vote {
	t.Helper()
	select {
	case mi := <-cs.internalMsgQueue:
		msg, ok := mi.Msg.(*VoteMessage)
		require.True(t, ok, "expected a vote, got %T", mi.Msg)
		return msg.Vote
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for our precommit")
		return nil
	}
}

func requireConflictingPrecommitRejected(t *testing.T, pv *privval.FilePV, vote *types.Vote) {
	t.Helper()
	conflict := vote.ToProto()
	conflict.BlockID = cmtproto.BlockID{}
	conflict.Extension = nil
	conflict.ExtensionSignature = nil
	conflict.Signature = nil
	err := pv.SignVote(test.DefaultTestChainID, conflict)
	require.Error(t, err)
	require.Contains(t, err.Error(), "conflicting data")
}
