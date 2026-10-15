package domain

import (
	"strings"
	"time"
)

// ContributionStatus is where a contribution is in its review lifecycle:
//
//	draft → pending_review → awaiting_merge → approved (merged into main)
//	                       ↘ changes_requested → (edit) → pending_review
//	                       ↘ rejected
//	awaiting_merge → changes_requested (sent back by the supervisor)
//	draft | changes_requested | rejected → archived
//
// The reviewer approves the content; only the supervisor merges it into
// main, one contribution at a time on main, or a whole feature branch at
// once. Stored "approved" contributions are in main. The status is separate
// from the item's lifecycle and from its validation state.
type ContributionStatus string

const (
	StatusDraft            ContributionStatus = "draft"
	StatusPendingReview    ContributionStatus = "pending_review"
	StatusChangesRequested ContributionStatus = "changes_requested"
	StatusAwaitingMerge    ContributionStatus = "awaiting_merge"
	StatusApproved         ContributionStatus = "approved"
	StatusRejected         ContributionStatus = "rejected"
	StatusArchived         ContributionStatus = "archived"
)

var ContributionStatuses = []ContributionStatus{
	StatusDraft, StatusPendingReview, StatusChangesRequested, StatusAwaitingMerge, StatusApproved, StatusRejected, StatusArchived,
}

func (s ContributionStatus) Valid() bool { return contains(ContributionStatuses, s) }

// Open reports whether the contribution is still in progress: it has not
// reached main yet and has not been rejected or withdrawn.
func (s ContributionStatus) Open() bool {
	return s == StatusDraft || s == StatusPendingReview || s == StatusChangesRequested || s == StatusAwaitingMerge
}

// ContributionKind says whether a contribution creates an item or revises one.
type ContributionKind string

const (
	KindCreate ContributionKind = "create"
	KindUpdate ContributionKind = "update"
)

func (k ContributionKind) Valid() bool { return k == KindCreate || k == KindUpdate }

// ReviewDecision is a reviewer's decision on a pending contribution, or the
// supervisor sending an approved contribution back before merging it.
type ReviewDecision string

const (
	DecisionApprove        ReviewDecision = "approve"
	DecisionReject         ReviewDecision = "reject"
	DecisionRequestChanges ReviewDecision = "request_changes"
	DecisionSendBack       ReviewDecision = "send_back" // recorded by SendBack; not a review decision
)

// Review records one reviewer decision.
type Review struct {
	ReviewerID string
	Decision   ReviewDecision
	Feedback   string
	At         time.Time
}

// PullRequestRef links a contribution to a pull request. It stays nil in
// local mode: no pull requests are created without a GitHub integration.
type PullRequestRef struct {
	Provider string
	Number   int
	URL      string
	Branch   string
}

// Contribution is a proposed new item or a proposed revision of an official
// item. Its content never becomes official context until it is approved and
// then merged by the supervisor.
type Contribution struct {
	ID                  string
	ProductID           string
	Kind                ContributionKind
	ItemID              string
	Feature             string // feature branch it targets; empty for main
	BaseVersion         int    // main version it was written against; 0 when the item is not in main (new, or created in the same feature)
	BaseContributionID  string // in a feature: the approved feature contribution a revision builds on
	Summary             string // what changed and why
	ContributorID       string
	ContributorRole     string
	RequestedReviewerID string // contributor's choice; used for categories without a fixed reviewer
	ReviewerID          string // set when submitted (routed) or reassigned
	ReviewerReason      string
	Status              ContributionStatus
	Item                Item
	Reviews             []Review
	Revision            int // increments on every save; guards against lost updates
	CreatedAt           time.Time
	UpdatedAt           time.Time
	SubmittedAt         *time.Time
	DecidedAt           *time.Time // when the reviewer approved or rejected it
	DecidedBy           string
	MergedAt            *time.Time // when the supervisor merged it into main; nil for contributions approved before merging existed
	MergedBy            string
	PullRequest         *PullRequestRef
	RelationProposals   []RelationProposal // relationships found in its content, waiting for or decided by a product lead
}

// Editable reports whether the contributor may still change the content.
func (c Contribution) Editable() bool {
	return c.Status == StatusDraft || c.Status == StatusChangesRequested
}

// CheckEdit verifies that actor may edit the contribution right now.
func (c Contribution) CheckEdit(actorID string) error {
	if actorID != c.ContributorID {
		return forbidden("only the contributor can edit %s", c.ID)
	}
	if !c.Editable() {
		return conflict("%s is %s and can no longer be edited", c.ID, c.Status)
	}
	return nil
}

// ReviewerRoute is who reviews a contribution and why.
type ReviewerRoute struct {
	ReviewerID string
	Reason     string
}

