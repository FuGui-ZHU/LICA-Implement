package sim

import (
	"testing"

	"qbftsim/internal/qbft"
)

func TestStrategyForScenarioUsesEquivocatingPrepareInBasicAttackGroup(t *testing.T) {
	scenario := Scenario{Validators: 4, Byzantine: 1, AttackProfile: BasicAttackProfileName}
	strategy, ok := strategyForScenario(scenario, 1, 1)
	if !ok {
		t.Fatal("strategy configured = false, want true")
	}
	messages := strategy.OnPreparePhase(qbft.ByzantineContext{From: 0, Height: 1, Round: 1})
	if len(messages) != 2 {
		t.Fatalf("prepare messages = %d, want 2", len(messages))
	}
	left, ok := messages[0].(qbft.PrepareMessage)
	if !ok {
		t.Fatalf("message 0 type = %T, want qbft.PrepareMessage", messages[0])
	}
	right, ok := messages[1].(qbft.PrepareMessage)
	if !ok {
		t.Fatalf("message 1 type = %T, want qbft.PrepareMessage", messages[1])
	}
	if left.Value == right.Value {
		t.Fatalf("prepare values = %q and %q, want conflicting values", left.Value, right.Value)
	}
}

func TestStrategyForScenarioUsesProposerAttackInCompleteAttackGroup(t *testing.T) {
	scenario := Scenario{Validators: 4, Byzantine: 1, AttackProfile: CompleteAttackProfileName}
	strategy, ok := strategyForScenario(scenario, 1, 3)
	if !ok {
		t.Fatal("strategy configured = false, want true")
	}
	messages := strategy.OnProposalPhase(qbft.ByzantineContext{From: 0, Height: 1, Round: 3})
	if len(messages) == 0 {
		t.Fatal("proposal messages = 0, want proposer-side attack output")
	}
	for _, message := range messages {
		if _, ok := message.(qbft.DirectedProposal); !ok {
			t.Fatalf("message type = %T, want qbft.DirectedProposal", message)
		}
	}
}

func TestByzantinePrepareMessagesForScenarioMatchProposalThenConflict(t *testing.T) {
	scenario := Scenario{Validators: 4, Byzantine: 1, AttackProfile: BasicAttackProfileName}
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}
	messages := byzantinePrepareMessagesForScenario(scenario, 0, proposal)
	if len(messages) != 2 {
		t.Fatalf("prepare messages = %d, want 2", len(messages))
	}
	first, ok := messages[0].(qbft.PrepareMessage)
	if !ok {
		t.Fatalf("message 0 type = %T, want qbft.PrepareMessage", messages[0])
	}
	second, ok := messages[1].(qbft.PrepareMessage)
	if !ok {
		t.Fatalf("message 1 type = %T, want qbft.PrepareMessage", messages[1])
	}
	if first.From != 0 || first.Height != 1 || first.Round != 1 || first.Value != proposal.Value {
		t.Fatalf("first prepare = %#v, want first vote to match proposal", first)
	}
	if second.From != 0 || second.Height != 1 || second.Round != 1 {
		t.Fatalf("second prepare = %#v, want same sender/height/round", second)
	}
	if second.Value == proposal.Value {
		t.Fatalf("second prepare value = %q, want conflicting value", second.Value)
	}
}

func TestByzantineProposalMessagesForScenarioSplitCompleteGroupAcrossHonestSubsets(t *testing.T) {
	scenario := Scenario{Validators: 10, Byzantine: 3, AttackProfile: CompleteAttackProfileName}
	messages := byzantineProposalMessagesForScenario(scenario, 2, qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("base")})
	if len(messages) != 7 {
		t.Fatalf("proposal messages = %d, want 7 directed proposals for honest validators", len(messages))
	}
	seenTargets := map[qbft.NodeID]qbft.Value{}
	for _, message := range messages {
		directed, ok := message.(qbft.DirectedProposal)
		if !ok {
			t.Fatalf("message type = %T, want qbft.DirectedProposal", message)
		}
		seenTargets[directed.To] = directed.Proposal.Value
	}
	if len(seenTargets) != 7 {
		t.Fatalf("unique targets = %d, want 7", len(seenTargets))
	}
	firstValue := seenTargets[3]
	conflictFound := false
	for _, value := range seenTargets {
		if value != firstValue {
			conflictFound = true
			break
		}
	}
	if !conflictFound {
		t.Fatalf("target values = %#v, want at least two conflicting proposal values", seenTargets)
	}
}

