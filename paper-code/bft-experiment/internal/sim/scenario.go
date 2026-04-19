package sim

const (
	SilentAttackProfileName              = "silent"
	EquivocatingPrepareAttackProfileName = "equivocating_prepare"
	BasicAttackProfileName               = "basic_attack_group"
	CompleteAttackProfileName            = "complete_attack_group"

	SafetyProfileName   = "safety_profile"
	LivenessProfileName = "liveness_profile"
	StressProfileName   = "stress_profile"
)

func SafetyNetworkProfile() NetworkProfile {
	return NetworkProfile{
		Name:       SafetyProfileName,
		GSTMs:      250,
		MaxDelayMs: 30,
		DropRate:   0.35,

		PreGSTMaxDelayMs:  30,
		PostGSTMaxDelayMs: 10,
		PreGSTDropRate:    0.35,
		PostGSTDropRate:   0.35,
	}
}

func LivenessNetworkProfile() NetworkProfile {
	return NetworkProfile{
		Name:       LivenessProfileName,
		GSTMs:      250,
		MaxDelayMs: 30,
		DropRate:   0.35,

		PreGSTMaxDelayMs:          30,
		PostGSTMaxDelayMs:         20,
		PreGSTDropRate:            0.35,
		PostGSTDropRate:           0.35,
		NoDropHonestLinksAfterGST: true,
	}
}

func StressNetworkProfile() NetworkProfile {
	return NetworkProfile{
		Name:       StressProfileName,
		GSTMs:      400,
		MaxDelayMs: 80,
		DropRate:   0.5,

		PreGSTMaxDelayMs:  80,
		PostGSTMaxDelayMs: 40,
		PreGSTDropRate:    0.5,
		PostGSTDropRate:   0.1,
	}
}

func NamedNetworkProfile(name string) (NetworkProfile, bool) {
	switch name {
	case SafetyProfileName:
		return SafetyNetworkProfile(), true
	case LivenessProfileName:
		return LivenessNetworkProfile(), true
	case StressProfileName:
		return StressNetworkProfile(), true
	default:
		return NetworkProfile{}, false
	}
}
