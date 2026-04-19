package tests

import (
	"math"
	"testing"

	"qbftsim/internal/qbft"
	"qbftsim/internal/sim"
)

type unsupportedMessage struct{}

func (unsupportedMessage) Type() qbft.MessageKind {
	return qbft.MsgProposal
}

func assertPrepareRejectedWithoutMutation(t *testing.T, prepare qbft.PrepareMessage, scenario string) {
	t.Helper()

	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("setup proposal for %s: %v", scenario, err)
	}

	acceptedBefore := node.State().AcceptedProposal
	roundProposalBefore := node.State().RoundState(1).Proposal

	out, err := node.HandlePrepare(prepare)
	if err == nil {
		t.Fatalf("expected error for %s", scenario)
	}
	if len(out) != 0 {
		t.Fatalf("messages for %s = %d, want 0", scenario, len(out))
	}
	if got := len(node.State().RoundState(1).Prepares); got != 0 {
		t.Fatalf("prepare count for %s = %d, want 0", scenario, got)
	}
	if node.State().AcceptedProposal != acceptedBefore {
		t.Fatalf("accepted proposal pointer changed for %s", scenario)
	}
	if node.State().RoundState(1).Proposal != roundProposalBefore {
		t.Fatalf("round proposal pointer changed for %s", scenario)
	}
	if node.State().PreparedRound != 0 {
		t.Fatalf("prepared round for %s = %d, want 0", scenario, node.State().PreparedRound)
	}
	if node.State().PreparedValue != "" {
		t.Fatalf("prepared value for %s = %q, want empty", scenario, node.State().PreparedValue)
	}
	if node.State().LockedRound != 0 {
		t.Fatalf("locked round for %s = %d, want 0", scenario, node.State().LockedRound)
	}
	if node.State().LockedValue != "" {
		t.Fatalf("locked value for %s = %q, want empty", scenario, node.State().LockedValue)
	}
}

func assertCommitRejectedWithoutMutation(t *testing.T, commit qbft.CommitMessage, scenario string) {
	t.Helper()

	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("setup proposal for %s: %v", scenario, err)
	}

	acceptedBefore := node.State().AcceptedProposal
	roundProposalBefore := node.State().RoundState(1).Proposal

	out, err := node.HandleCommit(commit)
	if err == nil {
		t.Fatalf("expected error for %s", scenario)
	}
	if len(out) != 0 {
		t.Fatalf("messages for %s = %d, want 0", scenario, len(out))
	}
	if got := len(node.State().RoundState(1).Commits); got != 0 {
		t.Fatalf("commit count for %s = %d, want 0", scenario, got)
	}
	if node.State().AcceptedProposal != acceptedBefore {
		t.Fatalf("accepted proposal pointer changed for %s", scenario)
	}
	if node.State().RoundState(1).Proposal != roundProposalBefore {
		t.Fatalf("round proposal pointer changed for %s", scenario)
	}
	if node.State().Decided {
		t.Fatalf("decided for %s = true, want false", scenario)
	}
	if node.State().DecidedValue != "" {
		t.Fatalf("decided value for %s = %q, want empty", scenario, node.State().DecidedValue)
	}
	if node.State().DecideCertificate != nil {
		t.Fatalf("decide certificate for %s = %#v, want nil", scenario, node.State().DecideCertificate)
	}
	if node.State().Height != 1 {
		t.Fatalf("height for %s = %d, want 1", scenario, node.State().Height)
	}
	if node.State().Round != 1 {
		t.Fatalf("round for %s = %d, want 1", scenario, node.State().Round)
	}
}

func TestQuorumFor16Nodes(t *testing.T) {
	if got := qbft.Quorum(16); got != 11 {
		t.Fatalf("quorum = %d, want 11", got)
	}
}

func TestQuorumBoundaryCases(t *testing.T) {
	tests := []struct {
		name string
		n    int
		want int
	}{
		{name: "negative", n: -1, want: 0},
		{name: "zero", n: 0, want: 0},
		{name: "one", n: 1, want: 1},
		{name: "two", n: 2, want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := qbft.Quorum(tt.n); got != tt.want {
				t.Fatalf("quorum(%d) = %d, want %d", tt.n, got, tt.want)
			}
		})
	}
}

func TestMaxFaultyFor16Nodes(t *testing.T) {
	if got := qbft.MaxFaulty(16); got != 5 {
		t.Fatalf("faulty = %d, want 5", got)
	}
}

func TestProposerRotation(t *testing.T) {
	vals := []qbft.NodeID{0, 1, 2, 3}
	if got := qbft.Proposer(vals, 2, 1); got != 3 {
		t.Fatalf("proposer = %d, want 3", got)
	}
}

func TestProposerLargeHeightRoundValues(t *testing.T) {
	vals := []qbft.NodeID{10, 11, 12}
	height := qbft.Height(math.MaxUint64)
	round := qbft.Round(2)

	if got := qbft.Proposer(vals, height, round); got != 12 {
		t.Fatalf("proposer = %d, want 12", got)
	}
}

func TestNewNodeStateStartsAtRoundOne(t *testing.T) {
	st := qbft.NewNodeState(1, []qbft.NodeID{0, 1, 2, 3})
	if st.Round != 1 {
		t.Fatalf("round = %d, want 1", st.Round)
	}
	if st.PreparedRound != 0 {
		t.Fatalf("prepared round = %d, want 0", st.PreparedRound)
	}
}

