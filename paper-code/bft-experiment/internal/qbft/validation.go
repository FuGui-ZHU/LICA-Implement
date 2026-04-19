package qbft

import "fmt"

func IsValidator(validators []NodeID, id NodeID) bool {
	for _, validator := range validators {
		if validator == id {
			return true
		}
	}
	return false
}

func ValidateProposalBasic(state *NodeState, proposal ProposalMessage) error {
	if !IsValidator(state.Validators, proposal.From) {
		return fmt.Errorf("proposal sender %d is not a validator", proposal.From)
	}
	if proposal.From != Proposer(state.Validators, proposal.Height, proposal.Round) {
		return fmt.Errorf("proposal sender %d is not proposer for height %d round %d", proposal.From, proposal.Height, proposal.Round)
	}
	if proposal.Height != state.Height {
		return fmt.Errorf("proposal height %d does not match state height %d", proposal.Height, state.Height)
	}
	if proposal.Round != state.Round {
		return fmt.Errorf("proposal round %d does not match state round %d", proposal.Round, state.Round)
	}
	if proposal.Round == 1 && proposal.Justification != nil {
		return fmt.Errorf("round-1 proposal must not include justification")
	}
	if proposal.Round > 1 {
		if err := ValidateProposalJustification(state.Validators, proposal); err != nil {
			return err
		}
	}
	if roundState := state.RoundState(proposal.Round); roundState.Proposal != nil {
		return fmt.Errorf("proposal for height %d round %d already handled", proposal.Height, proposal.Round)
	}
	return nil
}

func ValidateProposalJustification(validators []NodeID, proposal ProposalMessage) error {
	if proposal.Justification == nil {
		return fmt.Errorf("round-%d proposal must include justification", proposal.Round)
	}
	certificate := &proposal.Justification.RoundChanges
	selected, hasPrepared, err := highestPreparedFromRoundChangeCertificate(validators, certificate)
	if err != nil {
		return err
	}
	for _, roundChange := range certificate.RoundChanges {
		if roundChange.Height != proposal.Height {
			return fmt.Errorf("round-change height %d does not match proposal height %d", roundChange.Height, proposal.Height)
		}
		if roundChange.Round != proposal.Round {
			return fmt.Errorf("round-change round %d does not match proposal round %d", roundChange.Round, proposal.Round)
		}
	}
	if !hasPrepared {
		if proposal.Justification.Prepared != nil {
			return fmt.Errorf("proposal justification prepared certificate must be nil when round-change quorum has no prepared evidence")
		}
		return nil
	}
	if proposal.Justification.Prepared == nil {
		return fmt.Errorf("proposal justification prepared certificate required when round-change quorum has prepared evidence")
	}
	if err := ValidatePreparedCertificate(validators, proposal.Justification.Prepared); err != nil {
		return err
	}
	if !preparedCertificatesEqual(proposal.Justification.Prepared, selected) {
		return fmt.Errorf("proposal justification prepared certificate does not match highest prepared evidence")
	}
	if proposal.Value != selected.Proposal.Value {
		return fmt.Errorf("proposal value %q does not match highest prepared value %q", proposal.Value, selected.Proposal.Value)
	}
	return nil
}

func ValidateProposalLock(state *NodeState, proposal ProposalMessage) error {
	if state.LockedRound == 0 {
		return nil
	}
	if proposal.Value == state.LockedValue {
		return nil
	}
	if proposal.Justification == nil {
		return fmt.Errorf("proposal value %q conflicts with locked value %q without justification", proposal.Value, state.LockedValue)
	}

	selected, hasPrepared, err := highestPreparedFromRoundChangeCertificate(state.Validators, &proposal.Justification.RoundChanges)
	if err != nil {
		return err
	}
	if !hasPrepared {
		return fmt.Errorf("proposal value %q conflicts with locked value %q without higher prepared justification", proposal.Value, state.LockedValue)
	}
	if selected.Proposal.Round < state.LockedRound {
		return fmt.Errorf("proposal value %q conflicts with locked value %q: highest prepared round %d is lower than locked round %d", proposal.Value, state.LockedValue, selected.Proposal.Round, state.LockedRound)
	}
	return nil
}

