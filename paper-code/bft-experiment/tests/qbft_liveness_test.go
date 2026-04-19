package tests

import (
	"math"
	"testing"

	"qbftsim/internal/qbft"
	"qbftsim/internal/sim"
)

func TestExponentialTimeout(t *testing.T) {
	if got := qbft.RoundTimeout(100, 3); got != 400 {
		t.Fatalf("timeout = %d, want 400", got)
	}
}

func TestRoundTimeoutStartsAtBaseForRoundOne(t *testing.T) {
	if got := qbft.RoundTimeout(100, 1); got != 100 {
		t.Fatalf("timeout = %d, want 100", got)
	}
}

func TestRoundTimeoutSaturatesAtMaxInt64AtOverflowBoundary(t *testing.T) {
	const base int64 = 1 << 62

	if got := qbft.RoundTimeout(base, 2); got != math.MaxInt64 {
		t.Fatalf("timeout = %d, want %d", got, int64(math.MaxInt64))
	}
}

func TestRoundTimeoutStaysAtMaxInt64AfterSaturation(t *testing.T) {
	if got := qbft.RoundTimeout(math.MaxInt64, 2); got != math.MaxInt64 {
		t.Fatalf("timeout = %d, want %d", got, int64(math.MaxInt64))
	}
}

func TestSchedulerOrdersEventsByTime(t *testing.T) {
	s := sim.NewScheduler()
	s.Schedule(sim.Event{At: 20, Kind: "late"})
	s.Schedule(sim.Event{At: 10, Kind: "early"})

	first, ok := s.Pop()
	if !ok {
		t.Fatal("pop ok = false, want true")
	}
	if first.At != 10 {
		t.Fatalf("first event at %d, want 10", first.At)
	}
	if first.Kind != "early" {
		t.Fatalf("first event kind = %q, want early", first.Kind)
	}
}

func TestSchedulerUsesStableTieBreakForSameTime(t *testing.T) {
	s := sim.NewScheduler()
	s.Schedule(sim.Event{At: 10, Kind: "first"})
	s.Schedule(sim.Event{At: 10, Kind: "second"})
	s.Schedule(sim.Event{At: 10, Kind: "third"})

	for i, want := range []string{"first", "second", "third"} {
		event, ok := s.Pop()
		if !ok {
			t.Fatalf("pop %d ok = false, want true", i)
		}
		if event.Kind != want {
			t.Fatalf("pop %d kind = %q, want %q", i, event.Kind, want)
		}
	}
}

func TestSchedulerEmptyReflectsQueueState(t *testing.T) {
	s := sim.NewScheduler()
	if !s.Empty() {
		t.Fatal("empty = false, want true")
	}

	s.Schedule(sim.Event{At: 1})
	if s.Empty() {
		t.Fatal("empty = true after schedule, want false")
	}

	if _, ok := s.Pop(); !ok {
		t.Fatal("pop ok = false, want true")
	}
	if !s.Empty() {
		t.Fatal("empty = false after final pop, want true")
	}
}

func TestSchedulerPopEmptyQueue(t *testing.T) {
	s := sim.NewScheduler()
	event, ok := s.Pop()
	if ok {
		t.Fatalf("pop ok = true with event %#v, want false", event)
	}
}