func TestNewNodeStateInitializesHeightAndValidators(t *testing.T) {
	validators := []qbft.NodeID{0, 1, 2, 3}
	st := qbft.NewNodeState(2, validators)

	if st.Height != 1 {
		t.Fatalf("height = %d, want 1", st.Height)
	}
	if st.ID != 2 {
		t.Fatalf("id = %d, want 2", st.ID)
	}
	if len(st.Validators) != len(validators) {
		t.Fatalf("validators len = %d, want %d", len(st.Validators), len(validators))
	}
	for i, want := range validators {
		if st.Validators[i] != want {
			t.Fatalf("validator[%d] = %d, want %d", i, st.Validators[i], want)
		}
	}
}

func TestNewNodeStateCopiesValidatorsSlice(t *testing.T) {
	validators := []qbft.NodeID{0, 1, 2, 3}
	st := qbft.NewNodeState(1, validators)
	validators[0] = 99

	if st.Validators[0] != 0 {
		t.Fatalf("validator[0] = %d, want 0", st.Validators[0])
	}
}

func TestNewNodeStateIncludesSpecLocalStateContainers(t *testing.T) {
	st := qbft.NewNodeState(1, []qbft.NodeID{0, 1, 2, 3})

	if st.Step != 0 {
		t.Fatalf("step = %d, want 0", st.Step)
	}
	if st.InputValue != "" {
		t.Fatalf("input value = %q, want empty", st.InputValue)
	}
	if st.AcceptedProposal != nil {
		t.Fatalf("accepted proposal = %#v, want nil", st.AcceptedProposal)
	}
	if st.DecidedValue != "" {
		t.Fatalf("decided value = %q, want empty", st.DecidedValue)
	}
	if st.Decided {
		t.Fatal("decided = true, want false")
	}
	if st.ObservedEquivocations == nil {
		t.Fatal("observed equivocations = nil, want initialized map")
	}
	if len(st.ObservedEquivocations) != 0 {
		t.Fatalf("observed equivocations len = %d, want 0", len(st.ObservedEquivocations))
	}
	if st.CurrentRoundTimer.Active {
		t.Fatal("current round timer active = true, want false")
	}
	if st.CurrentRoundTimer.Round != st.Round {
		t.Fatalf("current round timer round = %d, want %d", st.CurrentRoundTimer.Round, st.Round)
	}
}

func TestNewRoundStateStartsEmpty(t *testing.T) {
	roundState := qbft.NewRoundState()

	if len(roundState.Prepares) != 0 {
		t.Fatalf("prepares len = %d, want 0", len(roundState.Prepares))
	}
	if len(roundState.Commits) != 0 {
		t.Fatalf("commits len = %d, want 0", len(roundState.Commits))
	}
	if len(roundState.RoundChanges) != 0 {
		t.Fatalf("round changes len = %d, want 0", len(roundState.RoundChanges))
	}
}

func TestMessageKindsAndCertificatesRetainAssignedFields(t *testing.T) {
	proposal := qbft.ProposalMessage{From: 1, Height: 2, Round: 3, Value: qbft.Value("v1")}
	prepare := qbft.PrepareMessage{From: 2, Height: 2, Round: 3, Value: qbft.Value("v1")}
	commit := qbft.CommitMessage{From: 3, Height: 2, Round: 3, Value: qbft.Value("v1")}
	roundChange := qbft.RoundChangeMessage{From: 0, Height: 2, Round: 4, PreparedRound: 0}

	if proposal.Type() != qbft.MsgProposal {
		t.Fatalf("proposal type = %v, want %v", proposal.Type(), qbft.MsgProposal)
	}
	if prepare.Type() != qbft.MsgPrepare {
		t.Fatalf("prepare type = %v, want %v", prepare.Type(), qbft.MsgPrepare)
	}
	if commit.Type() != qbft.MsgCommit {
		t.Fatalf("commit type = %v, want %v", commit.Type(), qbft.MsgCommit)
	}
	if roundChange.Type() != qbft.MsgRoundChange {
		t.Fatalf("round-change type = %v, want %v", roundChange.Type(), qbft.MsgRoundChange)
	}

	prepared := qbft.PreparedCertificate{Proposal: proposal, Prepares: []qbft.PrepareMessage{prepare}}
	committed := qbft.CommitCertificate{Proposal: proposal, Commits: []qbft.CommitMessage{commit}}
	rcCert := qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{roundChange}}
	justification := qbft.ProposalJustification{RoundChanges: rcCert, Prepared: &prepared}

	if prepared.Proposal.Value != qbft.Value("v1") {
		t.Fatalf("prepared proposal value = %q, want v1", prepared.Proposal.Value)
	}
	if len(committed.Commits) != 1 {
		t.Fatalf("commit certificate len = %d, want 1", len(committed.Commits))
	}
	if len(justification.RoundChanges.RoundChanges) != 1 {
		t.Fatalf("round-change certificate len = %d, want 1", len(justification.RoundChanges.RoundChanges))
	}
	if justification.Prepared == nil || justification.Prepared.Proposal.Round != 3 {
		t.Fatalf("prepared justification round = %d, want 3", justification.Prepared.Proposal.Round)
	}
}

