package main

import "hash/maphash"

const (
	maxAvgGroupLoad           = groupSize - 1
	tombstoneCleanupThreshold = 25
	maxGroupsPerTable         = 2
)

type SwissMap struct {
	directory   []*table
	globalDepth uint8
	seed        maphash.Seed
}

func NewSwissMap() *SwissMap {
	return &SwissMap{
		directory:   []*table{newTable(1)},
		globalDepth: 0,
		seed:        maphash.MakeSeed()}
}

func (m *SwissMap) doubleDirectory() {
	directory := make([]*table, 2*len(m.directory))
	for i, d := range m.directory {
		directory[2*i] = d
		directory[2*i+1] = d
	}
	m.directory = directory
	m.globalDepth++
}

func (m *SwissMap) Put(key string, value int) {
	hash := maphash.String(m.seed, key)

	for {
		t := m.tableFor(hash)
		sizeBefore := t.size

		if !t.tryPut(key, value, hash) {
			t.rehash(m, hash)
			continue
		}

		if t.size == sizeBefore {
			return // Обновили значение существующего ключа.
		}

		loadLimit := t.groupsCount() * maxAvgGroupLoad
		if t.size > loadLimit {
			t.rehash(m, hash)
		} else {
			t.cleanupTombstonesIfNeeded(loadLimit)
		}
		return
	}
}

func (t *table) rehash(m *SwissMap, hash uint64) { // Не пересчитывает, а переразмещает ключи при росте или разделении таблицы; go sources compatible.
	if 2*t.groupsCount() <= maxGroupsPerTable {
		t.rebuild(2 * t.groupsCount())
		return
	}
	t.split(m, hash)
}

func (m *SwissMap) Get(key string) (int, bool) {
	hash := maphash.String(m.seed, key)
	return m.tableFor(hash).get(key, hash)
}

func (m *SwissMap) Delete(key string) bool {
	hash := maphash.String(m.seed, key)
	return m.tableFor(hash).delete(key, hash)
}

// Range passes each key and value to yield until it returns false.
// The map must stay unchanged during the iteration.
func (m *SwissMap) Range(yield func(key string, value int) bool) {
	for i := 0; i < len(m.directory); {
		t := m.directory[i]
		groups := t.groups
		depthAtStart := m.globalDepth

		// Граница блока в директории на момент входа в таблицу.
		nextIndex := i + (1 << (depthAtStart - t.localDepth))

		for groupIndex := range groups {
			g := &groups[groupIndex]
			for slotIndex := range g.ctrl {
				ctrl := g.ctrl[slotIndex]
				if ctrl == ctrlEmpty || ctrl == ctrlDeleted {
					continue
				}

				s := g.slots[slotIndex]
				// Ключ берём из слота, а наличие и значение проверяем в текущей карте.
				current := m.tableFor(s.keyHash)
				if value, found := current.get(s.key, s.keyHash); found {
					if !yield(s.key, value) {
						return
					}
				}
			}
		}

		// Каждое удвоение директории удваивает индекс границы блока.
		i = nextIndex << (m.globalDepth - depthAtStart)
	}
}

type table struct {
	groups     []group
	localDepth uint8
	size       int
	tombstones int
}

func newTable(groupCount int) *table {
	if groupCount <= 0 || (groupCount&(groupCount-1)) != 0 {
		panic("groupCount must be a positive power of two")
	}
	t := &table{groups: make([]group, groupCount)}
	for i := range t.groups {
		t.groups[i] = newGroup()
	}
	return t
}

func (m *SwissMap) tableFor(hash uint64) *table {
	return m.directory[hashPrefix(hash, m.globalDepth)]
}

func hashPrefix(hash uint64, depth uint8) uint64 {
	return hash >> (64 - depth)
}

func (t *table) split(m *SwissMap, hash uint64) {
	newDepth := t.localDepth + 1
	left := newTable(t.groupsCount()).withLocalDepth(newDepth)
	right := newTable(t.groupsCount()).withLocalDepth(newDepth)
	children := [2]*table{left, right}
	for _, group := range t.groups {
		for i, fingerprint := range group.ctrl {
			if fingerprint == ctrlEmpty || fingerprint == ctrlDeleted {
				continue
			}
			slot := group.slots[i]
			prefix := hashPrefix(slot.keyHash, newDepth)
			splitBit := prefix & 1
			if !children[splitBit].tryPut(slot.key, slot.value, slot.keyHash) {
				panic("split: no room for migrated key")
			}
		}
	}
	m.installTableSplit(t, children, hash)
}

