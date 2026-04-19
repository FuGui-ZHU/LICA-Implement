package tests

import (
	"testing"

	"qbftsim/internal/qbft"
)

func TestHandlePrepareFiltersDuplicatesWithoutRecordingEquivocation(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}

	prepare := qbft.PrepareMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")}
	out, err := node.HandlePrepare(prepare)
	if err != nil {
		t.Fatalf("first prepare: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("first prepare emitted %d messages, want 0", len(out))
	}

	out, err = node.HandlePrepare(prepare)
	if err != nil {
		t.Fatalf("duplicate prepare: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("duplicate prepare emitted %d messages, want 0", len(out))
	}
	if got := len(node.State().RoundState(1).Prepares); got != 1 {
		t.Fatalf("prepare count = %d, want 1", got)
	}
	if got := len(node.State().ObservedEquivocations); got != 0 {
		t.Fatalf("observed equivocations len = %d, want 0", got)
	}
}

func TestHandlePrepareRecordsEquivocationAndKeepsOriginalVote(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}

	first := qbft.PrepareMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")}
	second := qbft.PrepareMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v2")}

	if _, err := node.HandlePrepare(first); err != nil {
		t.Fatalf("first prepare: %v", err)
	}
	out, err := node.HandlePrepare(second)
	if err != nil {
		t.Fatalf("equivocating prepare: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("equivocating prepare emitted %d messages, want 0", len(out))
	}

	stored, ok := node.State().RoundState(1).Prepares[1]
	if !ok {
		t.Fatal("stored prepare missing for sender 1")
	}
	if stored.Value != qbft.Value("v1") {
		t.Fatalf("stored prepare value = %q, want v1", stored.Value)
	}

	kindsByRound, ok := node.State().ObservedEquivocations[1]
	if !ok {
		t.Fatal("expected equivocation record for round 1")
	}
	kinds := kindsByRound[1]
	if len(kinds) != 1 {
		t.Fatalf("equivocation kinds len = %d, want 1", len(kinds))
	}
	if kinds[0] != qbft.MsgPrepare {
		t.Fatalf("equivocation kind = %v, want %v", kinds[0], qbft.MsgPrepare)
	}
}

func TestHandlePrepareTracksVotesPerRound(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})

	proposal1 := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}
	if _, err := node.HandleProposal(proposal1); err != nil {
		t.Fatalf("handle round 1 proposal: %v", err)
	}
	if _, err := node.HandlePrepare(qbft.PrepareMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")}); err != nil {
		t.Fatalf("handle round 1 prepare: %v", err)
	}

	node.State().Round = 2
	proposal2 := qbft.ProposalMessage{
		From:   3,
		Height: 1,
		Round:  2,
		Value:  qbft.Value("v2"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{From: 0, Height: 1, Round: 2},
				{From: 1, Height: 1, Round: 2},
				{From: 2, Height: 1, Round: 2},
			}},
		},
	}
	if _, err := node.HandleProposal(proposal2); err != nil {
		t.Fatalf("handle round 2 proposal: %v", err)
	}
	if _, err := node.HandlePrepare(qbft.PrepareMessage{From: 1, Height: 1, Round: 2, Value: qbft.Value("v2")}); err != nil {
		t.Fatalf("handle round 2 prepare: %v", err)
	}

	if got := len(node.State().RoundState(1).Prepares); got != 1 {
		t.Fatalf("round 1 prepare count = %d, want 1", got)
	}
	if got := len(node.State().RoundState(2).Prepares); got != 1 {
		t.Fatalf("round 2 prepare count = %d, want 1", got)
	}
	if stored := node.State().RoundState(1).Prepares[1]; stored.Value != qbft.Value("v1") {
		t.Fatalf("round 1 stored value = %q, want v1", stored.Value)
	}
	if stored := node.State().RoundState(2).Prepares[1]; stored.Value != qbft.Value("v2") {
		t.Fatalf("round 2 stored value = %q, want v2", stored.Value)
	}
}

