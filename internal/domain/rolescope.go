package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
)

// RoleScope is what one role needs from a product's approved context. It is
// chosen deterministically, from approved active items only:
//
//   - Context (R): items whose category is in the role's guide (for developer
//     roles, only shared items and items for the role's platform), plus items
//     the role owns.
//   - Dependencies (D): items one relationship away from R, in either
//     direction, and items stating a different value for one of R's facts.
//   - Findings (F): the rules engine's conflicts, gaps, assumptions, open
//     questions and stale relationships that involve R or D.
//
// Items outside R reach a role through relationships or the role guide's
// categories, never through guessing.
type RoleScope struct {
	Role       RoleDef
	Fallback   bool       // the role has no guide of its own and uses the general guide
	Categories []Category // the role guide's categories, in priority order
	Platform   Platform   // a developer role's platform; empty for other roles

	Context      []Item
	Dependencies []Dependency
	Findings     RoleFindings

	// RoleFingerprint changes when the role's guide categories, its platform
	// or any item in R (added, removed or changed) changes.
	RoleFingerprint string
	// DependencyFingerprint changes when any item in D, or how it relates to
	// R, changes.
	DependencyFingerprint string
}

// Dependency is an item outside a role's context that the context builds on,
// that builds on the context, or that contradicts it.
type Dependency struct {
	Item      Item
	Links     []Link   // links between this item and items in the role's context
	Conflicts []string // fact keys for which it states a different value than the role's context
}

// RoleFindings are the rules engine's findings that involve a role's context
// or its dependencies.
type RoleFindings struct {
	Conflicts     []FactConflict
	Gaps          []Gap
	Assumptions   []ContextNote
	OpenQuestions []ContextNote
	StaleLinks    []Link
}

// ScopeRole computes a role's scope from a catalog and the main context the
// rules engine generated from the same catalog.
func ScopeRole(c *Catalog, mc MainContext, g Guide, role RoleDef) RoleScope {
	rg, fallback := g.Role(role.ID)
	sc := RoleScope{Role: role, Fallback: fallback, Categories: rg.Categories}
	if p, ok := RolePlatform(role.ID); ok {
		sc.Platform = p
	}

	rank := map[Category]int{}
	for i, cat := range rg.Categories {
		rank[cat] = i
	}
	inContext := map[string]bool{}
	for _, it := range c.ActiveItems() {
		_, listed := rank[it.Category]
		if listed && sc.Platform != "" && len(it.Platforms) > 0 && !it.HasPlatform(sc.Platform) {
			listed = false
		}
		if listed || it.Owner.RoleID == role.ID {
			sc.Context = append(sc.Context, it)
			inContext[it.ID] = true
		}
	}
	categoryRank := func(cat Category) int {
		if r, ok := rank[cat]; ok {
			return r
		}
		return len(rank)
	}
	sort.SliceStable(sc.Context, func(i, j int) bool {
		ri, rj := categoryRank(sc.Context[i].Category), categoryRank(sc.Context[j].Category)
		if ri != rj {
			return ri < rj
		}
		return sc.Context[i].ID < sc.Context[j].ID
	})

	deps := map[string]*Dependency{}
	dependency := func(id string) *Dependency {
		if inContext[id] {
			return nil
		}
		if d, ok := deps[id]; ok {
			return d
		}
		it, ok := c.Item(id)
		if !ok || !it.IsActive() {
			return nil
		}
		d := &Dependency{Item: it}
		deps[id] = d
		return d
	}
	for _, it := range sc.Context {
		for _, l := range c.Outgoing(it.ID) {
			if d := dependency(l.To); d != nil {
				d.Links = append(d.Links, l)
			}
		}
		for _, l := range c.Incoming(it.ID) {
			if d := dependency(l.From); d != nil {
				d.Links = append(d.Links, l)
			}
		}
	}
	for _, cf := range mc.Conflicts {
		if !conflictInvolves(cf, func(id string) bool { return inContext[id] }) {
			continue
		}
		for _, cl := range cf.Claims {
			if d := dependency(cl.ItemID); d != nil && !ContainsString(d.Conflicts, cf.Key) {
				d.Conflicts = append(d.Conflicts, cf.Key)
			}
		}
	}
	for _, d := range deps {
		sort.SliceStable(d.Links, func(i, j int) bool { return linkKey(d.Links[i]) < linkKey(d.Links[j]) })
		sc.Dependencies = append(sc.Dependencies, *d)
	}
	sort.Slice(sc.Dependencies, func(i, j int) bool { return sc.Dependencies[i].Item.ID < sc.Dependencies[j].Item.ID })

	involved := func(id string) bool { return inContext[id] || deps[id] != nil }
	for _, cf := range mc.Conflicts {
		if conflictInvolves(cf, involved) {
			sc.Findings.Conflicts = append(sc.Findings.Conflicts, cf)
		}
	}
	for _, gap := range mc.Gaps {
		if gap.ItemID != "" && involved(gap.ItemID) {
			sc.Findings.Gaps = append(sc.Findings.Gaps, gap)
		}
	}
	for _, n := range mc.Assumptions {
		if involved(n.ItemID) {
			sc.Findings.Assumptions = append(sc.Findings.Assumptions, n)
		}
	}
	for _, n := range mc.OpenQuestions {
		if involved(n.ItemID) {
			sc.Findings.OpenQuestions = append(sc.Findings.OpenQuestions, n)
		}
	}
	for _, l := range mc.StaleLinks {
		if involved(l.From) || involved(l.To) {
			sc.Findings.StaleLinks = append(sc.Findings.StaleLinks, l)
		}
	}

	sc.RoleFingerprint = roleFingerprint(sc)
	sc.DependencyFingerprint = dependencyFingerprint(sc)
	return sc
}

func conflictInvolves(cf FactConflict, in func(string) bool) bool {
	for _, cl := range cf.Claims {
		if in(cl.ItemID) {
			return true
		}
	}
	return false
}

func linkKey(l Link) string { return l.From + " " + string(l.Type) + " " + l.To }

func roleFingerprint(sc RoleScope) string {
	h := sha256.New()
	fmt.Fprintf(h, "role %s\nplatform %s\n", sc.Role.ID, sc.Platform)
	for _, cat := range sc.Categories {
		fmt.Fprintf(h, "category %s\n", cat)
	}
	for _, it := range sc.Context {
		fmt.Fprintf(h, "item %s %d %s\n", it.ID, it.Version, it.ContentHash())
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func dependencyFingerprint(sc RoleScope) string {
	h := sha256.New()
	for _, d := range sc.Dependencies {
		fmt.Fprintf(h, "item %s %d %s\n", d.Item.ID, d.Item.Version, d.Item.ContentHash())
		for _, l := range d.Links {
			fmt.Fprintf(h, "link %s %s %s %d %t\n", l.From, l.Type, l.To, l.PinnedVersion, l.Stale)
		}
		for _, k := range d.Conflicts {
			fmt.Fprintf(h, "conflict %s\n", k)
		}
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}
