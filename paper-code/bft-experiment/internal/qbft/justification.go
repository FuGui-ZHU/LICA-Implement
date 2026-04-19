package qbft

import (
	"fmt"
	"sort"
)

type PreparedCertificate struct {
	Proposal ProposalMessage
	Prepares []PrepareMessage
}

type CommitCertificate struct {
	Proposal ProposalMessage
	Commits  []CommitMessage
}

type RoundChangeCertificate struct {
	RoundChanges []RoundChangeMessage
}

type ProposalJustification struct {
	RoundChanges RoundChangeCertificate
	Prepared     *PreparedCertificate
}

func BuildProposal(state *NodeState, self NodeID) (ProposalMessage, error) {
	proposal := ProposalMessage{
		From:   self,
		Height: state.Height,
		Round:  state.Round,
		Value:  state.InputValue,
	}
	if state.Round == 1 {
		return proposal, nil
	}

	roundChanges := state.RoundState(state.Round).RoundChanges
	if len(roundChanges) < Quorum(len(state.Validators)) {
		return ProposalMessage{}, fmt.Errorf("round-change quorum for height %d round %d has %d messages, need %d", state.Height, state.Round, len(roundChanges), Quorum(len(state.Validators)))
	}

	certificate := buildRoundChangeCertificate(roundChanges)
	selected, hasPrepared, err := highestPreparedFromRoundChangeCertificate(state.Validators, certificate)
	if err != nil {
		return ProposalMessage{}, err
	}
	proposal.Justification = &ProposalJustification{RoundChanges: *certificate}
	if hasPrepared {
		proposal.Value = selected.Proposal.Value
		proposal.Justification.Prepared = selected
	}
	return proposal, nil
}

func buildRoundChangeCertificate(roundChanges map[NodeID]RoundChangeMessage) *RoundChangeCertificate {
	messages := make([]RoundChangeMessage, 0, len(roundChanges))
	ids := make([]int, 0, len(roundChanges))
	for id := range roundChanges {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	for _, id := range ids {
		messages = append(messages, roundChanges[NodeID(id)])
	}
	return &RoundChangeCertificate{RoundChanges: messages}
}

func highestPreparedFromRoundChangeCertificate(validators []NodeID, certificate *RoundChangeCertificate) (*PreparedCertificate, bool, error) {
	if err := ValidateRoundChangeCertificate(validators, certificate); err != nil {
		return nil, false, err
	}

	var selected *PreparedCertificate
	var selectedRound Round
	for _, roundChange := range certificate.RoundChanges {
		if roundChange.PreparedRound == 0 {
			continue
		}
		if selected == nil || roundChange.PreparedRound > selectedRound {
			selected = roundChange.PreparedCertificate
			selectedRound = roundChange.PreparedRound
		}
	}
	if selected == nil {
		return nil, false, nil
	}
	return selected, true, nil
}