func TestNodeAcceptsValidRoundOneProposal(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	out, err := node.HandleProposal(proposal)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("messages = %d, want 1", len(out))
	}
	prepare, ok := out[0].(qbft.PrepareMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.PrepareMessage", out[0])
	}
	if prepare.Type() != qbft.MsgPrepare {
		t.Fatalf("prepare kind = %v, want %v", prepare.Type(), qbft.MsgPrepare)
	}
	if prepare.From != 1 || prepare.Height != 1 || prepare.Round != 1 || prepare.Value != qbft.Value("v1") {
		t.Fatalf("prepare = %#v, want self-prepare for accepted proposal", prepare)
	}
	if got := node.AcceptedProposal(); got == nil {
		t.Fatal("accepted proposal = nil, want stored proposal")
	} else if got.From != proposal.From || got.Height != proposal.Height || got.Round != proposal.Round || got.Value != proposal.Value {
		t.Fatalf("accepted proposal = %#v, want %#v", *got, proposal)
	}
	if node.State().AcceptedProposal == nil {
		t.Fatal("state accepted proposal = nil, want stored proposal")
	}
	if got := node.State().RoundState(proposal.Round).Proposal; got == nil {
		t.Fatal("round proposal = nil, want stored proposal")
	} else if *got != proposal {
		t.Fatalf("round proposal = %#v, want %#v", *got, proposal)
	}
}

func TestNodeRejectsDuplicateProposalInSameRoundWithoutReemittingPrepare(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	out, err := node.HandleProposal(proposal)
	if err != nil {
		t.Fatalf("first proposal returned unexpected error: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("first messages = %d, want 1", len(out))
	}

	acceptedBefore := node.State().AcceptedProposal
	roundProposalBefore := node.State().RoundState(proposal.Round).Proposal

	out, err = node.HandleProposal(proposal)
	if err == nil {
		t.Fatal("expected error for duplicate proposal in same round")
	}
	if len(out) != 0 {
		t.Fatalf("duplicate messages = %d, want 0", len(out))
	}
	if node.State().AcceptedProposal != acceptedBefore {
		t.Fatal("accepted proposal pointer changed after duplicate proposal")
	}
	if node.State().RoundState(proposal.Round).Proposal != roundProposalBefore {
		t.Fatal("round proposal pointer changed after duplicate proposal")
	}
}

func TestRejectedProposalDoesNotMutateAcceptedProposalOrRoundState(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})
	accepted := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(accepted); err != nil {
		t.Fatalf("initial proposal returned unexpected error: %v", err)
	}

	acceptedBefore := node.State().AcceptedProposal
	roundProposalBefore := node.State().RoundState(accepted.Round).Proposal

	_, err := node.HandleProposal(qbft.ProposalMessage{From: 9, Height: 1, Round: 1, Value: qbft.Value("bad")})
	if err == nil {
		t.Fatal("expected error for non-validator proposal sender")
	}
	if node.State().AcceptedProposal != acceptedBefore {
		t.Fatal("accepted proposal pointer changed after rejected proposal")
	}
	if node.State().RoundState(accepted.Round).Proposal != roundProposalBefore {
		t.Fatal("round proposal pointer changed after rejected proposal")
	}
	if got := node.AcceptedProposal(); got == nil || *got != accepted {
		t.Fatalf("accepted proposal = %#v, want %#v", got, accepted)
	}
	if got := node.State().RoundState(accepted.Round).Proposal; got == nil || *got != accepted {
		t.Fatalf("round proposal = %#v, want %#v", got, accepted)
	}
}

func TestNodeRejectsProposalFromNonValidator(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})

	_, err := node.HandleProposal(qbft.ProposalMessage{From: 9, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err == nil {
		t.Fatal("expected error for non-validator proposal sender")
	}
}

func TestNodeRejectsProposalFromWrongProposer(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})

	_, err := node.HandleProposal(qbft.ProposalMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err == nil {
		t.Fatal("expected error for wrong proposer")
	}
}

func TestNodeRejectsProposalAtWrongHeightOrRound(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})

	_, err := node.HandleProposal(qbft.ProposalMessage{From: 2, Height: 2, Round: 1, Value: qbft.Value("v1")})
	if err == nil {
		t.Fatal("expected error for wrong height")
	}

	_, err = node.HandleProposal(qbft.ProposalMessage{From: 2, Height: 1, Round: 2, Value: qbft.Value("v1")})
	if err == nil {
		t.Fatal("expected error for wrong round")
	}
}

func TestRoundOneProposalRejectsJustification(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})

	_, err := node.HandleProposal(qbft.ProposalMessage{
		From:   2,
		Height: 1,
		Round:  1,
		Value:  qbft.Value("v1"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{},
		},
	})
	if err == nil {
		t.Fatal("expected error for round-1 proposal with justification")
	}
}

func TestHandleMessageRejectsUnsupportedMessageType(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})

	out, err := node.HandleMessage(unsupportedMessage{})
	if err == nil {
		t.Fatal("expected error for unsupported message type")
	}
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
}

func TestHandleMessageAcceptsDirectedProposalForMatchingTarget(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})

	out, err := node.HandleMessage(qbft.DirectedProposal{
		To: 1,
		Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("messages = %d, want 1", len(out))
	}
	prepare, ok := out[0].(qbft.PrepareMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.PrepareMessage", out[0])
	}
	if prepare.From != 1 || prepare.Value != qbft.Value("v1") {
		t.Fatalf("prepare = %#v, want self-prepare for directed proposal", prepare)
	}
}

func TestHandleMessageRejectsDirectedProposalForDifferentTarget(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})

	out, err := node.HandleMessage(qbft.DirectedProposal{
		To: 0,
		Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
	})
	if err == nil {
		t.Fatal("expected error for directed proposal aimed at another node")
	}
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
	if node.State().AcceptedProposal != nil {
		t.Fatalf("accepted proposal = %#v, want nil", node.State().AcceptedProposal)
	}
}

