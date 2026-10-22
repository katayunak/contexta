package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"contexta/internal/domain"
)

// Feature branches are separate lines of product context inside Contexta
// (not Git branches). A feature's approved contributions are part of its
// context at once: the feature's context is main plus, for every item the
// feature changed, its latest approved change. Nothing reaches main until
// the feature is merged: a technical feature by the Engineering Manager, a
// product feature once each supervisor whose group it changed has
// confirmed.

type FeatureInput struct {
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Kind        domain.FeatureKind `json:"kind"` // required: product or technical
}

type FeatureKindInput struct {
	Kind domain.FeatureKind `json:"kind"`
}

// FeatureConfirmationView is one confirmation a feature's merge needs: the
// position, who holds it now, and whether they confirmed. "PM ✓ · EM:
// waiting".
type FeatureConfirmationView struct {
	As        domain.Confirmer `json:"as"`
	AsLabel   string           `json:"asLabel"`
	Person    *ActorRef        `json:"person,omitempty"`
	Confirmed bool             `json:"confirmed"`
	At        *time.Time       `json:"at,omitempty"`
}

// FeatureRef names the feature branch a contribution or item belongs to.
type FeatureRef struct {
	ID     string               `json:"id"`
	Name   string               `json:"name"`
	Status domain.FeatureStatus `json:"status"`
}

// FeatureCounts counts a feature's contributions by status. Approved
// contributions are part of the feature and wait for the feature's merge.
type FeatureCounts struct {
	Drafts           int `json:"drafts"`
	PendingReview    int `json:"pendingReview"`
	ChangesRequested int `json:"changesRequested"`
	Approved         int `json:"approved"`
	Merged           int `json:"merged"`
	Rejected         int `json:"rejected"`
	Archived         int `json:"archived"`
}

type FeatureSummary struct {
	ID          string               `json:"id"`
	Name        string               `json:"name"`
	Description string               `json:"description"`
	Kind        domain.FeatureKind   `json:"kind"`
	Status      domain.FeatureStatus `json:"status"`
	// Confirmations are, for an open feature, the confirmations its merge
	// needs given the groups its approved changes touch; for a merged
	// feature, the ones that merged it.
	Confirmations []FeatureConfirmationView `json:"confirmations"`
	CreatedBy     ActorRef                  `json:"createdBy"`
	CreatedAt     time.Time                 `json:"createdAt"`
	UpdatedAt     time.Time                 `json:"updatedAt"` // latest change to the feature or its contributions
	MergedBy      *ActorRef                 `json:"mergedBy,omitempty"`
	MergedAt      *time.Time                `json:"mergedAt,omitempty"`
	ClosedBy      *ActorRef                 `json:"closedBy,omitempty"`
	ClosedAt      *time.Time                `json:"closedAt,omitempty"`
	Counts        FeatureCounts             `json:"counts"`
	ChangedItems  int                       `json:"changedItems"` // items with approved (or, once merged, merged) changes
	OpenWork      int                       `json:"openWork"`     // drafts, pending reviews and requested changes; they block the merge
	Conflicts     int                       `json:"conflicts"`    // changed items that conflict with main
	Platforms     []domain.Platform         `json:"platforms"`    // platforms its contributions are about
	Contributors  []ActorRef                `json:"contributors"`
	// Permissions are the acting person's, so the Supervisor panel can show
	// each supervisor their own confirmation.
	Permissions FeaturePermissions `json:"permissions"`
}

// FeatureChangeView is one item the feature changes, compared with main.
type FeatureChangeView struct {
	ItemID          string            `json:"itemId"`
	Title           string            `json:"title"`
	Category        domain.Category   `json:"category"`
	Capability      string            `json:"capability"`
	Platforms       []domain.Platform `json:"platforms"`
	New             bool              `json:"new"`             // not in main when the feature changed it
	BaseVersion     int               `json:"baseVersion"`     // main version the feature started from; 0 for new items
	MainVersion     int               `json:"mainVersion"`     // version in main today; 0 if it is not in main
	Version         int               `json:"version"`         // version it becomes in main when the feature is merged
	ContributionID  string            `json:"contributionId"`  // the latest approved change
	ContributionIDs []string          `json:"contributionIds"` // every approved change to the item, oldest first
	FactChanges     []FactChangeView  `json:"factChanges"`     // against main today
	Conflict        string            `json:"conflict,omitempty"`
}

