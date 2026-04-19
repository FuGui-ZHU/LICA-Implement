package sim

import (
	"fmt"
	"math"
	"math/rand"

	"qbftsim/internal/qbft"
)

const (
	defaultHeightsTarget         = 20
	defaultTrialsPerScenario     = 100
	robustnessPlotTrialsPerScenario = 100
	singleTrialBaseTimeout       = int64(120)
	singleTrialMaxRounds         = 16
	singleTrialProposalSlack     = int64(1)
)

type Scenario struct {
	Validators     int
	Byzantine      int
	AttackProfile  string
	NetworkProfile NetworkProfile
	HeightsTarget  int
}

func DefaultScenario() Scenario {
	return Scenario{
		Validators:     4,
		Byzantine:      1,
		AttackProfile:  SilentAttackProfileName,
		NetworkProfile: LivenessNetworkProfile(),
		HeightsTarget:  defaultHeightsTarget,
	}
}

type Runner struct {
	scenario Scenario
}

func NewRunner(scenario Scenario) *Runner {
	if scenario.Validators <= 0 {
		scenario.Validators = 4
	}
	if scenario.Byzantine < 0 {
		scenario.Byzantine = 0
	}
	if scenario.AttackProfile == "" {
		scenario.AttackProfile = SilentAttackProfileName
	}
	if scenario.NetworkProfile.Name == "" {
		scenario.NetworkProfile = LivenessNetworkProfile()
	}
	if scenario.HeightsTarget <= 0 {
		scenario.HeightsTarget = defaultHeightsTarget
	}
	return &Runner{scenario: scenario}
}

func (r *Runner) RunSingleTrial(seed int64) (SingleTrialResult, error) {
	if r == nil {
		return SingleTrialResult{}, fmt.Errorf("runner is nil")
	}

	scenario := r.scenario
	f := qbft.MaxFaulty(scenario.Validators)
	if scenario.Byzantine >= scenario.Validators {
		return SingleTrialResult{}, fmt.Errorf("scenario requires at least one honest validator")
	}
	switch scenario.AttackProfile {
	case SilentAttackProfileName, EquivocatingPrepareAttackProfileName, BasicAttackProfileName, CompleteAttackProfileName:
	default:
		return SingleTrialResult{}, fmt.Errorf("unsupported attack profile %q", scenario.AttackProfile)
	}

	validators := makeValidatorSet(scenario.Validators)
	honest := append([]qbft.NodeID(nil), validators[scenario.Byzantine:]...)
	if len(honest) == 0 {
		return SingleTrialResult{}, fmt.Errorf("scenario requires at least one honest validator")
	}

	nodes := make(map[qbft.NodeID]*qbft.HonestNode, len(honest))
	for _, id := range honest {
		nodes[id] = qbft.NewHonestNode(id, validators)
	}

	rng := rand.New(rand.NewSource(seed))
	latencies := make([]int64, 0, scenario.HeightsTarget)
	durationMs := int64(0)
	roundChanges := 0
	safetyViolation := false
	heightsDecided := 0
	livenessFailure := false

	for height := 1; height <= scenario.HeightsTarget; height++ {
		inputValue := qbft.Value(fmt.Sprintf("trial-%d-height-%d-%d", seed, height, rng.Int63()))
		for _, node := range nodes {
			node.State().InputValue = inputValue
		}

		outcome, err := r.runHeight(seed, nodes, validators, honest)
		if err != nil {
			return SingleTrialResult{}, err
		}

		durationMs += outcome.DurationMs
		roundChanges += outcome.RoundChanges
		safetyViolation = safetyViolation || outcome.SafetyViolation
		if !outcome.Decided {
			livenessFailure = true
			break
		}

		heightsDecided++
		latencies = append(latencies, outcome.DurationMs)
	}

	success := heightsDecided == scenario.HeightsTarget && !livenessFailure && !safetyViolation

	return SingleTrialResult{
		N: scenario.Validators,
		F: f,
		B: scenario.Byzantine,

		AttackProfile:  scenario.AttackProfile,
		NetworkProfile: scenario.NetworkProfile.Name,
		Seed:           seed,

		HeightsTarget:  scenario.HeightsTarget,
		HeightsDecided: heightsDecided,
		DurationMs:     durationMs,
		Success:        success,

		ThroughputDecisionsPerSec: throughputDecisionsPerSec(heightsDecided, durationMs),
		AvgLatencyMs:              averageLatencyMs(latencies),
		P95LatencyMs:              p95LatencyMs(latencies),
		RoundChanges:              roundChanges,
		SafetyViolation:           safetyViolation,
		LivenessFailure:           livenessFailure,
	}, nil
}

