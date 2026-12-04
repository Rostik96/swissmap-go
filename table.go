package main

const (
	maxAvgGroupLoad           = groupSize - 1
	tombstoneCleanupThreshold = 25
)

type table struct {
	groups     []group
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
