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

func TestTableTryPutAfterDelete(t *testing.T) {
	const (
		h2      = 0x2b
		keyHash = 7<<7 | h2
	)

	fill := func(t *testing.T, tbl *table, count int) {
		t.Helper()
		for i := range count {
			if !tbl.tryPut(strconv.Itoa(i), i, keyHash) {
				t.Fatalf("tryPut(%d) returned false", i)
			}
		}
	}

	t.Run("updates key beyond deleted slot without duplicating it", func(t *testing.T) {
		tbl := newTable(8)
		fill(t, tbl, groupSize)
		if !tbl.tryPut("beta", 20, keyHash) {
			t.Fatal("could not insert beta in the next group")
		}
		if !tbl.delete("0", keyHash) {
			t.Fatal("could not delete the first key")
		}
		if !tbl.tryPut("beta", 42, keyHash) {
			t.Fatal("could not update beta")
		}
		if value, found := tbl.get("beta", keyHash); value != 42 || !found {
			t.Fatalf("get(beta) = (%d, %t), want (42, true)", value, found)
		}
		if !tbl.delete("beta", keyHash) {
			t.Fatal("could not delete beta")
		}
		if value, found := tbl.get("beta", keyHash); value != 0 || found {
			t.Errorf("get(beta) after delete = (%d, %t), want (0, false)", value, found)
		}
	})

	t.Run("reuses deleted slot when there are no empty slots", func(t *testing.T) {
		tbl := newTable(8)
		capacity := len(tbl.groups) * groupSize
		fill(t, tbl, capacity)
		if tbl.tryPut("beta", 42, keyHash) {
			t.Fatal("tryPut(beta) succeeded in a full table")
		}
		if tbl.size != capacity {
			t.Errorf("size after failed insert = %d, want %d", tbl.size, capacity)
		}
		if !tbl.delete("0", keyHash) {
			t.Fatal("could not delete the first key")
		}
		if !tbl.tryPut("beta", 42, keyHash) {
			t.Fatal("tryPut(beta) did not reuse the deleted slot")
		}
		if value, found := tbl.get("beta", keyHash); value != 42 || !found {
			t.Errorf("get(beta) = (%d, %t), want (42, true)", value, found)
		}
		if tbl.size != capacity {
			t.Errorf("size after reusing deleted slot = %d, want %d", tbl.size, capacity)
		}
	})

	t.Run("prefers deleted slot over empty in the same group", func(t *testing.T) {
		tbl := newTable(8)
		fill(t, tbl, 2)
		if !tbl.delete("1", keyHash) {
			t.Fatal("could not delete the second key")
		}
		if value, found := tbl.get("0", keyHash); value != 0 || !found {
			t.Fatalf("get(0) = (%d, %t), want (0, true)", value, found)
		}
		if !tbl.tryPut("beta", 42, keyHash) {
			t.Fatal("could not insert beta")
		}
		g := &tbl.groups[7]
		if index, found := g.find("beta", h2); index != 1 || !found {
			t.Errorf("find(beta) = (%d, %t), want (1, true)", index, found)
		}
		if tbl.size != 2 {
			t.Errorf("size after reusing deleted slot = %d, want 2", tbl.size)
		}
	})
}

func TestTableTombstones(t *testing.T) {
	const keyHash = 42
	tbl := newTable(2)
	check := func(operation string, want int) {
		t.Helper()
		if tbl.tombstones != want {
			t.Fatalf("after %s: tombstones = %d, want %d", operation, tbl.tombstones, want)
		}
	}

	tbl.tryPut("alpha", 1, keyHash)
	check("insert", 0)
	tbl.delete("alpha", keyHash)
	check("delete", 1)
	tbl.delete("alpha", keyHash)
	check("repeat delete", 1)

	const otherGroupHash = keyHash + (1 << 7)
	tbl.tryPut("beta", 2, otherGroupHash)
	check("insert in another group", 1)
	tbl.tryPut("beta", 3, otherGroupHash)
	check("update", 1)
	tbl.tryPut("gamma", 4, keyHash)
	check("reuse deleted slot", 0)
}