func ValidatePreparedCertificate(validators []NodeID, certificate *PreparedCertificate) error {
	if certificate == nil {
		return fmt.Errorf("prepared certificate is nil")
	}
	if !IsValidator(validators, certificate.Proposal.From) {
		return fmt.Errorf("prepared certificate proposal sender %d is not a validator", certificate.Proposal.From)
	}
	if certificate.Proposal.From != Proposer(validators, certificate.Proposal.Height, certificate.Proposal.Round) {
		return fmt.Errorf("prepared certificate proposal sender %d is not proposer for height %d round %d", certificate.Proposal.From, certificate.Proposal.Height, certificate.Proposal.Round)
	}
	if len(certificate.Prepares) < Quorum(len(validators)) {
		return fmt.Errorf("prepared certificate has %d prepares, need %d", len(certificate.Prepares), Quorum(len(validators)))
	}

	seen := make(map[NodeID]struct{}, len(certificate.Prepares))
	for _, prepare := range certificate.Prepares {
		if !IsValidator(validators, prepare.From) {
			return fmt.Errorf("prepared certificate prepare sender %d is not a validator", prepare.From)
		}
		if _, ok := seen[prepare.From]; ok {
			return fmt.Errorf("prepared certificate has duplicate sender %d", prepare.From)
		}
		seen[prepare.From] = struct{}{}
		if prepare.Height != certificate.Proposal.Height {
			return fmt.Errorf("prepared certificate prepare height %d does not match proposal height %d", prepare.Height, certificate.Proposal.Height)
		}
		if prepare.Round != certificate.Proposal.Round {
			return fmt.Errorf("prepared certificate prepare round %d does not match proposal round %d", prepare.Round, certificate.Proposal.Round)
		}
		if prepare.Value != certificate.Proposal.Value {
			return fmt.Errorf("prepared certificate prepare value %q does not match proposal value %q", prepare.Value, certificate.Proposal.Value)
		}
	}

	return nil
}

func ValidateRoundChangeCertificate(validators []NodeID, certificate *RoundChangeCertificate) error {
	if certificate == nil {
		return fmt.Errorf("round-change certificate is nil")
	}
	if len(certificate.RoundChanges) < Quorum(len(validators)) {
		return fmt.Errorf("round-change certificate has %d messages, need %d", len(certificate.RoundChanges), Quorum(len(validators)))
	}

	seen := make(map[NodeID]struct{}, len(certificate.RoundChanges))
	var expectedHeight Height
	var expectedRound Round
	for i, roundChange := range certificate.RoundChanges {
		if !IsValidator(validators, roundChange.From) {
			return fmt.Errorf("round-change sender %d is not a validator", roundChange.From)
		}
		if _, ok := seen[roundChange.From]; ok {
			return fmt.Errorf("round-change certificate has duplicate sender %d", roundChange.From)
		}
		seen[roundChange.From] = struct{}{}
		if i == 0 {
			expectedHeight = roundChange.Height
			expectedRound = roundChange.Round
		} else {
			if roundChange.Height != expectedHeight {
				return fmt.Errorf("round-change height %d does not match certificate height %d", roundChange.Height, expectedHeight)
			}
			if roundChange.Round != expectedRound {
				return fmt.Errorf("round-change round %d does not match certificate round %d", roundChange.Round, expectedRound)
			}
		}
		if err := ValidateRoundChange(validators, roundChange); err != nil {
			return err
		}
	}

	return nil
}

func ValidateRoundChange(validators []NodeID, roundChange RoundChangeMessage) error {
	if !IsValidator(validators, roundChange.From) {
		return fmt.Errorf("round-change sender %d is not a validator", roundChange.From)
	}
	if roundChange.Round < 2 {
		return fmt.Errorf("round-change round %d must be at least 2", roundChange.Round)
	}
	if roundChange.PreparedRound == 0 {
		if roundChange.PreparedValue != "" {
			return fmt.Errorf("round-change prepared value must be empty when prepared round is 0")
		}
		if roundChange.PreparedCertificate != nil {
			return fmt.Errorf("round-change prepared certificate must be nil when prepared round is 0")
		}
		return nil
	}
	if roundChange.PreparedValue == "" {
		return fmt.Errorf("round-change prepared value must be set when prepared round is non-zero")
	}
	if roundChange.PreparedRound >= roundChange.Round {
		return fmt.Errorf("round-change prepared round %d must be lower than target round %d", roundChange.PreparedRound, roundChange.Round)
	}
	if roundChange.PreparedCertificate == nil {
		return fmt.Errorf("round-change prepared certificate must be present when prepared round is non-zero")
	}
	if err := ValidatePreparedCertificate(validators, roundChange.PreparedCertificate); err != nil {
		return err
	}
	if roundChange.PreparedCertificate.Proposal.Height != roundChange.Height {
		return fmt.Errorf("prepared certificate height %d does not match round-change height %d", roundChange.PreparedCertificate.Proposal.Height, roundChange.Height)
	}
	if roundChange.PreparedCertificate.Proposal.Round != roundChange.PreparedRound {
		return fmt.Errorf("prepared certificate round %d does not match round-change prepared round %d", roundChange.PreparedCertificate.Proposal.Round, roundChange.PreparedRound)
	}
	if roundChange.PreparedCertificate.Proposal.Value != roundChange.PreparedValue {
		return fmt.Errorf("prepared certificate value %q does not match round-change prepared value %q", roundChange.PreparedCertificate.Proposal.Value, roundChange.PreparedValue)
	}
	return nil
}