func TestByzantineProposalMessagesForScenarioReuseRoundGreaterThanOneJustification(t *testing.T) {
	scenario := Scenario{Validators: 10, Byzantine: 3, AttackProfile: CompleteAttackProfileName}
	baseProposal := qbft.ProposalMessage{
		From:   0,
		Height: 3,
		Round:  7,
		Value:  qbft.Value("prepared"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{From: 3, Height: 3, Round: 7},
				{From: 4, Height: 3, Round: 7},
				{From: 5, Height: 3, Round: 7},
				{From: 6, Height: 3, Round: 7},
				{From: 7, Height: 3, Round: 7},
			},},
		},
	}

	messages := byzantineProposalMessagesForScenario(scenario, 0, baseProposal)
	if len(messages) != 7 {
		t.Fatalf("proposal messages = %d, want 7 directed proposals for honest validators", len(messages))
	}
	for _, message := range messages {
		directed, ok := message.(qbft.DirectedProposal)
		if !ok {
			t.Fatalf("message type = %T, want qbft.DirectedProposal", message)
		}
		if directed.Proposal.Round != baseProposal.Round {
			t.Fatalf("proposal round = %d, want %d", directed.Proposal.Round, baseProposal.Round)
		}
		if directed.Proposal.Justification == nil {
			t.Fatal("proposal justification = nil, want round-change justification copied from base proposal")
		}
		if len(directed.Proposal.Justification.RoundChanges.RoundChanges) != len(baseProposal.Justification.RoundChanges.RoundChanges) {
			t.Fatalf("round-change certificate len = %d, want %d", len(directed.Proposal.Justification.RoundChanges.RoundChanges), len(baseProposal.Justification.RoundChanges.RoundChanges))
		}
	}
}

func TestByzantineProposalMessagesForScenarioKeepHighestPreparedValueWhenJustificationHasPreparedEvidence(t *testing.T) {
	scenario := Scenario{Validators: 10, Byzantine: 3, AttackProfile: CompleteAttackProfileName}
	baseProposal := qbft.ProposalMessage{
		From:   0,
		Height: 3,
		Round:  7,
		Value:  qbft.Value("prepared"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{
					From:          3,
					Height:        3,
					Round:         7,
					PreparedRound: 6,
					PreparedValue: qbft.Value("prepared"),
					PreparedCertificate: &qbft.PreparedCertificate{
						Proposal: qbft.ProposalMessage{From: 9, Height: 3, Round: 6, Value: qbft.Value("prepared")},
						Prepares: []qbft.PrepareMessage{
							{From: 3, Height: 3, Round: 6, Value: qbft.Value("prepared")},
							{From: 4, Height: 3, Round: 6, Value: qbft.Value("prepared")},
							{From: 5, Height: 3, Round: 6, Value: qbft.Value("prepared")},
							{From: 6, Height: 3, Round: 6, Value: qbft.Value("prepared")},
							{From: 7, Height: 3, Round: 6, Value: qbft.Value("prepared")},
							{From: 8, Height: 3, Round: 6, Value: qbft.Value("prepared")},
							{From: 9, Height: 3, Round: 6, Value: qbft.Value("prepared")},
						},
					},
				},
				{From: 4, Height: 3, Round: 7},
				{From: 5, Height: 3, Round: 7},
				{From: 6, Height: 3, Round: 7},
				{From: 7, Height: 3, Round: 7},
				{From: 8, Height: 3, Round: 7},
				{From: 9, Height: 3, Round: 7},
			},},
			Prepared: &qbft.PreparedCertificate{
				Proposal: qbft.ProposalMessage{From: 9, Height: 3, Round: 6, Value: qbft.Value("prepared")},
				Prepares: []qbft.PrepareMessage{
					{From: 3, Height: 3, Round: 6, Value: qbft.Value("prepared")},
					{From: 4, Height: 3, Round: 6, Value: qbft.Value("prepared")},
					{From: 5, Height: 3, Round: 6, Value: qbft.Value("prepared")},
					{From: 6, Height: 3, Round: 6, Value: qbft.Value("prepared")},
					{From: 7, Height: 3, Round: 6, Value: qbft.Value("prepared")},
					{From: 8, Height: 3, Round: 6, Value: qbft.Value("prepared")},
					{From: 9, Height: 3, Round: 6, Value: qbft.Value("prepared")},
				},
			},
		},
	}

	messages := byzantineProposalMessagesForScenario(scenario, 0, baseProposal)
	if len(messages) != 7 {
		t.Fatalf("proposal messages = %d, want 7 directed proposals for honest validators", len(messages))
	}
	for _, message := range messages {
		directed, ok := message.(qbft.DirectedProposal)
		if !ok {
			t.Fatalf("message type = %T, want qbft.DirectedProposal", message)
		}
		if directed.Proposal.Value != baseProposal.Value {
			t.Fatalf("proposal value = %q, want highest prepared value %q copied from base proposal", directed.Proposal.Value, baseProposal.Value)
		}
	}
}

