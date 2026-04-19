package tests

import (
	"reflect"
	"testing"

	"qbftsim/internal/qbft"
	"qbftsim/internal/sim"
)

func TestSilentByzantineSendsNoMessages(t *testing.T) {
	strategy := qbft.NewSilentStrategy()

	if out := strategy.OnProposalPhase(qbft.ByzantineContext{}); len(out) != 0 {
		t.Fatalf("proposal messages = %d, want 0", len(out))
	}
	if out := strategy.OnPreparePhase(qbft.ByzantineContext{}); len(out) != 0 {
		t.Fatalf("prepare messages = %d, want 0", len(out))
	}
	if out := strategy.OnCommitPhase(qbft.ByzantineContext{}); len(out) != 0 {
		t.Fatalf("commit messages = %d, want 0", len(out))
	}
}

func TestEquivocatingPrepareStrategySendsTwoConflictingPrepares(t *testing.T) {
	strategy := qbft.NewEquivocatingPrepareStrategy(qbft.Value("v1"), qbft.Value("v2"))

	if out := strategy.OnProposalPhase(qbft.ByzantineContext{From: 3, Height: 2, Round: 4}); len(out) != 0 {
		t.Fatalf("proposal messages = %d, want 0", len(out))
	}
	out := strategy.OnPreparePhase(qbft.ByzantineContext{From: 3, Height: 2, Round: 4})
	if len(out) != 2 {
		t.Fatalf("messages = %d, want 2", len(out))
	}
	left, ok := out[0].(qbft.PrepareMessage)
	if !ok {
		t.Fatalf("message 0 type = %T, want qbft.PrepareMessage", out[0])
	}
	right, ok := out[1].(qbft.PrepareMessage)
	if !ok {
		t.Fatalf("message 1 type = %T, want qbft.PrepareMessage", out[1])
	}
	if left.From != 3 || left.Height != 2 || left.Round != 4 || left.Value != qbft.Value("v1") {
		t.Fatalf("left prepare = %#v, want from=3 height=2 round=4 value=v1", left)
	}
	if right.From != 3 || right.Height != 2 || right.Round != 4 || right.Value != qbft.Value("v2") {
		t.Fatalf("right prepare = %#v, want from=3 height=2 round=4 value=v2", right)
	}
	if out := strategy.OnCommitPhase(qbft.ByzantineContext{From: 3, Height: 2, Round: 4}); len(out) != 0 {
		t.Fatalf("commit messages = %d, want 0", len(out))
	}
}

func TestEquivocatingCommitStrategySendsTwoConflictingCommits(t *testing.T) {
	strategy := qbft.NewEquivocatingCommitStrategy(qbft.Value("c1"), qbft.Value("c2"))

	if out := strategy.OnProposalPhase(qbft.ByzantineContext{From: 4, Height: 5, Round: 6}); len(out) != 0 {
		t.Fatalf("proposal messages = %d, want 0", len(out))
	}
	if out := strategy.OnPreparePhase(qbft.ByzantineContext{From: 4, Height: 5, Round: 6}); len(out) != 0 {
		t.Fatalf("prepare messages = %d, want 0", len(out))
	}
	out := strategy.OnCommitPhase(qbft.ByzantineContext{From: 4, Height: 5, Round: 6})
	if len(out) != 2 {
		t.Fatalf("messages = %d, want 2", len(out))
	}
	left, ok := out[0].(qbft.CommitMessage)
	if !ok {
		t.Fatalf("message 0 type = %T, want qbft.CommitMessage", out[0])
	}
	right, ok := out[1].(qbft.CommitMessage)
	if !ok {
		t.Fatalf("message 1 type = %T, want qbft.CommitMessage", out[1])
	}
	if left.From != 4 || left.Height != 5 || left.Round != 6 || left.Value != qbft.Value("c1") {
		t.Fatalf("left commit = %#v, want from=4 height=5 round=6 value=c1", left)
	}
	if right.From != 4 || right.Height != 5 || right.Round != 6 || right.Value != qbft.Value("c2") {
		t.Fatalf("right commit = %#v, want from=4 height=5 round=6 value=c2", right)
	}
}