// RouteReviewer picks the reviewer for a category:
//   - product and business context → the Product Manager
//   - technical and architectural context → the supervisor
//   - anything else → the requested reviewer, else the supervisor
//
// Nobody reviews their own contribution: if the routed reviewer is the
// contributor, the other product lead reviews instead.
func RouteReviewer(p Product, category Category, contributorID, requestedID string) (ReviewerRoute, error) {
	var r ReviewerRoute
	switch category.Info().Domain {
	case DomainProduct:
		r = ReviewerRoute{p.ProductManagerID, "Product Manager reviews product and business context"}
	case DomainTechnical:
		r = ReviewerRoute{p.SupervisorID, p.SupervisorTitle + " reviews technical context"}
	default:
		if requestedID != "" {
			r = ReviewerRoute{requestedID, "Reviewer requested by the contributor"}
		} else {
			r = ReviewerRoute{p.SupervisorID, p.SupervisorTitle + " is the default reviewer"}
		}
	}
	if r.ReviewerID == contributorID {
		other := p.SupervisorID
		if r.ReviewerID == p.SupervisorID {
			other = p.ProductManagerID
		}
		r = ReviewerRoute{other, "Routed to the other product lead to avoid self-review"}
	}
	if !p.IsMember(r.ReviewerID) {
		return ReviewerRoute{}, invalid("reviewerId", "the reviewer must be a member of the product")
	}
	if r.ReviewerID == contributorID {
		return ReviewerRoute{}, invalid("reviewerId", "contributors cannot review their own contributions")
	}
	return r, nil
}

// Submit sends the contribution for review after full validation.
func (c *Contribution) Submit(p Product, actorID string, now time.Time) error {
	if actorID != c.ContributorID {
		return forbidden("only the contributor can submit %s", c.ID)
	}
	if !c.Editable() {
		return conflict("%s is %s and cannot be submitted", c.ID, c.Status)
	}
	candidate := c.Item
	candidate.Version = c.BaseVersion + 1
	candidate.Updated = ChangeRecord{At: now, By: c.ContributorID, Note: c.Summary}
	if err := candidate.Validate(); err != nil {
		return err
	}
	if c.Kind == KindUpdate && strings.TrimSpace(c.Summary) == "" {
		return invalid("changeSummary", "describe what changed and why")
	}
	if !p.HasRole(c.Item.Owner.PersonID, c.Item.Owner.RoleID) {
		return invalid("owner.role", "the owner must be a product member holding this role")
	}
	route, err := RouteReviewer(p, c.Item.Category, c.ContributorID, c.RequestedReviewerID)
	if err != nil {
		return err
	}
	c.ReviewerID, c.ReviewerReason = route.ReviewerID, route.Reason
	c.Status = StatusPendingReview
	c.SubmittedAt = &now
	c.UpdatedAt = now
	return nil
}

// Decide records the assigned reviewer's decision. Approval does not change
// official context: the contribution waits for the supervisor to merge it.
func (c *Contribution) Decide(actorID string, decision ReviewDecision, feedback string, now time.Time) error {
	if c.Status != StatusPendingReview {
		return conflict("%s is %s; only contributions pending review can be reviewed", c.ID, c.Status)
	}
	if actorID != c.ReviewerID {
		return forbidden("only the assigned reviewer can review %s", c.ID)
	}
	feedback = strings.TrimSpace(feedback)
	switch decision {
	case DecisionApprove:
		c.Status = StatusAwaitingMerge
	case DecisionReject:
		if feedback == "" {
			return invalid("feedback", "explain why the contribution is rejected")
		}
		c.Status = StatusRejected
	case DecisionRequestChanges:
		if feedback == "" {
			return invalid("feedback", "describe the changes you need")
		}
		c.Status = StatusChangesRequested
	default:
		return invalid("decision", "must be approve, reject or request_changes")
	}
	c.Reviews = append(c.Reviews, Review{ReviewerID: actorID, Decision: decision, Feedback: feedback, At: now})
	c.UpdatedAt = now
	if c.Status == StatusAwaitingMerge || c.Status == StatusRejected {
		c.DecidedAt, c.DecidedBy = &now, actorID
	}
	return nil
}

func requireSupervisor(p Product, actorID, action, id string) error {
	if !p.IsSupervisor(actorID) {
		return forbidden("only the %s can %s %s", p.SupervisorTitle, action, id)
	}
	return nil
}

// Merge records that the supervisor merged an approved contribution into
// main. The caller writes MergedItem to official context.
func (c *Contribution) Merge(p Product, actorID string, now time.Time) error {
	if err := requireSupervisor(p, actorID, "merge", c.ID); err != nil {
		return err
	}
	if c.Status != StatusAwaitingMerge {
		return conflict("%s is %s; only approved contributions awaiting merge can be merged", c.ID, c.Status)
	}
	c.Status = StatusApproved
	c.MergedAt, c.MergedBy = &now, actorID
	c.UpdatedAt = now
	return nil
}

