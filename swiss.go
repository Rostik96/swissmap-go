package main

import (
	"encoding/binary"
	"math/bits"
)

const (
	groupSize   = 8
	ctrlEmpty   = 0x80 // 1000_0000 — пустой слот.
	ctrlH2Mask  = 0x7f // 0111_1111 — маска семи младших битов.
	ctrlDeleted = 0xfe
)

type group struct {
	ctrl  [groupSize]byte
	slots [groupSize]slot
}

type slot struct {
	keyHash uint64 //for further re-balancing

	key   string
	value int
}

func newGroup() group {
	var g group
	for i := range g.ctrl {
		g.ctrl[i] = ctrlEmpty
	}
	return g
}

func splitHash(hash uint64) (h1 uint64, h2 byte) {
	// Старшие 57 бит задают начальную группу, младшие 7 дают отпечаток.
	return hash >> 7, byte(hash & ctrlH2Mask)
}

func (g *group) find(key string, h2 byte) (int, bool) {
	matches := g.matchCtrl(h2)
	for matches != 0 {
		i := bits.TrailingZeros64(matches) / 8
		if g.slots[i].key == key {
			return i, true
		}
		matches &= matches - 1 // Сбрасываем крайнюю правую единицу.
	}
	return 0, false
}

// SWAR (SIMD Within A Register)
func (g *group) matchCtrl(h2 byte) uint64 {
	const (
		highBitInEachByte      = 0x8080_8080_8080_8080
		lowSevenBitsInEachByte = 0x7f7f_7f7f_7f7f_7f7f
		oneInEachByte          = 0x0101_0101_0101_0101
	)
	packedCtrl := binary.LittleEndian.Uint64(g.ctrl[:])
	repeatedH2 := uint64(h2) * oneInEachByte
	invertedDiff := ^(packedCtrl ^ repeatedH2)
	sum := (invertedDiff & lowSevenBitsInEachByte) + oneInEachByte
	return sum & invertedDiff & highBitInEachByte
}

func (g *group) firstEmpty() (int, bool) {
	matches := g.matchCtrl(ctrlEmpty)
	if matches != 0 {
		return bits.TrailingZeros64(matches) / 8, true
	}
	return 0, false
}

func (g *group) firstDeleted() (int, bool) {
	matches := g.matchCtrl(ctrlDeleted)
	if matches != 0 {
		return bits.TrailingZeros64(matches) / 8, true
	}
	return 0, false
}