func (r *Runner) runHeight(seed int64, nodes map[qbft.NodeID]*qbft.HonestNode, validators, honest []qbft.NodeID) (singleHeightOutcome, error) {
	height := nodes[honest[0]].State().Height
	profile := r.scenario.NetworkProfile
	heightStartAt := profile.GSTMs
	if heightStartAt < 0 {
		heightStartAt = 0
	}
	network := NewNetwork(profile)
	network.SetSeed(seedForHeight(seed, height))
	network.SetHonestNodes(honest)
	if r.scenario.AttackProfile == CompleteAttackProfileName {
		targets := partialProposalTargets(honest)
		network.SetSelectiveForwarder(func(from qbft.NodeID, validators []qbft.NodeID, payload any) []qbft.NodeID {
			if int(from) >= r.scenario.Byzantine {
				return validators
			}
			switch payload.(type) {
			case qbft.PrepareMessage, qbft.CommitMessage:
				return targets
			default:
				return validators
			}
		})
	}
	scheduler := NewScheduler()
	proposalAttempts := make(map[proposalKey]struct{})
	prepareAttempts := make(map[proposalKey]struct{})
	commitAttempts := make(map[proposalKey]struct{})
	roundChanges := 0
	reachedRounds := map[qbft.Round]struct{}{1: {}}
	var lastEventAt int64

	scheduleTimeout := func(at int64, nodeID qbft.NodeID, height qbft.Height, round qbft.Round) {
		scheduler.Schedule(Event{At: at, Kind: "timeout", Data: trialTimeout{Node: nodeID, Height: height, Round: round}})
	}
	scheduleMessage := func(at int64, from qbft.NodeID, message qbft.Message) {
		switch directed := message.(type) {
		case qbft.DirectedProposal:
			if network.dropAt(at, from, directed.To) {
				return
			}
			deliveryAt := at + network.delayAt(at)
			scheduler.Schedule(Event{At: deliveryAt, Kind: "delivery", Data: Delivery{From: from, To: directed.To, Payload: directed, At: deliveryAt}})
		default:
			scheduler.ScheduleBroadcast(network.BroadcastAt(at, from, validators, message))
		}
	}
	broadcastMessages := func(now int64, from qbft.NodeID, messages []qbft.Message) {
		sendAt := now + network.maxDelayAt(now) + singleTrialProposalSlack
		for _, message := range messages {
			scheduleMessage(sendAt, from, message)
		}
	}
	maybeScheduleByzantineProposal := func(now int64, state *qbft.NodeState) error {
		if state == nil {
			return nil
		}
		proposer := qbft.Proposer(validators, state.Height, state.Round)
		if int(proposer) >= r.scenario.Byzantine {
			return nil
		}
		key := proposalKey{From: proposer, Height: state.Height, Round: state.Round}
		if _, ok := proposalAttempts[key]; ok {
			return nil
		}
		if state.Round > 1 {
			if len(state.RoundState(state.Round).RoundChanges) < qbft.Quorum(len(validators)) {
				return nil
			}
			if now < profile.GSTMs {
				return nil
			}
			postGSTDelay := profile.PostGSTMaxDelayMs
			if postGSTDelay <= 0 {
				postGSTDelay = profile.MaxDelayMs
			}
			if qbft.RoundTimeout(singleTrialBaseTimeout, state.Round) <= 3*postGSTDelay {
				return nil
			}
		}
		proposal, err := qbft.BuildProposal(state, proposer)
		if err != nil {
			return fmt.Errorf("build byzantine proposal for node %d height %d round %d: %w", proposer, state.Height, state.Round, err)
		}
		proposalAttempts[key] = struct{}{}
		sendAt := now
		if state.Round > 1 {
			postGSTDelay := profile.PostGSTMaxDelayMs
			if postGSTDelay <= 0 {
				postGSTDelay = profile.MaxDelayMs
			}
			sendAt = now + postGSTDelay
		}
		for _, message := range byzantineProposalMessagesForScenario(r.scenario, proposer, proposal) {
			scheduleMessage(sendAt, proposer, message)
		}
		return nil
	}
	maybeScheduleProposal := func(now int64, nodeID qbft.NodeID) error {
		node := nodes[nodeID]
		if node == nil {
			return nil
		}
		state := node.State()
		if state.Height != height {
			return nil
		}
		if qbft.Proposer(validators, state.Height, state.Round) != nodeID {
			return nil
		}

		key := proposalKey{From: nodeID, Height: state.Height, Round: state.Round}
		if _, ok := proposalAttempts[key]; ok {
			return nil
		}

		if state.Round > 1 {
			if len(state.RoundState(state.Round).RoundChanges) < qbft.Quorum(len(validators)) {
				return nil
			}
			if now < profile.GSTMs {
				return nil
			}
			postGSTDelay := profile.PostGSTMaxDelayMs
			if postGSTDelay <= 0 {
				postGSTDelay = profile.MaxDelayMs
			}
			if qbft.RoundTimeout(singleTrialBaseTimeout, state.Round) <= 3*postGSTDelay {
				return nil
			}
		}

		proposal, err := qbft.BuildProposal(state, nodeID)
		if err != nil {
			return fmt.Errorf("build proposal for node %d height %d round %d: %w", nodeID, state.Height, state.Round, err)
		}
		proposalAttempts[key] = struct{}{}

		sendAt := now
		if state.Round > 1 {
			postGSTDelay := profile.PostGSTMaxDelayMs
			if postGSTDelay <= 0 {
				postGSTDelay = profile.MaxDelayMs
			}
			sendAt = now + postGSTDelay
		}
		if int(nodeID) < r.scenario.Byzantine {
			for _, message := range byzantineProposalMessagesForScenario(r.scenario, nodeID, proposal) {
				scheduleMessage(sendAt, nodeID, message)
			}
			return nil
		}
		scheduler.ScheduleBroadcast(network.BroadcastAt(sendAt, nodeID, validators, proposal))
		return nil
	}
	processOutputs := func(now int64, from qbft.NodeID, out []qbft.Message) {
		for _, message := range out {
			if roundChange, ok := message.(qbft.RoundChangeMessage); ok {
				if _, seen := reachedRounds[roundChange.Round]; !seen {
					reachedRounds[roundChange.Round] = struct{}{}
					roundChanges++
				}
			}
		}
		broadcastMessages(now, from, out)
	}

	for _, id := range honest {
		scheduleTimeout(heightStartAt+qbft.RoundTimeout(singleTrialBaseTimeout, 1), id, height, 1)
		if err := maybeScheduleProposal(heightStartAt, id); err != nil {
			return singleHeightOutcome{}, err
		}
		if err := maybeScheduleByzantineProposal(heightStartAt, nodes[id].State()); err != nil {
			return singleHeightOutcome{}, err
		}
	}

	deadline := heightStartAt + singleHeightDeadline(profile)
	for !scheduler.Empty() {
		event, ok := scheduler.Pop()
		if !ok {
			break
		}
		if event.At > deadline {
			return singleHeightOutcome{DurationMs: deadline - heightStartAt, RoundChanges: roundChanges}, nil
		}
		lastEventAt = event.At

		switch event.Kind {
		case "timeout":
			timeout, ok := event.Data.(trialTimeout)
			if !ok {
				return singleHeightOutcome{}, fmt.Errorf("timeout data type = %T, want trialTimeout", event.Data)
			}
			node := nodes[timeout.Node]
			if node == nil {
				continue
			}
			if node.State().Height != timeout.Height || node.State().Round != timeout.Round {
				continue
			}
			out, err := node.HandleTimeout(timeout.Round)
			if err != nil {
				return singleHeightOutcome{}, fmt.Errorf("node %d timeout for height %d round %d at %d: %w", timeout.Node, timeout.Height, timeout.Round, event.At, err)
			}
			processOutputs(event.At, timeout.Node, out)
			scheduleTimeout(event.At+qbft.RoundTimeout(singleTrialBaseTimeout, node.State().Round), timeout.Node, node.State().Height, node.State().Round)
			if err := maybeScheduleProposal(event.At, timeout.Node); err != nil {
				return singleHeightOutcome{}, err
			}
			if err := maybeScheduleByzantineProposal(event.At, node.State()); err != nil {
				return singleHeightOutcome{}, err
			}
		case "delivery":
			delivery, ok := event.Data.(Delivery)
			if !ok {
				return singleHeightOutcome{}, fmt.Errorf("delivery data type = %T, want sim.Delivery", event.Data)
			}
			node := nodes[delivery.To]
			if node == nil {
				continue
			}
			var out []qbft.Message
			var err error
			switch message := delivery.Payload.(type) {
			case qbft.RoundChangeMessage:
				if message.Height > node.State().Height {
					continue
				}
				if message.Height == node.State().Height {
					if highest := node.State().HighestRoundChange(message.Height, message.From); highest != 0 && message.Round <= highest {
						continue
					}
				}
				out, err = node.HandleMessage(message)
				if err != nil {
					return singleHeightOutcome{}, fmt.Errorf("deliver round-change from %d to node %d at %d: %w", message.From, delivery.To, event.At, err)
				}
				processOutputs(event.At, delivery.To, out)
				if err := maybeScheduleProposal(event.At, delivery.To); err != nil {
					return singleHeightOutcome{}, err
				}
				if err := maybeScheduleByzantineProposal(event.At, node.State()); err != nil {
					return singleHeightOutcome{}, err
				}
			case qbft.ProposalMessage:
				if message.Height != node.State().Height || message.Round != node.State().Round {
					continue
				}
				out, err = node.HandleMessage(message)
				if err != nil {
					if int(message.From) < r.scenario.Byzantine && shouldIgnoreByzantineProposalError(node.State(), message) {
						continue
					}
					return singleHeightOutcome{}, fmt.Errorf("deliver proposal from %d to node %d at %d: %w", message.From, delivery.To, event.At, err)
				}
				processOutputs(event.At, delivery.To, out)
				if int(message.From) < r.scenario.Byzantine {
					key := proposalKey{From: message.From, Height: message.Height, Round: message.Round}
					if _, seen := prepareAttempts[key]; !seen {
						prepareAttempts[key] = struct{}{}
						for _, prepare := range byzantinePrepareMessagesForScenario(r.scenario, message.From, message) {
							scheduleMessage(event.At, message.From, prepare)
						}
					}
					if _, seen := commitAttempts[key]; !seen {
						commitAttempts[key] = struct{}{}
						for _, commit := range byzantineCommitMessagesForScenario(r.scenario, message.From, message) {
							scheduleMessage(event.At, message.From, commit)
						}
					}
				}
			case qbft.DirectedProposal:
				if message.Proposal.Height != node.State().Height || message.Proposal.Round != node.State().Round {
					continue
				}
				out, err = node.HandleMessage(message)
				if err != nil {
					if int(message.Proposal.From) < r.scenario.Byzantine && shouldIgnoreByzantineProposalError(node.State(), message.Proposal) {
						continue
					}
					return singleHeightOutcome{}, fmt.Errorf("deliver directed proposal from %d to node %d at %d: %w", message.Proposal.From, delivery.To, event.At, err)
				}
				processOutputs(event.At, delivery.To, out)
				if int(message.Proposal.From) < r.scenario.Byzantine {
					key := proposalKey{From: message.Proposal.From, Height: message.Proposal.Height, Round: message.Proposal.Round}
					if _, seen := prepareAttempts[key]; !seen {
						prepareAttempts[key] = struct{}{}
						for _, prepare := range byzantinePrepareMessagesForScenario(r.scenario, message.Proposal.From, message.Proposal) {
							scheduleMessage(event.At, message.Proposal.From, prepare)
						}
					}
					if _, seen := commitAttempts[key]; !seen {
						commitAttempts[key] = struct{}{}
						for _, commit := range byzantineCommitMessagesForScenario(r.scenario, message.Proposal.From, message.Proposal) {
							scheduleMessage(event.At, message.Proposal.From, commit)
						}
					}
				}
			case qbft.PrepareMessage:
				if message.Height != node.State().Height || message.Round != node.State().Round {
					continue
				}
				proposal := node.State().RoundState(message.Round).Proposal
				if proposal == nil {
					continue
				}
				if message.Value != proposal.Value {
					continue
				}
				out, err = node.HandleMessage(message)
				if err != nil {
					return singleHeightOutcome{}, fmt.Errorf("deliver prepare from %d to node %d at %d: %w", message.From, delivery.To, event.At, err)
				}
				processOutputs(event.At, delivery.To, out)
			case qbft.CommitMessage:
				if message.Height > node.State().Height {
					continue
				}
				if message.Height == node.State().Height && message.Round != node.State().Round {
					continue
				}
				if message.Height == node.State().Height {
					proposal := node.State().RoundState(message.Round).Proposal
					if proposal == nil {
						continue
					}
					if message.Value != proposal.Value {
						continue
					}
				}
				out, err = node.HandleMessage(message)
				if err != nil {
					return singleHeightOutcome{}, fmt.Errorf("deliver commit from %d to node %d at %d: %w", message.From, delivery.To, event.At, err)
				}
				processOutputs(event.At, delivery.To, out)
			default:
				return singleHeightOutcome{}, fmt.Errorf("unexpected delivery payload type %T", delivery.Payload)
			}
		default:
			return singleHeightOutcome{}, fmt.Errorf("unexpected event kind %q", event.Kind)
		}

		decisions := collectHeightDecisions(nodes, honest, height)
		if decisions.SafetyViolation || decisions.AllDecided {
			return singleHeightOutcome{
				Decided:         decisions.AllDecided,
				DurationMs:      event.At - heightStartAt,
				RoundChanges:    roundChanges,
				SafetyViolation: decisions.SafetyViolation,
			}, nil
		}
	}

	duration := lastEventAt - heightStartAt
	if duration <= 0 {
		duration = singleTrialProposalSlack
	}
	return singleHeightOutcome{DurationMs: duration, RoundChanges: roundChanges}, nil
}

