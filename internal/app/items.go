package app

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"contexta/internal/domain"
)

// ItemFilter narrows the context explorer. Empty fields do not filter.
type ItemFilter struct {
	Text       string
	Capability string // a capability, or "_none" for whole-product items (never a valid capability ID)
	Category   string
	Platform   string // a platform, or "shared" for items that apply to every platform
	Role       string // owner's role, or the contributor's role for contributions
	Status     string // approved, archived, a contribution status, or "all"; empty hides archived
	Relation   string // depends_on, implements, validates, stale or none
	RelatedTo  string // only items directly linked to this item
	Feature    string // list the feature branch's view (main plus its approved changes) instead of main
	Limit      int
}

const (
	defaultItemLimit = 200
	maxItemLimit     = 500
)

type explorerEntry struct {
	summary ItemSummary
	item    domain.Item
	roles   []string
	linked  map[string]bool // directly linked item IDs
	types   map[domain.RelationType]bool
	stale   bool
}

// ListItems lists official items and proposed new items, filtered. Proposed
// items carry their contribution status and are never shown as approved.
// With a feature, it lists the feature's view instead: main plus the
// feature's approved changes, and the new items proposed in the feature.
func (s *Service) ListItems(ctx context.Context, productID string, f ItemFilter) (ItemList, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ItemList{}, err
	}
	if f.Feature != "" {
		if _, ok := snap.findFeature(f.Feature); !ok {
			return ItemList{}, fmt.Errorf("feature %q: %w", f.Feature, domain.ErrNotFound)
		}
		snap = snap.forFeature(f.Feature)
	}
	v := views{snap}
	c := snap.catalog

	var entries []explorerEntry
	for _, it := range c.Items() {
		e := explorerEntry{summary: v.officialSummary(it), item: it, roles: []string{it.Owner.RoleID},
			linked: map[string]bool{}, types: map[domain.RelationType]bool{}}
		for _, l := range append(append([]domain.Link(nil), c.Outgoing(it.ID)...), c.Incoming(it.ID)...) {
			other := l.To
			if other == it.ID {
				other = l.From
			}
			e.linked[other] = true
			e.types[l.Type] = true
			e.stale = e.stale || l.Stale
		}
		entries = append(entries, e)
	}
	for _, ct := range snap.contributions {
		if ct.Kind != domain.KindCreate || ct.Status == domain.StatusApproved || ct.Feature != snap.feature ||
			(snap.feature != "" && ct.Status == domain.StatusAwaitingMerge) {
			continue // revisions show on their item; approved items are in the catalog; other features are not shown
		}
		e := explorerEntry{summary: v.contributionItemSummary(ct), item: ct.Item,
			roles: []string{ct.Item.Owner.RoleID, ct.ContributorRole}, linked: map[string]bool{}, types: map[domain.RelationType]bool{}}
		for _, r := range ct.Item.Relations {
			e.linked[r.Target] = true
			e.types[r.Type] = true
		}
		entries = append(entries, e)
	}

	type match struct {
		e     explorerEntry
		score int
	}
	var matches []match
	for _, e := range entries {
		if !statusMatches(e.summary.Status, f.Status) ||
			!capabilityMatches(e.item, f.Capability) ||
			(f.Category != "" && string(e.item.Category) != f.Category) ||
			!platformMatches(e.item, f.Platform) ||
			(f.Role != "" && !domain.ContainsString(e.roles, f.Role)) ||
			(f.RelatedTo != "" && !e.linked[f.RelatedTo]) ||
			!relationMatches(e, f.Relation) {
			continue
		}
		extra := e.summary.Owner.Name + " " + e.summary.Owner.RoleName
		score := domain.MatchScore(e.item, f.Text, extra)
		if score == 0 {
			continue
		}
		matches = append(matches, match{e, score})
	}

	capRank := map[string]int{}
	for i, cp := range snap.product.Capabilities {
		capRank[cp.ID] = i
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		ci, cj := rankOf(capRank, matches[i].e.item.Capability), rankOf(capRank, matches[j].e.item.Capability)
		if ci != cj {
			return ci < cj
		}
		return matches[i].e.item.ID < matches[j].e.item.ID
	})

	limit := f.Limit
	if limit <= 0 {
		limit = defaultItemLimit
	}
	if limit > maxItemLimit {
		limit = maxItemLimit
	}
	list := ItemList{Items: []ItemSummary{}, Total: len(matches)}
	for i, m := range matches {
		if i == limit {
			break
		}
		list.Items = append(list.Items, m.e.summary)
	}
	return list, nil
}