type FeaturePermissions struct {
	CanContribute bool `json:"canContribute"`
	// CanMerge: the acting person may confirm the merge now. MergesNow says
	// that their confirmation is the last one needed, so it merges the
	// feature.
	CanMerge      bool `json:"canMerge"`
	MergesNow     bool `json:"mergesNow"`
	CanClose      bool `json:"canClose"`
	CanChangeKind bool `json:"canChangeKind"`
}

type FeatureDetail struct {
	FeatureSummary
	Contributions []ContributionSummary `json:"contributions"`
	Changes       []FeatureChangeView   `json:"changes"`
	Context       *MainContextView      `json:"context,omitempty"` // main plus the feature, while it is open
	MergeBlockers []string              `json:"mergeBlockers"`     // why the feature cannot be merged now
	Activity      []ActivityView        `json:"activity"`
}

const featureActivityLimit = 30

// inProgress reports whether a contribution is still being worked on where
// it targets: on main until it is merged; in a feature until it is approved,
// because approved changes are already part of the feature.
func inProgress(ct domain.Contribution) bool {
	if ct.Feature == "" {
		return ct.Status.Open()
	}
	return ct.Status == domain.StatusDraft || ct.Status == domain.StatusPendingReview || ct.Status == domain.StatusChangesRequested
}

// featureHeads returns, per item, the feature's latest contribution with the
// given status: awaiting_merge for an open feature's approved changes.
func featureHeads(cs []domain.Contribution, featureID string, status domain.ContributionStatus) map[string]domain.Contribution {
	heads := map[string]domain.Contribution{}
	for _, ct := range cs {
		if ct.Feature != featureID || ct.Status != status {
			continue
		}
		if prev, ok := heads[ct.ItemID]; !ok || decidedAfter(ct, prev) {
			heads[ct.ItemID] = ct
		}
	}
	return heads
}

func decidedAfter(a, b domain.Contribution) bool {
	if a.DecidedAt != nil && b.DecidedAt != nil && !a.DecidedAt.Equal(*b.DecidedAt) {
		return a.DecidedAt.After(*b.DecidedAt)
	}
	return a.ID > b.ID
}

func sortedHeads(heads map[string]domain.Contribution) []domain.Contribution {
	out := make([]domain.Contribution, 0, len(heads))
	for _, h := range heads {
		out = append(out, h)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ItemID < out[j].ItemID })
	return out
}

// featureItem is how a feature's latest approved change of an item reads in
// the feature's context: the version it will have in main once merged.
func featureItem(h domain.Contribution) domain.Item {
	it := h.Item
	it.Version = h.BaseVersion + 1
	it.Updated = domain.ChangeRecord{At: h.UpdatedAt, By: h.ContributorID, Note: h.Summary}
	if h.DecidedAt != nil {
		it.Approved = &domain.ChangeRecord{At: *h.DecidedAt, By: h.DecidedBy, Note: h.ID}
	}
	return it
}

// featureCatalog is main plus the feature's approved changes.
func (snap snapshot) featureCatalog(featureID string) *domain.Catalog {
	if c, ok := snap.featureCats[featureID]; ok {
		return c
	}
	heads := featureHeads(snap.contributions, featureID, domain.StatusAwaitingMerge)
	items := make([]domain.Item, 0, len(snap.main.Items())+len(heads))
	for _, it := range snap.main.Items() {
		if _, changed := heads[it.ID]; !changed {
			items = append(items, it)
		}
	}
	for _, h := range heads {
		items = append(items, featureItem(h))
	}
	c := domain.NewCatalog(snap.product, items)
	snap.featureCats[featureID] = c
	return c
}

// forFeature returns the snapshot as seen from a feature branch.
func (snap snapshot) forFeature(featureID string) snapshot {
	v := snap
	v.catalog, v.feature = snap.featureCatalog(featureID), featureID
	return v
}

