package main

import (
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
