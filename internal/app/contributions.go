package app

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"contexta/internal/domain"
)

// ContributionInput creates or edits a contribution. Kind and ItemID are
// only read on creation.
type ContributionInput struct {
	Kind                domain.ContributionKind `json:"kind"`
	ItemID              string                  `json:"itemId"`
	Item                ItemFields              `json:"item"`
	Summary             string                  `json:"summary"`
	ContributorRole     string                  `json:"contributorRole"`
	RequestedReviewerID string                  `json:"requestedReviewerId"`
	Revision            int                     `json:"revision"` // required when editing
	Rebase              bool                    `json:"rebase"`   // move a revision onto the current official version
}

type ContributionFilter struct {
	Status        string // a status, "open", or empty for all
	ContributorID string
	ReviewerID    string
	ItemID        string
}

type ReviewInput struct {
	Decision domain.ReviewDecision `json:"decision"`
	Feedback string                `json:"feedback"`
}

type AssignInput struct {
	ReviewerID string `json:"reviewerId"`
}

// ListContributions lists contributions, most recently updated first.
func (s *Service) ListContributions(ctx context.Context, productID string, f ContributionFilter) ([]ContributionSummary, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return nil, err
	}
	v := views{snap}
	out := []ContributionSummary{}
	for _, ct := range snap.contributions {
		switch {
		case f.Status == "open" && !ct.Status.Open(),
			f.Status != "" && f.Status != "open" && string(ct.Status) != f.Status,
			f.ContributorID != "" && ct.ContributorID != f.ContributorID,
			f.ReviewerID != "" && ct.ReviewerID != f.ReviewerID,
			f.ItemID != "" && ct.ItemID != f.ItemID:
			continue
		}
		out = append(out, v.contributionSummary(ct))
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out, nil
}

// GetContribution returns a contribution with what the acting person may do.
func (s *Service) GetContribution(ctx context.Context, actorID, productID, id string) (ContributionDetail, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ContributionDetail{}, err
	}
	ct, err := s.store.Contribution(ctx, productID, id)
	if err != nil {
		return ContributionDetail{}, err
	}
	return contributionDetail(snap, ct, actorID), nil
}

func contributionDetail(snap snapshot, ct domain.Contribution, actorID string) ContributionDetail {
	v := views{snap}
	p := snap.product
	d := ContributionDetail{
		ContributionSummary: v.contributionSummary(ct),
		RequestedReviewerID: ct.RequestedReviewerID,
		Item:                itemFieldsFromDomain(ct.Item),
		Reviews:             []ReviewView{},
		FactChanges:         []FactChangeView{},
	}
	var before []domain.Fact
	if current, ok := snap.catalog.Item(ct.ItemID); ok && ct.Kind == domain.KindUpdate {
		base := itemFieldsFromDomain(current)
		d.BaseItem = &base
		d.CurrentVersion = current.Version
		d.Outdated = ct.Status.Open() && current.Version != ct.BaseVersion
		before = current.Facts
	}
	for _, fc := range domain.DiffFacts(before, ct.Item.Facts) {
		d.FactChanges = append(d.FactChanges, FactChangeView{Key: fc.Key, Before: fc.Before, After: fc.After})
	}
	for _, r := range ct.Reviews {
		d.Reviews = append(d.Reviews, ReviewView{Reviewer: v.person(r.ReviewerID), Decision: r.Decision, Feedback: r.Feedback, At: r.At})
	}
	if ct.Editable() && ct.Item.Category.Valid() {
		if route, err := domain.RouteReviewer(p, ct.Item.Category, ct.ContributorID, ct.RequestedReviewerID); err == nil {
			r := v.person(route.ReviewerID)
			d.ReviewerPreview, d.ReviewerPreviewReason = &r, route.Reason
		}
	}
	editable := ct.CheckEdit(actorID) == nil
	d.Permissions = ContributionPermissions{
		CanEdit:   editable,
		CanSubmit: editable,
		CanReview: ct.Status == domain.StatusPendingReview && actorID == ct.ReviewerID,
		CanAssign: ct.Status == domain.StatusPendingReview && (p.IsLead(actorID) || actorID == ct.ReviewerID),
		CanArchive: (actorID == ct.ContributorID || p.IsLead(actorID)) &&
			(ct.Status == domain.StatusDraft || ct.Status == domain.StatusChangesRequested || ct.Status == domain.StatusRejected),
	}
	return d
}

