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
