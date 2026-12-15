package text

// Assoc chooses which side of inserted/replaced text an ambiguous position
// sticks to while it is mapped.
type Assoc int8

const (
	AssocBefore Assoc = -1
	AssocAfter  Assoc = 1
)

type change struct {
	from, to Offset
	inserted int
}

type changeSet []change

// Mapping carries positions through one or more committed text transactions.
// Each appended change set uses the coordinate space produced by the previous
// one, so mappings can be composed without rewriting their individual edits.
type Mapping struct {
	sets []changeSet
}

func identityMapping() Mapping { return Mapping{} }

// Map returns pos in the final document. Positions inside deleted text are
// associated with the start or end of the replacement according to assoc.
func (m Mapping) Map(pos Offset, assoc Assoc) Offset {
	if assoc >= 0 {
		assoc = AssocAfter
	} else {
		assoc = AssocBefore
	}
	for _, set := range m.sets {
		pos = mapSet(pos, assoc, set)
	}
	return pos
}

func mapSet(pos Offset, assoc Assoc, set changeSet) Offset {
	delta := 0
	for _, c := range set {
		from, to := c.from, c.to
		if pos < from {
			return pos + Offset(delta)
		}
		if pos > to {
			delta += c.inserted - int(to-from)
			continue
		}
		start := from + Offset(delta)
		// At the shared boundary of adjacent edits, association chooses the
		// preceding replacement's end or continues into the following one.
		if pos == to && from != to && assoc == AssocAfter {
			delta += c.inserted - int(to-from)
			continue
		}
		if assoc == AssocAfter {
			return start + Offset(c.inserted)
		}
		return start
	}
	return pos + Offset(delta)
}

// Append composes next after m and returns the resulting mapping.
func (m Mapping) Append(next Mapping) Mapping {
	if len(next.sets) == 0 {
		return m
	}
	out := Mapping{sets: make([]changeSet, 0, len(m.sets)+len(next.sets))}
	out.sets = append(out.sets, m.sets...)
	out.sets = append(out.sets, next.sets...)
	return out
}

func (m Mapping) MapSelection(s Selection) Selection {
	if s.Empty() {
		// Keep a caret collapsed when text is inserted at its position.
		return Cursor(m.Map(s.Head, AssocAfter))
	}
	anchorAssoc, headAssoc := AssocBefore, AssocAfter
	if !s.Forward() {
		anchorAssoc, headAssoc = AssocAfter, AssocBefore
	}
	return Selection{
		Anchor: m.Map(s.Anchor, anchorAssoc),
		Head:   m.Map(s.Head, headAssoc),
	}
}

func mappingFor(edits []Edit) Mapping {
	set := make(changeSet, 0, len(edits))
	for _, e := range edits {
		set = append(set, change{from: e.Range.From, to: e.Range.To, inserted: len(e.Insert)})
	}
	return Mapping{sets: []changeSet{set}}
}