func statusMatches(status, filter string) bool {
	switch filter {
	case "", "active":
		return status != ItemStatusArchived && status != string(domain.StatusArchived)
	case "all":
		return true
	}
	return status == filter
}

func capabilityMatches(it domain.Item, filter string) bool {
	switch filter {
	case "":
		return true
	case "_none":
		return it.Capability == ""
	}
	return it.Capability == filter
}

func platformMatches(it domain.Item, filter string) bool {
	switch filter {
	case "":
		return true
	case "shared":
		return len(it.Platforms) == 0
	}
	return it.HasPlatform(domain.Platform(filter))
}

func relationMatches(e explorerEntry, filter string) bool {
	switch filter {
	case "":
		return true
	case "stale":
		return e.stale
	case "none":
		return len(e.linked) == 0
	}
	return e.types[domain.RelationType(filter)]
}

func rankOf(rank map[string]int, id string) int {
	if r, ok := rank[id]; ok {
		return r
	}
	return len(rank)
}

// GetItem returns an official item, or a proposed new item, with its
// relationships in both directions, contributions and history. With a
// feature, it returns the item as the feature sees it: its latest approved
// change in the feature, if any, else the item in main.
func (s *Service) GetItem(ctx context.Context, actorID, productID, itemID, featureID string) (ItemDetail, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ItemDetail{}, err
	}
	var feature domain.Feature
	if featureID != "" {
		f, ok := snap.findFeature(featureID)
		if !ok {
			return ItemDetail{}, fmt.Errorf("feature %q: %w", featureID, domain.ErrNotFound)
		}
		feature, snap = f, snap.forFeature(featureID)
	}
	v := views{snap}
	c := snap.catalog
	p := snap.product

	var d ItemDetail
	var it domain.Item
	if official, ok := c.Item(itemID); ok {
		it = official
		d.ItemSummary = v.officialSummary(it)
		d.Outgoing, d.Incoming = []LinkView{}, []LinkView{}
		for _, l := range c.Outgoing(it.ID) {
			target, _ := c.Item(l.To)
			d.Outgoing = append(d.Outgoing, v.link(l, &target))
		}
		for _, l := range c.Incoming(it.ID) {
			source, _ := c.Item(l.From)
			d.Incoming = append(d.Incoming, v.link(l, &source))
		}
		if it.Archived != nil {
			d.Archived = v.change(*it.Archived)
		}
		hasOpenRevision := d.PendingRevisionID != ""
		d.Permissions = ItemPermissions{
			CanProposeChange: it.Lifecycle != domain.LifecycleArchived && p.IsMember(actorID) && !hasOpenRevision,
			CanArchive:       it.Lifecycle != domain.LifecycleArchived && p.IsLead(actorID) && !hasOpenRevision,
			CanVerifyLinks:   it.IsActive() && (actorID == it.Owner.PersonID || p.IsLead(actorID)),
		}
		if snap.feature != "" {
			// Feature views change nothing in main: no archiving or re-verifying here.
			d.Permissions.CanProposeChange = d.Permissions.CanProposeChange && feature.Status == domain.FeatureOpen
			d.Permissions.CanArchive, d.Permissions.CanVerifyLinks = false, false
		}
	} else {
		ct, ok := latestCreateContribution(snap.contributions, itemID)
		if !ok {
			return ItemDetail{}, fmt.Errorf("item %s: %w", itemID, domain.ErrNotFound)
		}
		it = ct.Item
		d.ItemSummary = v.contributionItemSummary(ct)
		d.Outgoing, d.Incoming = []LinkView{}, []LinkView{}
		for _, r := range it.Relations {
			target, ok := c.Item(r.Target)
			if !ok {
				continue
			}
			l := domain.Link{From: it.ID, To: r.Target, Type: r.Type, PinnedVersion: r.PinnedVersion, CurrentVersion: target.Version,
				Stale: r.PinnedVersion < target.Version}
			d.Outgoing = append(d.Outgoing, v.link(l, &target))
		}
	}

	d.Body = it.Body
	d.References = []ReferenceView{}
	for _, r := range it.References {
		d.References = append(d.References, ReferenceView{Label: r.Label, URL: r.URL})
	}
	d.Assumptions = orEmpty(it.Assumptions)
	d.OpenQuestions = orEmpty(it.OpenQuestions)
	d.Provenance = ProvenanceView{Kind: it.Provenance.Kind, Author: v.person(it.Provenance.Author)}
	if it.Provenance.OnBehalfOf != "" {
		ob := v.person(it.Provenance.OnBehalfOf)
		d.Provenance.OnBehalfOf = &ob
	}

	d.Contributions = []ContributionSummary{}
	for _, ct := range snap.contributions {
		if ct.ItemID == itemID {
			d.Contributions = append(d.Contributions, v.contributionSummary(ct))
		}
	}
	sort.Slice(d.Contributions, func(i, j int) bool { return d.Contributions[i].UpdatedAt.After(d.Contributions[j].UpdatedAt) })

	events, err := s.store.Events(ctx, productID)
	if err != nil {
		return ItemDetail{}, err
	}
	d.History = []ActivityView{}
	for i := len(events) - 1; i >= 0 && len(d.History) < 50; i-- {
		if events[i].ItemID == itemID {
			d.History = append(d.History, v.activity(events[i]))
		}
	}
	return d, nil
}

