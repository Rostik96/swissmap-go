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

func TestTableGet(t *testing.T) {
	const (
		h2      = 0x2b
		keyHash = 3<<7 | h2 // Порядок обхода групп: 3 → 0 → 2 → 1.
	)

	fillGroup := func(t *table, groupIndex int) {
		g := &t.groups[groupIndex]
		for i := range g.ctrl {
			g.ctrl[i] = 0
			g.slots[i] = slot{key: strconv.Itoa(groupIndex*groupSize + i)}
		}
	}

	t.Run("finds key with matching fingerprint in partly empty group", func(t *testing.T) {
		tbl := newTable(4)
		g := &tbl.groups[3]
		g.ctrl[1] = h2
		g.slots[1] = slot{key: "alpha", value: 10}
		g.ctrl[5] = h2
		g.slots[5] = slot{key: "beta", value: 0}

		if value, found := tbl.get("beta", keyHash); value != 0 || !found {
			t.Errorf("get(beta) = (%d, %t), want (0, true)", value, found)
		}
	})

	t.Run("probes past full groups", func(t *testing.T) {
		tbl := newTable(4)
		fillGroup(tbl, 3)
		fillGroup(tbl, 0)
		tbl.groups[2].ctrl[0] = h2
		tbl.groups[2].slots[0] = slot{key: "beta", value: 20}

		if value, found := tbl.get("beta", keyHash); value != 20 || !found {
			t.Errorf("get(beta) = (%d, %t), want (20, true)", value, found)
		}
	})

	t.Run("stops at first group with an empty slot", func(t *testing.T) {
		tbl := newTable(4)
		fillGroup(tbl, 3)
		// Намеренно кладём beta за пустой группой 0, чтобы заметить лишний шаг.
		tbl.groups[2].ctrl[0] = h2
		tbl.groups[2].slots[0] = slot{key: "beta", value: 20}

		if value, found := tbl.get("beta", keyHash); value != 0 || found {
			t.Errorf("get(beta) = (%d, %t), want (0, false)", value, found)
		}
	})

	t.Run("returns missing when all groups are full", func(t *testing.T) {
		tbl := newTable(4)
		for groupIndex := range tbl.groups {
			fillGroup(tbl, groupIndex)
		}

		if value, found := tbl.get("beta", keyHash); value != 0 || found {
			t.Errorf("get(beta) = (%d, %t), want (0, false)", value, found)
		}
	})
}

func TestTableTryPutUpdatesSecondKeyWithSameFingerprint(t *testing.T) {
	const keyHash = 42
	tbl := newTable(1)
	tbl.tryPut("alpha", 1, keyHash)
	tbl.tryPut("beta", 2, keyHash)

	if !tbl.tryPut("beta", 3, keyHash) {
		t.Fatal("could not update beta")
	}

	if value, found := tbl.get("beta", keyHash); value != 3 || !found {
		t.Errorf("get(beta) = (%d, %t), want (3, true)", value, found)
	}
	if tbl.size != 2 {
		t.Errorf("size after updating beta = %d, want 2", tbl.size)
	}
}
