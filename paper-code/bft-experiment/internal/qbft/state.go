package qbft

type NodeState struct {
	ID                             NodeID
	Validators                     []NodeID
	Height                         Height
	Round                          Round
	Step                           Step
	InputValue                     Value
	AcceptedProposal               *ProposalMessage
	PreparedRound                  Round
	PreparedValue                  Value
	LockedRound                    Round
	LockedValue                    Value
	DecidedValue                   Value
	Decided                        bool
	DecideCertificate              *CommitCertificate
	LastDecidedPreparedCertificate *PreparedCertificate
	LastDecidedHeight              Height
	PostDecisionCommitRebroadcasts map[Height]bool
	PostDecisionRoundChangeHelps   map[Height]uint8
	ObservedEquivocations          map[Round]map[NodeID][]MessageKind
	SentCommits                    map[Height]map[Round]map[Value]bool
	HighestRoundChangeBySender     map[Height]map[NodeID]Round
	CurrentRoundTimer              RoundTimerState
	RoundStates                    map[Round]*RoundState
}

type RoundTimerState struct {
	Round  Round
	Active bool
}

type RoundState struct {
	Proposal     *ProposalMessage
	Prepares     map[NodeID]PrepareMessage
	Commits      map[NodeID]CommitMessage
	RoundChanges map[NodeID]RoundChangeMessage
}

func NewNodeState(id NodeID, validators []NodeID) *NodeState {
	copiedValidators := append([]NodeID(nil), validators...)
	return &NodeState{
		ID:                             id,
		Validators:                     copiedValidators,
		Height:                         1,
		Round:                          1,
		Step:                           0,
		InputValue:                     "",
		AcceptedProposal:               nil,
		PreparedRound:                  0,
		LockedRound:                    0,
		DecidedValue:                   "",
		Decided:                        false,
		DecideCertificate:              nil,
		LastDecidedPreparedCertificate: nil,
		LastDecidedHeight:              0,
		PostDecisionCommitRebroadcasts: make(map[Height]bool),
		PostDecisionRoundChangeHelps:   make(map[Height]uint8),
		ObservedEquivocations:          make(map[Round]map[NodeID][]MessageKind),
		SentCommits:                    make(map[Height]map[Round]map[Value]bool),
		HighestRoundChangeBySender:     make(map[Height]map[NodeID]Round),
		CurrentRoundTimer:              RoundTimerState{Round: 1, Active: false},
		RoundStates:                    make(map[Round]*RoundState),
	}
}

func NewRoundState() *RoundState {
	return &RoundState{
		Prepares:     make(map[NodeID]PrepareMessage),
		Commits:      make(map[NodeID]CommitMessage),
		RoundChanges: make(map[NodeID]RoundChangeMessage),
	}
}

func (s *NodeState) RoundState(round Round) *RoundState {
	if s.RoundStates == nil {
		s.RoundStates = make(map[Round]*RoundState)
	}
	if s.RoundStates[round] == nil {
		s.RoundStates[round] = NewRoundState()
	}
	return s.RoundStates[round]
}

func (s *NodeState) RecordEquivocation(round Round, from NodeID, kind MessageKind) {
	if s.ObservedEquivocations == nil {
		s.ObservedEquivocations = make(map[Round]map[NodeID][]MessageKind)
	}
	if s.ObservedEquivocations[round] == nil {
		s.ObservedEquivocations[round] = make(map[NodeID][]MessageKind)
	}
	for _, existing := range s.ObservedEquivocations[round][from] {
		if existing == kind {
			return
		}
	}
	s.ObservedEquivocations[round][from] = append(s.ObservedEquivocations[round][from], kind)
}

func (s *NodeState) HasSentCommit(height Height, round Round, value Value) bool {
	if s.SentCommits == nil || s.SentCommits[height] == nil || s.SentCommits[height][round] == nil {
		return false
	}
	return s.SentCommits[height][round][value]
}

func (s *NodeState) MarkCommitSent(height Height, round Round, value Value) {
	if s.SentCommits == nil {
		s.SentCommits = make(map[Height]map[Round]map[Value]bool)
	}
	if s.SentCommits[height] == nil {
		s.SentCommits[height] = make(map[Round]map[Value]bool)
	}
	if s.SentCommits[height][round] == nil {
		s.SentCommits[height][round] = make(map[Value]bool)
	}
	s.SentCommits[height][round][value] = true
}

func (s *NodeState) MarkPostDecisionCommitRebroadcast(height Height) {
	if s.PostDecisionCommitRebroadcasts == nil {
		s.PostDecisionCommitRebroadcasts = make(map[Height]bool)
	}
	s.PostDecisionCommitRebroadcasts[height] = true
}

func (s *NodeState) HasPostDecisionCommitRebroadcast(height Height) bool {
	if s.PostDecisionCommitRebroadcasts == nil {
		return false
	}
	return s.PostDecisionCommitRebroadcasts[height]
}

func (s *NodeState) MarkPostDecisionRoundChangeHelp(height Height) {
	if s.PostDecisionRoundChangeHelps == nil {
		s.PostDecisionRoundChangeHelps = make(map[Height]uint8)
	}
	s.PostDecisionRoundChangeHelps[height]++
}

func (s *NodeState) PostDecisionRoundChangeHelpCount(height Height) uint8 {
	if s.PostDecisionRoundChangeHelps == nil {
		return 0
	}
	return s.PostDecisionRoundChangeHelps[height]
}

func (s *NodeState) HighestRoundChange(height Height, from NodeID) Round {
	if s.HighestRoundChangeBySender == nil || s.HighestRoundChangeBySender[height] == nil {
		return 0
	}
	return s.HighestRoundChangeBySender[height][from]
}

func (s *NodeState) RecordRoundChange(height Height, roundChange RoundChangeMessage) {
	roundState := s.RoundState(roundChange.Round)
	roundState.RoundChanges[roundChange.From] = roundChange
	if s.HighestRoundChangeBySender == nil {
		s.HighestRoundChangeBySender = make(map[Height]map[NodeID]Round)
	}
	if s.HighestRoundChangeBySender[height] == nil {
		s.HighestRoundChangeBySender[height] = make(map[NodeID]Round)
	}
	s.HighestRoundChangeBySender[height][roundChange.From] = roundChange.Round
}

func (s *NodeState) AdvanceToNextHeight() {
	oldHeight := s.Height
	s.Height++
	s.Round = 1
	s.Step = 0
	s.AcceptedProposal = nil
	s.PreparedRound = 0
	s.PreparedValue = ""
	s.LockedRound = 0
	s.LockedValue = ""
	s.Decided = false
	s.DecidedValue = ""
	s.CurrentRoundTimer = RoundTimerState{Round: s.Round, Active: false}
	s.RoundStates = make(map[Round]*RoundState)
	delete(s.HighestRoundChangeBySender, oldHeight)
}