func TestLockedNodeRejectsConflictingProposalWithoutPreparedJustification(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	node.State().Round = 2
	node.State().PreparedRound = 1
	node.State().PreparedValue = qbft.Value("v1")
	node.State().LockedRound = 1
	node.State().LockedValue = qbft.Value("v1")

	proposal := qbft.ProposalMessage{
		From:   3,
		Height: 1,
		Round:  2,
		Value:  qbft.Value("v2"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{From: 0, Height: 1, Round: 2},
				{From: 1, Height: 1, Round: 2},
				{From: 2, Height: 1, Round: 2},
			}},
		},
	}

	out, err := node.HandleProposal(proposal)
	if err == nil {
		t.Fatal("expected conflicting locked proposal without prepared justification to fail")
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

func TestLockedNodeRejectsConflictingProposalWithLowerPreparedRoundThanLocalLock(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	node.State().Round = 3
	node.State().PreparedRound = 2
	node.State().PreparedValue = qbft.Value("v1")
	node.State().LockedRound = 2
	node.State().LockedValue = qbft.Value("v1")

	proposal := qbft.ProposalMessage{
		From:   0,
		Height: 1,
		Round:  3,
		Value:  qbft.Value("v2"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{From: 1, Height: 1, Round: 3},
				{From: 2, Height: 1, Round: 3},
				{
					From:          3,
					Height:        1,
					Round:         3,
					PreparedRound: 1,
					PreparedValue: qbft.Value("v2"),
					PreparedCertificate: &qbft.PreparedCertificate{
						Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v2")},
						Prepares: []qbft.PrepareMessage{
							{From: 0, Height: 1, Round: 1, Value: qbft.Value("v2")},
							{From: 1, Height: 1, Round: 1, Value: qbft.Value("v2")},
							{From: 2, Height: 1, Round: 1, Value: qbft.Value("v2")},
						},
					},
				},
			}},
			Prepared: &qbft.PreparedCertificate{
				Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v2")},
				Prepares: []qbft.PrepareMessage{
					{From: 0, Height: 1, Round: 1, Value: qbft.Value("v2")},
					{From: 1, Height: 1, Round: 1, Value: qbft.Value("v2")},
					{From: 2, Height: 1, Round: 1, Value: qbft.Value("v2")},
				},
			},
		},
	}

	out, err := node.HandleProposal(proposal)
	if err == nil {
		t.Fatal("expected conflicting locked proposal with lower prepared round to fail")
	}
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
	if node.State().AcceptedProposal != nil {
		t.Fatalf("accepted proposal = %#v, want nil", node.State().AcceptedProposal)
	}
	if node.State().RoundState(3).Proposal != nil {
		t.Fatalf("round 3 proposal = %#v, want nil", node.State().RoundState(3).Proposal)
	}
}

func TestLockedNodeAcceptsSameValueProposalWithoutPreparedEvidence(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	node.State().Round = 2
	node.State().PreparedRound = 1
	node.State().PreparedValue = qbft.Value("v1")
	node.State().LockedRound = 1
	node.State().LockedValue = qbft.Value("v1")

	proposal := qbft.ProposalMessage{
		From:   3,
		Height: 1,
		Round:  2,
		Value:  qbft.Value("v1"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{From: 0, Height: 1, Round: 2},
				{From: 1, Height: 1, Round: 2},
				{From: 2, Height: 1, Round: 2},
			}},
		},
	}

	out, err := node.HandleProposal(proposal)
	if err != nil {
		t.Fatalf("same-value locked proposal: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("messages = %d, want 1", len(out))
	}
	prepare, ok := out[0].(qbft.PrepareMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.PrepareMessage", out[0])
	}
	if prepare.From != 0 || prepare.Height != 1 || prepare.Round != 2 || prepare.Value != qbft.Value("v1") {
		t.Fatalf("prepare = %#v, want self-prepare for locked same-value proposal", prepare)
	}
	if node.State().AcceptedProposal == nil {
		t.Fatal("accepted proposal = nil, want stored proposal")
	}
	if node.State().AcceptedProposal.Value != qbft.Value("v1") {
		t.Fatalf("accepted proposal value = %q, want v1", node.State().AcceptedProposal.Value)
	}
}