// CreateContribution starts a draft: a new item or a revision of an
// official item. Drafts never affect official context.
func (s *Service) CreateContribution(ctx context.Context, actorID, productID string, in ContributionInput) (ContributionDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return ContributionDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ContributionDetail{}, err
	}
	p := snap.product
	if err := requireMember(p, actorID); err != nil {
		return ContributionDetail{}, err
	}
	role, err := contributorRole(p, actorID, in.ContributorRole)
	if err != nil {
		return ContributionDetail{}, err
	}
	now := s.now()
	kind := in.Kind
	if kind == "" {
		kind = domain.KindCreate
	}

	ct := domain.Contribution{
		ProductID:       productID,
		Kind:            kind,
		Summary:         strings.TrimSpace(in.Summary),
		ContributorID:   actorID,
		ContributorRole: role,
		Status:          domain.StatusDraft,
		Revision:        1,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	var base *domain.Item
	switch kind {
	case domain.KindCreate:
		if !in.Item.Category.Valid() {
			return ContributionDetail{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "category", Message: "choose a category"}}}
		}
		ct.ItemID = domain.NextID(in.Item.Category.Info().Prefix, usedItemIDs(snap))
	case domain.KindUpdate:
		current, ok := snap.catalog.Item(in.ItemID)
		if !ok {
			return ContributionDetail{}, fmt.Errorf("item %s: %w", in.ItemID, domain.ErrNotFound)
		}
		if current.Lifecycle == domain.LifecycleArchived {
			return ContributionDetail{}, fmt.Errorf("%w: %s is archived and cannot be revised", domain.ErrConflict, in.ItemID)
		}
		for _, other := range snap.contributions {
			if other.ItemID == in.ItemID && other.Status.Open() {
				return ContributionDetail{}, fmt.Errorf("%w: %s already has an open revision (%s)", domain.ErrConflict, in.ItemID, other.ID)
			}
		}
		ct.ItemID, ct.BaseVersion, base = current.ID, current.Version, &current
	default:
		return ContributionDetail{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "kind", Message: "must be create or update"}}}
	}
	ct.ID = domain.NextID(domain.ContributionPrefix, contributionIDs(snap.contributions))
	ct.Item = buildItem(in.Item, productID, ct.ItemID, actorID, role)
	ct.Item.Relations = pinRelations(ct.Item.Relations, nil, base, snap.catalog)
	if err := setRequestedReviewer(&ct, p, in.RequestedReviewerID); err != nil {
		return ContributionDetail{}, err
	}
	if err := checkDraft(p, snap.catalog, ct); err != nil {
		return ContributionDetail{}, err
	}
	if err := s.store.SaveContribution(ctx, ct); err != nil {
		return ContributionDetail{}, err
	}
	summary := fmt.Sprintf("Started a draft for new %s %s: %s.", strings.ToLower(ct.Item.Category.Info().Label), ct.ItemID, ct.Item.Title)
	if kind == domain.KindUpdate {
		summary = fmt.Sprintf("Started a revision of %s (based on v%d).", ct.ItemID, ct.BaseVersion)
	}
	if err := s.record(ctx, productID, actorID, domain.ActivityContributionCreated, ct.ItemID, ct.ID, summary); err != nil {
		return ContributionDetail{}, err
	}
	return contributionDetail(snap, ct, actorID), nil
}

// UpdateContribution saves edits to a draft, or to a contribution whose
// reviewer requested changes. Revision guards against overwriting a newer save.
func (s *Service) UpdateContribution(ctx context.Context, actorID, productID, id string, in ContributionInput) (ContributionDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return ContributionDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ContributionDetail{}, err
	}
	p := snap.product
	ct, err := s.store.Contribution(ctx, productID, id)
	if err != nil {
		return ContributionDetail{}, err
	}
	if err := ct.CheckEdit(actorID); err != nil {
		return ContributionDetail{}, err
	}
	if in.Revision != ct.Revision {
		return ContributionDetail{}, fmt.Errorf("%w: %s was saved elsewhere (revision %d, yours is %d); reload before editing", domain.ErrConflict, id, ct.Revision, in.Revision)
	}
	role, err := contributorRole(p, actorID, in.ContributorRole)
	if err != nil {
		return ContributionDetail{}, err
	}
	var base *domain.Item
	if ct.Kind == domain.KindUpdate {
		current, ok := snap.catalog.Item(ct.ItemID)
		if !ok {
			return ContributionDetail{}, fmt.Errorf("%w: %s no longer exists", domain.ErrConflict, ct.ItemID)
		}
		base = &current
		if in.Rebase {
			ct.BaseVersion = current.Version
		}
	}
	// The item ID was assigned when the draft was created and stays stable,
	// even if the category (and so its usual prefix) changes.
	previous := ct.Item.Relations
	ct.Item = buildItem(in.Item, productID, ct.ItemID, actorID, role)
	ct.Item.Relations = pinRelations(ct.Item.Relations, previous, base, snap.catalog)
	ct.Summary = strings.TrimSpace(in.Summary)
	ct.ContributorRole = role
	if err := setRequestedReviewer(&ct, p, in.RequestedReviewerID); err != nil {
		return ContributionDetail{}, err
	}
	if err := checkDraft(p, snap.catalog, ct); err != nil {
		return ContributionDetail{}, err
	}
	ct.Revision++
	ct.UpdatedAt = s.now()
	if err := s.store.SaveContribution(ctx, ct); err != nil {
		return ContributionDetail{}, err
	}
	return contributionDetail(snap, ct, actorID), nil
}