func (m *SwissMap) installTableSplit(old *table, children [2]*table, hash uint64) {
	if old.localDepth == m.globalDepth {
		m.doubleDirectory()
	}
	index := int(hashPrefix(hash, m.globalDepth))
	count := 1 << (m.globalDepth - old.localDepth)
	start := index - index%count
	end := start + count
	newDepth := old.localDepth + 1
	for i := start; i < end; i++ {
		// i уже содержит globalDepth старших битов хэша.
		prefix := i >> (m.globalDepth - newDepth)
		splitBit := prefix & 1
		m.directory[i] = children[splitBit]
	}
}

func (t *table) withLocalDepth(depth uint8) *table {
	t.localDepth = depth
	return t
}

func (t *table) groupsCount() int {
	return len(t.groups)
}

func (t *table) capacity() int {
	return t.groupsCount() * groupSize
}

type probeSeq struct {
	groupsCount uint64
	index       uint64
	step        uint64
}

func (t *table) newProbeSeq(seed uint64) probeSeq {
	groupsCount := uint64(t.groupsCount())
	return probeSeq{
		groupsCount: groupsCount,
		index:       seed % groupsCount}
}

func (p *probeSeq) next() {
	p.step++
	p.index = (p.index + p.step) % p.groupsCount
}

func (t *table) rebuild(groupCount int) {
	tmpT := newTable(groupCount)
	for _, group := range t.groups {
		for i, fingerprint := range group.ctrl {
			if fingerprint == ctrlEmpty || fingerprint == ctrlDeleted {
				continue
			}
			slot := group.slots[i]
			tmpT.tryPut(slot.key, slot.value, slot.keyHash)
		}
	}
	if t.size != tmpT.size {
		panic("size mismatch")
	}
	t.groups = tmpT.groups
	t.tombstones = 0
}

func (t *table) get(key string, keyHash uint64) (int, bool) {
	h1, h2 := splitHash(keyHash)
	probeSeq := t.newProbeSeq(h1)
	for range t.groups {
		group := t.groups[probeSeq.index]
		if i, ok := group.find(key, h2); ok {
			return group.slots[i].value, true
		}
		if _, ok := group.firstEmpty(); ok {
			return 0, false
		}
		probeSeq.next()
	}
	return 0, false
}

type deleted struct {
	table    *table
	groupIdx uint64
	index    int
}

func (d deleted) tryFill(keyHash uint64, key string, value int, keyFingerprint byte) bool {
	if d.isNotInitialized() {
		return false
	}
	d.table.groups[d.groupIdx].ctrl[d.index] = keyFingerprint
	d.table.groups[d.groupIdx].slots[d.index] = slot{keyHash, key, value}
	d.table.tombstones--
	return true
}

func (d deleted) isNotInitialized() bool {
	return d.table == nil
}

func (t *table) cleanupTombstonesIfNeeded(loadLimit int) {
	tooFewEmptySlots := t.size+t.tombstones > loadLimit
	minTombstonesForCleanup := t.capacity() * tombstoneCleanupThreshold / 100
	tooManyTombstones := t.tombstones >= minTombstonesForCleanup
	if tooFewEmptySlots && tooManyTombstones {
		t.rebuild(t.groupsCount())
	}
}

func (t *table) tryPut(key string, value int, keyHash uint64) bool {
	h1, h2 := splitHash(keyHash)
	probeSeq := t.newProbeSeq(h1)
	var del deleted
	for range t.groups {
		group := &t.groups[probeSeq.index] //Указатель, т.к. в get копии группы хватало для чтения, а в tryPut запись должна попасть в саму таблицу.
		if i, ok := group.find(key, h2); ok {
			group.slots[i].value = value
			return true
		}
		if del.isNotInitialized() {
			if i, ok := group.firstDeleted(); ok {
				del = deleted{table: t, groupIdx: probeSeq.index, index: i}
			}
		}
		if i, ok := group.firstEmpty(); ok {
			if del.tryFill(keyHash, key, value, h2) {
				t.size++
				return true
			}
			group.ctrl[i] = h2
			group.slots[i] = slot{keyHash, key, value}
			t.size++
			return true
		}
		probeSeq.next()
	}
	if del.tryFill(keyHash, key, value, h2) {
		t.size++
		return true
	}
	return false
}

func (t *table) delete(key string, keyHash uint64) bool {
	h1, h2 := splitHash(keyHash)
	probeSeq := t.newProbeSeq(h1)
	for range t.groups {
		group := &t.groups[probeSeq.index]
		if i, ok := group.find(key, h2); ok {
			group.ctrl[i] = ctrlDeleted
			group.slots[i] = slot{}
			t.size--
			t.tombstones++
			return true
		}
		if _, ok := group.firstEmpty(); ok {
			return false
		}
		probeSeq.next()
	}
	return false
}