func TestInvalidProposalStrategyKeepsOwnIdentityAndEmitsInvalidValue(t *testing.T) {
	strategy := qbft.NewInvalidProposalStrategy(qbft.Value("bad"))

	out := strategy.OnProposalPhase(qbft.ByzantineContext{From: 2, Height: 3, Round: 1})
	if len(out) != 1 {
		t.Fatalf("messages = %d, want 1", len(out))
	}
	proposal, ok := out[0].(qbft.ProposalMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.ProposalMessage", out[0])
	}
	if proposal.From != 2 || proposal.Height != 3 || proposal.Round != 1 || proposal.Value != qbft.Value("bad") {
		t.Fatalf("proposal = %#v, want invalid proposal from byzantine node identity", proposal)
	}
	if out := strategy.OnPreparePhase(qbft.ByzantineContext{From: 2, Height: 3, Round: 1}); len(out) != 0 {
		t.Fatalf("prepare messages = %d, want 0", len(out))
	}
	if out := strategy.OnCommitPhase(qbft.ByzantineContext{From: 2, Height: 3, Round: 1}); len(out) != 0 {
		t.Fatalf("commit messages = %d, want 0", len(out))
	}
}

func TestNetworkBroadcastDeliversToAllValidatorsByDefault(t *testing.T) {
	network := sim.NewNetwork(sim.NetworkProfile{MaxDelayMs: 5})

	delivered := network.Broadcast(0, []qbft.NodeID{0, 1, 2, 3}, "msg")
	if len(delivered) != 4 {
		t.Fatalf("deliveries = %d, want 4", len(delivered))
	}
	for i, delivery := range delivered {
		if delivery.From != 0 {
			t.Fatalf("delivery[%d].from = %d, want 0", i, delivery.From)
		}
		if delivery.To != qbft.NodeID(i) {
			t.Fatalf("delivery[%d].to = %d, want %d", i, delivery.To, i)
		}
		if delivery.Payload != "msg" {
			t.Fatalf("delivery[%d].payload = %#v, want msg", i, delivery.Payload)
		}
		if delivery.At < 0 || delivery.At > 5 {
			t.Fatalf("delivery[%d].at = %d, want within [0,5]", i, delivery.At)
		}
	}
}

func TestSelectiveForwardingBroadcastsOnlyToTargetSubset(t *testing.T) {
	network := sim.NewNetwork(sim.NetworkProfile{MaxDelayMs: 5})
	network.SetSelectiveForwarder(func(from qbft.NodeID, validators []qbft.NodeID, payload any) []qbft.NodeID {
		return []qbft.NodeID{1, 3}
	})

	delivered := network.Broadcast(0, []qbft.NodeID{0, 1, 2, 3}, "msg")
	if len(delivered) != 2 {
		t.Fatalf("deliveries = %d, want 2", len(delivered))
	}
	if delivered[0].To != 1 || delivered[1].To != 3 {
		t.Fatalf("targets = [%d %d], want [1 3]", delivered[0].To, delivered[1].To)
	}
}

func TestSplitProposalStrategyEmitsDistinctProposalsPerTargetSubset(t *testing.T) {
	strategy := qbft.NewSplitProposalStrategy(
		map[qbft.NodeID]qbft.Value{0: qbft.Value("left"), 1: qbft.Value("left")},
		map[qbft.NodeID]qbft.Value{2: qbft.Value("right"), 3: qbft.Value("right")},
	)

	out := strategy.OnProposalPhase(qbft.ByzantineContext{From: 3, Height: 4, Round: 2})
	if len(out) != 4 {
		t.Fatalf("messages = %d, want 4", len(out))
	}
	seen := map[qbft.NodeID]qbft.Value{}
	for _, message := range out {
		directed, ok := message.(qbft.DirectedProposal)
		if !ok {
			t.Fatalf("message type = %T, want qbft.DirectedProposal", message)
		}
		seen[directed.To] = directed.Proposal.Value
	}
	if seen[0] != qbft.Value("left") || seen[1] != qbft.Value("left") || seen[2] != qbft.Value("right") || seen[3] != qbft.Value("right") {
		t.Fatalf("seen = %#v, want split proposal delivery", seen)
	}
}

