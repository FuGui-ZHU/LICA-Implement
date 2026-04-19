package qbft

type MessageKind uint8

const (
	MsgProposal MessageKind = iota + 1
	MsgPrepare
	MsgCommit
	MsgRoundChange
)

type Message interface {
	Type() MessageKind
}

type ProposalMessage struct {
	From          NodeID
	Height        Height
	Round         Round
	Value         Value
	Justification *ProposalJustification
}

func (m ProposalMessage) Type() MessageKind {
	return MsgProposal
}

type PrepareMessage struct {
	From   NodeID
	Height Height
	Round  Round
	Value  Value
}

func (m PrepareMessage) Type() MessageKind {
	return MsgPrepare
}

type CommitMessage struct {
	From   NodeID
	Height Height
	Round  Round
	Value  Value
}

func (m CommitMessage) Type() MessageKind {
	return MsgCommit
}

type RoundChangeMessage struct {
	From                NodeID
	Height              Height
	Round               Round
	PreparedRound       Round
	PreparedValue       Value
	PreparedCertificate *PreparedCertificate
}

func (m RoundChangeMessage) Type() MessageKind {
	return MsgRoundChange
}

type DirectedProposal struct {
	To       NodeID
	Proposal ProposalMessage
}

func (m DirectedProposal) Type() MessageKind {
	return MsgProposal
}