// SubmitContribution validates the contribution fully and routes it to the
// appropriate reviewer.
func (s *Service) SubmitContribution(ctx context.Context, actorID, productID, id string) (ContributionDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return ContributionDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ContributionDetail{}, err
	}
	ct, err := s.store.Contribution(ctx, productID, id)
	if err != nil {
		return ContributionDetail{}, err
	}
	if err := snap.catalog.CheckRelationTargets(ct.Item); err != nil {
		return ContributionDetail{}, err
	}
	if ct.Kind == domain.KindUpdate {
		if current, ok := snap.catalog.Item(ct.ItemID); ok && current.Version != ct.BaseVersion {
			return ContributionDetail{}, fmt.Errorf("%w: %s changed to v%d after this revision was started on v%d; update the revision before submitting",
				domain.ErrConflict, ct.ItemID, current.Version, ct.BaseVersion)
		}
	}
	if err := ct.Submit(snap.product, actorID, s.now()); err != nil {
		return ContributionDetail{}, err
	}
	ct.Revision++
	if err := s.store.SaveContribution(ctx, ct); err != nil {
		return ContributionDetail{}, err
	}
	reviewer := snap.people[ct.ReviewerID].Name
	if err := s.record(ctx, productID, actorID, domain.ActivityContributionSubmitted, ct.ItemID, ct.ID,
		fmt.Sprintf("Submitted %s for review by %s. %s.", ct.ItemID, reviewer, ct.ReviewerReason)); err != nil {
		return ContributionDetail{}, err
	}
	return contributionDetail(snap, ct, actorID), nil
}

// ReviewContribution records the reviewer's decision. Approval writes the
// item to official context and regenerates the main context.
func (s *Service) ReviewContribution(ctx context.Context, actorID, productID, id string, in ReviewInput) (ContributionDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return ContributionDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ContributionDetail{}, err
	}
	ct, err := s.store.Contribution(ctx, productID, id)
	if err != nil {
		return ContributionDetail{}, err
	}
	now := s.now()
	decided := ct
	decided.Reviews = append([]domain.Review(nil), ct.Reviews...)
	if err := decided.Decide(actorID, in.Decision, in.Feedback, now); err != nil {
		return ContributionDetail{}, err
	}
	decided.Revision++

	if in.Decision != domain.DecisionApprove {
		if err := s.store.SaveContribution(ctx, decided); err != nil {
			return ContributionDetail{}, err
		}
		kind, verb := domain.ActivityReviewRejected, "Rejected"
		if in.Decision == domain.DecisionRequestChanges {
			kind, verb = domain.ActivityChangesRequested, "Requested changes"
		}
		if err := s.record(ctx, productID, actorID, kind, ct.ItemID, ct.ID, fmt.Sprintf("%s: %s", verb, strings.TrimSpace(in.Feedback))); err != nil {
			return ContributionDetail{}, err
		}
		return contributionDetail(snap, decided, actorID), nil
	}

	if err := snap.catalog.CheckRelationTargets(ct.Item); err != nil {
		return ContributionDetail{}, fmt.Errorf("%w: %v; request changes so the contributor can update the relationships", domain.ErrConflict, err)
	}
	var current *domain.Item
	if it, ok := snap.catalog.Item(ct.ItemID); ok {
		current = &it
	}
	approved, err := ct.ApprovedItem(current, actorID, now)
	if err != nil {
		return ContributionDetail{}, err
	}
	if err := s.store.SaveItem(ctx, approved); err != nil {
		return ContributionDetail{}, err
	}
	if err := s.store.SaveContribution(ctx, decided); err != nil {
		return ContributionDetail{}, err
	}
	if err := s.record(ctx, productID, actorID, domain.ActivityReviewApproved, ct.ItemID, ct.ID,
		fmt.Sprintf("Approved %s v%d: %s.", approved.ID, approved.Version, approved.Title)); err != nil {
		return ContributionDetail{}, err
	}
	snap, err = s.load(ctx, productID)
	if err != nil {
		return ContributionDetail{}, err
	}
	if _, err := s.refreshMainContextLocked(ctx, snap.catalog, actorID, ct.ID+" approved"); err != nil {
		return ContributionDetail{}, err
	}
	return contributionDetail(snap, decided, actorID), nil
}