func TestSchedulerSchedulesNetworkBroadcastDeliveries(t *testing.T) {
	scheduler := sim.NewScheduler()
	network := sim.NewNetwork(sim.NetworkProfile{MaxDelayMs: 0})

	scheduler.ScheduleBroadcast(network.Broadcast(2, []qbft.NodeID{0, 1, 2, 3}, qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}))

	for _, wantTo := range []qbft.NodeID{0, 1, 2, 3} {
		event, ok := scheduler.Pop()
		if !ok {
			t.Fatalf("pop for target %d ok = false, want true", wantTo)
		}
		if event.Kind != "delivery" {
			t.Fatalf("event kind = %q, want delivery", event.Kind)
		}
		delivery, ok := event.Data.(sim.Delivery)
		if !ok {
			t.Fatalf("event data type = %T, want sim.Delivery", event.Data)
		}
		if delivery.To != wantTo {
			t.Fatalf("delivery.to = %d, want %d", delivery.To, wantTo)
		}
	}
	if !scheduler.Empty() {
		t.Fatal("scheduler empty = false, want true after all deliveries pop")
	}
}

func TestBuildProposalSelectsHighestPreparedValueForRoundGreaterThanOne(t *testing.T) {
	validators := []qbft.NodeID{0, 1, 2, 3}
	state := qbft.NewNodeState(1, validators)
	state.Round = 2
	state.InputValue = qbft.Value("local-input")

	roundChanges := []qbft.RoundChangeMessage{
		{From: 0, Height: 1, Round: 2},
		{
			From:          1,
			Height:        1,
			Round:         2,
			PreparedRound: 1,
			PreparedValue: qbft.Value("high"),
			PreparedCertificate: &qbft.PreparedCertificate{
				Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("high")},
				Prepares: []qbft.PrepareMessage{
					{From: 0, Height: 1, Round: 1, Value: qbft.Value("high")},
					{From: 1, Height: 1, Round: 1, Value: qbft.Value("high")},
					{From: 2, Height: 1, Round: 1, Value: qbft.Value("high")},
				},
			},
		},
		{
			From:          2,
			Height:        1,
			Round:         2,
			PreparedRound: 1,
			PreparedValue: qbft.Value("low"),
			PreparedCertificate: &qbft.PreparedCertificate{
				Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("low")},
				Prepares: []qbft.PrepareMessage{
					{From: 0, Height: 1, Round: 1, Value: qbft.Value("low")},
					{From: 2, Height: 1, Round: 1, Value: qbft.Value("low")},
					{From: 3, Height: 1, Round: 1, Value: qbft.Value("low")},
				},
			},
		},
	}
	for _, roundChange := range roundChanges {
		state.RecordRoundChange(1, roundChange)
	}

	proposal, err := qbft.BuildProposal(state, 3)
	if err != nil {
		t.Fatalf("build proposal: %v", err)
	}
	if proposal.From != 3 || proposal.Height != 1 || proposal.Round != 2 {
		t.Fatalf("proposal = %#v, want proposer message for height 1 round 2", proposal)
	}
	if proposal.Value != qbft.Value("high") {
		t.Fatalf("proposal value = %q, want highest prepared value", proposal.Value)
	}
	if proposal.Justification == nil {
		t.Fatal("proposal justification = nil, want round-change justification")
	}
	if len(proposal.Justification.RoundChanges.RoundChanges) != 3 {
		t.Fatalf("round-change certificate len = %d, want 3", len(proposal.Justification.RoundChanges.RoundChanges))
	}
	if proposal.Justification.Prepared == nil {
		t.Fatal("prepared justification = nil, want highest prepared certificate")
	}
	if proposal.Justification.Prepared.Proposal.Value != qbft.Value("high") {
		t.Fatalf("prepared justification value = %q, want high", proposal.Justification.Prepared.Proposal.Value)
	}
}