func seedForHeight(seed int64, height qbft.Height) int64 {
	return seed*1000 + int64(height)
}

func makeValidatorSet(n int) []qbft.NodeID {
	validators := make([]qbft.NodeID, n)
	for i := range validators {
		validators[i] = qbft.NodeID(i)
	}
	return validators
}

func byzantineAttackValue(label string, height qbft.Height, round qbft.Round) qbft.Value {
	return qbft.Value(fmt.Sprintf("%s-h%d-r%d", label, height, round))
}

func strategyForScenario(scenario Scenario, height qbft.Height, round qbft.Round) (qbft.ByzantineStrategy, bool) {
	if scenario.Byzantine <= 0 || scenario.Validators <= 0 {
		return nil, false
	}

	switch scenario.AttackProfile {
	case SilentAttackProfileName:
		return qbft.NewSilentStrategy(), true
	case EquivocatingPrepareAttackProfileName, BasicAttackProfileName:
		return qbft.NewEquivocatingPrepareStrategy(
			byzantineAttackValue("prepare-left", height, round),
			byzantineAttackValue("prepare-right", height, round),
		), true
	case CompleteAttackProfileName:
		return qbft.NewCompositeStrategy(
			completeProposalStrategyForScenario(scenario, height, round),
			qbft.NewEquivocatingPrepareStrategy(
				byzantineAttackValue("complete-prepare-left", height, round),
				byzantineAttackValue("complete-prepare-right", height, round),
			),
			qbft.NewEquivocatingCommitStrategy(
				byzantineAttackValue("complete-commit-left", height, round),
				byzantineAttackValue("complete-commit-right", height, round),
			),
		), true
	default:
		return nil, false
	}
}

