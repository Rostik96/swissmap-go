package main

import (
	"hash/maphash"
	"maps"
	"strconv"
	"testing"
)

func TestSwissMapPutGetDelete(t *testing.T) {
	m := NewSwissMap()

	m.Put("alpha", 0)
	if value, found := m.Get("alpha"); value != 0 || !found {
		t.Fatalf("Get(alpha) = (%d, %t), want (0, true)", value, found)
	}

	m.Put("alpha", 42)
	if value, found := m.Get("alpha"); value != 42 || !found {
		t.Fatalf("Get(alpha) after update = (%d, %t), want (42, true)", value, found)
	}

	if !m.Delete("alpha") {
		t.Fatal("Delete(alpha) returned false for a present key")
	}
	if value, found := m.Get("alpha"); value != 0 || found {
		t.Errorf("Get(alpha) after deletion = (%d, %t), want (0, false)", value, found)
	}
	if m.Delete("alpha") {
		t.Error("Delete(alpha) returned true for a missing key")
	}
}

func TestSwissMapRangeVisitsEachLiveEntryOnce(t *testing.T) {
	a0 := newTable(1).withLocalDepth(2)
	a1 := newTable(1).withLocalDepth(2)
	b := newTable(2).withLocalDepth(1)
	m := &SwissMap{directory: []*table{a0, a1, b, b}, globalDepth: 2}

	const a1Hash, bHash, deletedHash uint64 = 1 << 62, 1<<63 | 1<<7, 1 << 63
	if !a0.tryPut("", 0, 0) || !a1.tryPut("alpha", 10, a1Hash) ||
		!b.tryPut("beta", 20, bHash) || !b.tryPut("deleted", 30, deletedHash) ||
		!b.delete("deleted", deletedHash) {
		t.Fatal("could not prepare tables for iteration")
	}

	got := make(map[string]int)
	for key, value := range m.Range {
		if _, seen := got[key]; seen {
			t.Fatalf("Range visited key %q more than once", key)
		}
		got[key] = value
	}
	want := map[string]int{"": 0, "alpha": 10, "beta": 20}
	if !maps.Equal(got, want) {
		t.Errorf("Range entries = %v, want %v", got, want)
	}
}

func TestSwissMapRangeStopsOnBreak(t *testing.T) {
	m := NewSwissMap()
	m.Put("alpha", 10)
	m.Put("beta", 20)

	visits := 0
	for range m.Range {
		visits++
		break
	}
	if visits != 1 {
		t.Errorf("Range visited %d entries before stopping, want 1", visits)
	}
}

func TestSwissMapKeepsKeysAfterGrowth(t *testing.T) {
	m := NewSwissMap()
	for i := range maxAvgGroupLoad {
		m.Put(strconv.Itoa(i), i)
	}
	m.Put("0", -1)
	if got := m.directory[0].groupsCount(); got != 1 {
		t.Fatalf("after update at the load limit: got %d groups, want 1", got)
	}
	// Восьмой ключ вызывает рост таблицы с одной группы до двух.
	m.Put(strconv.Itoa(maxAvgGroupLoad), maxAvgGroupLoad)
	if got := len(m.directory); got != 1 || m.globalDepth != 0 {
		t.Fatalf("after growth: directory length = %d, globalDepth = %d, want (1, 0)", got, m.globalDepth)
	}
	if got := m.directory[0].groupsCount(); got != 2 {
		t.Fatalf("after %d inserts: got %d groups, want 2", groupSize, got)
	}
	if got := m.directory[0].size; got != groupSize {
		t.Fatalf("size after growth = %d, want %d", got, groupSize)
	}
	for i := range groupSize {
		key := strconv.Itoa(i)
		want := i
		if i == 0 {
			want = -1
		}
		if value, found := m.Get(key); value != want || !found {
			t.Errorf("Get(%q) after growth = (%d, %t), want (%d, true)", key, value, found, want)
		}
	}
}