func TestLockedNodeAcceptsConflictingProposalWhenHighestPreparedRoundEqualsLocalLock(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	node.State().Round = 3
	node.State().PreparedRound = 2
	node.State().PreparedValue = qbft.Value("v1")
	node.State().LockedRound = 2
	node.State().LockedValue = qbft.Value("v1")

	proposal := qbft.ProposalMessage{
		From:   0,
		Height: 1,
		Round:  3,
		Value:  qbft.Value("v2"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				{From: 1, Height: 1, Round: 3},
				{From: 2, Height: 1, Round: 3},
				{
					From:          3,
					Height:        1,
					Round:         3,
					PreparedRound: 2,
					PreparedValue: qbft.Value("v2"),
					PreparedCertificate: &qbft.PreparedCertificate{
						Proposal: qbft.ProposalMessage{From: 3, Height: 1, Round: 2, Value: qbft.Value("v2")},
						Prepares: []qbft.PrepareMessage{
							{From: 0, Height: 1, Round: 2, Value: qbft.Value("v2")},
							{From: 1, Height: 1, Round: 2, Value: qbft.Value("v2")},
							{From: 2, Height: 1, Round: 2, Value: qbft.Value("v2")},
						},
					},
				},
			}},
			Prepared: &qbft.PreparedCertificate{
				Proposal: qbft.ProposalMessage{From: 3, Height: 1, Round: 2, Value: qbft.Value("v2")},
				Prepares: []qbft.PrepareMessage{
					{From: 0, Height: 1, Round: 2, Value: qbft.Value("v2")},
					{From: 1, Height: 1, Round: 2, Value: qbft.Value("v2")},
					{From: 2, Height: 1, Round: 2, Value: qbft.Value("v2")},
				},
			},
		},
	}

	out, err := node.HandleProposal(proposal)
	if err != nil {
		t.Fatalf("conflicting locked proposal at equal prepared round: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("messages = %d, want 1", len(out))
	}
	prepare, ok := out[0].(qbft.PrepareMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.PrepareMessage", out[0])
	}
	if prepare.From != 0 || prepare.Height != 1 || prepare.Round != 3 || prepare.Value != qbft.Value("v2") {
		t.Fatalf("prepare = %#v, want self-prepare for accepted conflicting locked proposal", prepare)
	}
	if node.State().AcceptedProposal == nil {
		t.Fatal("accepted proposal = nil, want stored proposal")
	}
	if node.State().AcceptedProposal.Value != qbft.Value("v2") {
		t.Fatalf("accepted proposal value = %q, want v2", node.State().AcceptedProposal.Value)
	}
}

func deliverToHonestNodes(t *testing.T, nodes map[qbft.NodeID]*qbft.HonestNode, targets []qbft.NodeID, message qbft.Message) []qbft.Message {
	t.Helper()

	var out []qbft.Message
	for _, target := range targets {
		emitted, err := nodes[target].HandleMessage(message)
		if err != nil {
			t.Fatalf("deliver %T to node %d: %v", message, target, err)
		}
		out = append(out, emitted...)
	}
	return out
}

func decisionValue(node *qbft.HonestNode) (qbft.Value, bool) {
	certificate, ok := node.LastDecision()
	if !ok {
		return "", false
	}
	return certificate.Proposal.Value, true
}

