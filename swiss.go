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
