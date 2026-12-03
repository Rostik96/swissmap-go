package main

const (
	groupSize   = 8
	ctrlDeleted = 0xfe
	ctrlEmpty   = 0x80 // 1000_0000 — пустой слот.
	ctrlH2Mask  = 0x7f // 0111_1111 — маска семи младших битов.

)

type group struct {
	ctrl  [groupSize]byte
	slots [groupSize]slot
}

type slot struct {
	keyHash uint64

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
	for i, ctrl := range g.ctrl {
		if ctrl == h2 && g.slots[i].key == key {
			return i, true
		}
	}
	return 0, false
}

func (g *group) firstEmpty() (int, bool) {
	for i, ctrl := range g.ctrl {
		if ctrl == ctrlEmpty {
			return i, true
		}
	}
	return 0, false
}

func (g *group) firstDeleted() (int, bool) {
	for i, ctrl := range g.ctrl {
		if ctrl == ctrlDeleted {
			return i, true
		}
	}
	return 0, false
}
