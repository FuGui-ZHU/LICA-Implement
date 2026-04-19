package sim

import (
	"math/rand"

	"qbftsim/internal/qbft"
)

type NetworkProfile struct {
	Name string

	MaxDelayMs int64
	DropRate   float64

	GSTMs      int64
	PreGSTMaxDelayMs  int64
	PostGSTMaxDelayMs int64
	PreGSTDropRate    float64
	PostGSTDropRate   float64

	NoDropHonestLinksAfterGST bool
}

type Delivery struct {
	From    qbft.NodeID
	To      qbft.NodeID
	Payload any
	At      int64
}

type SelectiveForwarder func(from qbft.NodeID, validators []qbft.NodeID, payload any) []qbft.NodeID

type Network struct {
	profile    NetworkProfile
	rng        *rand.Rand
	forwarder  SelectiveForwarder
	honestNodes map[qbft.NodeID]struct{}
}

func NewNetwork(profile NetworkProfile) *Network {
	return &Network{
		profile: profile,
		rng:     rand.New(rand.NewSource(1)),
	}
}

func (n *Network) SetSeed(seed int64) {
	n.rng = rand.New(rand.NewSource(seed))
}

func (n *Network) SetSelectiveForwarder(forwarder SelectiveForwarder) {
	n.forwarder = forwarder
}

func (n *Network) SetHonestNodes(nodes []qbft.NodeID) {
	n.honestNodes = make(map[qbft.NodeID]struct{}, len(nodes))
	for _, id := range nodes {
		n.honestNodes[id] = struct{}{}
	}
}

func (n *Network) Broadcast(from qbft.NodeID, validators []qbft.NodeID, payload any) []Delivery {
	return n.BroadcastAt(0, from, validators, payload)
}

func (n *Network) BroadcastAt(now int64, from qbft.NodeID, validators []qbft.NodeID, payload any) []Delivery {
	targets := append([]qbft.NodeID(nil), validators...)
	if n.forwarder != nil {
		targets = append([]qbft.NodeID(nil), n.forwarder(from, validators, payload)...)
	}

	validatorSet := make(map[qbft.NodeID]struct{}, len(validators))
	for _, id := range validators {
		validatorSet[id] = struct{}{}
	}

	seen := make(map[qbft.NodeID]struct{}, len(targets))
	deliveries := make([]Delivery, 0, len(targets))
	for _, to := range targets {
		if _, ok := validatorSet[to]; !ok {
			continue
		}
		if _, ok := seen[to]; ok {
			continue
		}
		seen[to] = struct{}{}
		if n.dropAt(now, from, to) {
			continue
		}
		deliveries = append(deliveries, Delivery{
			From:    from,
			To:      to,
			Payload: payload,
			At:      now + n.delayAt(now),
		})
	}
	return deliveries
}

func (n *Network) dropAt(now int64, from, to qbft.NodeID) bool {
	if n.noDropAfterGST(now, from, to) {
		return false
	}
	dropRate := n.dropRateAt(now)
	if dropRate <= 0 {
		return false
	}
	if dropRate >= 1 {
		return true
	}
	return n.rng.Float64() < dropRate
}

func (n *Network) delayAt(now int64) int64 {
	maxDelay := n.maxDelayAt(now)
	if maxDelay <= 0 {
		return 0
	}
	return n.rng.Int63n(maxDelay + 1)
}

func (n *Network) noDropAfterGST(now int64, from, to qbft.NodeID) bool {
	if !n.profile.NoDropHonestLinksAfterGST || !n.afterGST(now) {
		return false
	}
	if len(n.honestNodes) == 0 {
		return false
	}
	_, fromHonest := n.honestNodes[from]
	_, toHonest := n.honestNodes[to]
	return fromHonest && toHonest
}

func (n *Network) afterGST(now int64) bool {
	return now >= n.profile.GSTMs
}

func (n *Network) dropRateAt(now int64) float64 {
	if n.afterGST(now) {
		if n.profile.PostGSTDropRate > 0 || n.profile.GSTMs > 0 {
			return n.profile.PostGSTDropRate
		}
		return n.profile.DropRate
	}
	if n.profile.PreGSTDropRate > 0 {
		return n.profile.PreGSTDropRate
	}
	return n.profile.DropRate
}

func (n *Network) maxDelayAt(now int64) int64 {
	if n.afterGST(now) {
		if n.profile.PostGSTMaxDelayMs > 0 || n.profile.GSTMs > 0 {
			return n.profile.PostGSTMaxDelayMs
		}
		return n.profile.MaxDelayMs
	}
	if n.profile.PreGSTMaxDelayMs > 0 {
		return n.profile.PreGSTMaxDelayMs
	}
	return n.profile.MaxDelayMs
}
