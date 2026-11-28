package main

const (
	groupSize  = 8
	ctrlEmpty  = 0x80 // 1000_0000 — пустой слот.
	ctrlH2Mask = 0x7f // 0111_1111 — маска семи младших битов.

)

type group struct {
	ctrl  [groupSize]byte
	slots [groupSize]slot
}

type slot struct {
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
