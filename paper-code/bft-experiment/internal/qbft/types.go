package qbft

type NodeID uint64

type Height uint64

type Round uint64

type Step uint8

type Value string

type Block struct {
	Height Height
	Value  Value
}