func TestSwissMapPutSplitsAtTableLoadLimit(t *testing.T) {
	m := NewSwissMap()
	const loadLimit = maxGroupsPerTable * maxAvgGroupLoad
	for i := range loadLimit {
		m.Put(strconv.Itoa(i), i)
	}
	if len(m.directory) != 1 || m.globalDepth != 0 {
		t.Fatalf("after %d inserts: directory length = %d, globalDepth = %d, want (1, 0)",
			loadLimit, len(m.directory), m.globalDepth)
	}

	m.Put(strconv.Itoa(loadLimit), loadLimit)

	if len(m.directory) != 2 || m.globalDepth != 1 {
		t.Fatalf("after %d inserts: directory length = %d, globalDepth = %d, want (2, 1)",
			loadLimit+1, len(m.directory), m.globalDepth)
	}
	for i := range loadLimit + 1 {
		key := strconv.Itoa(i)
		if value, found := m.Get(key); value != i || !found {
			t.Errorf("Get(%q) after split = (%d, %t), want (%d, true)", key, value, found, i)
		}
	}
}

func TestSwissMapPutRetriesWhenFirstSplitLeavesTableFull(t *testing.T) {
	m := NewSwissMap()
	full := newTable(maxGroupsPerTable)
	m.directory[0] = full

	var existing []string
	var newKey string
	for i := range 4096 {
		key := strconv.Itoa(i)
		hash := maphash.String(m.seed, key)
		switch hash >> 62 {
		case 0b00:
			if len(existing) < full.capacity() {
				if !full.tryPut(key, len(existing), hash) {
					t.Fatalf("could not prepare full table: tryPut(%q) returned false", key)
				}
				existing = append(existing, key)
			}
		case 0b01:
			newKey = key
		}
		if len(existing) == full.capacity() && newKey != "" {
			break
		}
	}
	if len(existing) != full.capacity() || newKey == "" {
		t.Fatal("could not find enough keys with prefixes 00 and 01")
	}

	// После первого split все ключи с префиксом 00 остаются вместе.
	m.Put(newKey, 42)

	if value, found := m.Get(newKey); !found || value != 42 {
		t.Errorf("Get(%q) after Put = (%d, %t), want (42, true)", newKey, value, found)
	}
	for want, key := range existing {
		if value, found := m.Get(key); !found || value != want {
			t.Errorf("Get(%q) after split = (%d, %t), want (%d, true)", key, value, found, want)
		}
	}
}

func TestSwissMapTableFor(t *testing.T) {
	t.Run("zero depth", func(t *testing.T) {
		m := NewSwissMap()
		const hash uint64 = 0xffff_ffff_ffff_ffff
		if got := m.tableFor(hash); got != m.directory[0] {
			t.Errorf("tableFor(%#016x) = %p, want %p", hash, got, m.directory[0])
		}
	})

	t.Run("two high bits", func(t *testing.T) {
		m := &SwissMap{
			directory:   []*table{newTable(1), newTable(1), newTable(1), newTable(1)},
			globalDepth: 2,
		}
		// Меняем только два старших бита. Остальные 62 бита одинаковы.
		for index, hash := range []uint64{
			0x3fff_ffff_ffff_ffff, // 00
			0x7fff_ffff_ffff_ffff, // 01
			0xbfff_ffff_ffff_ffff, // 10
			0xffff_ffff_ffff_ffff, // 11
		} {
			if got, want := m.tableFor(hash), m.directory[index]; got != want {
				t.Errorf("tableFor(%#016x) = %p, want directory[%d] (%p)", hash, got, index, want)
			}
		}
	})
}

