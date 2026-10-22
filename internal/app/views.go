package app

import (
	"time"

	"contexta/internal/domain"
)

// View models are the JSON shapes returned by the API. Approval status,
// lifecycle, certainty (epistemic) and validation stay separate fields.

// ActorRef identifies a person, optionally in a product role.
type ActorRef struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Kind     domain.ActorKind `json:"kind"`
	RoleID   string           `json:"roleId,omitempty"`
	RoleName string           `json:"roleName,omitempty"`
}

type RoleRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ChangeView struct {
	At   time.Time `json:"at"`
	By   ActorRef  `json:"by"`
	Note string    `json:"note,omitempty"`
}

type ValidationView struct {
	State      domain.ValidationState `json:"state"`
	CurrentBy  []string               `json:"currentBy"`
	OutdatedBy []string               `json:"outdatedBy"`
}

type ReferenceView struct {
	Label string `json:"label"`
	URL   string `json:"url,omitempty"`
}

type FactView struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Item status values shown in lists. Official items are "approved" or
// "archived"; everything else is a contribution status.
const (
	ItemStatusApproved = "approved"
	ItemStatusArchived = "archived"
)

// ItemSummary is an item without its body, as listed in the explorer.
type ItemSummary struct {
	ID                string            `json:"id"`
	Title             string            `json:"title"`
	Summary           string            `json:"summary"`
	Category          domain.Category   `json:"category"`
	Capability        string            `json:"capability"`
	Platforms         []domain.Platform `json:"platforms"`
	Owner             ActorRef          `json:"owner"`
	Status            string            `json:"status"`
	Official          bool              `json:"official"`
	Lifecycle         domain.Lifecycle  `json:"lifecycle"`
	Epistemic         domain.Epistemic  `json:"epistemic"`
	Validation        ValidationView    `json:"validation"`
	Version           int               `json:"version"`
	ContentHash       string            `json:"contentHash"`
	ContributionID    string            `json:"contributionId,omitempty"`
	Feature           *FeatureRef       `json:"feature,omitempty"` // set for items that exist only in a feature branch
	PendingRevisionID string            `json:"pendingRevisionId,omitempty"`
	StaleLinkCount    int               `json:"staleLinkCount"`
	LinkCount         int               `json:"linkCount"`
	Updated           *ChangeView       `json:"updated,omitempty"`
	Approved          *ChangeView       `json:"approved,omitempty"`
	OpenQuestionCount int               `json:"openQuestionCount"`
	Facts             []FactView        `json:"facts"`
}

type LinkedItem struct {
	ID        string           `json:"id"`
	Title     string           `json:"title"`
	Category  domain.Category  `json:"category"`
	Lifecycle domain.Lifecycle `json:"lifecycle"`
}

type LinkView struct {
	From           string              `json:"from"`
	To             string              `json:"to"`
	Type           domain.RelationType `json:"type"`
	PinnedVersion  int                 `json:"pinnedVersion"`
	CurrentVersion int                 `json:"currentVersion"`
	Stale          bool                `json:"stale"`
	StaleReason    string              `json:"staleReason,omitempty"`
	Other          *LinkedItem         `json:"other,omitempty"` // the item at the other end, in item details
}

type ItemPermissions struct {
	CanProposeChange bool `json:"canProposeChange"`
	CanArchive       bool `json:"canArchive"`
	CanVerifyLinks   bool `json:"canVerifyLinks"`
}

type ItemDetail struct {
	ItemSummary
	Body          string                `json:"body"`
	References    []ReferenceView       `json:"references"`
	Assumptions   []string              `json:"assumptions"`
	OpenQuestions []string              `json:"openQuestions"`
	Provenance    ProvenanceView        `json:"provenance"`
	Outgoing      []LinkView            `json:"outgoing"`
	Incoming      []LinkView            `json:"incoming"`
	Archived      *ChangeView           `json:"archived,omitempty"`
	Contributions []ContributionSummary `json:"contributions"`
	History       []ActivityView        `json:"history"`
	Permissions   ItemPermissions       `json:"permissions"`
}

