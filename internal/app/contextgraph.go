package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"contexta/internal/domain"
)

// ContextGraph shows how sections and items build the main context: the main
// context at the center, its sections in order, the approved, active items in
// each section and the relationships among them.
type ContextGraph struct {
	Center   GraphCenter    `json:"center"`
	Sections []GraphSection `json:"sections"`
	Items    []GraphItem    `json:"items"`
	Links    []GraphLink    `json:"links"`
}

// GraphCenter is the main context itself.
type GraphCenter struct {
	Revision    int       `json:"revision"`
	GeneratedAt time.Time `json:"generatedAt"`
	Trigger     string    `json:"trigger"`
	ItemCount   int       `json:"itemCount"`
	Health      Health    `json:"health"`
	Conflicts   int       `json:"conflicts"`
	StaleLinks  int       `json:"staleLinks"`
	Gaps        int       `json:"gaps"`
}

// GraphSection is one main-context section. ItemIDs lists its approved items
// in main-context order; ghosts never count toward a section.
type GraphSection struct {
	ID           domain.SectionID         `json:"id"`
	Title        string                   `json:"title"`
	Missing      bool                     `json:"missing"`
	ItemIDs      []string                 `json:"itemIds"`
	Capabilities []CapabilityCoverageView `json:"capabilities,omitempty"` // the capabilities section only
}

// GraphItem is an item with the section it builds. A ghost is a proposed new
// item on main (draft, pending review, changes requested or awaiting merge):
// shown faded, never part of the main context.
type GraphItem struct {
	ItemSummary
	Section domain.SectionID `json:"section"`
	Ghost   bool             `json:"ghost"`
}

// GraphLink is a relationship between two items of the graph. Ghost links
// are declared by a proposed item.
type GraphLink struct {
	LinkView
	Ghost bool `json:"ghost,omitempty"`
}

// ContextGraph returns the main context as a graph. With drafts, proposed new
// items on main are added as ghosts with their relationships; feature-branch
// work is never included.
func (s *Service) ContextGraph(ctx context.Context, productID string, drafts bool) (ContextGraph, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ContextGraph{}, err
	}
	mc, err := s.refreshMainContextLocked(ctx, snap.catalog, SystemActor, "")
	if err != nil {
		return ContextGraph{}, err
	}
	v := views{snap}
	c := snap.catalog
	g := ContextGraph{
		Center: GraphCenter{
			Revision:    mc.Revision,
			GeneratedAt: mc.GeneratedAt,
			Trigger:     mc.Trigger,
			ItemCount:   len(mc.Sources),
			Health:      assessHealth(countItems(snap, mc)),
			Conflicts:   len(mc.Conflicts),
			StaleLinks:  len(mc.StaleLinks),
			Gaps:        len(mc.Gaps),
		},
		Sections: []GraphSection{},
		Items:    []GraphItem{},
		Links:    []GraphLink{},
	}

	included := map[string]bool{}
	sectionRank := map[domain.SectionID]int{}
	for i, sec := range mc.Sections {
		sectionRank[sec.ID] = i
		gs := GraphSection{ID: sec.ID, Title: sec.Title, Missing: sec.Missing, ItemIDs: []string{}}
		for _, e := range sec.Entries {
			it, ok := c.Item(e.ItemID)
			if !ok {
				continue
			}
			gs.ItemIDs = append(gs.ItemIDs, it.ID)
			g.Items = append(g.Items, GraphItem{ItemSummary: v.officialSummary(it), Section: sec.ID})
			included[it.ID] = true
		}
		if sec.ID == domain.SectionCapabilities {
			gs.Capabilities = coverageViews(mc.Capabilities)
		}
		g.Sections = append(g.Sections, gs)
	}
	for _, l := range c.Links() {
		if included[l.From] && included[l.To] {
			g.Links = append(g.Links, GraphLink{LinkView: v.link(l, nil)})
		}
	}
	if !drafts {
		return g, nil
	}

	var ghosts []domain.Contribution
	seen := map[string]bool{}
	for _, ct := range snap.contributions {
		section := ct.Item.Category.Info().Section
		if ct.Kind != domain.KindCreate || ct.Feature != "" || !ct.Status.Open() || section == "" ||
			included[ct.ItemID] || seen[ct.ItemID] {
			continue
		}
		seen[ct.ItemID] = true
		ghosts = append(ghosts, ct)
	}
	capRank := map[string]int{}
	for i, cp := range snap.product.Capabilities {
		capRank[cp.ID] = i
	}
	sort.SliceStable(ghosts, func(i, j int) bool {
		a, b := ghosts[i].Item, ghosts[j].Item
		if sa, sb := sectionRank[a.Category.Info().Section], sectionRank[b.Category.Info().Section]; sa != sb {
			return sa < sb
		}
		if ca, cb := capabilityRank(capRank, a.Capability), capabilityRank(capRank, b.Capability); ca != cb {
			return ca < cb
		}
		return a.ID < b.ID
	})
	for _, ct := range ghosts {
		g.Items = append(g.Items, GraphItem{ItemSummary: v.contributionItemSummary(ct), Section: ct.Item.Category.Info().Section, Ghost: true})
		for _, r := range ct.Item.Relations {
			target, ok := c.Item(r.Target)
			if !ok || !included[target.ID] {
				continue
			}
			l := domain.Link{From: ct.ItemID, To: target.ID, Type: r.Type, PinnedVersion: r.PinnedVersion, CurrentVersion: target.Version,
				Stale: r.PinnedVersion < target.Version}
			g.Links = append(g.Links, GraphLink{LinkView: v.link(l, nil), Ghost: true})
		}
	}
	return g, nil
}

// capabilityRank orders whole-product items first, then items by
// capability, as the main context does.
func capabilityRank(rank map[string]int, id string) int {
	if id == "" {
		return -1
	}
	return rankOf(rank, id)
}

// ItemFile returns an official item's file exactly as stored. Proposed items
// have no file until they are merged.
func (s *Service) ItemFile(ctx context.Context, productID, itemID string) ([]byte, error) {
	if _, err := s.store.Product(ctx, productID); err != nil {
		return nil, err
	}
	data, err := s.store.ItemFile(ctx, productID, itemID)
	if !errors.Is(err, domain.ErrNotFound) {
		return data, err
	}
	contributions, cerr := s.store.Contributions(ctx, productID)
	if cerr != nil {
		return nil, cerr
	}
	if ct, ok := latestCreateContribution(contributions, itemID); ok {
		return nil, fmt.Errorf("item %s is proposed in %s and has no file until it is merged: %w", itemID, ct.ID, domain.ErrNotFound)
	}
	return nil, err
}