// AssignReviewer hands a pending contribution to another reviewer.
func (s *Service) AssignReviewer(ctx context.Context, actorID, productID, id string, in AssignInput) (ContributionDetail, error) {
	return s.mutateContribution(ctx, actorID, productID, id, func(snap snapshot, ct *domain.Contribution) (domain.ActivityKind, string, error) {
		if err := ct.AssignReviewer(snap.product, actorID, in.ReviewerID, s.now()); err != nil {
			return "", "", err
		}
		return domain.ActivityReviewerAssigned, fmt.Sprintf("Assigned the review of %s to %s.", ct.ItemID, snap.people[in.ReviewerID].Name), nil
	})
}

// ArchiveContribution withdraws a contribution that will not be pursued.
func (s *Service) ArchiveContribution(ctx context.Context, actorID, productID, id string) (ContributionDetail, error) {
	return s.mutateContribution(ctx, actorID, productID, id, func(snap snapshot, ct *domain.Contribution) (domain.ActivityKind, string, error) {
		if err := ct.Archive(snap.product, actorID, s.now()); err != nil {
			return "", "", err
		}
		return domain.ActivityContributionArchived, fmt.Sprintf("Archived contribution %s for %s.", ct.ID, ct.ItemID), nil
	})
}

func (s *Service) mutateContribution(ctx context.Context, actorID, productID, id string,
	change func(snap snapshot, ct *domain.Contribution) (domain.ActivityKind, string, error)) (ContributionDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return ContributionDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ContributionDetail{}, err
	}
	ct, err := s.store.Contribution(ctx, productID, id)
	if err != nil {
		return ContributionDetail{}, err
	}
	kind, summary, err := change(snap, &ct)
	if err != nil {
		return ContributionDetail{}, err
	}
	ct.Revision++
	if err := s.store.SaveContribution(ctx, ct); err != nil {
		return ContributionDetail{}, err
	}
	if err := s.record(ctx, productID, actorID, kind, ct.ItemID, ct.ID, summary); err != nil {
		return ContributionDetail{}, err
	}
	return contributionDetail(snap, ct, actorID), nil
}

// buildItem maps editable fields onto an item. Owner defaults to the
// contributor; the server controls identity, product and provenance.
func buildItem(f ItemFields, productID, itemID, actorID, role string) domain.Item {
	it := domain.Item{
		ID:            itemID,
		Product:       productID,
		Capability:    strings.TrimSpace(f.Capability),
		Category:      f.Category,
		Platforms:     domain.NormalizePlatforms(f.Platforms),
		Title:         strings.TrimSpace(f.Title),
		Summary:       strings.TrimSpace(f.Summary),
		Body:          strings.TrimSpace(f.Body),
		Owner:         domain.Owner{PersonID: f.Owner.PersonID, RoleID: f.Owner.RoleID},
		Epistemic:     f.Epistemic,
		Lifecycle:     f.Lifecycle,
		Provenance:    domain.Provenance{Kind: domain.ActorHuman, Author: actorID},
		Assumptions:   cleanList(f.Assumptions),
		OpenQuestions: cleanList(f.OpenQuestions),
	}
	if it.Owner.PersonID == "" {
		it.Owner = domain.Owner{PersonID: actorID, RoleID: role}
	}
	if it.Epistemic == "" {
		it.Epistemic = domain.EpistemicDecided
	}
	if it.Lifecycle == "" {
		it.Lifecycle = domain.LifecycleActive
	}
	for _, r := range f.References {
		label, url := strings.TrimSpace(r.Label), strings.TrimSpace(r.URL)
		if label == "" && url == "" {
			continue
		}
		it.References = append(it.References, domain.Reference{Label: label, URL: url})
	}
	for _, fact := range f.Facts {
		key, value := strings.TrimSpace(fact.Key), strings.TrimSpace(fact.Value)
		if key == "" && value == "" {
			continue
		}
		it.Facts = append(it.Facts, domain.Fact{Key: key, Value: value})
	}
	for _, r := range f.Relations {
		if strings.TrimSpace(r.Target) == "" {
			continue
		}
		it.Relations = append(it.Relations, domain.Relation{Type: r.Type, Target: strings.TrimSpace(r.Target)})
	}
	return it
}