// targetCatalog is the catalog a contribution's base and links resolve in.
func (snap snapshot) targetCatalog(ct domain.Contribution) *domain.Catalog {
	if ct.Feature == "" {
		return snap.main
	}
	return snap.featureCatalog(ct.Feature)
}

func (snap snapshot) findFeature(id string) (domain.Feature, bool) {
	for _, f := range snap.features {
		if f.ID == id {
			return f, true
		}
	}
	return domain.Feature{}, false
}

// openFeature returns a feature that contributions may target.
func (snap snapshot) openFeature(id string) (domain.Feature, error) {
	f, ok := snap.findFeature(id)
	if !ok {
		return domain.Feature{}, fmt.Errorf("feature %q: %w", id, domain.ErrNotFound)
	}
	if f.Status != domain.FeatureOpen {
		return domain.Feature{}, fmt.Errorf("%w: %s is %s; contributions can no longer target it", domain.ErrConflict, f.Name, f.Status)
	}
	return f, nil
}

// featureState is what a feature contains and what stands between it and main.
type featureState struct {
	feature   domain.Feature
	all       []domain.Contribution // every contribution that targets it
	heads     []domain.Contribution // per changed item, the latest approved (or merged) change
	chains    map[string][]string   // per changed item, its approved changes, oldest first
	openWork  []domain.Contribution
	conflicts map[string]string // item ID → why it conflicts with main
	// Which groups the approved changes touch: product-group context, and
	// any other group. They decide whose confirmations the merge needs.
	changesProduct, changesOther bool
}

// required lists the confirmations the feature's merge needs.
func (st featureState) required() []domain.Confirmer {
	return st.feature.RequiredConfirmers(st.changesProduct, st.changesOther)
}

// productContributions counts the feature's open contributions with
// product-group context, which keep it from becoming a technical feature.
func (st featureState) productContributions() int {
	n := 0
	for _, ct := range st.all {
		if ct.Status.Open() && ct.RoutingCategory().IsProductGroup() {
			n++
		}
	}
	return n
}

func (snap snapshot) featureState(f domain.Feature) featureState {
	st := featureState{feature: f, chains: map[string][]string{}, conflicts: map[string]string{}}
	status := domain.StatusAwaitingMerge
	if f.Status == domain.FeatureMerged {
		status = domain.StatusApproved
	}
	var changes []domain.Contribution
	for _, ct := range snap.contributions {
		if ct.Feature != f.ID {
			continue
		}
		st.all = append(st.all, ct)
		if inProgress(ct) {
			st.openWork = append(st.openWork, ct)
		}
		if ct.Status == status {
			changes = append(changes, ct)
		}
	}
	sort.Slice(changes, func(i, j int) bool { return decidedAfter(changes[j], changes[i]) })
	for _, ct := range changes {
		st.chains[ct.ItemID] = append(st.chains[ct.ItemID], ct.ID)
	}
	st.heads = sortedHeads(featureHeads(snap.contributions, f.ID, status))
	for _, h := range st.heads {
		// Compared with main too: an earlier change in the chain may have
		// moved the item out of the product group.
		onMain, _ := snap.main.Item(h.ItemID)
		if h.RoutingCategory().IsProductGroup() || onMain.Category.IsProductGroup() {
			st.changesProduct = true
		} else {
			st.changesOther = true
		}
	}
	if f.Status != domain.FeatureOpen {
		return st
	}
	cat := snap.featureCatalog(f.ID)
	for _, h := range st.heads {
		if msg := featureConflict(snap.main, cat, h); msg != "" {
			st.conflicts[h.ItemID] = msg
		}
	}
	return st
}