func TestHonestNodesNeverDecideDifferentValuesUnderEquivocation(t *testing.T) {
	validators := []qbft.NodeID{0, 1, 2, 3}
	nodes := map[qbft.NodeID]*qbft.HonestNode{
		0: qbft.NewHonestNode(0, validators),
		1: qbft.NewHonestNode(1, validators),
		2: qbft.NewHonestNode(2, validators),
	}

	roundOneProposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}
	roundOneOut := deliverToHonestNodes(t, nodes, []qbft.NodeID{0, 1, 2}, roundOneProposal)

	for _, message := range roundOneOut {
		prepare, ok := message.(qbft.PrepareMessage)
		if !ok {
			t.Fatalf("round 1 message type = %T, want qbft.PrepareMessage", message)
		}
		deliverToHonestNodes(t, nodes, []qbft.NodeID{0, 1}, prepare)
	}

	for _, id := range []qbft.NodeID{0, 1} {
		if nodes[id].State().LockedRound != 1 || nodes[id].State().LockedValue != qbft.Value("v1") {
			t.Fatalf("node %d lock = (%d, %q), want (1, v1)", id, nodes[id].State().LockedRound, nodes[id].State().LockedValue)
		}
	}
	if nodes[2].State().LockedRound != 0 {
		t.Fatalf("node 2 locked round = %d, want 0", nodes[2].State().LockedRound)
	}

	roundChangeByNode := make(map[qbft.NodeID]qbft.RoundChangeMessage, 3)
	for _, id := range []qbft.NodeID{0, 1, 2} {
		out, err := nodes[id].HandleTimeout(1)
		if err != nil {
			t.Fatalf("node %d timeout: %v", id, err)
		}
		if len(out) != 1 {
			t.Fatalf("node %d timeout messages = %d, want 1", id, len(out))
		}
		roundChange, ok := out[0].(qbft.RoundChangeMessage)
		if !ok {
			t.Fatalf("node %d timeout message type = %T, want qbft.RoundChangeMessage", id, out[0])
		}
		roundChangeByNode[id] = roundChange
	}

	prepared := roundChangeByNode[0].PreparedCertificate
	if prepared == nil {
		t.Fatal("prepared certificate = nil, want round-change prepared evidence")
	}

	lockedProposal := qbft.ProposalMessage{
		From:   3,
		Height: 1,
		Round:  2,
		Value:  qbft.Value("v1"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				roundChangeByNode[0],
				roundChangeByNode[1],
				roundChangeByNode[2],
			}},
			Prepared: prepared,
		},
	}
	conflictingProposal := qbft.ProposalMessage{
		From:   3,
		Height: 1,
		Round:  2,
		Value:  qbft.Value("v2"),
		Justification: &qbft.ProposalJustification{
			RoundChanges: qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
				roundChangeByNode[0],
				roundChangeByNode[1],
				roundChangeByNode[2],
			}},
			Prepared: prepared,
		},
	}

	roundTwoOut := deliverToHonestNodes(t, nodes, []qbft.NodeID{0, 1}, lockedProposal)
	if _, err := nodes[2].HandleMessage(conflictingProposal); err == nil {
		t.Fatal("expected node 2 to reject proposer equivocation with non-highest prepared value")
	}

	for _, message := range roundTwoOut {
		prepare, ok := message.(qbft.PrepareMessage)
		if !ok {
			t.Fatalf("round 2 message type = %T, want qbft.PrepareMessage", message)
		}
		deliverToHonestNodes(t, nodes, []qbft.NodeID{0, 1}, prepare)
	}
	byzantinePrepare := qbft.PrepareMessage{From: 3, Height: 1, Round: 2, Value: qbft.Value("v1")}
	roundTwoCommitOut := deliverToHonestNodes(t, nodes, []qbft.NodeID{0, 1}, byzantinePrepare)
	for _, message := range roundTwoCommitOut {
		commit, ok := message.(qbft.CommitMessage)
		if !ok {
			t.Fatalf("commit-phase message type = %T, want qbft.CommitMessage", message)
		}
		deliverToHonestNodes(t, nodes, []qbft.NodeID{0, 1}, commit)
	}
	byzantineCommit := qbft.CommitMessage{From: 3, Height: 1, Round: 2, Value: qbft.Value("v1")}
	deliverToHonestNodes(t, nodes, []qbft.NodeID{0, 1}, byzantineCommit)

	decidedValues := make(map[qbft.Value]struct{})
	for _, id := range []qbft.NodeID{0, 1, 2} {
		if value, ok := decisionValue(nodes[id]); ok {
			decidedValues[value] = struct{}{}
		}
	}
	if len(decidedValues) > 1 {
		t.Fatalf("honest nodes decided conflicting values: %#v", decidedValues)
	}
	if value, ok := decisionValue(nodes[0]); !ok || value != qbft.Value("v1") {
		t.Fatalf("node 0 decision = (%q, %t), want (v1, true)", value, ok)
	}
	if value, ok := decisionValue(nodes[1]); !ok || value != qbft.Value("v1") {
		t.Fatalf("node 1 decision = (%q, %t), want (v1, true)", value, ok)
	}
	if _, ok := decisionValue(nodes[2]); ok {
		t.Fatal("node 2 unexpectedly decided in split-view scenario")
	}
}