func TestShouldIgnoreByzantineProposalErrorReturnsTrueForLockConflict(t *testing.T) {
	validators := makeValidatorSet(7)
	state := qbft.NewNodeState(3, validators)
	state.Round = 13
	state.LockedRound = 12
	state.LockedValue = qbft.Value("locked")

	proposal := qbft.ProposalMessage{
		From:   0,
		Height: 1,
		Round:  13,
		Value:  qbft.Value("conflict"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{From: 2, Height: 1, Round: 13},
				{From: 3, Height: 1, Round: 13},
				{From: 4, Height: 1, Round: 13},
				{From: 5, Height: 1, Round: 13},
				{From: 6, Height: 1, Round: 13},
			},},
		},
	}

	if !shouldIgnoreByzantineProposalError(state, proposal) {
		t.Fatal("shouldIgnoreByzantineProposalError = false, want true for invalid conflicting byzantine proposal")
	}
}

func TestShouldIgnoreByzantineProposalErrorReturnsFalseForValidProposal(t *testing.T) {
	validators := makeValidatorSet(7)
	state := qbft.NewNodeState(3, validators)
	state.Round = 13

	proposal := qbft.ProposalMessage{
		From:   0,
		Height: 1,
		Round:  13,
		Value:  qbft.Value("v1"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{From: 2, Height: 1, Round: 13},
				{From: 3, Height: 1, Round: 13},
				{From: 4, Height: 1, Round: 13},
				{From: 5, Height: 1, Round: 13},
				{From: 6, Height: 1, Round: 13},
			},},
		},
	}

	if shouldIgnoreByzantineProposalError(state, proposal) {
		t.Fatal("shouldIgnoreByzantineProposalError = true, want false for valid proposal")
	}
}

func TestRunSingleTrialCompleteAttackGroupIgnoresInvalidLockedDirectedProposal(t *testing.T) {
	scenario := DefaultScenario()
	scenario.Validators = 7
	scenario.Byzantine = 1
	scenario.AttackProfile = CompleteAttackProfileName
	scenario.NetworkProfile = SafetyNetworkProfile()
	scenario.HeightsTarget = 20

	trial, err := NewRunner(scenario).RunSingleTrial(7)
	if err != nil {
		t.Fatalf("run single trial: %v", err)
	}
	if trial.AttackProfile != CompleteAttackProfileName {
		t.Fatalf("attack_profile = %q, want %q", trial.AttackProfile, CompleteAttackProfileName)
	}
}

func TestRunSingleTrialSimulatesFaultBoundaryPlusOneScenario(t *testing.T) {
	scenario := Scenario{
		Validators:     4,
		Byzantine:      2,
		AttackProfile:  BasicAttackProfileName,
		NetworkProfile: LivenessNetworkProfile(),
		HeightsTarget:  1,
	}

	trial, err := NewRunner(scenario).RunSingleTrial(1)
	if err != nil {
		t.Fatalf("run single trial: %v", err)
	}
	if trial.B != 2 {
		t.Fatalf("b = %d, want 2", trial.B)
	}
	if trial.DurationMs <= 0 {
		t.Fatalf("duration_ms = %d, want > 0 from a simulated boundary-plus-one run", trial.DurationMs)
	}
}

func TestStrategyForScenarioUsesSilentProposerModeInCompleteAttackGroup(t *testing.T) {
	scenario := Scenario{Validators: 4, Byzantine: 1, AttackProfile: CompleteAttackProfileName}
	strategy, ok := strategyForScenario(scenario, 3, 1)
	if !ok {
		t.Fatal("strategy configured = false, want true")
	}
	messages := strategy.OnProposalPhase(qbft.ByzantineContext{From: 0, Height: 3, Round: 1})
	if len(messages) != 0 {
		t.Fatalf("proposal messages = %d, want 0 for silent proposer mode", len(messages))
	}
}

