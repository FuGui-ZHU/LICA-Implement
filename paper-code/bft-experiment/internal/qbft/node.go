package qbft

import "fmt"

type HonestNode struct {
	id    NodeID
	state *NodeState
}

func NewHonestNode(id NodeID, validators []NodeID) *HonestNode {
	return &HonestNode{
		id:    id,
		state: NewNodeState(id, validators),
	}
}

func (n *HonestNode) State() *NodeState {
	return n.state
}

func (n *HonestNode) AcceptedProposal() *ProposalMessage {
	return n.state.AcceptedProposal
}

func (n *HonestNode) HandleProposal(proposal ProposalMessage) ([]Message, error) {
	return HandleProposal(n.state, n.id, proposal)
}

func (n *HonestNode) HandlePrepare(prepare PrepareMessage) ([]Message, error) {
	return HandlePrepare(n.state, n.id, prepare)
}

func (n *HonestNode) HandleCommit(commit CommitMessage) ([]Message, error) {
	return HandleCommit(n.state, n.id, commit)
}

func (n *HonestNode) HandleRoundChange(roundChange RoundChangeMessage) ([]Message, error) {
	return HandleRoundChange(n.state, n.id, roundChange)
}

func (n *HonestNode) HandleTimeout(round Round) ([]Message, error) {
	return HandleTimeout(n.state, n.id, round)
}

func (n *HonestNode) HandleMessage(message Message) ([]Message, error) {
	switch m := message.(type) {
	case ProposalMessage:
		return n.HandleProposal(m)
	case DirectedProposal:
		if m.To != n.id {
			return nil, fmt.Errorf("directed proposal target %d does not match node %d", m.To, n.id)
		}
		return n.HandleProposal(m.Proposal)
	case PrepareMessage:
		return n.HandlePrepare(m)
	case CommitMessage:
		return n.HandleCommit(m)
	case RoundChangeMessage:
		return n.HandleRoundChange(m)
	default:
		return nil, fmt.Errorf("unsupported message type %T", message)
	}
}

func (n *HonestNode) LastDecision() (*CommitCertificate, bool) {
	if n.state.DecideCertificate == nil {
		return nil, false
	}
	return n.state.DecideCertificate, true
}