type ProvenanceView struct {
	Kind       domain.ActorKind `json:"kind"`
	Author     ActorRef         `json:"author"`
	OnBehalfOf *ActorRef        `json:"onBehalfOf,omitempty"`
}

type ItemList struct {
	Items []ItemSummary `json:"items"`
	Total int           `json:"total"`
}

type Graph struct {
	Nodes []ItemSummary `json:"nodes"`
	Edges []LinkView    `json:"edges"`
}

// ItemFields is the editable content of an item, used for both requests and
// responses. Pinned versions are controlled by the server.
type ItemFields struct {
	Title         string            `json:"title"`
	Summary       string            `json:"summary"`
	Body          string            `json:"body"`
	Capability    string            `json:"capability"`
	Category      domain.Category   `json:"category"`
	Platforms     []domain.Platform `json:"platforms"`
	Owner         OwnerFields       `json:"owner"`
	Epistemic     domain.Epistemic  `json:"epistemic"`
	Lifecycle     domain.Lifecycle  `json:"lifecycle"`
	References    []ReferenceView   `json:"references"`
	Facts         []FactView        `json:"facts"`
	Relations     []RelationFields  `json:"relations"`
	Assumptions   []string          `json:"assumptions"`
	OpenQuestions []string          `json:"openQuestions"`
}

type OwnerFields struct {
	PersonID string `json:"personId"`
	RoleID   string `json:"roleId"`
}

type RelationFields struct {
	Type          domain.RelationType `json:"type"`
	Target        string              `json:"target"`
	PinnedVersion int                 `json:"pinnedVersion,omitempty"`
}

type ReviewView struct {
	Reviewer ActorRef              `json:"reviewer"`
	Decision domain.ReviewDecision `json:"decision"`
	Feedback string                `json:"feedback,omitempty"`
	At       time.Time             `json:"at"`
	// ByAuthor marks the Product Manager's decision on their own product
	// context: "approved by its author, the Product Manager".
	ByAuthor bool `json:"byAuthor,omitempty"`
}

type PullRequestView struct {
	Provider string `json:"provider"`
	Number   int    `json:"number"`
	URL      string `json:"url"`
	Branch   string `json:"branch"`
}

type ContributionSummary struct {
	ID               string                    `json:"id"`
	Kind             domain.ContributionKind   `json:"kind"`
	ItemID           string                    `json:"itemId"`
	Feature          *FeatureRef               `json:"feature,omitempty"` // the feature branch it targets; nil for main
	Title            string                    `json:"title"`
	Category         domain.Category           `json:"category"`
	Capability       string                    `json:"capability"`
	Platforms        []domain.Platform         `json:"platforms"`
	Summary          string                    `json:"summary"`
	Status           domain.ContributionStatus `json:"status"`
	Contributor      ActorRef                  `json:"contributor"`
	Reviewer         *ActorRef                 `json:"reviewer"`
	ReviewerReason   string                    `json:"reviewerReason,omitempty"`
	LastFeedback     string                    `json:"lastFeedback,omitempty"`
	BaseVersion      int                       `json:"baseVersion"`
	BaseContribution string                    `json:"baseContributionId,omitempty"` // in a feature: the approved change a revision builds on
	Revision         int                       `json:"revision"`
	CreatedAt        time.Time                 `json:"createdAt"`
	UpdatedAt        time.Time                 `json:"updatedAt"`
	SubmittedAt      *time.Time                `json:"submittedAt,omitempty"`
	DecidedAt        *time.Time                `json:"decidedAt,omitempty"`
	DecidedBy        *ActorRef                 `json:"decidedBy,omitempty"`
	MergedAt         *time.Time                `json:"mergedAt,omitempty"`
	MergedBy         *ActorRef                 `json:"mergedBy,omitempty"`
	// Merger is who merges the contribution into main or sends it back: the
	// Product Manager for product-group context, the Engineering Manager
	// otherwise. Set while a contribution to main is pending review or
	// awaits merge.
	Merger        *ActorRef `json:"merger,omitempty"`
	MergeConflict string    `json:"mergeConflict,omitempty"` // why an approved contribution cannot be merged into main now
	// UndecidedRelations counts relationships found in the contribution that
	// wait for the Product Manager or the supervisor; it cannot be merged until they are decided.
	UndecidedRelations int              `json:"undecidedRelations"`
	PullRequest        *PullRequestView `json:"pullRequest"`
}