func TestStrategyForScenarioUsesPartialProposalModeInCompleteAttackGroup(t *testing.T) {
	scenario := Scenario{Validators: 4, Byzantine: 1, AttackProfile: CompleteAttackProfileName}
	strategy, ok := strategyForScenario(scenario, 2, 2)
	if !ok {
		t.Fatal("strategy configured = false, want true")
	}
	messages := strategy.OnProposalPhase(qbft.ByzantineContext{From: 0, Height: 2, Round: 2})
	if len(messages) == 0 {
		t.Fatal("proposal messages = 0, want partial proposal output")
	}
	if len(messages) >= 3 {
		t.Fatalf("proposal messages = %d, want fewer than 3 honest targets for partial proposal mode", len(messages))
	}
	for _, message := range messages {
		if _, ok := message.(qbft.DirectedProposal); !ok {
			t.Fatalf("message type = %T, want qbft.DirectedProposal", message)
		}
	}
}

func TestStrategyForScenarioUsesInvalidProposalModeInCompleteAttackGroup(t *testing.T) {
	scenario := Scenario{Validators: 4, Byzantine: 1, AttackProfile: CompleteAttackProfileName}
	strategy, ok := strategyForScenario(scenario, 4, 4)
	if !ok {
		t.Fatal("strategy configured = false, want true")
	}
	messages := strategy.OnProposalPhase(qbft.ByzantineContext{From: 0, Height: 4, Round: 4})
	if len(messages) != 1 {
		t.Fatalf("proposal messages = %d, want 1 invalid proposal message", len(messages))
	}
	proposal, ok := messages[0].(qbft.ProposalMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.ProposalMessage", messages[0])
	}
	if proposal.From != 0 || proposal.Height != 4 || proposal.Round != 4 {
		t.Fatalf("proposal = %#v, want sender/height/round to match context", proposal)
	}
	if proposal.Justification != nil {
		t.Fatalf("proposal justification = %#v, want nil for invalid round>1 proposal", proposal.Justification)
	}
}

func TestStrategyForScenarioUsesCommitEquivocationInCompleteAttackGroup(t *testing.T) {
	scenario := Scenario{Validators: 4, Byzantine: 1, AttackProfile: CompleteAttackProfileName}
	strategy, ok := strategyForScenario(scenario, 1, 1)
	if !ok {
		t.Fatal("strategy configured = false, want true")
	}
	messages := strategy.OnCommitPhase(qbft.ByzantineContext{From: 0, Height: 1, Round: 1})
	if len(messages) != 2 {
		t.Fatalf("commit messages = %d, want 2 conflicting commit messages", len(messages))
	}
	left, ok := messages[0].(qbft.CommitMessage)
	if !ok {
		t.Fatalf("message 0 type = %T, want qbft.CommitMessage", messages[0])
	}
	right, ok := messages[1].(qbft.CommitMessage)
	if !ok {
		t.Fatalf("message 1 type = %T, want qbft.CommitMessage", messages[1])
	}
	if left.Value == right.Value {
		t.Fatalf("commit values = %q and %q, want conflicting values", left.Value, right.Value)
	}
}

func TestStrategyForScenarioCommitEquivocationProducesConflictingCommitValues(t *testing.T) {
	scenario := Scenario{Validators: 4, Byzantine: 1, AttackProfile: CompleteAttackProfileName}
	strategy, ok := strategyForScenario(scenario, 1, 1)
	if !ok {
		t.Fatal("strategy configured = false, want true")
	}
	messages := strategy.OnCommitPhase(qbft.ByzantineContext{From: 0, Height: 1, Round: 1})
	if len(messages) != 2 {
		t.Fatalf("commit messages = %d, want 2", len(messages))
	}
	first, ok := messages[0].(qbft.CommitMessage)
	if !ok {
		t.Fatalf("message 0 type = %T, want qbft.CommitMessage", messages[0])
	}
	second, ok := messages[1].(qbft.CommitMessage)
	if !ok {
		t.Fatalf("message 1 type = %T, want qbft.CommitMessage", messages[1])
	}
	if first.From != 0 || first.Height != 1 || first.Round != 1 {
		t.Fatalf("first commit = %#v, want sender/height/round to match context", first)
	}
	if second.From != 0 || second.Height != 1 || second.Round != 1 {
		t.Fatalf("second commit = %#v, want sender/height/round to match context", second)
	}
	if second.Value == first.Value {
		t.Fatalf("commit values = %q and %q, want conflicting values", first.Value, second.Value)
	}
}