func completeProposalStrategyForScenario(scenario Scenario, height qbft.Height, round qbft.Round) qbft.ByzantineStrategy {
	validators := makeValidatorSet(scenario.Validators)
	proposer := qbft.Proposer(validators, height, round)
	if int(proposer) >= scenario.Byzantine {
		return nil
	}
	if round == 1 && height%3 == 0 {
		return qbft.NewSilentProposerStrategy()
	}

	honest := append([]qbft.NodeID(nil), validators[scenario.Byzantine:]...)
	if round == 2 {
		return qbft.NewPartialProposalStrategy(partialProposalTargets(honest), byzantineAttackValue("proposal-partial", height, round))
	}
	if round == 4 {
		return qbft.NewInvalidProposalStrategy(byzantineAttackValue("proposal-invalid", height, round))
	}
	leftTargets, rightTargets := splitProposalTargets(honest, height, round)
	return qbft.NewSplitProposalStrategy(leftTargets, rightTargets)
}

func partialProposalTargets(honest []qbft.NodeID) []qbft.NodeID {
	if len(honest) == 0 {
		return nil
	}
	count := (len(honest) + 1) / 2
	return append([]qbft.NodeID(nil), honest[:count]...)
}

func splitProposalTargets(honest []qbft.NodeID, height qbft.Height, round qbft.Round) (map[qbft.NodeID]qbft.Value, map[qbft.NodeID]qbft.Value) {
	left := make(map[qbft.NodeID]qbft.Value)
	right := make(map[qbft.NodeID]qbft.Value)
	leftValue := byzantineAttackValue("proposal-left", height, round)
	rightValue := byzantineAttackValue("proposal-right", height, round)
	cut := (len(honest) + 1) / 2
	for i, id := range honest {
		if i < cut {
			left[id] = leftValue
			continue
		}
		right[id] = rightValue
	}
	if len(right) == 0 && len(honest) > 1 {
		last := honest[len(honest)-1]
		delete(left, last)
		right[last] = rightValue
	}
	return left, right
}

