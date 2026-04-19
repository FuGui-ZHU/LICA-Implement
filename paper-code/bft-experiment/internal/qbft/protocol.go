package qbft

import (
	"fmt"
	"sort"
)

func HandleProposal(state *NodeState, self NodeID, proposal ProposalMessage) ([]Message, error) {
	if err := ValidateProposalBasic(state, proposal); err != nil {
		return nil, err
	}
	if err := ValidateProposalLock(state, proposal); err != nil {
		return nil, err
	}

	accepted := proposal
	roundState := state.RoundState(proposal.Round)
	roundState.Proposal = &accepted
	state.AcceptedProposal = roundState.Proposal

	prepare := PrepareMessage{
		From:   self,
		Height: proposal.Height,
		Round:  proposal.Round,
		Value:  proposal.Value,
	}

	return []Message{prepare}, nil
}

func HandlePrepare(state *NodeState, self NodeID, prepare PrepareMessage) ([]Message, error) {
	if !IsValidator(state.Validators, prepare.From) {
		return nil, fmt.Errorf("prepare sender %d is not a validator", prepare.From)
	}
	if prepare.Height != state.Height {
		return nil, fmt.Errorf("prepare height %d does not match state height %d", prepare.Height, state.Height)
	}
	if prepare.Round != state.Round {
		return nil, fmt.Errorf("prepare round %d does not match state round %d", prepare.Round, state.Round)
	}

	roundState := state.RoundState(prepare.Round)
	if roundState.Proposal == nil {
		return nil, fmt.Errorf("prepare for height %d round %d has no accepted proposal", prepare.Height, prepare.Round)
	}

	if existing, ok := roundState.Prepares[prepare.From]; ok {
		if existing == prepare {
			return nil, nil
		}
		state.RecordEquivocation(prepare.Round, prepare.From, MsgPrepare)
		return nil, nil
	}
	if roundState.Proposal.Value != prepare.Value {
		return nil, fmt.Errorf("prepare value %q does not match accepted proposal value %q", prepare.Value, roundState.Proposal.Value)
	}

	roundState.Prepares[prepare.From] = prepare
	if len(roundState.Prepares) < Quorum(len(state.Validators)) {
		return nil, nil
	}

	state.PreparedRound = prepare.Round
	state.PreparedValue = prepare.Value
	state.LockedRound = prepare.Round
	state.LockedValue = prepare.Value

	if state.HasSentCommit(prepare.Height, prepare.Round, prepare.Value) {
		return nil, nil
	}

	commit := CommitMessage{
		From:   self,
		Height: prepare.Height,
		Round:  prepare.Round,
		Value:  prepare.Value,
	}
	state.MarkCommitSent(prepare.Height, prepare.Round, prepare.Value)
	return []Message{commit}, nil
}

func HandleCommit(state *NodeState, self NodeID, commit CommitMessage) ([]Message, error) {
	if commit.Height < state.Height {
		return handleDecidedOldHeightCommit(state, self, commit)
	}
	if !IsValidator(state.Validators, commit.From) {
		return nil, fmt.Errorf("commit sender %d is not a validator", commit.From)
	}
	if commit.Height != state.Height {
		return nil, fmt.Errorf("commit height %d does not match state height %d", commit.Height, state.Height)
	}
	if commit.Round != state.Round {
		return nil, fmt.Errorf("commit round %d does not match state round %d", commit.Round, state.Round)
	}

	roundState := state.RoundState(commit.Round)
	if roundState.Proposal == nil {
		return nil, fmt.Errorf("commit for height %d round %d has no accepted proposal", commit.Height, commit.Round)
	}
	if existing, ok := roundState.Commits[commit.From]; ok {
		if existing == commit {
			return nil, nil
		}
		state.RecordEquivocation(commit.Round, commit.From, MsgCommit)
		return nil, nil
	}
	if roundState.Proposal.Value != commit.Value {
		return nil, fmt.Errorf("commit value %q does not match accepted proposal value %q", commit.Value, roundState.Proposal.Value)
	}

	roundState.Commits[commit.From] = commit
	if len(roundState.Commits) < Quorum(len(state.Validators)) {
		return nil, nil
	}

	state.Decided = true
	state.DecidedValue = commit.Value
	state.DecideCertificate = buildCommitCertificate(*roundState.Proposal, roundState.Commits)
	state.LastDecidedPreparedCertificate = nil
	if len(roundState.Prepares) >= Quorum(len(state.Validators)) {
		state.LastDecidedPreparedCertificate = buildPreparedCertificate(*roundState.Proposal, roundState.Prepares)
	}
	state.LastDecidedHeight = commit.Height
	state.AdvanceToNextHeight()
	return nil, nil
}

func HandleTimeout(state *NodeState, self NodeID, round Round) ([]Message, error) {
	if round != state.Round {
		return nil, fmt.Errorf("timeout round %d does not match state round %d", round, state.Round)
	}

	state.Round++
	state.CurrentRoundTimer = RoundTimerState{Round: state.Round, Active: true}

	roundChange := RoundChangeMessage{
		From:   self,
		Height: state.Height,
		Round:  state.Round,
	}
	if state.PreparedRound > 0 {
		roundChange.PreparedRound = state.PreparedRound
		roundChange.PreparedValue = state.PreparedValue
		roundChange.PreparedCertificate = buildPreparedCertificateFromState(state, state.PreparedRound)
	}
	state.RecordRoundChange(state.Height, roundChange)
	return []Message{roundChange}, nil
}