func TestRoundGreaterThanOneProposalRejectsValueMismatchAgainstHighestPreparedJustification(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	node.State().Round = 2

	proposal := qbft.ProposalMessage{
		From:   3,
		Height: 1,
		Round:  2,
		Value:  qbft.Value("bad"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{From: 0, Height: 1, Round: 2},
				{
					From:          1,
					Height:        1,
					Round:         2,
					PreparedRound: 1,
					PreparedValue: qbft.Value("v1"),
					PreparedCertificate: &qbft.PreparedCertificate{
						Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
						Prepares: []qbft.PrepareMessage{
							{From: 0, Height: 1, Round: 1, Value: qbft.Value("v1")},
							{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")},
							{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
						},
					},
				},
				{From: 2, Height: 1, Round: 2},
			}},
			Prepared: &qbft.PreparedCertificate{
				Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
				Prepares: []qbft.PrepareMessage{
					{From: 0, Height: 1, Round: 1, Value: qbft.Value("v1")},
					{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")},
					{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
				},
			},
		},
	}

	out, err := node.HandleProposal(proposal)
	if err == nil {
		t.Fatal("expected round>1 proposal with mismatched highest prepared value to fail")
	}
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
	if node.State().AcceptedProposal != nil {
		t.Fatalf("accepted proposal = %#v, want nil", node.State().AcceptedProposal)
	}
	if node.State().RoundState(2).Proposal != nil {
		t.Fatalf("round 2 proposal = %#v, want nil", node.State().RoundState(2).Proposal)
	}
}

func TestRoundGreaterThanOneProposalRejectsMissingPreparedCertificateWhenRoundChangeQuorumHasPreparedEvidence(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	node.State().Round = 2

	proposal := qbft.ProposalMessage{
		From:   3,
		Height: 1,
		Round:  2,
		Value:  qbft.Value("v1"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{From: 0, Height: 1, Round: 2},
				{
					From:          1,
					Height:        1,
					Round:         2,
					PreparedRound: 1,
					PreparedValue: qbft.Value("v1"),
					PreparedCertificate: &qbft.PreparedCertificate{
						Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
						Prepares: []qbft.PrepareMessage{
							{From: 0, Height: 1, Round: 1, Value: qbft.Value("v1")},
							{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")},
							{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
						},
					},
				},
				{From: 2, Height: 1, Round: 2},
			}},
		},
	}

	out, err := node.HandleProposal(proposal)
	if err == nil {
		t.Fatal("expected round>1 proposal missing highest prepared certificate to fail")
	}
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
}

func TestPrepareQuorumLocksValueAndEmitsCommit(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}

	for i, from := range []qbft.NodeID{0, 1, 2} {
		out, err := node.HandlePrepare(qbft.PrepareMessage{From: from, Height: 1, Round: 1, Value: qbft.Value("v1")})
		if err != nil {
			t.Fatalf("handle prepare %d from %d: %v", i, from, err)
		}
		if from != 2 && len(out) != 0 {
			t.Fatalf("prepare %d emitted %d messages before quorum, want 0", i, len(out))
		}
		if from == 2 {
			if len(out) != 1 {
				t.Fatalf("quorum emitted %d messages, want 1", len(out))
			}
			commit, ok := out[0].(qbft.CommitMessage)
			if !ok {
				t.Fatalf("message type = %T, want qbft.CommitMessage", out[0])
			}
			if commit.From != 0 || commit.Height != 1 || commit.Round != 1 || commit.Value != qbft.Value("v1") {
				t.Fatalf("commit = %#v, want self-commit for prepared value", commit)
			}
		}
	}

	if node.State().PreparedRound != 1 {
		t.Fatalf("prepared round = %d, want 1", node.State().PreparedRound)
	}
	if node.State().PreparedValue != qbft.Value("v1") {
		t.Fatalf("prepared value = %q, want v1", node.State().PreparedValue)
	}
	if node.State().LockedRound != 1 {
		t.Fatalf("locked round = %d, want 1", node.State().LockedRound)
	}
	if node.State().LockedValue != qbft.Value("v1") {
		t.Fatalf("locked value = %q, want v1", node.State().LockedValue)
	}
	if got := len(node.State().RoundState(1).Prepares); got != 3 {
		t.Fatalf("prepare count = %d, want 3", got)
	}
}

func TestPrepareQuorumEmitsCommitOnlyOncePerHeightRoundValue(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}

	for _, from := range []qbft.NodeID{0, 1, 2} {
		if _, err := node.HandlePrepare(qbft.PrepareMessage{From: from, Height: 1, Round: 1, Value: qbft.Value("v1")}); err != nil {
			t.Fatalf("seed quorum prepare from %d: %v", from, err)
		}
	}

	out, err := node.HandlePrepare(qbft.PrepareMessage{From: 3, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err != nil {
		t.Fatalf("post-quorum prepare: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("post-quorum prepare emitted %d messages, want 0", len(out))
	}
}

func TestHandlePrepareRejectsNonValidatorSenderWithoutMutation(t *testing.T) {
	assertPrepareRejectedWithoutMutation(t,
		qbft.PrepareMessage{From: 9, Height: 1, Round: 1, Value: qbft.Value("v1")},
		"non-validator sender",
	)
}

func TestHandlePrepareRejectsWrongHeightWithoutMutation(t *testing.T) {
	assertPrepareRejectedWithoutMutation(t,
		qbft.PrepareMessage{From: 1, Height: 2, Round: 1, Value: qbft.Value("v1")},
		"wrong height",
	)
}

func TestHandlePrepareRejectsWrongRoundWithoutMutation(t *testing.T) {
	assertPrepareRejectedWithoutMutation(t,
		qbft.PrepareMessage{From: 1, Height: 1, Round: 2, Value: qbft.Value("v1")},
		"wrong round",
	)
}

func TestHandlePrepareRejectsWithoutAcceptedProposalAndDoesNotCreatePrepareRecord(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})

	out, err := node.HandlePrepare(qbft.PrepareMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err == nil {
		t.Fatal("expected error when no accepted proposal exists")
	}
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
	if got := len(node.State().RoundState(1).Prepares); got != 0 {
		t.Fatalf("prepare count = %d, want 0", got)
	}
	if node.State().AcceptedProposal != nil {
		t.Fatalf("accepted proposal = %#v, want nil", node.State().AcceptedProposal)
	}
}

func TestHandlePrepareRejectsValueMismatchAgainstAcceptedProposalWithoutMutation(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}

	acceptedBefore := node.State().AcceptedProposal
	roundProposalBefore := node.State().RoundState(1).Proposal

	out, err := node.HandlePrepare(qbft.PrepareMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("bad")})
	if err == nil {
		t.Fatal("expected error for prepare value mismatch")
	}
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
	if got := len(node.State().RoundState(1).Prepares); got != 0 {
		t.Fatalf("prepare count = %d, want 0", got)
	}
	if node.State().AcceptedProposal != acceptedBefore {
		t.Fatal("accepted proposal pointer changed after rejected prepare")
	}
	if node.State().RoundState(1).Proposal != roundProposalBefore {
		t.Fatal("round proposal pointer changed after rejected prepare")
	}
	if node.State().PreparedRound != 0 {
		t.Fatalf("prepared round = %d, want 0", node.State().PreparedRound)
	}
	if node.State().LockedRound != 0 {
		t.Fatalf("locked round = %d, want 0", node.State().LockedRound)
	}
}

