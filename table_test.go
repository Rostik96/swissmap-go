package main

import (
	"strconv"
	"testing"
)

func TestNewTable(t *testing.T) {
	for _, groupCount := range []int{1, 4, 8} {
		t.Run(strconv.Itoa(groupCount), func(t *testing.T) {
			tbl := newTable(groupCount)
			if len(tbl.groups) != groupCount {
				t.Fatalf("got %d groups, want %d", len(tbl.groups), groupCount)
			}
			for groupIndex, g := range tbl.groups {
				for slotIndex, ctrl := range g.ctrl {
					if ctrl != ctrlEmpty {
						t.Fatalf("group %d slot %d: ctrl = %#02x, want %#02x", groupIndex, slotIndex, ctrl, ctrlEmpty)
					}
				}
			}
		})
	}
}

func TestNewTableRejectsInvalidGroupCount(t *testing.T) {
	for _, groupCount := range []int{-1, 0, 3, 6} {
		t.Run(strconv.Itoa(groupCount), func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("newTable(%d) did not panic", groupCount)
				}
			}()
			newTable(groupCount)
		})
	}
}

func TestProbeSequence(t *testing.T) {
	tests := []struct {
		groupCount int
		seed       uint64
		want       []uint64
	}{
		{groupCount: 1, seed: 7, want: []uint64{0}},
		{groupCount: 4, seed: 3, want: []uint64{3, 0, 2, 1}},
		{groupCount: 8, seed: 7, want: []uint64{7, 0, 2, 5, 1, 6, 4, 3}},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.groupCount), func(t *testing.T) {
			p := newTable(tt.groupCount).newProbeSeq(tt.seed)
			for step, want := range tt.want {
				if p.index != want {
					t.Fatalf("probe %d visits group %d, want %d", step, p.index, want)
				}
				p.next()
			}
		})
	}
}
