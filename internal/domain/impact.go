package domain

import (
	"fmt"
	"sort"
)

// ImpactHop is an item reached from the origin by following explicit
// relationships backwards (from what an item builds on to its dependents).
type ImpactHop struct {
	ItemID string
	Depth  int
	Via    Link     // the link that reached this item
	Path   []string // origin → … → this item
}

type OwnerImpact struct {
	PersonID string
	ItemIDs  []string
}

// ImpactReport is a deterministic impact analysis for one item.
//
// Direct dependents are certain to be connected to the change: they declare
// an explicit relationship to the origin. Indirect dependents are only
// connected through other items, so a human must decide whether the change
// actually reaches them.
type ImpactReport struct {
	OriginID       string
	Direct         []ImpactHop
	Indirect       []ImpactHop
	StaleLinks     []Link // stale today, among the origin and affected items
	ProjectedStale []Link // links that become stale once a new origin version is approved
	QAScenarios    []string
	OpenQuestions  []ContextNote
	Owners         []OwnerImpact
}

// AnalyzeImpact walks dependents of originID up to maxDepth hops.
func AnalyzeImpact(c *Catalog, originID string, maxDepth int) (ImpactReport, error) {
	origin, ok := c.Item(originID)
	if !ok {
		return ImpactReport{}, fmt.Errorf("item %s: %w", originID, ErrNotFound)
	}
	report := ImpactReport{OriginID: originID}

	type node struct {
		id    string
		depth int
		path  []string
	}
	visited := map[string]bool{originID: true}
	queue := []node{{originID, 0, []string{originID}}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= maxDepth {
			continue
		}
		incoming := append([]Link(nil), c.Incoming(cur.id)...)
		sort.Slice(incoming, func(i, j int) bool { return incoming[i].From < incoming[j].From })
		for _, l := range incoming {
			src, ok := c.Item(l.From)
			if !ok || !src.IsActive() || visited[l.From] {
				continue
			}
			visited[l.From] = true
			path := append(append([]string(nil), cur.path...), l.From)
			hop := ImpactHop{ItemID: l.From, Depth: cur.depth + 1, Via: l, Path: path}
			if hop.Depth == 1 {
				report.Direct = append(report.Direct, hop)
			} else {
				report.Indirect = append(report.Indirect, hop)
			}
			queue = append(queue, node{l.From, hop.Depth, path})
		}
	}

	affected := map[string]bool{originID: true}
	byOwner := map[string][]string{}
	for _, hop := range append(append([]ImpactHop(nil), report.Direct...), report.Indirect...) {
		affected[hop.ItemID] = true
		it, _ := c.Item(hop.ItemID)
		byOwner[it.Owner.PersonID] = append(byOwner[it.Owner.PersonID], it.ID)
		if it.Category == CategoryQAScenario {
			report.QAScenarios = append(report.QAScenarios, it.ID)
		}
	}

	for _, l := range c.Incoming(originID) {
		if src, ok := c.Item(l.From); ok && src.IsActive() && l.PinnedVersion == origin.Version {
			projected := l
			projected.CurrentVersion = origin.Version + 1
			projected.Stale = true
			report.ProjectedStale = append(report.ProjectedStale, projected)
		}
	}
	for _, l := range c.StaleLinks() {
		if affected[l.From] || affected[l.To] {
			report.StaleLinks = append(report.StaleLinks, l)
		}
	}
	for _, it := range c.ActiveItems() {
		if !affected[it.ID] {
			continue
		}
		for _, q := range nonBlank(it.OpenQuestions) {
			report.OpenQuestions = append(report.OpenQuestions, ContextNote{ItemID: it.ID, ItemTitle: it.Title, OwnerID: it.Owner.PersonID, Text: q})
		}
	}

	owners := make([]string, 0, len(byOwner))
	for id := range byOwner {
		owners = append(owners, id)
	}
	sort.Strings(owners)
	for _, id := range owners {
		report.Owners = append(report.Owners, OwnerImpact{PersonID: id, ItemIDs: byOwner[id]})
	}
	return report, nil
}

// FactChange is a structured fact that differs between two versions.
type FactChange struct {
	Key    string
	Before string // empty when added
	After  string // empty when removed
}

// DiffFacts compares the facts of two versions of an item.
func DiffFacts(before, after []Fact) []FactChange {
	old := map[string]string{}
	for _, f := range before {
		old[f.Key] = f.Value
	}
	seen := map[string]bool{}
	var changes []FactChange
	for _, f := range after {
		seen[f.Key] = true
		if prev, ok := old[f.Key]; !ok || normalizeFactValue(prev) != normalizeFactValue(f.Value) {
			changes = append(changes, FactChange{Key: f.Key, Before: old[f.Key], After: f.Value})
		}
	}
	for _, f := range before {
		if !seen[f.Key] {
			changes = append(changes, FactChange{Key: f.Key, Before: f.Value})
		}
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Key < changes[j].Key })
	return changes
}