func TestSilentProposerStrategyEmitsNoProposalMessages(t *testing.T) {
	strategy := qbft.NewSilentProposerStrategy()

	out := strategy.OnProposalPhase(qbft.ByzantineContext{From: 2, Height: 1, Round: 1})
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
}

func TestPartialProposalStrategyEmitsDirectedProposalOnlyForTargetSubset(t *testing.T) {
	strategy := qbft.NewPartialProposalStrategy([]qbft.NodeID{3, 1, 3}, qbft.Value("only"))

	if out := strategy.OnPreparePhase(qbft.ByzantineContext{From: 2, Height: 5, Round: 4}); len(out) != 0 {
		t.Fatalf("prepare messages = %d, want 0", len(out))
	}
	if out := strategy.OnCommitPhase(qbft.ByzantineContext{From: 2, Height: 5, Round: 4}); len(out) != 0 {
		t.Fatalf("commit messages = %d, want 0", len(out))
	}

	out := strategy.OnProposalPhase(qbft.ByzantineContext{From: 2, Height: 5, Round: 4})
	if len(out) != 2 {
		t.Fatalf("messages = %d, want 2", len(out))
	}

	gotTargets := make([]qbft.NodeID, 0, len(out))
	for _, message := range out {
		directed, ok := message.(qbft.DirectedProposal)
		if !ok {
			t.Fatalf("message type = %T, want qbft.DirectedProposal", message)
		}
		gotTargets = append(gotTargets, directed.To)
		if directed.Proposal.From != 2 || directed.Proposal.Height != 5 || directed.Proposal.Round != 4 || directed.Proposal.Value != qbft.Value("only") {
			t.Fatalf("proposal = %#v, want directed proposal from=2 height=5 round=4 value=only", directed.Proposal)
		}
	}

	wantTargets := []qbft.NodeID{1, 3}
	if !reflect.DeepEqual(gotTargets, wantTargets) {
		t.Fatalf("targets = %#v, want %#v", gotTargets, wantTargets)
	}
}

func TestNetworkBroadcastDropsMessagesWhenDropRateIsOne(t *testing.T) {
	network := sim.NewNetwork(sim.NetworkProfile{MaxDelayMs: 5, DropRate: 1})

	delivered := network.Broadcast(0, []qbft.NodeID{0, 1, 2, 3}, "msg")
	if len(delivered) != 0 {
		t.Fatalf("deliveries = %d, want 0", len(delivered))
	}
}

func TestSelectiveForwardingDeduplicatesAndFiltersUnknownTargets(t *testing.T) {
	network := sim.NewNetwork(sim.NetworkProfile{MaxDelayMs: 5})
	network.SetSelectiveForwarder(func(from qbft.NodeID, validators []qbft.NodeID, payload any) []qbft.NodeID {
		return []qbft.NodeID{3, 3, 1, 9}
	})

	delivered := network.Broadcast(0, []qbft.NodeID{0, 1, 2, 3}, "msg")
	if len(delivered) != 2 {
		t.Fatalf("deliveries = %d, want 2", len(delivered))
	}
	if delivered[0].To != 3 || delivered[1].To != 1 {
		t.Fatalf("targets = [%d %d], want [3 1]", delivered[0].To, delivered[1].To)
	}
}

func TestSplitProposalStrategyOrdersDeliveriesDeterministically(t *testing.T) {
	strategy := qbft.NewSplitProposalStrategy(
		map[qbft.NodeID]qbft.Value{4: qbft.Value("left"), 1: qbft.Value("left")},
		map[qbft.NodeID]qbft.Value{3: qbft.Value("right"), 2: qbft.Value("right")},
	)

	out := strategy.OnProposalPhase(qbft.ByzantineContext{From: 7, Height: 9, Round: 2})
	got := make([]qbft.NodeID, 0, len(out))
	for _, message := range out {
		directed, ok := message.(qbft.DirectedProposal)
		if !ok {
			t.Fatalf("message type = %T, want qbft.DirectedProposal", message)
		}
		got = append(got, directed.To)
	}
	want := []qbft.NodeID{1, 4, 2, 3}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("targets = %#v, want %#v", got, want)
	}
}