func byzantinePrepareMessagesForScenario(scenario Scenario, byzantine qbft.NodeID, proposal qbft.ProposalMessage) []qbft.Message {
	strategy, ok := strategyForScenario(scenario, proposal.Height, proposal.Round)
	if !ok {
		return nil
	}
	messages := strategy.OnPreparePhase(qbft.ByzantineContext{From: byzantine, Height: proposal.Height, Round: proposal.Round})
	if len(messages) == 0 {
		return nil
	}
	prepareMessages := make([]qbft.Message, 0, len(messages))
	matchedProposal := false
	for _, message := range messages {
		prepare, ok := message.(qbft.PrepareMessage)
		if !ok {
			continue
		}
		if !matchedProposal {
			prepare.Value = proposal.Value
			matchedProposal = true
		}
		prepareMessages = append(prepareMessages, prepare)
	}
	if len(prepareMessages) == 0 {
		return nil
	}
	return prepareMessages
}

func byzantineCommitMessagesForScenario(scenario Scenario, byzantine qbft.NodeID, proposal qbft.ProposalMessage) []qbft.Message {
	strategy, ok := strategyForScenario(scenario, proposal.Height, proposal.Round)
	if !ok {
		return nil
	}
	messages := strategy.OnCommitPhase(qbft.ByzantineContext{From: byzantine, Height: proposal.Height, Round: proposal.Round})
	if len(messages) == 0 {
		return nil
	}
	commitMessages := make([]qbft.Message, 0, len(messages))
	matchedProposal := false
	for _, message := range messages {
		commit, ok := message.(qbft.CommitMessage)
		if !ok {
			continue
		}
		if !matchedProposal {
			commit.Value = proposal.Value
			matchedProposal = true
		}
		commitMessages = append(commitMessages, commit)
	}
	if len(commitMessages) == 0 {
		return nil
	}
	return commitMessages
}