type FactChangeView struct {
	Key    string `json:"key"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

type ContributionPermissions struct {
	CanEdit     bool `json:"canEdit"`
	CanSubmit   bool `json:"canSubmit"`
	CanReview   bool `json:"canReview"`
	CanAssign   bool `json:"canAssign"`
	CanArchive  bool `json:"canArchive"`
	CanMerge    bool `json:"canMerge"`
	CanSendBack bool `json:"canSendBack"`
	// CanDecideRelations: a product lead other than the contributor may accept,
	// reject or add relationships while the contribution is submitted.
	CanDecideRelations bool `json:"canDecideRelations"`
}

type ContributionDetail struct {
	ContributionSummary
	RequestedReviewerID   string                 `json:"requestedReviewerId,omitempty"`
	Item                  ItemFields             `json:"item"`
	BaseItem              *ItemFields            `json:"baseItem,omitempty"`
	CurrentVersion        int                    `json:"currentVersion"` // official version today; differs from baseVersion when outdated
	Outdated              bool                   `json:"outdated"`
	Reviews               []ReviewView           `json:"reviews"`
	FactChanges           []FactChangeView       `json:"factChanges"`
	ReviewerPreview       *ActorRef              `json:"reviewerPreview,omitempty"`
	ReviewerPreviewReason string                 `json:"reviewerPreviewReason,omitempty"`
	RelationProposals     []RelationProposalView `json:"relationProposals"`
	// ReviewerCandidates are the members the review may be reassigned to,
	// when the acting person may reassign it: never the contributor or the
	// current reviewer, and for product context only the Product Manager or
	// a product-team member.
	ReviewerCandidates []ActorRef              `json:"reviewerCandidates"`
	Permissions        ContributionPermissions `json:"permissions"`
}

type ActivityView struct {
	ID             string              `json:"id"`
	At             time.Time           `json:"at"`
	Actor          ActorRef            `json:"actor"`
	Kind           domain.ActivityKind `json:"kind"`
	ItemID         string              `json:"itemId,omitempty"`
	ItemTitle      string              `json:"itemTitle,omitempty"`
	ContributionID string              `json:"contributionId,omitempty"`
	Feature        *FeatureRef         `json:"feature,omitempty"`
	DraftID        string              `json:"draftId,omitempty"`
	Role           string              `json:"role,omitempty"`
	Summary        string              `json:"summary"`
}

type IssueView struct {
	Kind    domain.IssueKind `json:"kind"`
	ItemID  string           `json:"itemId"`
	Message string           `json:"message"`
}

type HealthLevel string

const (
	HealthAttention HealthLevel = "attention"
	HealthReview    HealthLevel = "review"
	HealthOK        HealthLevel = "healthy"
)

type Health struct {
	Level    HealthLevel `json:"level"`
	Headline string      `json:"headline"`
	Reasons  []string    `json:"reasons"`
}

// orEmpty makes nil slices encode as [] so clients never see null lists.
func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// views bundles the lookups needed to render views for one product.
type views struct {
	snap snapshot
}

func (v views) person(id string) ActorRef {
	if p, ok := v.snap.people[id]; ok {
		return ActorRef{ID: p.ID, Name: p.Name, Kind: p.Kind}
	}
	if id == SystemActor {
		return ActorRef{ID: id, Name: "Contexta", Kind: domain.ActorAgent}
	}
	return ActorRef{ID: id, Name: id, Kind: domain.ActorHuman}
}

func (v views) personInRole(id, roleID string) ActorRef {
	ref := v.person(id)
	if r, ok := v.snap.product.Role(roleID); ok {
		ref.RoleID, ref.RoleName = r.ID, r.Name
	}
	return ref
}

func (v views) change(c domain.ChangeRecord) *ChangeView {
	if c.At.IsZero() {
		return nil
	}
	return &ChangeView{At: c.At, By: v.person(c.By), Note: c.Note}
}

func (v views) facts(fs []domain.Fact) []FactView {
	out := []FactView{}
	for _, f := range fs {
		out = append(out, FactView{Key: f.Key, Value: f.Value})
	}
	return out
}

// officialSummary summarizes an item of the snapshot's catalog: an official
// item, or, in a feature's view, the feature's approved change of an item.
func (v views) officialSummary(it domain.Item) ItemSummary {
	c := v.snap.catalog
	val := c.Validation(it.ID)
	status := ItemStatusApproved
	if it.Lifecycle == domain.LifecycleArchived {
		status = ItemStatusArchived
	}
	s := ItemSummary{
		ID:                it.ID,
		Title:             it.Title,
		Summary:           it.Summary,
		Category:          it.Category,
		Capability:        it.Capability,
		Platforms:         orEmpty(it.Platforms),
		Owner:             v.personInRole(it.Owner.PersonID, it.Owner.RoleID),
		Status:            status,
		Official:          true,
		Lifecycle:         it.Lifecycle,
		Epistemic:         it.Epistemic,
		Validation:        ValidationView{State: val.State, CurrentBy: orEmpty(val.CurrentBy), OutdatedBy: orEmpty(val.OutdatedBy)},
		Version:           it.Version,
		ContentHash:       it.ContentHash(),
		StaleLinkCount:    c.StaleCount(it.ID),
		LinkCount:         len(c.Outgoing(it.ID)) + len(c.Incoming(it.ID)),
		Updated:           v.change(it.Updated),
		OpenQuestionCount: len(it.OpenQuestions),
		Facts:             v.facts(it.Facts),
	}
	if it.Approved != nil {
		s.Approved = v.change(*it.Approved)
	}
	for _, ct := range v.snap.contributions {
		if ct.ItemID == it.ID && ct.Kind == domain.KindUpdate && ct.Feature == v.snap.feature && inProgress(ct) {
			s.PendingRevisionID = ct.ID
		}
	}
	if v.snap.feature != "" {
		if head, ok := featureHeads(v.snap.contributions, v.snap.feature, domain.StatusAwaitingMerge)[it.ID]; ok {
			s.Official, s.ContributionID, s.Feature = false, head.ID, v.featureRef(v.snap.feature)
		}
	}
	return s
}

// contributionItemSummary summarizes an item that only exists in a
// contribution (a proposed new item). It is never presented as approved.
func (v views) contributionItemSummary(ct domain.Contribution) ItemSummary {
	it := ct.Item
	return ItemSummary{
		ID:                it.ID,
		Title:             it.Title,
		Summary:           it.Summary,
		Category:          it.Category,
		Capability:        it.Capability,
		Platforms:         orEmpty(it.Platforms),
		Owner:             v.personInRole(it.Owner.PersonID, it.Owner.RoleID),
		Status:            string(ct.Status),
		Official:          false,
		Lifecycle:         it.Lifecycle,
		Epistemic:         it.Epistemic,
		Validation:        ValidationView{State: domain.ValidationNotApplicable, CurrentBy: []string{}, OutdatedBy: []string{}},
		Version:           0,
		ContentHash:       it.ContentHash(),
		ContributionID:    ct.ID,
		Feature:           v.featureRef(ct.Feature),
		LinkCount:         len(it.Relations),
		Updated:           &ChangeView{At: ct.UpdatedAt, By: v.person(ct.ContributorID)},
		OpenQuestionCount: len(it.OpenQuestions),
		Facts:             v.facts(it.Facts),
	}
}

func (v views) link(l domain.Link, other *domain.Item) LinkView {
	lv := LinkView{
		From:           l.From,
		To:             l.To,
		Type:           l.Type,
		PinnedVersion:  l.PinnedVersion,
		CurrentVersion: l.CurrentVersion,
		Stale:          l.Stale,
		StaleReason:    l.StaleReason(),
	}
	if other != nil {
		lv.Other = &LinkedItem{ID: other.ID, Title: other.Title, Category: other.Category, Lifecycle: other.Lifecycle}
	}
	return lv
}

func (v views) contributionSummary(ct domain.Contribution) ContributionSummary {
	s := ContributionSummary{
		ID:               ct.ID,
		Kind:             ct.Kind,
		ItemID:           ct.ItemID,
		Feature:          v.featureRef(ct.Feature),
		Title:            ct.Item.Title,
		Category:         ct.Item.Category,
		Capability:       ct.Item.Capability,
		Platforms:        orEmpty(ct.Item.Platforms),
		Summary:          ct.Summary,
		Status:           ct.Status,
		Contributor:      v.personInRole(ct.ContributorID, ct.ContributorRole),
		ReviewerReason:   ct.ReviewerReason,
		BaseVersion:      ct.BaseVersion,
		BaseContribution: ct.BaseContributionID,
		Revision:         ct.Revision,
		CreatedAt:        ct.CreatedAt,
		UpdatedAt:        ct.UpdatedAt,
		SubmittedAt:      ct.SubmittedAt,
		DecidedAt:        ct.DecidedAt,
	}
	if ct.ReviewerID != "" {
		r := v.person(ct.ReviewerID)
		s.Reviewer = &r
	}
	if ct.DecidedBy != "" {
		d := v.person(ct.DecidedBy)
		s.DecidedBy = &d
	}
	if ct.MergedBy != "" {
		m := v.person(ct.MergedBy)
		s.MergedAt, s.MergedBy = ct.MergedAt, &m
	}
	if (ct.Status == domain.StatusAwaitingMerge || ct.Status == domain.StatusPendingReview) && ct.Feature == "" {
		p := v.snap.product
		m := v.person(p.GroupSupervisor(ct.RoutingCategory()))
		m.RoleName = p.GroupSupervisorTitle(ct.RoutingCategory())
		s.Merger = &m
	}
	if ct.Status == domain.StatusAwaitingMerge && ct.Feature == "" {
		s.MergeConflict = mergeConflict(v.snap, ct)
	}
	s.UndecidedRelations = undecidedRelations(v.snap, ct)
	if n := len(ct.Reviews); n > 0 {
		s.LastFeedback = ct.Reviews[n-1].Feedback
	}
	if ct.PullRequest != nil {
		s.PullRequest = &PullRequestView{Provider: ct.PullRequest.Provider, Number: ct.PullRequest.Number, URL: ct.PullRequest.URL, Branch: ct.PullRequest.Branch}
	}
	return s
}

func (v views) activity(e domain.ActivityEvent) ActivityView {
	a := ActivityView{
		ID:             e.ID,
		At:             e.At,
		Actor:          v.person(e.ActorID),
		Kind:           e.Kind,
		ItemID:         e.ItemID,
		ContributionID: e.ContributionID,
		Feature:        v.featureRef(e.FeatureID),
		DraftID:        e.DraftID,
		Role:           e.Role,
		Summary:        e.Summary,
	}
	if it, ok := v.snap.catalog.Item(e.ItemID); ok {
		a.ItemTitle = it.Title
	}
	return a
}

func itemFieldsFromDomain(it domain.Item) ItemFields {
	f := ItemFields{
		Title:         it.Title,
		Summary:       it.Summary,
		Body:          it.Body,
		Capability:    it.Capability,
		Category:      it.Category,
		Platforms:     orEmpty(it.Platforms),
		Owner:         OwnerFields{PersonID: it.Owner.PersonID, RoleID: it.Owner.RoleID},
		Epistemic:     it.Epistemic,
		Lifecycle:     it.Lifecycle,
		References:    []ReferenceView{},
		Facts:         []FactView{},
		Relations:     []RelationFields{},
		Assumptions:   orEmpty(it.Assumptions),
		OpenQuestions: orEmpty(it.OpenQuestions),
	}
	for _, r := range it.References {
		f.References = append(f.References, ReferenceView{Label: r.Label, URL: r.URL})
	}
	for _, fact := range it.Facts {
		f.Facts = append(f.Facts, FactView{Key: fact.Key, Value: fact.Value})
	}
	for _, r := range it.Relations {
		f.Relations = append(f.Relations, RelationFields{Type: r.Type, Target: r.Target, PinnedVersion: r.PinnedVersion})
	}
	return f
}
