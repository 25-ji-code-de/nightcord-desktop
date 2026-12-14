package desktop

import "fmt"

type repeatFold struct {
	key, content string
	first, units int
	last         int64
	order        int
	ids          []int
	actors       map[string]bool
	active       bool
	recent       []foldArrival
	recentActors map[string]int
}

type foldArrival struct {
	timestamp int64
	actor     string
}

// Index the group's last arrival, not its creation time. A group can stay
// alive across many windows. Keeping old buckets also preserves main's
// findLast semantics when history arrives out of chronological order.
type foldCandidateKey struct {
	minute  int64
	content string
}
type foldCandidates struct {
	exact      map[foldCandidateKey][]*repeatFold
	long       map[int64]map[*repeatFold]struct{}
	similarity foldSimilarity
	groupCount int
}

func (index *foldCandidates) add(g *repeatFold) {
	key := foldCandidateKey{g.last / 60000, g.content}
	index.exact[key] = append(index.exact[key], g)
	if g.units >= 40 {
		if index.long[key.minute] == nil {
			index.long[key.minute] = map[*repeatFold]struct{}{}
		}
		index.long[key.minute][g] = struct{}{}
	}
}

func (index *foldCandidates) remove(g *repeatFold) {
	key := foldCandidateKey{g.last / 60000, g.content}
	entries := index.exact[key]
	for i, entry := range entries {
		if entry == g {
			entries[i] = entries[len(entries)-1]
			entries[len(entries)-1] = nil
			entries = entries[:len(entries)-1]
			break
		}
	}
	if len(entries) == 0 {
		delete(index.exact, key)
	} else {
		index.exact[key] = entries
	}
	if g.units >= 40 {
		delete(index.long[key.minute], g)
		if len(index.long[key.minute]) == 0 {
			delete(index.long, key.minute)
		}
	}
}

func (index *foldCandidates) find(content string, units int, timestamp int64) *repeatFold {
	var best *repeatFold
	eligible := func(g *repeatFold) bool {
		return (best == nil || g.order > best.order) && g.last > timestamp-60000 && g.last <= timestamp
	}
	// Millisecond timestamps in a strict sixty-second window span at most
	// two minute buckets. Search exact matches first, then newer fuzzy groups;
	// map iteration order must never choose the winning group.
	for minute := (timestamp - 59999) / 60000; minute <= timestamp/60000; minute++ {
		for _, g := range index.exact[foldCandidateKey{minute, content}] {
			if eligible(g) {
				best = g
			}
		}
		if units >= 40 {
			for g := range index.long[minute] {
				if eligible(g) && float64(min(units, g.units))/float64(max(units, g.units)) >= .9 && index.similarity.similar(g.content, content) {
					best = g
				}
			}
		}
	}
	return best
}

func (g *repeatFold) arrive(timestamp int64, actor string) {
	if g.active {
		return
	}
	// Matching a group requires timestamp >= last, so its own arrivals are
	// ordered even if the input history is not. Retire each arrival once.
	if g.recentActors == nil {
		g.recentActors = map[string]int{}
	}
	for len(g.recent) > 0 && g.recent[0].timestamp <= timestamp-60000 {
		old := g.recent[0].actor
		g.recentActors[old]--
		if g.recentActors[old] == 0 {
			delete(g.recentActors, old)
		}
		g.recent[0] = foldArrival{}
		g.recent = g.recent[1:]
	}
	g.recent = append(g.recent, foldArrival{timestamp, actor})
	g.recentActors[actor]++
	g.active = len(g.recent) >= 8 && len(g.recentActors) >= 4
	if g.active {
		g.recent, g.recentActors = nil, nil
	}
}

func buildFoldGroups(rows []message, timestamps map[int]int64) map[int]*repeatFold {
	groups := map[int]*repeatFold{}
	index := foldCandidates{
		exact: map[foldCandidateKey][]*repeatFold{},
		long:  map[int64]map[*repeatFold]struct{}{},
	}
	// A history page often repeats the same rich body. Cache only during this
	// rebuild, with a limit for unrelated histories; never retain private text
	// in an application-wide analysis cache.
	fingerprints := map[string]string{}
	fingerprintBytes := 0
	for _, m := range rows {
		if m.system || m.id <= 0 || m.sender != nil || m.author.id == "" || groups[m.id] != nil {
			continue
		}
		content, cached := fingerprints[m.body]
		if !cached {
			content = messageFingerprint(m.body)
			cost := len(m.body) + len(content)
			if len(fingerprints) < foldAnalysisEntries && fingerprintBytes+cost <= foldAnalysisBytes {
				fingerprints[m.body] = content
				fingerprintBytes += cost
			}
		}
		if content == "" {
			continue
		}
		timestamp := int64(m.id)
		if value, ok := timestamps[m.id]; ok {
			timestamp = value
		}
		groups[m.id] = index.arrive(m.id, m.author.id, content, timestamp)
	}
	return groups
}

func (index *foldCandidates) arrive(id int, actor, content string, timestamp int64) *repeatFold {
	units := utf16Length(content)
	g := index.find(content, units, timestamp)
	move := g == nil || g.last/60000 != timestamp/60000
	if g == nil {
		g = &repeatFold{key: fmt.Sprint("group:", id), content: content, first: id, units: units, order: index.groupCount, actors: map[string]bool{}}
		index.groupCount++
	} else if move {
		index.remove(g)
	}
	g.last = timestamp
	if move {
		index.add(g)
	}
	g.ids = append(g.ids, id)
	g.actors[actor] = true
	g.arrive(timestamp, actor)
	return g
}
