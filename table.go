package main

type table struct {
	groups []group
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