func byzantineProposalMessagesForScenario(scenario Scenario, byzantine qbft.NodeID, baseProposal qbft.ProposalMessage) []qbft.Message {
	strategy, ok := strategyForScenario(scenario, baseProposal.Height, baseProposal.Round)
	if !ok {
		return nil
	}
	messages := strategy.OnProposalPhase(qbft.ByzantineContext{From: byzantine, Height: baseProposal.Height, Round: baseProposal.Round})
	if len(messages) == 0 {
		return nil
	}
	out := make([]qbft.Message, 0, len(messages))
	for _, message := range messages {
		directed, ok := message.(qbft.DirectedProposal)
		if !ok {
			out = append(out, message)
			continue
		}
		directed.Proposal.From = baseProposal.From
		directed.Proposal.Height = baseProposal.Height
		directed.Proposal.Round = baseProposal.Round
		directed.Proposal.Justification = baseProposal.Justification
		if baseProposal.Justification != nil && baseProposal.Justification.Prepared != nil {
			directed.Proposal.Value = baseProposal.Value
		}
		out = append(out, directed)
	}
	return out
}

func shouldIgnoreByzantineProposalError(state *qbft.NodeState, proposal qbft.ProposalMessage) bool {
	if state == nil {
		return false
	}
	if err := qbft.ValidateProposalBasic(state, proposal); err != nil {
		return true
	}
	if err := qbft.ValidateProposalLock(state, proposal); err != nil {
		return true
	}
	return false
}