// SendBack returns an approved contribution to its contributor instead of
// merging it, for example when it conflicts with main. Feedback is required.
func (c *Contribution) SendBack(p Product, actorID, feedback string, now time.Time) error {
	if err := requireSupervisor(p, actorID, "send back", c.ID); err != nil {
		return err
	}
	if c.Status != StatusAwaitingMerge {
		return conflict("%s is %s; only approved contributions awaiting merge can be sent back", c.ID, c.Status)
	}
	feedback = strings.TrimSpace(feedback)
	if feedback == "" {
		return invalid("feedback", "explain what the contributor needs to change")
	}
	c.Status = StatusChangesRequested
	c.Reviews = append(c.Reviews, Review{ReviewerID: actorID, Decision: DecisionSendBack, Feedback: feedback, At: now})
	c.DecidedAt, c.DecidedBy = nil, ""
	c.UpdatedAt = now
	return nil
}

// AssignReviewer hands a pending contribution to another reviewer. Product
// leads and the current reviewer may reassign.
func (c *Contribution) AssignReviewer(p Product, actorID, reviewerID string, now time.Time) error {
	if c.Status != StatusPendingReview {
		return conflict("reviewers can only be assigned while %s is pending review", c.ID)
	}
	if !p.IsLead(actorID) && actorID != c.ReviewerID {
		return forbidden("only the Product Manager, the supervisor or the current reviewer can reassign %s", c.ID)
	}
	if !p.IsMember(reviewerID) {
		return invalid("reviewerId", "the reviewer must be a member of the product")
	}
	if reviewerID == c.ContributorID {
		return invalid("reviewerId", "contributors cannot review their own contributions")
	}
	c.ReviewerID = reviewerID
	c.ReviewerReason = "Assigned by " + actorID
	c.UpdatedAt = now
	return nil
}

// Archive withdraws a contribution that will not be pursued.
func (c *Contribution) Archive(p Product, actorID string, now time.Time) error {
	if actorID != c.ContributorID && !p.IsLead(actorID) {
		return forbidden("only the contributor or a product lead can archive %s", c.ID)
	}
	switch c.Status {
	case StatusDraft, StatusChangesRequested, StatusRejected:
	default:
		return conflict("%s is %s and cannot be archived", c.ID, c.Status)
	}
	c.Status = StatusArchived
	c.UpdatedAt = now
	return nil
}

// MergeConflict reports why the contribution cannot be written to main as
// it is. current is the item in main, nil if there is none. A contribution
// written against a main version that is no longer current conflicts:
// another change reached main first, so it must be rebased. One written
// when the item was not in main (BaseVersion 0) expects it still not to be.
func (c Contribution) MergeConflict(current *Item) error {
	switch {
	case c.BaseVersion == 0 && current != nil:
		return conflict("%s already exists as an approved item", c.ItemID)
	case c.BaseVersion > 0 && current == nil:
		return conflict("%s no longer exists", c.ItemID)
	case c.BaseVersion > 0 && current.Version != c.BaseVersion:
		return conflict("%s changed to v%d after this revision was written against v%d", c.ItemID, current.Version, c.BaseVersion)
	}
	return nil
}

// Withdraw archives a contribution that is still in progress, whatever its
// status, because the feature branch it targets was closed.
func (c *Contribution) Withdraw(now time.Time) {
	if c.Status.Open() {
		c.Status = StatusArchived
		c.UpdatedAt = now
	}
}

// MergedItem builds the official item that results from merging the
// approved contribution: version 1 for items new to main, the next version
// otherwise. The approval record names the reviewer who approved it.
func (c Contribution) MergedItem(current *Item, now time.Time) (Item, error) {
	if c.DecidedAt == nil || c.DecidedBy == "" {
		return Item{}, conflict("%s has not been approved", c.ID)
	}
	if err := c.MergeConflict(current); err != nil {
		return Item{}, err
	}
	it := c.Item
	it.Version = 1
	if current != nil {
		it.Version = current.Version + 1
	}
	note := c.Summary
	if note == "" && c.Kind == KindCreate {
		note = "Created"
	}
	it.Updated = ChangeRecord{At: now, By: c.ContributorID, Note: note}
	it.Approved = &ChangeRecord{At: *c.DecidedAt, By: c.DecidedBy, Note: c.ID}
	if it.Provenance.Author == "" {
		it.Provenance = Provenance{Kind: ActorHuman, Author: c.ContributorID}
	}
	if err := it.Validate(); err != nil {
		return Item{}, err
	}
	return it, nil
}