// featureConflict explains why a feature's change to an item cannot be
// merged into main, or returns "": main changed the item after the feature
// started from it, or a linked item was archived.
func featureConflict(main, featureCat *domain.Catalog, h domain.Contribution) string {
	current, inMain := main.Item(h.ItemID)
	switch {
	case h.BaseVersion == 0 && inMain:
		return fmt.Sprintf("%s was added to main separately", h.ItemID)
	case h.BaseVersion > 0 && !inMain:
		return fmt.Sprintf("%s no longer exists in main", h.ItemID)
	case h.BaseVersion > 0 && current.Version != h.BaseVersion:
		return fmt.Sprintf("%s changed in main to v%d after this feature started from v%d; revise it in the feature and rebase onto v%d",
			h.ItemID, current.Version, h.BaseVersion, current.Version)
	}
	var verr *domain.ValidationError
	if errors.As(featureCat.CheckRelationTargets(h.Item), &verr) {
		msgs := make([]string, len(verr.Fields))
		for i, f := range verr.Fields {
			msgs[i] = f.Message
		}
		return h.ItemID + "'s relationships need updating (" + strings.Join(msgs, "; ") + ")"
	}
	return ""
}

// mergeBlockers lists why an open feature cannot be merged now.
func (st featureState) mergeBlockers() []string {
	out := []string{}
	if st.feature.Status != domain.FeatureOpen {
		return out
	}
	if len(st.openWork) > 0 {
		parts := make([]string, len(st.openWork))
		for i, ct := range st.openWork {
			parts[i] = fmt.Sprintf("%s (%s)", ct.ID, strings.ReplaceAll(string(ct.Status), "_", " "))
		}
		out = append(out, "Work in progress: "+strings.Join(parts, ", ")+". It must be approved, rejected or archived first.")
	}
	for _, h := range st.heads {
		if msg := st.conflicts[h.ItemID]; msg != "" {
			out = append(out, "Conflict with main: "+msg+".")
		}
	}
	var undecided []string
	for _, h := range st.heads {
		if n := h.UndecidedRelations(); n > 0 && st.feature.Status == domain.FeatureOpen && h.Status == domain.StatusAwaitingMerge {
			undecided = append(undecided, fmt.Sprintf("%s (%s)", h.ID, plural(n, "relationship", "relationships")))
		}
	}
	if len(undecided) > 0 {
		out = append(out, "Relationships to decide: "+strings.Join(undecided, ", ")+". The Product Manager or the supervisor must accept or reject them first.")
	}
	if len(st.heads) == 0 && len(st.openWork) == 0 {
		out = append(out, "There are no approved changes to merge yet.")
	}
	return out
}

