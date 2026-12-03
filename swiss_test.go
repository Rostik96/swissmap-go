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

func TestGroupFind(t *testing.T) {
	g := newGroup()
	g.ctrl[0] = 0x2b
	g.slots[0] = slot{key: "alpha"}
	g.ctrl[3] = 0x2b
	g.slots[3] = slot{key: "beta"}

	tests := []struct {
		name      string
		key       string
		h2        byte
		wantIndex int
		wantFound bool
	}{
		{name: "first slot", key: "alpha", h2: 0x2b, wantIndex: 0, wantFound: true},
		{name: "same H2 different key", key: "beta", h2: 0x2b, wantIndex: 3, wantFound: true},
		{name: "missing key with matching H2", key: "gamma", h2: 0x2b, wantIndex: 0, wantFound: false},
		{name: "existing key with different H2", key: "beta", h2: 0x2c, wantIndex: 0, wantFound: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			index, found := g.find(tt.key, tt.h2)
			if index != tt.wantIndex || found != tt.wantFound {
				t.Errorf("find(%q, %#02x) = (%d, %t), want (%d, %t)", tt.key, tt.h2, index, found, tt.wantIndex, tt.wantFound)
			}
		})
	}
}

func TestGroupFindEmptyGroup(t *testing.T) {
	g := newGroup()
	if index, found := g.find("", 0); index != 0 || found {
		t.Errorf("find(\"\", 0) = (%d, %t), want (0, false)", index, found)
	}
}

func TestGroupFirstEmptyAndDeleted(t *testing.T) {
	tests := []struct {
		name        string
		ctrl        [groupSize]byte
		wantEmpty   int
		wantDeleted int
	}{
		{
			name:        "returns the lowest matching indices",
			ctrl:        [groupSize]byte{0, ctrlDeleted, 0, ctrlEmpty, ctrlDeleted, 0, 0, ctrlEmpty},
			wantEmpty:   3,
			wantDeleted: 1,
		},
		{
			name:        "finds empty in the last slot",
			ctrl:        [groupSize]byte{0, 0, 0, 0, 0, 0, 0, ctrlEmpty},
			wantEmpty:   7,
			wantDeleted: -1,
		},
		{
			name:        "finds deleted in slot zero",
			ctrl:        [groupSize]byte{ctrlDeleted},
			wantEmpty:   -1,
			wantDeleted: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := group{ctrl: tt.ctrl}
			if i, ok := g.firstEmpty(); ok != (tt.wantEmpty >= 0) || ok && i != tt.wantEmpty {
				t.Errorf("firstEmpty() = (%d, %t), want index %d (-1 means absent)", i, ok, tt.wantEmpty)
			}
			if i, ok := g.firstDeleted(); ok != (tt.wantDeleted >= 0) || ok && i != tt.wantDeleted {
				t.Errorf("firstDeleted() = (%d, %t), want index %d (-1 means absent)", i, ok, tt.wantDeleted)
			}
		})
	}
}
