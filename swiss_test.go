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

func TestSplitHash(t *testing.T) {
	tests := []struct {
		hash uint64
		h1   uint64
		h2   byte
	}{
		{hash: 0x0280, h1: 5, h2: 0},
		{hash: 0x02ab, h1: 5, h2: 0x2b},
		{hash: 0x02ff, h1: 5, h2: 0x7f},
	}
	for _, tt := range tests {
		h1, h2 := splitHash(tt.hash)
		if h1 != tt.h1 || h2 != tt.h2 {
			t.Errorf("splitHash(%#x) = (%d, %#02x), want (%d, %#02x)", tt.hash, h1, h2, tt.h1, tt.h2)
		}
	}
}