// ListFeatures lists the product's feature branches: open ones first, most
// recently changed first.
func (s *Service) ListFeatures(ctx context.Context, actorID, productID string) ([]FeatureSummary, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return nil, err
	}
	v := views{snap}
	out := make([]FeatureSummary, 0, len(snap.features))
	for _, f := range snap.features {
		st := snap.featureState(f)
		fs := v.featureSummary(st)
		fs.Permissions = snap.featurePermissions(st, actorID)
		out = append(out, fs)
	}
	sort.SliceStable(out, func(i, j int) bool {
		oi, oj := out[i].Status == domain.FeatureOpen, out[j].Status == domain.FeatureOpen
		if oi != oj {
			return oi
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out, nil
}

// GetFeature returns a feature branch with its contributions, its changes
// compared with main, its context and what the acting person may do.
func (s *Service) GetFeature(ctx context.Context, actorID, productID, featureID string) (FeatureDetail, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return FeatureDetail{}, err
	}
	f, ok := snap.findFeature(featureID)
	if !ok {
		return FeatureDetail{}, fmt.Errorf("feature %q: %w", featureID, domain.ErrNotFound)
	}
	events, err := s.store.Events(ctx, productID)
	if err != nil {
		return FeatureDetail{}, err
	}
	return s.featureDetail(snap, f, actorID, events), nil
}

func (s *Service) featureDetail(snap snapshot, f domain.Feature, actorID string, events []domain.ActivityEvent) FeatureDetail {
	v := views{snap}
	st := snap.featureState(f)
	d := FeatureDetail{
		FeatureSummary: v.featureSummary(st),
		Contributions:  []ContributionSummary{},
		Changes:        []FeatureChangeView{},
		MergeBlockers:  st.mergeBlockers(),
		Activity:       []ActivityView{},
	}
	for _, ct := range st.all {
		d.Contributions = append(d.Contributions, v.contributionSummary(ct))
	}
	sort.SliceStable(d.Contributions, func(i, j int) bool { return d.Contributions[i].UpdatedAt.After(d.Contributions[j].UpdatedAt) })

	open := f.Status == domain.FeatureOpen
	for _, h := range st.heads {
		c := FeatureChangeView{
			ItemID:          h.ItemID,
			Title:           h.Item.Title,
			Category:        h.Item.Category,
			Capability:      h.Item.Capability,
			Platforms:       orEmpty(h.Item.Platforms),
			New:             h.BaseVersion == 0,
			BaseVersion:     h.BaseVersion,
			Version:         h.BaseVersion + 1,
			ContributionID:  h.ID,
			ContributionIDs: st.chains[h.ItemID],
			FactChanges:     []FactChangeView{},
			Conflict:        st.conflicts[h.ItemID],
		}
		var before []domain.Fact
		if current, ok := snap.main.Item(h.ItemID); ok {
			c.MainVersion, before = current.Version, current.Facts
		}
		if open {
			for _, fc := range domain.DiffFacts(before, h.Item.Facts) {
				c.FactChanges = append(c.FactChanges, FactChangeView{Key: fc.Key, Before: fc.Before, After: fc.After})
			}
		}
		d.Changes = append(d.Changes, c)
	}

	if open {
		fsnap := snap.forFeature(f.ID)
		mc := s.gen.Generate(fsnap.catalog)
		mc.Trigger = "Main plus the approved changes of " + f.Name
		cv := views{fsnap}.mainContext(mc)
		d.Context = &cv
	}
	for i := len(events) - 1; i >= 0 && len(d.Activity) < featureActivityLimit; i-- {
		if events[i].FeatureID == f.ID {
			d.Activity = append(d.Activity, v.activity(events[i]))
		}
	}
	d.Permissions = snap.featurePermissions(st, actorID)
	return d
}

// featurePermissions says what the acting person may do with a feature:
// confirm its merge (the last confirmation merges it), close it, change its
// kind or contribute to it.
func (snap snapshot) featurePermissions(st featureState, actorID string) FeaturePermissions {
	p := snap.product
	f := st.feature
	open := f.Status == domain.FeatureOpen
	closer := f.Closer(p).Holder(p)
	_, confirmErr := f.CheckConfirm(p, actorID, st.changesProduct, st.changesOther)
	canMerge := open && confirmErr == nil && len(st.mergeBlockers()) == 0
	return FeaturePermissions{
		CanContribute: open && p.IsMember(actorID),
		CanMerge:      canMerge,
		MergesNow:     canMerge && len(f.Missing(p, st.required())) == 1,
		CanClose:      open && ((actorID != "" && actorID == closer) || (actorID == f.CreatedBy && len(st.all) == 0)),
		CanChangeKind: open && p.IsLead(actorID) && (f.Kind == domain.FeatureTechnical || st.productContributions() == 0),
	}
}

// CreateFeature starts a feature branch from main, as a product feature or
// a technical feature. Any member can.
func (s *Service) CreateFeature(ctx context.Context, actorID, productID string, in FeatureInput) (FeatureDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return FeatureDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return FeatureDetail{}, err
	}
	if err := requireMember(snap.product, actorID); err != nil {
		return FeatureDetail{}, err
	}
	name := strings.TrimSpace(in.Name)
	base := domain.Slugify(name)
	if base == "" {
		msg := "is required"
		if name != "" {
			msg = "must contain letters or digits"
		}
		return FeatureDetail{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "name", Message: msg}}}
	}
	if !in.Kind.Valid() {
		return FeatureDetail{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "kind", Message: "choose a product feature or a technical feature"}}}
	}
	taken := map[string]bool{}
	for _, f := range snap.features {
		taken[f.ID] = true
		if f.Status == domain.FeatureOpen && strings.EqualFold(f.Name, name) {
			return FeatureDetail{}, fmt.Errorf("%w: an open feature branch named %q already exists", domain.ErrConflict, f.Name)
		}
	}
	f := domain.Feature{
		ID:          base,
		ProductID:   productID,
		Name:        name,
		Description: strings.TrimSpace(in.Description),
		Kind:        in.Kind,
		Status:      domain.FeatureOpen,
		CreatedBy:   actorID,
		CreatedAt:   s.now(),
	}
	for n := 2; taken[f.ID]; n++ {
		f.ID = fmt.Sprintf("%s-%d", base, n)
	}
	if err := f.Validate(); err != nil {
		return FeatureDetail{}, err
	}
	if err := s.store.SaveFeature(ctx, f); err != nil {
		return FeatureDetail{}, err
	}
	if err := s.recordEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: actorID, Kind: domain.ActivityFeatureCreated, FeatureID: f.ID,
		Summary: fmt.Sprintf("Started feature branch %s from main, as a %s.", f.Name, f.Kind.Title())}); err != nil {
		return FeatureDetail{}, err
	}
	return s.reloadFeature(ctx, actorID, productID, f.ID)
}