func latestCreateContribution(cs []domain.Contribution, itemID string) (domain.Contribution, bool) {
	var found domain.Contribution
	ok := false
	for _, ct := range cs {
		if ct.ItemID == itemID && ct.Kind == domain.KindCreate && (!ok || ct.UpdatedAt.After(found.UpdatedAt)) {
			found, ok = ct, true
		}
	}
	return found, ok
}

// Graph returns approved, non-archived items and their relationships.
func (s *Service) Graph(ctx context.Context, productID string) (Graph, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return Graph{}, err
	}
	v := views{snap}
	g := Graph{Nodes: []ItemSummary{}, Edges: []LinkView{}}
	visible := map[string]bool{}
	for _, it := range snap.catalog.Items() {
		if it.Lifecycle == domain.LifecycleArchived {
			continue
		}
		visible[it.ID] = true
		g.Nodes = append(g.Nodes, v.officialSummary(it))
	}
	for _, l := range snap.catalog.Links() {
		if visible[l.From] && visible[l.To] {
			g.Edges = append(g.Edges, v.link(l, nil))
		}
	}
	return g, nil
}

type VerifyLinkInput struct {
	Target string              `json:"target"`
	Type   domain.RelationType `json:"type"`
}

// VerifyLink records that a stale relationship is still correct against the
// target's current version. It changes the pin, not the item's content, so
// the item's version stays the same.
func (s *Service) VerifyLink(ctx context.Context, actorID, productID, itemID string, in VerifyLinkInput) (ItemDetail, error) {
	if err := s.verifyLink(ctx, actorID, productID, itemID, in); err != nil {
		return ItemDetail{}, err
	}
	return s.GetItem(ctx, actorID, productID, itemID, "")
}

