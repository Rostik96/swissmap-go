package main

import "testing"

func TestNewGroupMarksEverySlotEmpty(t *testing.T) {
	g := newGroup()
	for i, ctrl := range g.ctrl {
		if ctrl != ctrlEmpty {
			t.Errorf("ctrl[%d] = %#02x, want %#02x", i, ctrl, ctrlEmpty)
		}
	}
}