// MergeFeature records the acting supervisor's confirmation that the
// feature may be merged. A technical feature needs the Engineering
// Manager's; a product feature the Product Manager's when it changed
// product-group context and the Engineering Manager's when it changed
// anything else. The last confirmation writes the feature's approved
// changes to main: each changed item once, as its next version. All of its
// approved contributions are marked merged and the main context is
// regenerated once. A confirmation is refused while the feature has open
// work, conflicts or undecided relationships.
func (s *Service) MergeFeature(ctx context.Context, actorID, productID, featureID string) (FeatureDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return FeatureDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return FeatureDetail{}, err
	}
	f, ok := snap.findFeature(featureID)
	if !ok {
		return FeatureDetail{}, fmt.Errorf("feature %q: %w", featureID, domain.ErrNotFound)
	}
	p := snap.product
	now := s.now()
	st := snap.featureState(f)
	merged := f
	merged.Confirmations = append([]domain.MergeConfirmation(nil), f.Confirmations...)
	last, err := merged.Confirm(p, actorID, st.changesProduct, st.changesOther, now)
	if err != nil {
		return FeatureDetail{}, err
	}
	if blockers := st.mergeBlockers(); len(blockers) > 0 {
		return FeatureDetail{}, fmt.Errorf("%w: %s cannot be merged. %s", domain.ErrConflict, f.Name, strings.Join(blockers, " "))
	}
	if !last {
		if err := s.store.SaveFeature(ctx, merged); err != nil {
			return FeatureDetail{}, err
		}
		var waiting []string
		for _, as := range merged.Missing(p, st.required()) {
			waiting = append(waiting, "the "+as.Title(p))
		}
		as, _ := domain.ConfirmerFor(p, actorID)
		if err := s.recordEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: actorID, Kind: domain.ActivityFeatureMergeConfirmed, FeatureID: f.ID,
			Summary: fmt.Sprintf("Confirmed the merge of feature %s as the %s. It merges once %s confirms.", f.Name, as.Title(p), strings.Join(waiting, " and "))}); err != nil {
			return FeatureDetail{}, err
		}
		return s.reloadFeature(ctx, actorID, productID, f.ID)
	}

	// Build everything before writing anything.
	items := make([]domain.Item, 0, len(st.heads))
	for _, h := range st.heads {
		var current *domain.Item
		if it, ok := snap.main.Item(h.ItemID); ok {
			current = &it
		}
		it, err := h.MergedItem(current, now)
		if err != nil {
			return FeatureDetail{}, err
		}
		items = append(items, it)
	}
	var contributions []domain.Contribution
	for _, ct := range st.all {
		if ct.Status != domain.StatusAwaitingMerge {
			continue
		}
		if err := ct.MergeWithFeature(actorID, now); err != nil {
			return FeatureDetail{}, err
		}
		ct.Revision++
		contributions = append(contributions, ct)
	}

	for _, it := range items {
		if err := s.store.SaveItem(ctx, it); err != nil {
			return FeatureDetail{}, err
		}
	}
	for _, ct := range contributions {
		if err := s.store.SaveContribution(ctx, ct); err != nil {
			return FeatureDetail{}, err
		}
	}
	if err := s.store.SaveFeature(ctx, merged); err != nil {
		return FeatureDetail{}, err
	}
	written := make([]string, len(items))
	for i, it := range items {
		h := st.heads[i]
		written[i] = fmt.Sprintf("%s v%d", it.ID, it.Version)
		if err := s.recordContribution(ctx, actorID, domain.ActivityContributionMerged, h,
			fmt.Sprintf("Merged %s v%d into main with feature %s (%s).", it.ID, it.Version, f.Name, h.ID)); err != nil {
			return FeatureDetail{}, err
		}
	}
	if err := s.recordEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: actorID, Kind: domain.ActivityFeatureMerged, FeatureID: f.ID,
		Summary: fmt.Sprintf("Merged feature %s into main: %s.", f.Name, strings.Join(written, ", "))}); err != nil {
		return FeatureDetail{}, err
	}
	snap, err = s.load(ctx, productID)
	if err != nil {
		return FeatureDetail{}, err
	}
	if _, err := s.refreshMainContextLocked(ctx, snap.catalog, actorID, "Feature "+f.Name+" merged"); err != nil {
		return FeatureDetail{}, err
	}
	return s.reloadFeature(ctx, actorID, productID, f.ID)
}