func TestHandleCommitRejectsNonValidatorSenderWithoutMutation(t *testing.T) {
	assertCommitRejectedWithoutMutation(t,
		qbft.CommitMessage{From: 9, Height: 1, Round: 1, Value: qbft.Value("v1")},
		"non-validator sender",
	)
}

func TestHandleCommitRejectsWrongHeightWithoutMutation(t *testing.T) {
	assertCommitRejectedWithoutMutation(t,
		qbft.CommitMessage{From: 1, Height: 2, Round: 1, Value: qbft.Value("v1")},
		"wrong height",
	)
}

func TestHandleCommitRejectsWrongRoundWithoutMutation(t *testing.T) {
	assertCommitRejectedWithoutMutation(t,
		qbft.CommitMessage{From: 1, Height: 1, Round: 2, Value: qbft.Value("v1")},
		"wrong round",
	)
}

func TestHandleCommitRejectsWithoutAcceptedProposalAndDoesNotCreateCommitRecord(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})

	out, err := node.HandleCommit(qbft.CommitMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err == nil {
		t.Fatal("expected error when no accepted proposal exists")
	}
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
	if got := len(node.State().RoundState(1).Commits); got != 0 {
		t.Fatalf("commit count = %d, want 0", got)
	}
	if node.State().AcceptedProposal != nil {
		t.Fatalf("accepted proposal = %#v, want nil", node.State().AcceptedProposal)
	}
}

func TestHandleCommitRejectsValueMismatchAgainstAcceptedProposalWithoutMutation(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}

	acceptedBefore := node.State().AcceptedProposal
	roundProposalBefore := node.State().RoundState(1).Proposal

	out, err := node.HandleCommit(qbft.CommitMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("bad")})
	if err == nil {
		t.Fatal("expected error for commit value mismatch")
	}
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
	if got := len(node.State().RoundState(1).Commits); got != 0 {
		t.Fatalf("commit count = %d, want 0", got)
	}
	if node.State().AcceptedProposal != acceptedBefore {
		t.Fatal("accepted proposal pointer changed after rejected commit")
	}
	if node.State().RoundState(1).Proposal != roundProposalBefore {
		t.Fatal("round proposal pointer changed after rejected commit")
	}
	if node.State().Decided {
		t.Fatal("decided = true after rejected commit, want false")
	}
	if node.State().DecidedValue != "" {
		t.Fatalf("decided value = %q, want empty", node.State().DecidedValue)
	}
}