// pinRelations records, for each relationship, the target version it was
// checked against. Existing pins are kept so saving never hides staleness;
// new relationships are pinned to the target's current version.
func pinRelations(rels, previous []domain.Relation, base *domain.Item, c *domain.Catalog) []domain.Relation {
	find := func(list []domain.Relation, r domain.Relation) (domain.Relation, bool) {
		for _, x := range list {
			if x.Type == r.Type && x.Target == r.Target && x.PinnedVersion > 0 {
				return x, true
			}
		}
		return domain.Relation{}, false
	}
	for i, r := range rels {
		if prev, ok := find(previous, r); ok {
			rels[i].PinnedVersion = prev.PinnedVersion
			continue
		}
		if base != nil {
			if prev, ok := find(base.Relations, r); ok {
				rels[i].PinnedVersion = prev.PinnedVersion
				continue
			}
		}
		if target, ok := c.Item(r.Target); ok {
			rels[i].PinnedVersion = target.Version
		}
	}
	return rels
}

// checkDraft applies the save-time rules: structure, product references
// and governance. Completeness is checked on submit.
func checkDraft(p domain.Product, c *domain.Catalog, ct domain.Contribution) error {
	var errs domain.ValidationError
	if err := ct.Item.ValidateDraft(); err != nil {
		errs.Fields = append(errs.Fields, err.(*domain.ValidationError).Fields...)
	}
	if ct.Item.Capability != "" {
		if _, ok := p.Capability(ct.Item.Capability); !ok {
			errs.Add("capability", "is not a capability of "+p.Name)
		}
	}
	if !p.IsMember(ct.Item.Owner.PersonID) {
		errs.Add("owner.personId", "the owner must be a member of "+p.Name)
	} else if !p.HasRole(ct.Item.Owner.PersonID, ct.Item.Owner.RoleID) {
		errs.Add("owner.roleId", "the owner does not hold this role in "+p.Name)
	}
	if ct.Item.Lifecycle == domain.LifecycleArchived {
		errs.Add("lifecycle", "use Archive on the item instead of proposing an archived revision")
	}
	if ct.Kind == domain.KindCreate && ct.Item.Lifecycle != domain.LifecycleActive {
		errs.Add("lifecycle", "new items start active")
	}
	if err := c.CheckRelationTargets(ct.Item); err != nil {
		errs.Fields = append(errs.Fields, err.(*domain.ValidationError).Fields...)
	}
	return errs.OrNil()
}

func contributorRole(p domain.Product, actorID, requested string) (string, error) {
	m, ok := p.Member(actorID)
	if !ok || len(m.Roles) == 0 {
		return "", fmt.Errorf("%w: %s is not a member of %s", domain.ErrForbidden, actorID, p.Name)
	}
	if requested == "" {
		return m.Roles[0], nil
	}
	if !domain.ContainsString(m.Roles, requested) {
		return "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "contributorRole", Message: "you do not hold this role in " + p.Name}}}
	}
	return requested, nil
}

func setRequestedReviewer(ct *domain.Contribution, p domain.Product, reviewerID string) error {
	reviewerID = strings.TrimSpace(reviewerID)
	if reviewerID != "" {
		if !p.IsMember(reviewerID) {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "requestedReviewerId", Message: "the reviewer must be a member of " + p.Name}}}
		}
		if reviewerID == ct.ContributorID {
			return &domain.ValidationError{Fields: []domain.FieldError{{Field: "requestedReviewerId", Message: "you cannot review your own contribution"}}}
		}
	}
	ct.RequestedReviewerID = reviewerID
	return nil
}

func usedItemIDs(snap snapshot) []string {
	var ids []string
	for _, it := range snap.catalog.Items() {
		ids = append(ids, it.ID)
	}
	for _, ct := range snap.contributions {
		ids = append(ids, ct.ItemID)
	}
	return ids
}

func contributionIDs(cs []domain.Contribution) []string {
	ids := make([]string, len(cs))
	for i, c := range cs {
		ids[i] = c.ID
	}
	return ids
}
