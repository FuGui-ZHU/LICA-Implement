package qbft

import "sort"

type ByzantineContext struct {
	From   NodeID
	Height Height
	Round  Round
}

type ByzantineStrategy interface {
	OnProposalPhase(ByzantineContext) []Message
	OnPreparePhase(ByzantineContext) []Message
	OnCommitPhase(ByzantineContext) []Message
}

type CompositeStrategy struct {
	proposal ByzantineStrategy
	prepare  ByzantineStrategy
	commit   ByzantineStrategy
}

func NewCompositeStrategy(proposal, prepare, commit ByzantineStrategy) CompositeStrategy {
	return CompositeStrategy{proposal: proposal, prepare: prepare, commit: commit}
}

func (s CompositeStrategy) OnProposalPhase(ctx ByzantineContext) []Message {
	if s.proposal == nil {
		return nil
	}
	return s.proposal.OnProposalPhase(ctx)
}

func (s CompositeStrategy) OnPreparePhase(ctx ByzantineContext) []Message {
	if s.prepare == nil {
		return nil
	}
	return s.prepare.OnPreparePhase(ctx)
}

func (s CompositeStrategy) OnCommitPhase(ctx ByzantineContext) []Message {
	if s.commit == nil {
		return nil
	}
	return s.commit.OnCommitPhase(ctx)
}

type SilentStrategy struct{}

func NewSilentStrategy() SilentStrategy {
	return SilentStrategy{}
}

func (SilentStrategy) OnProposalPhase(ByzantineContext) []Message {
	return nil
}

func (SilentStrategy) OnPreparePhase(ByzantineContext) []Message {
	return nil
}

func (SilentStrategy) OnCommitPhase(ByzantineContext) []Message {
	return nil
}

type EquivocatingPrepareStrategy struct {
	left  Value
	right Value
}

func NewEquivocatingPrepareStrategy(left, right Value) EquivocatingPrepareStrategy {
	return EquivocatingPrepareStrategy{left: left, right: right}
}

func (s EquivocatingPrepareStrategy) OnProposalPhase(ByzantineContext) []Message {
	return nil
}

func (s EquivocatingPrepareStrategy) OnPreparePhase(ctx ByzantineContext) []Message {
	return []Message{
		PrepareMessage{From: ctx.From, Height: ctx.Height, Round: ctx.Round, Value: s.left},
		PrepareMessage{From: ctx.From, Height: ctx.Height, Round: ctx.Round, Value: s.right},
	}
}

func (s EquivocatingPrepareStrategy) OnCommitPhase(ByzantineContext) []Message {
	return nil
}

type EquivocatingCommitStrategy struct {
	left  Value
	right Value
}

func NewEquivocatingCommitStrategy(left, right Value) EquivocatingCommitStrategy {
	return EquivocatingCommitStrategy{left: left, right: right}
}

func (s EquivocatingCommitStrategy) OnProposalPhase(ByzantineContext) []Message {
	return nil
}

func (s EquivocatingCommitStrategy) OnPreparePhase(ByzantineContext) []Message {
	return nil
}

func (s EquivocatingCommitStrategy) OnCommitPhase(ctx ByzantineContext) []Message {
	return []Message{
		CommitMessage{From: ctx.From, Height: ctx.Height, Round: ctx.Round, Value: s.left},
		CommitMessage{From: ctx.From, Height: ctx.Height, Round: ctx.Round, Value: s.right},
	}
}

type InvalidProposalStrategy struct {
	value Value
}

func NewInvalidProposalStrategy(value Value) InvalidProposalStrategy {
	return InvalidProposalStrategy{value: value}
}

func (s InvalidProposalStrategy) OnProposalPhase(ctx ByzantineContext) []Message {
	return []Message{ProposalMessage{From: ctx.From, Height: ctx.Height, Round: ctx.Round, Value: s.value}}
}

func (s InvalidProposalStrategy) OnPreparePhase(ByzantineContext) []Message {
	return nil
}

func (s InvalidProposalStrategy) OnCommitPhase(ByzantineContext) []Message {
	return nil
}

type SilentProposerStrategy struct{}

func NewSilentProposerStrategy() SilentProposerStrategy {
	return SilentProposerStrategy{}
}

func (SilentProposerStrategy) OnProposalPhase(ByzantineContext) []Message {
	return nil
}

func (SilentProposerStrategy) OnPreparePhase(ByzantineContext) []Message {
	return nil
}

func (SilentProposerStrategy) OnCommitPhase(ByzantineContext) []Message {
	return nil
}

type PartialProposalStrategy struct {
	targets []NodeID
	value   Value
}

func NewPartialProposalStrategy(targets []NodeID, value Value) PartialProposalStrategy {
	copied := append([]NodeID(nil), targets...)
	sort.Slice(copied, func(i, j int) bool {
		return copied[i] < copied[j]
	})
	unique := copied[:0]
	for _, id := range copied {
		if len(unique) > 0 && unique[len(unique)-1] == id {
			continue
		}
		unique = append(unique, id)
	}
	return PartialProposalStrategy{targets: append([]NodeID(nil), unique...), value: value}
}

func (s PartialProposalStrategy) OnProposalPhase(ctx ByzantineContext) []Message {
	out := make([]Message, 0, len(s.targets))
	for _, id := range s.targets {
		out = append(out, DirectedProposal{To: id, Proposal: ProposalMessage{From: ctx.From, Height: ctx.Height, Round: ctx.Round, Value: s.value}})
	}
	return out
}

func (PartialProposalStrategy) OnPreparePhase(ByzantineContext) []Message {
	return nil
}

func (PartialProposalStrategy) OnCommitPhase(ByzantineContext) []Message {
	return nil
}

type SplitProposalStrategy struct {
	leftTargets  map[NodeID]Value
	rightTargets map[NodeID]Value
}

func NewSplitProposalStrategy(leftTargets, rightTargets map[NodeID]Value) SplitProposalStrategy {
	leftCopy := make(map[NodeID]Value, len(leftTargets))
	for id, value := range leftTargets {
		leftCopy[id] = value
	}
	rightCopy := make(map[NodeID]Value, len(rightTargets))
	for id, value := range rightTargets {
		rightCopy[id] = value
	}
	return SplitProposalStrategy{leftTargets: leftCopy, rightTargets: rightCopy}
}

func (s SplitProposalStrategy) OnProposalPhase(ctx ByzantineContext) []Message {
	out := make([]Message, 0, len(s.leftTargets)+len(s.rightTargets))
	for _, id := range sortedTargetIDs(s.leftTargets) {
		out = append(out, DirectedProposal{To: id, Proposal: ProposalMessage{From: ctx.From, Height: ctx.Height, Round: ctx.Round, Value: s.leftTargets[id]}})
	}
	for _, id := range sortedTargetIDs(s.rightTargets) {
		out = append(out, DirectedProposal{To: id, Proposal: ProposalMessage{From: ctx.From, Height: ctx.Height, Round: ctx.Round, Value: s.rightTargets[id]}})
	}
	return out
}

func sortedTargetIDs(targets map[NodeID]Value) []NodeID {
	ids := make([]NodeID, 0, len(targets))
	for id := range targets {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return ids[i] < ids[j]
	})
	return ids
}

func (s SplitProposalStrategy) OnPreparePhase(ByzantineContext) []Message {
	return nil
}

func (s SplitProposalStrategy) OnCommitPhase(ByzantineContext) []Message {
	return nil
}