func TestHandleCommitDuplicateIsIdempotent(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}

	commit := qbft.CommitMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")}
	out, err := node.HandleCommit(commit)
	if err != nil {
		t.Fatalf("first commit: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("first commit emitted %d messages, want 0", len(out))
	}
	if got := len(node.State().RoundState(1).Commits); got != 1 {
		t.Fatalf("commit count after first commit = %d, want 1", got)
	}

	out, err = node.HandleCommit(commit)
	if err != nil {
		t.Fatalf("duplicate commit: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("duplicate commit emitted %d messages, want 0", len(out))
	}
	if got := len(node.State().RoundState(1).Commits); got != 1 {
		t.Fatalf("commit count after duplicate commit = %d, want 1", got)
	}
	if stored := node.State().RoundState(1).Commits[1]; stored != commit {
		t.Fatalf("stored commit after duplicate = %#v, want %#v", stored, commit)
	}
	if got := len(node.State().ObservedEquivocations); got != 0 {
		t.Fatalf("equivocation rounds = %d, want 0", got)
	}
}

func TestHandleCommitConflictingDuplicateRecordsEquivocationAndPreservesOriginalVote(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}

	original := qbft.CommitMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")}
	if _, err := node.HandleCommit(original); err != nil {
		t.Fatalf("first commit: %v", err)
	}

	conflicting := qbft.CommitMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v2")}
	out, err := node.HandleCommit(conflicting)
	if err != nil {
		t.Fatalf("conflicting duplicate commit: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("conflicting duplicate commit emitted %d messages, want 0", len(out))
	}
	if got := len(node.State().RoundState(1).Commits); got != 1 {
		t.Fatalf("commit count after conflicting duplicate = %d, want 1", got)
	}
	if stored := node.State().RoundState(1).Commits[1]; stored != original {
		t.Fatalf("stored commit after conflicting duplicate = %#v, want %#v", stored, original)
	}
	observed := node.State().ObservedEquivocations[1][1]
	if len(observed) != 1 || observed[0] != qbft.MsgCommit {
		t.Fatalf("observed equivocations = %#v, want [%v]", observed, qbft.MsgCommit)
	}
}

func TestCommitQuorumDecidesAndAdvancesToNextHeight(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}
	for _, from := range []qbft.NodeID{0, 1, 2} {
		if _, err := node.HandlePrepare(qbft.PrepareMessage{From: from, Height: 1, Round: 1, Value: qbft.Value("v1")}); err != nil {
			t.Fatalf("seed quorum prepare from %d: %v", from, err)
		}
	}

	for i, from := range []qbft.NodeID{0, 1, 2} {
		out, err := node.HandleCommit(qbft.CommitMessage{From: from, Height: 1, Round: 1, Value: qbft.Value("v1")})
		if err != nil {
			t.Fatalf("handle commit %d from %d: %v", i, from, err)
		}
		if len(out) != 0 {
			t.Fatalf("commit %d emitted %d messages, want 0", i, len(out))
		}
	}

	state := node.State()
	if state.Decided {
		t.Fatal("decided = true, want false after height advance")
	}
	if state.DecidedValue != "" {
		t.Fatalf("decided value = %q, want empty after height advance", state.DecidedValue)
	}
	if state.Height != 2 {
		t.Fatalf("height = %d, want 2", state.Height)
	}
	if state.Round != 1 {
		t.Fatalf("round = %d, want 1", state.Round)
	}
	if state.Step != 0 {
		t.Fatalf("step = %d, want 0", state.Step)
	}
	if state.AcceptedProposal != nil {
		t.Fatalf("accepted proposal = %#v, want nil", state.AcceptedProposal)
	}
	if state.PreparedRound != 0 {
		t.Fatalf("prepared round = %d, want 0", state.PreparedRound)
	}
	if state.PreparedValue != "" {
		t.Fatalf("prepared value = %q, want empty", state.PreparedValue)
	}
	if state.LockedRound != 0 {
		t.Fatalf("locked round = %d, want 0", state.LockedRound)
	}
	if state.LockedValue != "" {
		t.Fatalf("locked value = %q, want empty", state.LockedValue)
	}
	if len(state.RoundStates) != 0 {
		t.Fatalf("round states len = %d, want 0 after height advance", len(state.RoundStates))
	}
	if state.LastDecidedHeight != 1 {
		t.Fatalf("last decided height = %d, want 1", state.LastDecidedHeight)
	}
	if state.DecideCertificate == nil {
		t.Fatal("decide certificate = nil, want stored certificate")
	}
	if state.DecideCertificate.Proposal != proposal {
		t.Fatalf("decide certificate proposal = %#v, want %#v", state.DecideCertificate.Proposal, proposal)
	}
	if len(state.DecideCertificate.Commits) != 3 {
		t.Fatalf("decide certificate commits len = %d, want 3", len(state.DecideCertificate.Commits))
	}

	out, err := node.HandleCommit(qbft.CommitMessage{From: 3, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err != nil {
		t.Fatalf("old-height commit assistance after advance: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("old-height commit assistance after advance emitted %d messages, want 1", len(out))
	}
}

func TestInvalidOldHeightCommitAssistanceDoesNotEmitOrBurnBudget(t *testing.T) {
	node := decideHeightOneNode(t)

	out, err := node.HandleCommit(qbft.CommitMessage{From: 3, Height: 1, Round: 2, Value: qbft.Value("v1")})
	if err != nil {
		t.Fatalf("invalid old-height commit assistance: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("invalid old-height commit emitted %d messages, want 0", len(out))
	}
	if node.State().HasPostDecisionCommitRebroadcast(1) {
		t.Fatal("post-decision commit rebroadcast marked after invalid old-height commit")
	}
	if got := node.State().PostDecisionRoundChangeHelpCount(1); got != 0 {
		t.Fatalf("round-change help count after invalid old-height commit = %d, want 0", got)
	}

	out, err = node.HandleCommit(qbft.CommitMessage{From: 3, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err != nil {
		t.Fatalf("valid old-height commit assistance after invalid request: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("valid old-height commit emitted %d messages, want 1", len(out))
	}
}

func decideHeightOneNode(t *testing.T) *qbft.HonestNode {
	t.Helper()

	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}
	for _, from := range []qbft.NodeID{0, 1, 2} {
		if _, err := node.HandlePrepare(qbft.PrepareMessage{From: from, Height: 1, Round: 1, Value: qbft.Value("v1")}); err != nil {
			t.Fatalf("seed quorum prepare from %d: %v", from, err)
		}
	}
	for _, from := range []qbft.NodeID{0, 1, 2} {
		if _, err := node.HandleCommit(qbft.CommitMessage{From: from, Height: 1, Round: 1, Value: qbft.Value("v1")}); err != nil {
			t.Fatalf("seed quorum commit from %d: %v", from, err)
		}
	}

	return node
}

func decideHeightOneNodeWithoutPrepareQuorum(t *testing.T) *qbft.HonestNode {
	t.Helper()

	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}
	for _, from := range []qbft.NodeID{0, 1, 2} {
		if _, err := node.HandleCommit(qbft.CommitMessage{From: from, Height: 1, Round: 1, Value: qbft.Value("v1")}); err != nil {
			t.Fatalf("seed quorum commit from %d: %v", from, err)
		}
	}

	return node
}

func TestDecidedNodeRebroadcastsCommitAtMostOnceForOldHeight(t *testing.T) {
	node := decideHeightOneNode(t)

	out, err := node.HandleCommit(qbft.CommitMessage{From: 3, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err != nil {
		t.Fatalf("old-height commit assistance: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("first old-height commit emitted %d messages, want 1", len(out))
	}
	commit, ok := out[0].(qbft.CommitMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.CommitMessage", out[0])
	}
	if commit.From != 0 || commit.Height != 1 || commit.Round != 1 || commit.Value != qbft.Value("v1") {
		t.Fatalf("rebroadcast commit = %#v, want self-commit for decided height", commit)
	}

	out, err = node.HandleCommit(qbft.CommitMessage{From: 3, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err != nil {
		t.Fatalf("second old-height commit assistance: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("second old-height commit emitted %d messages, want 0", len(out))
	}
}

func TestDecidedNodeRespondsToAtMostOneOldHeightRoundChangeWithSelfRoundChange(t *testing.T) {
	node := decideHeightOneNode(t)

	out, err := node.HandleRoundChange(qbft.RoundChangeMessage{From: 3, Height: 1, Round: 2})
	if err != nil {
		t.Fatalf("old-height round-change assistance: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("first old-height round-change emitted %d messages, want 1", len(out))
	}
	roundChange, ok := out[0].(qbft.RoundChangeMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.RoundChangeMessage", out[0])
	}
	if roundChange.From != 0 || roundChange.Height != 1 || roundChange.Round != 2 {
		t.Fatalf("round-change assistance message = %#v, want self round-change for requested old height/round", roundChange)
	}
	if roundChange.PreparedRound != 1 {
		t.Fatalf("prepared round = %d, want 1", roundChange.PreparedRound)
	}
	if roundChange.PreparedValue != qbft.Value("v1") {
		t.Fatalf("prepared value = %q, want v1", roundChange.PreparedValue)
	}
	if roundChange.PreparedCertificate == nil {
		t.Fatal("prepared certificate = nil, want stored prepared certificate")
	}
	if roundChange.PreparedCertificate.Proposal != (qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}) {
		t.Fatalf("prepared certificate proposal = %#v, want decided proposal", roundChange.PreparedCertificate.Proposal)
	}
	if len(roundChange.PreparedCertificate.Prepares) != 3 {
		t.Fatalf("prepared certificate prepares len = %d, want 3", len(roundChange.PreparedCertificate.Prepares))
	}
	for i, want := range []qbft.NodeID{0, 1, 2} {
		prepare := roundChange.PreparedCertificate.Prepares[i]
		if prepare.From != want || prepare.Height != 1 || prepare.Round != 1 || prepare.Value != qbft.Value("v1") {
			t.Fatalf("prepared certificate prepare[%d] = %#v, want quorum prepare from %d", i, prepare, want)
		}
	}
	if got := node.State().PostDecisionRoundChangeHelpCount(1); got != 1 {
		t.Fatalf("round-change help count = %d, want 1", got)
	}

	out, err = node.HandleRoundChange(qbft.RoundChangeMessage{From: 2, Height: 1, Round: 3})
	if err != nil {
		t.Fatalf("second old-height round-change assistance: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("second old-height round-change emitted %d messages, want 0", len(out))
	}
}

func TestDecidedNodeAllowsOnlyOnePostDecisionAssistAcrossCommitAndRoundChange(t *testing.T) {
	node := decideHeightOneNode(t)

	out, err := node.HandleCommit(qbft.CommitMessage{From: 3, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err != nil {
		t.Fatalf("old-height commit assistance: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("old-height commit emitted %d messages, want 1", len(out))
	}

	out, err = node.HandleRoundChange(qbft.RoundChangeMessage{From: 2, Height: 1, Round: 2})
	if err != nil {
		t.Fatalf("old-height round-change after commit assistance: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("old-height round-change after commit assistance emitted %d messages, want 0", len(out))
	}
}

func TestDecidedNodeAllowsOnlyOnePostDecisionAssistAcrossRoundChangeAndCommit(t *testing.T) {
	node := decideHeightOneNode(t)

	out, err := node.HandleRoundChange(qbft.RoundChangeMessage{From: 3, Height: 1, Round: 2})
	if err != nil {
		t.Fatalf("old-height round-change assistance: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("old-height round-change emitted %d messages, want 1", len(out))
	}

	out, err = node.HandleCommit(qbft.CommitMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")})
	if err != nil {
		t.Fatalf("old-height commit after round-change assistance: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("old-height commit after round-change assistance emitted %d messages, want 0", len(out))
	}
}

func TestDecidedNodeOldHeightRoundChangeWithoutLocalPrepareQuorumUsesZeroPreparedFields(t *testing.T) {
	node := decideHeightOneNodeWithoutPrepareQuorum(t)

	out, err := node.HandleRoundChange(qbft.RoundChangeMessage{From: 3, Height: 1, Round: 2})
	if err != nil {
		t.Fatalf("old-height round-change assistance without prepare quorum: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("old-height round-change emitted %d messages, want 1", len(out))
	}
	roundChange, ok := out[0].(qbft.RoundChangeMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.RoundChangeMessage", out[0])
	}
	if roundChange.From != 0 || roundChange.Height != 1 || roundChange.Round != 2 {
		t.Fatalf("round-change assistance message = %#v, want self round-change for requested old height/round", roundChange)
	}
	if roundChange.PreparedRound != 0 {
		t.Fatalf("prepared round = %d, want 0", roundChange.PreparedRound)
	}
	if roundChange.PreparedValue != "" {
		t.Fatalf("prepared value = %q, want empty", roundChange.PreparedValue)
	}
	if roundChange.PreparedCertificate != nil {
		t.Fatalf("prepared certificate = %#v, want nil", roundChange.PreparedCertificate)
	}
	if got := node.State().PostDecisionRoundChangeHelpCount(1); got != 1 {
		t.Fatalf("round-change help count = %d, want 1", got)
	}
}

func TestDecidedNodeIgnoresStaleOldHeightRoundChangeWithoutBurningAssistBudget(t *testing.T) {
	node := decideHeightOneNode(t)

	out, err := node.HandleRoundChange(qbft.RoundChangeMessage{From: 3, Height: 1, Round: 1})
	if err != nil {
		t.Fatalf("stale old-height round-change assistance: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("stale old-height round-change emitted %d messages, want 0", len(out))
	}
	if got := node.State().PostDecisionRoundChangeHelpCount(1); got != 0 {
		t.Fatalf("round-change help count after stale request = %d, want 0", got)
	}

	out, err = node.HandleRoundChange(qbft.RoundChangeMessage{From: 3, Height: 1, Round: 2})
	if err != nil {
		t.Fatalf("valid old-height round-change assistance after stale request: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("valid old-height round-change emitted %d messages, want 1", len(out))
	}
	if got := node.State().PostDecisionRoundChangeHelpCount(1); got != 1 {
		t.Fatalf("round-change help count after valid request = %d, want 1", got)
	}
}