func singleHeightDeadline(profile NetworkProfile) int64 {
	deadline := profile.GSTMs
	if deadline < 0 {
		deadline = 0
	}
	for round := qbft.Round(1); round <= singleTrialMaxRounds; round++ {
		deadline += qbft.RoundTimeout(singleTrialBaseTimeout, round)
	}
	postGSTDelay := profile.PostGSTMaxDelayMs
	if postGSTDelay <= 0 {
		postGSTDelay = profile.MaxDelayMs
	}
	if postGSTDelay > 0 {
		deadline += 4 * postGSTDelay
	}
	if deadline <= 0 {
		deadline = singleTrialProposalSlack
	}
	return deadline
}

func (r *Runner) RunExperiment() ([]SingleTrialResult, []SummaryResult, error) {
	if r == nil {
		return nil, nil, fmt.Errorf("runner is nil")
	}
	return runScenarioBatch(experimentScenarioMatrix(r.scenario), defaultTrialsPerScenario)
}

func (r *Runner) RunRobustnessPlotExperiment() ([]SingleTrialResult, []SummaryResult, error) {
	if r == nil {
		return nil, nil, fmt.Errorf("runner is nil")
	}
	return runScenarioBatch(robustnessPlotScenarioMatrix(r.scenario), robustnessPlotTrialsPerScenario)
}

func runScenarioBatch(matrix []Scenario, trialsPerScenario int) ([]SingleTrialResult, []SummaryResult, error) {
	if trialsPerScenario <= 0 {
		return nil, nil, fmt.Errorf("trials per scenario must be positive")
	}
	raw := make([]SingleTrialResult, 0, len(matrix)*trialsPerScenario)
	summary := make([]SummaryResult, 0, len(matrix))
	for _, scenario := range matrix {
		trials := make([]SingleTrialResult, 0, trialsPerScenario)
		for seed := int64(1); seed <= int64(trialsPerScenario); seed++ {
			trial, err := NewRunner(scenario).RunSingleTrial(seed)
			if err != nil {
				return nil, nil, err
			}
			trials = append(trials, trial)
			raw = append(raw, trial)
		}
		summary = append(summary, summarizeTrials(trials))
	}
	return raw, summary, nil
}