// CloseFeature abandons a feature branch: its contributions in progress,
// including approved ones, are archived and nothing reaches main. The
// Product Manager closes a product feature, the Engineering Manager a
// technical one, and its creator any feature nobody has contributed to.
func (s *Service) CloseFeature(ctx context.Context, actorID, productID, featureID string) (FeatureDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return FeatureDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return FeatureDetail{}, err
	}
	f, ok := snap.findFeature(featureID)
	if !ok {
		return FeatureDetail{}, fmt.Errorf("feature %q: %w", featureID, domain.ErrNotFound)
	}
	st := snap.featureState(f)
	now := s.now()
	closed := f
	if err := closed.Close(snap.product, actorID, len(st.all), now); err != nil {
		return FeatureDetail{}, err
	}
	archived := 0
	for _, ct := range st.all {
		if !ct.Status.Open() {
			continue
		}
		ct.Withdraw(now)
		ct.Revision++
		if err := s.store.SaveContribution(ctx, ct); err != nil {
			return FeatureDetail{}, err
		}
		archived++
	}
	if err := s.store.SaveFeature(ctx, closed); err != nil {
		return FeatureDetail{}, err
	}
	if err := s.recordEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: actorID, Kind: domain.ActivityFeatureClosed, FeatureID: f.ID,
		Summary: fmt.Sprintf("Closed feature %s and archived %s. Nothing reached main.", f.Name, plural(archived, "contribution", "contributions"))}); err != nil {
		return FeatureDetail{}, err
	}
	return s.reloadFeature(ctx, actorID, productID, f.ID)
}

// SetFeatureKind turns a technical feature into a product feature, or a
// product feature without product-group contributions into a technical
// one. Only product leads change it.
func (s *Service) SetFeatureKind(ctx context.Context, actorID, productID, featureID string, in FeatureKindInput) (FeatureDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return FeatureDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return FeatureDetail{}, err
	}
	f, ok := snap.findFeature(featureID)
	if !ok {
		return FeatureDetail{}, fmt.Errorf("feature %q: %w", featureID, domain.ErrNotFound)
	}
	changed := f
	if err := changed.SetKind(snap.product, actorID, in.Kind, snap.featureState(f).productContributions()); err != nil {
		return FeatureDetail{}, err
	}
	if err := s.store.SaveFeature(ctx, changed); err != nil {
		return FeatureDetail{}, err
	}
	if err := s.recordEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: actorID, Kind: domain.ActivityFeatureKindChanged, FeatureID: f.ID,
		Summary: fmt.Sprintf("Made %s a %s.", f.Name, changed.Kind.Title())}); err != nil {
		return FeatureDetail{}, err
	}
	return s.reloadFeature(ctx, actorID, productID, f.ID)
}