func TestSwissMapDoubleDirectoryPreservesRouting(t *testing.T) {
	a, b := newTable(1), newTable(1)
	m := &SwissMap{directory: []*table{a, b}, globalDepth: 1}
	hashes := []uint64{
		0b00 << 62,
		0b01 << 62,
		0b10 << 62,
		0b11 << 62,
	}
	before := make([]*table, len(hashes))
	for i, hash := range hashes {
		before[i] = m.tableFor(hash)
	}

	m.doubleDirectory()

	if got := m.globalDepth; got != 2 {
		t.Errorf("globalDepth = %d, want 2", got)
	}
	wantDirectory := []*table{a, a, b, b}
	if got := len(m.directory); got != len(wantDirectory) {
		t.Fatalf("directory length = %d, want %d", got, len(wantDirectory))
	}
	for i, want := range wantDirectory {
		if got := m.directory[i]; got != want {
			t.Errorf("directory[%d] = %p, want %p", i, got, want)
		}
	}
	for i, hash := range hashes {
		if got := m.tableFor(hash); got != before[i] {
			t.Errorf("tableFor(%#016x) after doubling = %p, before = %p", hash, got, before[i])
		}
	}
}

func TestSwissMapSplitTableDoublesDirectory(t *testing.T) {
	m := NewSwissMap()
	old := m.directory[0]
	const leftHash, rightHash, deletedHash uint64 = 0, 1 << 63, 1
	if !old.tryPut("left", 10, leftHash) || !old.tryPut("right", 20, rightHash) ||
		!old.tryPut("deleted", 30, deletedHash) || !old.delete("deleted", deletedHash) {
		t.Fatal("could not prepare table for split")
	}

	old.split(m, rightHash)

	if got := len(m.directory); got != 2 || m.globalDepth != 1 {
		t.Fatalf("directory length = %d, globalDepth = %d, want (2, 1)", got, m.globalDepth)
	}
	left, right := m.tableFor(leftHash), m.tableFor(rightHash)
	if left == old || right == old || left == right {
		t.Fatal("split must route to two distinct new tables")
	}
	for i, child := range m.directory {
		if child.localDepth != 1 || child.size != 1 || child.tombstones != 0 {
			t.Errorf("directory[%d]: localDepth = %d, size = %d, tombstones = %d, want (1, 1, 0)",
				i, child.localDepth, child.size, child.tombstones)
		}
	}
	if value, found := left.get("left", leftHash); !found || value != 10 {
		t.Errorf("left.get(left) = (%d, %t), want (10, true)", value, found)
	}
	if value, found := right.get("right", rightHash); !found || value != 20 {
		t.Errorf("right.get(right) = (%d, %t), want (20, true)", value, found)
	}
}

func TestSwissMapSplitTableReusesDirectory(t *testing.T) {
	left := newTable(1).withLocalDepth(1)
	old := newTable(2).withLocalDepth(1)
	m := &SwissMap{
		directory:   []*table{left, left, left, left, old, old, old, old},
		globalDepth: 3,
	}
	const firstHash, secondHash uint64 = 0b101 << 61, 0b110 << 61
	if !old.tryPut("first", 10, firstHash) || !old.tryPut("second", 20, secondHash) {
		t.Fatal("could not prepare table for split")
	}

	old.split(m, secondHash)

	if got := len(m.directory); got != 8 || m.globalDepth != 3 {
		t.Fatalf("directory length = %d, globalDepth = %d, want (8, 3)", got, m.globalDepth)
	}
	first, second := m.tableFor(firstHash), m.tableFor(secondHash)
	if first == old || second == old || first == second || first == left || second == left {
		t.Fatal("split must route to two distinct new tables")
	}
	wantDirectory := []*table{left, left, left, left, first, first, second, second}
	for i, want := range wantDirectory {
		if got := m.directory[i]; got != want {
			t.Errorf("directory[%d] = %p, want %p", i, got, want)
		}
	}
	for _, child := range []*table{first, second} {
		if child.localDepth != 2 || child.groupsCount() != 2 {
			t.Errorf("localDepth = %d, groups = %d, want (2, 2)", child.localDepth, child.groupsCount())
		}
	}
	if value, found := first.get("first", firstHash); !found || value != 10 {
		t.Errorf("first.get(first) = (%d, %t), want (10, true)", value, found)
	}
	if value, found := second.get("second", secondHash); !found || value != 20 {
		t.Errorf("second.get(second) = (%d, %t), want (20, true)", value, found)
	}
}