func (s *Service) verifyLink(ctx context.Context, actorID, productID, itemID string, in VerifyLinkInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return err
	}
	it, ok := snap.catalog.Item(itemID)
	if !ok {
		return fmt.Errorf("item %s: %w", itemID, domain.ErrNotFound)
	}
	if actorID != it.Owner.PersonID && !snap.product.IsLead(actorID) {
		return fmt.Errorf("%w: only the owner of %s or a product lead can re-verify its relationships", domain.ErrForbidden, itemID)
	}
	if !it.IsActive() {
		return fmt.Errorf("%w: %s is %s", domain.ErrConflict, itemID, it.Lifecycle)
	}
	target, ok := snap.catalog.Item(in.Target)
	if !ok {
		return fmt.Errorf("item %s: %w", in.Target, domain.ErrNotFound)
	}
	idx := -1
	for i, r := range it.Relations {
		if r.Target == in.Target && r.Type == in.Type {
			idx = i
		}
	}
	if idx < 0 {
		return fmt.Errorf("relationship %s %s %s: %w", itemID, in.Type, in.Target, domain.ErrNotFound)
	}
	from := it.Relations[idx].PinnedVersion
	if from == target.Version {
		return nil // already current
	}
	it.Relations[idx].PinnedVersion = target.Version
	if err := s.store.SaveItem(ctx, it); err != nil {
		return err
	}
	if err := s.record(ctx, productID, actorID, domain.ActivityLinkVerified, itemID, "",
		fmt.Sprintf("Re-verified that %s still %s %s (v%d → v%d).", itemID, strings.ReplaceAll(string(in.Type), "_", " "), in.Target, from, target.Version)); err != nil {
		return err
	}
	snap, err = s.load(ctx, productID)
	if err != nil {
		return err
	}
	_, err = s.refreshMainContextLocked(ctx, snap.catalog, actorID, fmt.Sprintf("Relationship %s → %s re-verified", itemID, in.Target))
	return err
}

type ArchiveInput struct {
	Reason string `json:"reason"`
}

// ArchiveItem removes an approved item from official context. Product leads
// decide this; the item stays readable for history.
func (s *Service) ArchiveItem(ctx context.Context, actorID, productID, itemID string, in ArchiveInput) (ItemDetail, error) {
	if err := s.archiveItem(ctx, actorID, productID, itemID, in); err != nil {
		return ItemDetail{}, err
	}
	return s.GetItem(ctx, actorID, productID, itemID, "")
}

func (s *Service) archiveItem(ctx context.Context, actorID, productID, itemID string, in ArchiveInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return err
	}
	if err := requireLead(snap.product, actorID, "archive approved context"); err != nil {
		return err
	}
	it, ok := snap.catalog.Item(itemID)
	if !ok {
		return fmt.Errorf("item %s: %w", itemID, domain.ErrNotFound)
	}
	if it.Lifecycle == domain.LifecycleArchived {
		return fmt.Errorf("%w: %s is already archived", domain.ErrConflict, itemID)
	}
	for _, ct := range snap.contributions {
		if ct.ItemID == itemID && ct.Status.Open() {
			return fmt.Errorf("%w: %s has an open revision (%s, %s); finish or withdraw it first", domain.ErrConflict, itemID, ct.ID, strings.ReplaceAll(string(ct.Status), "_", " "))
		}
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return &domain.ValidationError{Fields: []domain.FieldError{{Field: "reason", Message: "explain why the item is archived"}}}
	}
	it.Lifecycle = domain.LifecycleArchived
	it.Archived = &domain.ChangeRecord{At: s.now(), By: actorID, Note: reason}
	if err := s.store.SaveItem(ctx, it); err != nil {
		return err
	}
	if err := s.record(ctx, productID, actorID, domain.ActivityItemArchived, itemID, "", "Archived: "+reason); err != nil {
		return err
	}
	snap, err = s.load(ctx, productID)
	if err != nil {
		return err
	}
	_, err = s.refreshMainContextLocked(ctx, snap.catalog, actorID, itemID+" archived")
	return err
}