// reloadFeature returns a feature's details after a change. Callers hold s.mu.
func (s *Service) reloadFeature(ctx context.Context, actorID, productID, featureID string) (FeatureDetail, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return FeatureDetail{}, err
	}
	f, ok := snap.findFeature(featureID)
	if !ok {
		return FeatureDetail{}, fmt.Errorf("feature %q: %w", featureID, domain.ErrNotFound)
	}
	events, err := s.store.Events(ctx, productID)
	if err != nil {
		return FeatureDetail{}, err
	}
	return s.featureDetail(snap, f, actorID, events), nil
}

func (v views) featureRef(id string) *FeatureRef {
	if id == "" {
		return nil
	}
	if f, ok := v.snap.findFeature(id); ok {
		return &FeatureRef{ID: f.ID, Name: f.Name, Status: f.Status}
	}
	return &FeatureRef{ID: id, Name: id}
}

// featureConfirmations lists, for an open feature, the confirmations its
// merge needs with who gave them; for a merged one, those recorded.
func (v views) featureConfirmations(st featureState) []FeatureConfirmationView {
	p, f := v.snap.product, st.feature
	out := []FeatureConfirmationView{}
	if f.Status != domain.FeatureOpen {
		for _, c := range f.Confirmations {
			person, at := v.person(c.PersonID), c.At
			out = append(out, FeatureConfirmationView{As: c.As, AsLabel: c.As.Title(p), Person: &person, Confirmed: true, At: &at})
		}
		return out
	}
	for _, as := range st.required() {
		cv := FeatureConfirmationView{As: as, AsLabel: as.Title(p)}
		if holder := as.Holder(p); holder != "" {
			person := v.person(holder)
			cv.Person = &person
		}
		if c, ok := f.Confirmed(p, as); ok {
			at := c.At
			cv.Confirmed, cv.At = true, &at
		}
		out = append(out, cv)
	}
	return out
}

func (v views) featureSummary(st featureState) FeatureSummary {
	f := st.feature
	s := FeatureSummary{
		ID:            f.ID,
		Name:          f.Name,
		Description:   f.Description,
		Kind:          f.Kind,
		Status:        f.Status,
		Confirmations: v.featureConfirmations(st),
		CreatedBy:     v.person(f.CreatedBy),
		CreatedAt:     f.CreatedAt,
		UpdatedAt:     f.CreatedAt,
		MergedAt:      f.MergedAt,
		ClosedAt:      f.ClosedAt,
		ChangedItems:  len(st.heads),
		OpenWork:      len(st.openWork),
		Conflicts:     len(st.conflicts),
		Platforms:     []domain.Platform{},
		Contributors:  []ActorRef{},
	}
	if f.MergedBy != "" {
		m := v.person(f.MergedBy)
		s.MergedBy = &m
	}
	if f.ClosedBy != "" {
		c := v.person(f.ClosedBy)
		s.ClosedBy = &c
	}
	for _, t := range []*time.Time{f.MergedAt, f.ClosedAt} {
		if t != nil && t.After(s.UpdatedAt) {
			s.UpdatedAt = *t
		}
	}
	contributors := map[string]bool{}
	var platforms []domain.Platform
	for _, ct := range st.all {
		switch ct.Status {
		case domain.StatusDraft:
			s.Counts.Drafts++
		case domain.StatusPendingReview:
			s.Counts.PendingReview++
		case domain.StatusChangesRequested:
			s.Counts.ChangesRequested++
		case domain.StatusAwaitingMerge:
			s.Counts.Approved++
		case domain.StatusApproved:
			s.Counts.Merged++
		case domain.StatusRejected:
			s.Counts.Rejected++
		case domain.StatusArchived:
			s.Counts.Archived++
		}
		if ct.UpdatedAt.After(s.UpdatedAt) {
			s.UpdatedAt = ct.UpdatedAt
		}
		if ct.Status != domain.StatusArchived && ct.Status != domain.StatusRejected {
			platforms = append(platforms, ct.Item.Platforms...)
		}
		if !contributors[ct.ContributorID] {
			contributors[ct.ContributorID] = true
			s.Contributors = append(s.Contributors, v.person(ct.ContributorID))
		}
	}
	s.Platforms = orEmpty(domain.NormalizePlatforms(platforms))
	sort.Slice(s.Contributors, func(i, j int) bool { return s.Contributors[i].Name < s.Contributors[j].Name })
	return s
}