func HandleRoundChange(state *NodeState, self NodeID, roundChange RoundChangeMessage) ([]Message, error) {
	if roundChange.Height < state.Height {
		return handleDecidedOldHeightRoundChange(state, self, roundChange)
	}
	if roundChange.Height != state.Height {
		return nil, fmt.Errorf("round-change height %d does not match state height %d", roundChange.Height, state.Height)
	}
	if err := ValidateRoundChange(state.Validators, roundChange); err != nil {
		return nil, err
	}
	if existing, ok := state.RoundState(roundChange.Round).RoundChanges[roundChange.From]; ok && roundChangeMessagesEqual(existing, roundChange) {
		return nil, nil
	}
	if highest := state.HighestRoundChange(roundChange.Height, roundChange.From); highest != 0 {
		if roundChange.Round <= highest {
			return nil, fmt.Errorf("round-change round %d is not greater than previous round %d for sender %d at height %d", roundChange.Round, highest, roundChange.From, roundChange.Height)
		}
	}

	state.RecordRoundChange(roundChange.Height, roundChange)
	return nil, nil
}

func handleDecidedOldHeightCommit(state *NodeState, self NodeID, commit CommitMessage) ([]Message, error) {
	if commit.Height != state.LastDecidedHeight {
		return nil, nil
	}
	if state.DecideCertificate == nil {
		return nil, nil
	}
	if !IsValidator(state.Validators, commit.From) {
		return nil, nil
	}
	if commit.Round != state.DecideCertificate.Proposal.Round || commit.Value != state.DecideCertificate.Proposal.Value {
		return nil, nil
	}
	if state.HasPostDecisionCommitRebroadcast(commit.Height) || state.PostDecisionRoundChangeHelpCount(commit.Height) > 0 {
		return nil, nil
	}

	state.MarkPostDecisionCommitRebroadcast(commit.Height)
	return []Message{CommitMessage{
		From:   self,
		Height: commit.Height,
		Round:  commit.Round,
		Value:  commit.Value,
	}}, nil
}

func handleDecidedOldHeightRoundChange(state *NodeState, self NodeID, roundChange RoundChangeMessage) ([]Message, error) {
	if roundChange.Height != state.LastDecidedHeight {
		return nil, nil
	}
	if state.DecideCertificate == nil {
		return nil, nil
	}
	if !IsValidator(state.Validators, roundChange.From) {
		return nil, nil
	}
	if roundChange.Round <= state.DecideCertificate.Proposal.Round {
		return nil, nil
	}
	if state.PostDecisionRoundChangeHelpCount(roundChange.Height) > 0 || state.HasPostDecisionCommitRebroadcast(roundChange.Height) {
		return nil, nil
	}

	response := RoundChangeMessage{
		From:   self,
		Height: roundChange.Height,
		Round:  roundChange.Round,
	}
	if state.LastDecidedPreparedCertificate != nil {
		response.PreparedRound = state.LastDecidedPreparedCertificate.Proposal.Round
		response.PreparedValue = state.LastDecidedPreparedCertificate.Proposal.Value
		response.PreparedCertificate = state.LastDecidedPreparedCertificate
	}

	state.MarkPostDecisionRoundChangeHelp(roundChange.Height)
	return []Message{response}, nil
}

func buildPreparedCertificate(proposal ProposalMessage, prepares map[NodeID]PrepareMessage) *PreparedCertificate {
	prepareList := make([]PrepareMessage, 0, len(prepares))
	ids := make([]int, 0, len(prepares))
	for id := range prepares {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	for _, id := range ids {
		prepareList = append(prepareList, prepares[NodeID(id)])
	}
	return &PreparedCertificate{Proposal: proposal, Prepares: prepareList}
}

func buildPreparedCertificateFromState(state *NodeState, round Round) *PreparedCertificate {
	roundState := state.RoundState(round)
	if roundState.Proposal == nil {
		return nil
	}
	if len(roundState.Prepares) < Quorum(len(state.Validators)) {
		return nil
	}
	return buildPreparedCertificate(*roundState.Proposal, roundState.Prepares)
}

func buildCommitCertificate(proposal ProposalMessage, commits map[NodeID]CommitMessage) *CommitCertificate {
	commitList := make([]CommitMessage, 0, len(commits))
	ids := make([]int, 0, len(commits))
	for id := range commits {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	for _, id := range ids {
		commitList = append(commitList, commits[NodeID(id)])
	}
	return &CommitCertificate{Proposal: proposal, Commits: commitList}
}

func roundChangeMessagesEqual(a, b RoundChangeMessage) bool {
	if a.From != b.From || a.Height != b.Height || a.Round != b.Round || a.PreparedRound != b.PreparedRound || a.PreparedValue != b.PreparedValue {
		return false
	}
	return preparedCertificatesEqual(a.PreparedCertificate, b.PreparedCertificate)
}

func preparedCertificatesEqual(a, b *PreparedCertificate) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Proposal != b.Proposal {
		return false
	}
	if len(a.Prepares) != len(b.Prepares) {
		return false
	}
	left := append([]PrepareMessage(nil), a.Prepares...)
	right := append([]PrepareMessage(nil), b.Prepares...)
	sort.Slice(left, func(i, j int) bool { return left[i].From < left[j].From })
	sort.Slice(right, func(i, j int) bool { return right[i].From < right[j].From })
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