func TestHandleTimeoutIncrementsRoundEmitsRoundChangeAndResetsTimer(t *testing.T) {
	node := qbft.NewHonestNode(1, []qbft.NodeID{0, 1, 2, 3})
	node.State().CurrentRoundTimer = qbft.RoundTimerState{Round: 1, Active: true}

	out, err := node.HandleTimeout(1)
	if err != nil {
		t.Fatalf("handle timeout: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("messages = %d, want 1", len(out))
	}
	roundChange, ok := out[0].(qbft.RoundChangeMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.RoundChangeMessage", out[0])
	}
	if roundChange.From != 1 || roundChange.Height != 1 || roundChange.Round != 2 {
		t.Fatalf("round-change = %#v, want self round-change for height 1 round 2", roundChange)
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
	if node.State().Round != 2 {
		t.Fatalf("state round = %d, want 2", node.State().Round)
	}
	if !node.State().CurrentRoundTimer.Active {
		t.Fatal("round timer active = false, want true")
	}
	if node.State().CurrentRoundTimer.Round != 2 {
		t.Fatalf("timer round = %d, want 2", node.State().CurrentRoundTimer.Round)
	}
	stored := node.State().RoundState(2).RoundChanges[1]
	if stored != roundChange {
		t.Fatalf("stored round-change = %#v, want %#v", stored, roundChange)
	}
}

func TestHandleTimeoutIncludesPreparedCertificateInRoundChange(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}

	if _, err := node.HandleProposal(proposal); err != nil {
		t.Fatalf("handle proposal: %v", err)
	}
	for _, from := range []qbft.NodeID{0, 1, 2} {
		if _, err := node.HandlePrepare(qbft.PrepareMessage{From: from, Height: 1, Round: 1, Value: qbft.Value("v1")}); err != nil {
			t.Fatalf("handle prepare from %d: %v", from, err)
		}
	}

	out, err := node.HandleTimeout(1)
	if err != nil {
		t.Fatalf("handle timeout: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("messages = %d, want 1", len(out))
	}
	roundChange, ok := out[0].(qbft.RoundChangeMessage)
	if !ok {
		t.Fatalf("message type = %T, want qbft.RoundChangeMessage", out[0])
	}
	if roundChange.Round != 2 {
		t.Fatalf("round-change round = %d, want 2", roundChange.Round)
	}
	if roundChange.PreparedRound != 1 {
		t.Fatalf("prepared round = %d, want 1", roundChange.PreparedRound)
	}
	if roundChange.PreparedValue != qbft.Value("v1") {
		t.Fatalf("prepared value = %q, want v1", roundChange.PreparedValue)
	}
	if roundChange.PreparedCertificate == nil {
		t.Fatal("prepared certificate = nil, want quorum prepares")
	}
	if roundChange.PreparedCertificate.Proposal != proposal {
		t.Fatalf("prepared certificate proposal = %#v, want %#v", roundChange.PreparedCertificate.Proposal, proposal)
	}
	if len(roundChange.PreparedCertificate.Prepares) != 3 {
		t.Fatalf("prepared certificate prepares len = %d, want 3", len(roundChange.PreparedCertificate.Prepares))
	}
}

func TestHandleRoundChangeBuffersFutureRoundWithoutAdvancingLocalState(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	node.State().CurrentRoundTimer = qbft.RoundTimerState{Round: 1, Active: true}
	roundChange := qbft.RoundChangeMessage{From: 1, Height: 1, Round: 3}

	out, err := node.HandleRoundChange(roundChange)
	if err != nil {
		t.Fatalf("handle round-change: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("messages = %d, want 0", len(out))
	}
	if node.State().Round != 1 {
		t.Fatalf("state round = %d, want 1", node.State().Round)
	}
	if !node.State().CurrentRoundTimer.Active {
		t.Fatal("round timer active = false, want true")
	}
	if node.State().CurrentRoundTimer.Round != 1 {
		t.Fatalf("timer round = %d, want 1", node.State().CurrentRoundTimer.Round)
	}
	stored := node.State().RoundState(3).RoundChanges[1]
	if stored != roundChange {
		t.Fatalf("stored round-change = %#v, want %#v", stored, roundChange)
	}
}

func TestHandleRoundChangeIgnoresExactDuplicateFromSameSenderForHeight(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	first := qbft.RoundChangeMessage{From: 1, Height: 1, Round: 3}

	out, err := node.HandleRoundChange(first)
	if err != nil {
		t.Fatalf("first round-change: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("first messages = %d, want 0", len(out))
	}

	out, err = node.HandleRoundChange(first)
	if err != nil {
		t.Fatalf("duplicate round-change: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("duplicate messages = %d, want 0", len(out))
	}

	if stored := node.State().RoundState(3).RoundChanges[1]; stored != first {
		t.Fatalf("stored round-change = %#v, want %#v", stored, first)
	}
}

func TestHandleRoundChangeIgnoresSemanticallyIdenticalDuplicateWithPreparedCertificate(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	first := qbft.RoundChangeMessage{
		From:          1,
		Height:        1,
		Round:         3,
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
	}
	duplicate := qbft.RoundChangeMessage{
		From:          1,
		Height:        1,
		Round:         3,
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
	}

	out, err := node.HandleRoundChange(first)
	if err != nil {
		t.Fatalf("first round-change: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("first messages = %d, want 0", len(out))
	}

	out, err = node.HandleRoundChange(duplicate)
	if err != nil {
		t.Fatalf("duplicate round-change with prepared certificate: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("duplicate messages = %d, want 0", len(out))
	}

	stored := node.State().RoundState(3).RoundChanges[1]
	if stored.PreparedCertificate == nil {
		t.Fatal("stored prepared certificate = nil, want certificate")
	}
	if stored.PreparedCertificate.Proposal != duplicate.PreparedCertificate.Proposal {
		t.Fatalf("stored proposal = %#v, want %#v", stored.PreparedCertificate.Proposal, duplicate.PreparedCertificate.Proposal)
	}
}

func TestHandleRoundChangeRejectsLowerTargetAfterHigherTargetFromSameSenderForHeight(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	first := qbft.RoundChangeMessage{From: 1, Height: 1, Round: 3}

	out, err := node.HandleRoundChange(first)
	if err != nil {
		t.Fatalf("first round-change: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("first messages = %d, want 0", len(out))
	}

	out, err = node.HandleRoundChange(qbft.RoundChangeMessage{From: 1, Height: 1, Round: 2})
	if err == nil {
		t.Fatal("expected lower round-change target to fail")
	}
	if len(out) != 0 {
		t.Fatalf("messages for lower target = %d, want 0", len(out))
	}

	stored := node.State().RoundState(3).RoundChanges[1]
	if stored != first {
		t.Fatalf("stored round-change = %#v, want %#v", stored, first)
	}
	if got := len(node.State().RoundState(2).RoundChanges); got != 0 {
		t.Fatalf("round 2 round-change count = %d, want 0", got)
	}
	if node.State().Round != 1 {
		t.Fatalf("state round = %d, want 1", node.State().Round)
	}
}

func TestHandleRoundChangeIgnoresSemanticallyIdenticalDuplicateWithPermutedPreparedOrder(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	first := qbft.RoundChangeMessage{
		From:          1,
		Height:        1,
		Round:         3,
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
	}
	duplicate := qbft.RoundChangeMessage{
		From:          1,
		Height:        1,
		Round:         3,
		PreparedRound: 1,
		PreparedValue: qbft.Value("v1"),
		PreparedCertificate: &qbft.PreparedCertificate{
			Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
			Prepares: []qbft.PrepareMessage{
				{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
				{From: 0, Height: 1, Round: 1, Value: qbft.Value("v1")},
				{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")},
			},
		},
	}

	out, err := node.HandleRoundChange(first)
	if err != nil {
		t.Fatalf("first round-change: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("first messages = %d, want 0", len(out))
	}

	out, err = node.HandleRoundChange(duplicate)
	if err != nil {
		t.Fatalf("duplicate round-change with permuted prepared order: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("duplicate messages = %d, want 0", len(out))
	}
}

func TestHandleRoundChangeIgnoresOlderExactReplayAfterHigherRoundRecorded(t *testing.T) {
	node := qbft.NewHonestNode(0, []qbft.NodeID{0, 1, 2, 3})
	roundThree := qbft.RoundChangeMessage{From: 1, Height: 1, Round: 3}
	roundFive := qbft.RoundChangeMessage{From: 1, Height: 1, Round: 5}

	out, err := node.HandleRoundChange(roundThree)
	if err != nil {
		t.Fatalf("round 3 round-change: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("round 3 messages = %d, want 0", len(out))
	}

	out, err = node.HandleRoundChange(roundFive)
	if err != nil {
		t.Fatalf("round 5 round-change: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("round 5 messages = %d, want 0", len(out))
	}

	out, err = node.HandleRoundChange(roundThree)
	if err != nil {
		t.Fatalf("older exact replay after higher round: %v", err)
	}
	if len(out) != 0 {
		t.Fatalf("older replay messages = %d, want 0", len(out))
	}

	if got := node.State().HighestRoundChange(1, 1); got != 5 {
		t.Fatalf("highest round-change = %d, want 5", got)
	}
	if stored := node.State().RoundState(3).RoundChanges[1]; stored != roundThree {
		t.Fatalf("stored round 3 message = %#v, want %#v", stored, roundThree)
	}
	if stored := node.State().RoundState(5).RoundChanges[1]; stored != roundFive {
		t.Fatalf("stored round 5 message = %#v, want %#v", stored, roundFive)
	}
}

func TestValidatePreparedCertificateChecksMembershipDedupConsistencyAndQuorum(t *testing.T) {
	validators := []qbft.NodeID{0, 1, 2, 3}
	proposal := qbft.ProposalMessage{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")}
	valid := &qbft.PreparedCertificate{
		Proposal: proposal,
		Prepares: []qbft.PrepareMessage{
			{From: 0, Height: 1, Round: 1, Value: qbft.Value("v1")},
			{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")},
			{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
		},
	}
	if err := qbft.ValidatePreparedCertificate(validators, valid); err != nil {
		t.Fatalf("valid prepared certificate: %v", err)
	}

	wrongProposer := &qbft.PreparedCertificate{
		Proposal: qbft.ProposalMessage{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")},
		Prepares: []qbft.PrepareMessage{
			{From: 0, Height: 1, Round: 1, Value: qbft.Value("v1")},
			{From: 1, Height: 1, Round: 1, Value: qbft.Value("v1")},
			{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
		},
	}
	if err := qbft.ValidatePreparedCertificate(validators, wrongProposer); err == nil {
		t.Fatal("expected wrong proposer prepared certificate to fail validation")
	}

	duplicate := &qbft.PreparedCertificate{
		Proposal: proposal,
		Prepares: []qbft.PrepareMessage{
			{From: 0, Height: 1, Round: 1, Value: qbft.Value("v1")},
			{From: 0, Height: 1, Round: 1, Value: qbft.Value("v1")},
			{From: 2, Height: 1, Round: 1, Value: qbft.Value("v1")},
		},
	}
	if err := qbft.ValidatePreparedCertificate(validators, duplicate); err == nil {
		t.Fatal("expected duplicate sender prepared certificate to fail validation")
	}
}

func TestValidateRoundChangeRejectsRoundOneTarget(t *testing.T) {
	validators := []qbft.NodeID{0, 1, 2, 3}
	if err := qbft.ValidateRoundChange(validators, qbft.RoundChangeMessage{From: 1, Height: 1, Round: 1}); err == nil {
		t.Fatal("expected round-1 round-change to fail validation")
	}
}

func TestValidateRoundChangeRejectsPreparedRoundAtOrAboveTargetRound(t *testing.T) {
	validators := []qbft.NodeID{0, 1, 2, 3}
	for _, msg := range []qbft.RoundChangeMessage{
		{
			From:          1,
			Height:        1,
			Round:         3,
			PreparedRound: 3,
			PreparedValue: qbft.Value("v1"),
			PreparedCertificate: &qbft.PreparedCertificate{
				Proposal: qbft.ProposalMessage{From: 2, Height: 1, Round: 3, Value: qbft.Value("v1")},
				Prepares: []qbft.PrepareMessage{
					{From: 0, Height: 1, Round: 3, Value: qbft.Value("v1")},
					{From: 1, Height: 1, Round: 3, Value: qbft.Value("v1")},
					{From: 2, Height: 1, Round: 3, Value: qbft.Value("v1")},
				},
			},
		},
		{
			From:          1,
			Height:        1,
			Round:         3,
			PreparedRound: 4,
			PreparedValue: qbft.Value("v1"),
			PreparedCertificate: &qbft.PreparedCertificate{
				Proposal: qbft.ProposalMessage{From: 1, Height: 1, Round: 4, Value: qbft.Value("v1")},
				Prepares: []qbft.PrepareMessage{
					{From: 0, Height: 1, Round: 4, Value: qbft.Value("v1")},
					{From: 1, Height: 1, Round: 4, Value: qbft.Value("v1")},
					{From: 2, Height: 1, Round: 4, Value: qbft.Value("v1")},
				},
			},
		},
	} {
		if err := qbft.ValidateRoundChange(validators, msg); err == nil {
			t.Fatalf("expected prepared round >= target round to fail for %#v", msg)
		}
	}
}

func TestValidateRoundChangeCertificateChecksMembershipDedupConsistencyAndQuorum(t *testing.T) {
	validators := []qbft.NodeID{0, 1, 2, 3}
	valid := &qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
		{From: 0, Height: 1, Round: 4},
		{From: 1, Height: 1, Round: 4},
		{From: 2, Height: 1, Round: 4},
	}}
	if err := qbft.ValidateRoundChangeCertificate(validators, valid); err != nil {
		t.Fatalf("valid round-change certificate: %v", err)
	}

	roundOne := &qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
		{From: 0, Height: 1, Round: 1},
		{From: 1, Height: 1, Round: 1},
		{From: 2, Height: 1, Round: 1},
	}}
	if err := qbft.ValidateRoundChangeCertificate(validators, roundOne); err == nil {
		t.Fatal("expected round-1 round-change certificate to fail validation")
	}

	inconsistent := &qbft.RoundChangeCertificate{RoundChanges: []qbft.RoundChangeMessage{
		{From: 0, Height: 1, Round: 4},
		{From: 1, Height: 1, Round: 5},
		{From: 2, Height: 1, Round: 4},
	}}
	if err := qbft.ValidateRoundChangeCertificate(validators, inconsistent); err == nil {
		t.Fatal("expected inconsistent round-change certificate to fail validation")
	}
}

func TestAdvanceToNextHeightClearsPreviousHeightRoundChangeTracking(t *testing.T) {
	state := qbft.NewNodeState(0, []qbft.NodeID{0, 1, 2, 3})
	state.RecordRoundChange(1, qbft.RoundChangeMessage{From: 1, Height: 1, Round: 3})

	state.AdvanceToNextHeight()

	if got := state.HighestRoundChange(1, 1); got != 0 {
		t.Fatalf("highest round-change for old height = %d, want 0", got)
	}
	if got := state.HighestRoundChange(2, 1); got != 0 {
		t.Fatalf("highest round-change for new height = %d, want 0", got)
	}
}

func TestNamedNetworkProfilesAreAvailable(t *testing.T) {
	for _, tc := range []struct {
		name string
		want string
	}{
		{name: sim.SafetyProfileName, want: sim.SafetyProfileName},
		{name: sim.LivenessProfileName, want: sim.LivenessProfileName},
		{name: sim.StressProfileName, want: sim.StressProfileName},
	} {
		profile, ok := sim.NamedNetworkProfile(tc.name)
		if !ok {
			t.Fatalf("profile %q not found", tc.name)
		}
		if profile.Name != tc.want {
			t.Fatalf("profile name = %q, want %q", profile.Name, tc.want)
		}
	}
}

func TestLivenessProfileHonestLinksDoNotDropAfterGST(t *testing.T) {
	profile := sim.LivenessNetworkProfile()
	if profile.PostGSTDropRate <= 0 {
		t.Fatalf("liveness profile post-GST drop rate = %v, want positive value so only configured honest links get no-drop guarantee", profile.PostGSTDropRate)
	}

	net := sim.NewNetwork(profile)
	net.SetHonestNodes([]qbft.NodeID{0, 1, 2})

	for i := 0; i < 8; i++ {
		deliveries := net.BroadcastAt(500, 0, []qbft.NodeID{1, 2}, "msg")
		if len(deliveries) != 2 {
			t.Fatalf("post-GST honest deliveries = %d, want 2", len(deliveries))
		}
	}
}

func TestSafetyProfileDoesNotGetPostGSTNoDropGuarantee(t *testing.T) {
	validators := []qbft.NodeID{0, 1, 2, 3}
	net := sim.NewNetwork(sim.SafetyNetworkProfile())

	dropped := false
	for i := 0; i < 8; i++ {
		if got := len(net.BroadcastAt(500, 0, validators, "msg")); got < len(validators) {
			dropped = true
			break
		}
	}
	if !dropped {
		t.Fatal("expected at least one post-GST drop outside liveness profile")
	}
}

func TestBroadcastAtUsesAbsoluteDeliveryTimes(t *testing.T) {
	net := sim.NewNetwork(sim.NetworkProfile{MaxDelayMs: 5})
	deliveries := net.BroadcastAt(100, 0, []qbft.NodeID{0, 1, 2, 3}, "msg")
	if len(deliveries) != 4 {
		t.Fatalf("deliveries = %d, want 4", len(deliveries))
	}
	for i, delivery := range deliveries {
		if delivery.At < 100 || delivery.At > 105 {
			t.Fatalf("delivery %d at %d, want within [100,105]", i, delivery.At)
		}
	}
}

func TestRoundTimeoutEventuallyExceedsBoundedPostGSTDelay(t *testing.T) {
	profile := sim.LivenessNetworkProfile()
	if profile.PostGSTMaxDelayMs <= 0 {
		t.Fatalf("post-GST max delay = %d, want > 0", profile.PostGSTMaxDelayMs)
	}

	base := int64(10)
	exceeds := false
	for round := qbft.Round(1); round <= 16; round++ {
		if qbft.RoundTimeout(base, round) > profile.PostGSTMaxDelayMs {
			exceeds = true
			break
		}
	}
	if !exceeds {
		t.Fatalf("expected timeout growth from base %d to exceed post-GST delay bound %d", base, profile.PostGSTMaxDelayMs)
	}
}

type livenessTimeout struct {
	Node   qbft.NodeID
	Height qbft.Height
	Round  qbft.Round
}

func TestLivenessProfileNoDropAfterGSTAppliesOnlyToConfiguredHonestLinks(t *testing.T) {
	net := sim.NewNetwork(sim.NetworkProfile{
		GSTMs:                     100,
		PostGSTDropRate:           1,
		NoDropHonestLinksAfterGST: true,
	})
	net.SetHonestNodes([]qbft.NodeID{0, 1, 2})

	deliveries := net.BroadcastAt(200, 0, []qbft.NodeID{1, 2, 3}, "msg")
	if len(deliveries) != 2 {
		t.Fatalf("deliveries = %d, want 2 honest-target deliveries", len(deliveries))
	}
	if deliveries[0].To != 1 || deliveries[1].To != 2 {
		t.Fatalf("targets = [%d %d], want [1 2]", deliveries[0].To, deliveries[1].To)
	}
}

func TestImmediateGSTUsesPostGSTNoDropBehavior(t *testing.T) {
	net := sim.NewNetwork(sim.NetworkProfile{
		GSTMs:                     0,
		PostGSTDropRate:           1,
		NoDropHonestLinksAfterGST: true,
	})
	net.SetHonestNodes([]qbft.NodeID{0, 1, 2})

	deliveries := net.BroadcastAt(0, 0, []qbft.NodeID{1, 2, 3}, "msg")
	if len(deliveries) != 2 {
		t.Fatalf("deliveries = %d, want 2 honest-target deliveries with immediate GST", len(deliveries))
	}
	if deliveries[0].To != 1 || deliveries[1].To != 2 {
		t.Fatalf("targets = [%d %d], want [1 2]", deliveries[0].To, deliveries[1].To)
	}
}

func TestLivenessProfileEventuallyDecidesAfterGSTWithSilentAndDelayedProposers(t *testing.T) {
	validators := []qbft.NodeID{0, 1, 2, 3}
	honest := []qbft.NodeID{0, 1, 3}
	profile := sim.LivenessNetworkProfile()
	network := sim.NewNetwork(profile)
	network.SetHonestNodes(honest)
	scheduler := sim.NewScheduler()

	nodes := map[qbft.NodeID]*qbft.HonestNode{}
	for _, id := range honest {
		node := qbft.NewHonestNode(id, validators)
		node.State().InputValue = qbft.Value("v1")
		nodes[id] = node
	}

	const baseTimeout int64 = 10
	type proposalKey struct {
		From   qbft.NodeID
		Height qbft.Height
		Round  qbft.Round
	}
	proposalAttempts := make(map[proposalKey]struct{})
	proposalPrepares := make(map[qbft.NodeID]qbft.PrepareMessage)

	scheduleTimeout := func(at int64, nodeID qbft.NodeID, height qbft.Height, round qbft.Round) {
		scheduler.Schedule(sim.Event{At: at, Kind: "timeout", Data: livenessTimeout{Node: nodeID, Height: height, Round: round}})
	}
	broadcastMessages := func(now int64, from qbft.NodeID, messages []qbft.Message) {
		for _, message := range messages {
			scheduler.ScheduleBroadcast(network.BroadcastAt(now, from, validators, message))
		}
	}
	maybeScheduleProposal := func(now int64, nodeID qbft.NodeID) {
		node := nodes[nodeID]
		if node == nil {
			return
		}
		state := node.State()
		if qbft.Proposer(validators, state.Height, state.Round) != nodeID {
			return
		}
		if len(state.RoundState(state.Round).RoundChanges) < qbft.Quorum(len(validators)) {
			return
		}
		key := proposalKey{From: nodeID, Height: state.Height, Round: state.Round}
		if _, ok := proposalAttempts[key]; ok {
			return
		}
		if now < profile.GSTMs {
			return
		}
		if qbft.RoundTimeout(baseTimeout, state.Round) <= 3*profile.PostGSTMaxDelayMs {
			return
		}

		proposal, err := qbft.BuildProposal(state, nodeID)
		if err != nil {
			t.Fatalf("build proposal for node %d height %d round %d: %v", nodeID, state.Height, state.Round, err)
		}
		proposalAttempts[key] = struct{}{}
		scheduler.ScheduleBroadcast(network.BroadcastAt(now+profile.PostGSTMaxDelayMs, nodeID, validators, proposal))
	}

	for _, id := range honest {
		scheduleTimeout(qbft.RoundTimeout(baseTimeout, 1), id, 1, 1)
	}

	var acceptedAt int64 = -1
	for !scheduler.Empty() && len(proposalPrepares) < len(honest) {
		event, ok := scheduler.Pop()
		if !ok {
			break
		}
		switch event.Kind {
		case "timeout":
			timeout, ok := event.Data.(livenessTimeout)
			if !ok {
				t.Fatalf("timeout data type = %T, want livenessTimeout", event.Data)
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
				t.Fatalf("node %d timeout for height %d round %d at %d: %v", timeout.Node, timeout.Height, timeout.Round, event.At, err)
			}
			emitted := make([]qbft.Message, 0, len(out))
			for _, message := range out {
				roundChange, ok := message.(qbft.RoundChangeMessage)
				if !ok {
					t.Fatalf("timeout message type = %T, want qbft.RoundChangeMessage", message)
				}
				emitted = append(emitted, roundChange)
			}
			broadcastMessages(event.At, timeout.Node, emitted)
			scheduleTimeout(event.At+qbft.RoundTimeout(baseTimeout, node.State().Round), timeout.Node, node.State().Height, node.State().Round)
			maybeScheduleProposal(event.At, timeout.Node)
		case "delivery":
			delivery, ok := event.Data.(sim.Delivery)
			if !ok {
				t.Fatalf("delivery data type = %T, want sim.Delivery", event.Data)
			}
			node := nodes[delivery.To]
			if node == nil {
				continue
			}
			switch message := delivery.Payload.(type) {
			case qbft.RoundChangeMessage:
				if message.Height != node.State().Height {
					continue
				}
				if highest := node.State().HighestRoundChange(message.Height, message.From); highest != 0 && message.Round <= highest {
					continue
				}
				out, err := node.HandleMessage(message)
				if err != nil {
					t.Fatalf("deliver round-change from %d to node %d at %d: %v", message.From, delivery.To, event.At, err)
				}
				if len(out) != 0 {
					t.Fatalf("round-change delivery emitted %d messages, want 0", len(out))
				}
				maybeScheduleProposal(event.At, delivery.To)
			case qbft.ProposalMessage:
				if message.Height != node.State().Height || message.Round != node.State().Round {
					continue
				}
				out, err := node.HandleMessage(message)
				if err != nil {
					t.Fatalf("deliver proposal from %d to node %d at %d: %v", message.From, delivery.To, event.At, err)
				}
				if len(out) != 1 {
					t.Fatalf("proposal delivery emitted %d messages, want 1 prepare", len(out))
				}
				prepare, ok := out[0].(qbft.PrepareMessage)
				if !ok {
					t.Fatalf("proposal delivery message type = %T, want qbft.PrepareMessage", out[0])
				}
				proposalPrepares[delivery.To] = prepare
				if len(proposalPrepares) == len(honest) {
					acceptedAt = event.At
				}
			default:
				t.Fatalf("unexpected delivery payload type %T", delivery.Payload)
			}
		default:
			t.Fatalf("unexpected event kind %q", event.Kind)
		}
	}

	if len(proposalPrepares) != len(honest) {
		t.Fatalf("accepted proposal count = %d, want %d", len(proposalPrepares), len(honest))
	}
	if acceptedAt < profile.GSTMs {
		t.Fatalf("accepted proposal time = %d, want >= GST %d", acceptedAt, profile.GSTMs)
	}

	var acceptedRound qbft.Round
	for i, id := range honest {
		proposal := nodes[id].AcceptedProposal()
		if proposal == nil {
			t.Fatalf("node %d accepted proposal = nil, want post-GST proposal", id)
		}
		if i == 0 {
			acceptedRound = proposal.Round
		} else if proposal.Round != acceptedRound {
			t.Fatalf("node %d accepted round = %d, want %d", id, proposal.Round, acceptedRound)
		}
		if proposal.Value != qbft.Value("v1") {
			t.Fatalf("node %d accepted value = %q, want v1", id, proposal.Value)
		}
	}
	if acceptedRound <= 1 {
		t.Fatalf("accepted round = %d, want > 1 after silent proposer recovery", acceptedRound)
	}

	prepareOrder := []qbft.PrepareMessage{
		proposalPrepares[0],
		proposalPrepares[1],
		proposalPrepares[3],
	}
	commits := make([]qbft.CommitMessage, 0, len(honest))
	for _, prepare := range prepareOrder {
		for _, target := range honest {
			out, err := nodes[target].HandleMessage(prepare)
			if err != nil {
				t.Fatalf("deliver prepare from %d to node %d: %v", prepare.From, target, err)
			}
			if len(out) == 0 {
				continue
			}
			if len(out) != 1 {
				t.Fatalf("prepare delivery emitted %d messages, want at most 1 commit", len(out))
			}
			commit, ok := out[0].(qbft.CommitMessage)
			if !ok {
				t.Fatalf("prepare delivery message type = %T, want qbft.CommitMessage", out[0])
			}
			commits = append(commits, commit)
		}
	}
	if len(commits) != len(honest) {
		t.Fatalf("commit count = %d, want %d", len(commits), len(honest))
	}

	for _, commit := range commits {
		for _, target := range honest {
			if _, err := nodes[target].HandleMessage(commit); err != nil {
				t.Fatalf("deliver commit from %d to node %d: %v", commit.From, target, err)
			}
		}
	}

	for _, id := range honest {
		certificate, ok := nodes[id].LastDecision()
		if !ok {
			t.Fatalf("node %d decision = missing, want commit certificate", id)
		}
		if certificate.Proposal.Value != qbft.Value("v1") {
			t.Fatalf("node %d decided value = %q, want v1", id, certificate.Proposal.Value)
		}
		if certificate.Proposal.Round != acceptedRound {
			t.Fatalf("node %d decided round = %d, want %d", id, certificate.Proposal.Round, acceptedRound)
		}
	}
}