func experimentScenarioMatrix(base Scenario) []Scenario {
	attackProfiles := []string{
		BasicAttackProfileName,
		CompleteAttackProfileName,
	}
	networkProfiles := []NetworkProfile{
		SafetyNetworkProfile(),
		LivenessNetworkProfile(),
		StressNetworkProfile(),
	}
	validatorCounts := []int{4, 7, 10, 13, 16}

	matrix := make([]Scenario, 0)
	for _, n := range validatorCounts {
		f := qbft.MaxFaulty(n)
		for b := 0; b <= f+1; b++ {
			for _, attackProfile := range attackProfiles {
				for _, networkProfile := range networkProfiles {
					scenario := base
					scenario.Validators = n
					scenario.Byzantine = b
					scenario.AttackProfile = attackProfile
					scenario.NetworkProfile = networkProfile
					if scenario.HeightsTarget <= 0 {
						scenario.HeightsTarget = defaultHeightsTarget
					}
					matrix = append(matrix, scenario)
				}
			}
		}
	}
	return matrix
}

func robustnessPlotScenarioMatrix(base Scenario) []Scenario {
	validatorCounts := []int{4, 8, 12, 16, 20, 24}
	matrix := make([]Scenario, 0)
	for _, n := range validatorCounts {
		f := qbft.MaxFaulty(n)
		for b := 0; b <= f+1; b++ {
			scenario := base
			scenario.Validators = n
			scenario.Byzantine = b
			scenario.AttackProfile = CompleteAttackProfileName
			scenario.NetworkProfile = LivenessNetworkProfile()
			if scenario.HeightsTarget <= 0 {
				scenario.HeightsTarget = defaultHeightsTarget
			}
			matrix = append(matrix, scenario)
		}
	}
	return matrix
}

func summarizeTrials(trials []SingleTrialResult) SummaryResult {
	if len(trials) == 0 {
		return SummaryResult{}
	}

	latencies := make([]int64, 0, len(trials))
	successSamples := make([]float64, 0, len(trials))
	throughputSamples := make([]float64, 0, len(trials))
	latencySamples := make([]float64, 0, len(trials))
	successes := 0
	safetyViolations := 0
	livenessFailures := 0
	var throughputTotal float64
	var latencyTotal float64
	var roundChangesTotal int64
	for _, trial := range trials {
		successValue := 0.0
		if trial.Success {
			successes++
			successValue = 1.0
		}
		successSamples = append(successSamples, successValue)
		if trial.SafetyViolation {
			safetyViolations++
		}
		if trial.LivenessFailure {
			livenessFailures++
		}
		throughputTotal += trial.ThroughputDecisionsPerSec
		latencyTotal += trial.AvgLatencyMs
		roundChangesTotal += int64(trial.RoundChanges)
		throughputSamples = append(throughputSamples, trial.ThroughputDecisionsPerSec)
		latencySamples = append(latencySamples, trial.AvgLatencyMs)
		latencies = append(latencies, int64(trial.P95LatencyMs))
	}

	trialCount := float64(len(trials))
	successRate := float64(successes) / trialCount
	meanThroughput := throughputTotal / trialCount
	meanLatency := latencyTotal / trialCount
	first := trials[0]
	return SummaryResult{
		N:                   first.N,
		F:                   first.F,
		B:                   first.B,
		AttackProfile:       first.AttackProfile,
		NetworkProfile:      first.NetworkProfile,
		Trials:              len(trials),
		SuccessRate:         successRate,
		SuccessRateVariance: populationVariance(successSamples, successRate),
		SuccessRateStddev:   populationStddev(successSamples, successRate),
		MeanThroughput:      meanThroughput,
		ThroughputVariance:  populationVariance(throughputSamples, meanThroughput),
		ThroughputStddev:    populationStddev(throughputSamples, meanThroughput),
		MeanLatencyMs:       meanLatency,
		LatencyVarianceMs:   populationVariance(latencySamples, meanLatency),
		LatencyStddevMs:     populationStddev(latencySamples, meanLatency),
		P95LatencyMs:        p95LatencyMs(latencies),
		MeanRoundChanges:    float64(roundChangesTotal) / trialCount,
		SafetyViolations:    safetyViolations,
		LivenessFailures:    livenessFailures,
	}
}

func populationVariance(samples []float64, mean float64) float64 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, sample := range samples {
		delta := sample - mean
		sum += delta * delta
	}
	return sum / float64(len(samples))
}

func populationStddev(samples []float64, mean float64) float64 {
	return math.Sqrt(populationVariance(samples, mean))
}

