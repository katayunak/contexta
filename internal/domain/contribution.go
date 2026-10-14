package domain

import (
	"strings"
	"time"
)

// ContributionStatus is where a contribution is in its review lifecycle:
//
//	draft → pending_review → approved
//	                       ↘ changes_requested → (edit) → pending_review
//	                       ↘ rejected
//	draft | changes_requested | rejected → archived
//
// It is separate from the item's lifecycle and from its validation state.
type ContributionStatus string

const (
	StatusDraft            ContributionStatus = "draft"
	StatusPendingReview    ContributionStatus = "pending_review"
	StatusChangesRequested ContributionStatus = "changes_requested"
	StatusApproved         ContributionStatus = "approved"
	StatusRejected         ContributionStatus = "rejected"
	StatusArchived         ContributionStatus = "archived"
)

var ContributionStatuses = []ContributionStatus{
	StatusDraft, StatusPendingReview, StatusChangesRequested, StatusApproved, StatusRejected, StatusArchived,
}

func (s ContributionStatus) Valid() bool { return contains(ContributionStatuses, s) }

// Open reports whether the contribution can still change official context.
func (s ContributionStatus) Open() bool {
	return s == StatusDraft || s == StatusPendingReview || s == StatusChangesRequested
}

// ContributionKind says whether a contribution creates an item or revises one.
type ContributionKind string

const (
	KindCreate ContributionKind = "create"
	KindUpdate ContributionKind = "update"
)

func (k ContributionKind) Valid() bool { return k == KindCreate || k == KindUpdate }

// ReviewDecision is a reviewer's decision on a pending contribution.
type ReviewDecision string

const (
	DecisionApprove        ReviewDecision = "approve"
	DecisionReject         ReviewDecision = "reject"
	DecisionRequestChanges ReviewDecision = "request_changes"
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
// item. Its content never becomes official context until it is approved.
type Contribution struct {
	ID                  string
	ProductID           string
	Kind                ContributionKind
	ItemID              string
	BaseVersion         int    // official version a revision was written against; 0 for new items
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
	DecidedAt           *time.Time
	DecidedBy           string
	PullRequest         *PullRequestRef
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

// Decide records the assigned reviewer's decision. Approval only changes the
// contribution; the caller applies ApprovedItem to official context.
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
		c.Status = StatusApproved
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
	if c.Status == StatusApproved || c.Status == StatusRejected {
		c.DecidedAt, c.DecidedBy = &now, actorID
	}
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

// ApprovedItem builds the official item that results from approving the
// contribution. current is the official item for revisions, nil for new items.
// A revision whose base version is no longer current is a conflict: someone
// else's change was approved first, so the revision must be rebased.
func (c Contribution) ApprovedItem(current *Item, approverID string, now time.Time) (Item, error) {
	it := c.Item
	switch c.Kind {
	case KindCreate:
		if current != nil {
			return Item{}, conflict("%s already exists as an approved item", c.ItemID)
		}
		it.Version = 1
	case KindUpdate:
		if current == nil {
			return Item{}, conflict("%s no longer exists", c.ItemID)
		}
		if current.Version != c.BaseVersion {
			return Item{}, conflict("%s changed to v%d after this revision was written against v%d; the contributor must update the revision first",
				c.ItemID, current.Version, c.BaseVersion)
		}
		it.Version = current.Version + 1
	}
	note := c.Summary
	if note == "" && c.Kind == KindCreate {
		note = "Created"
	}
	it.Updated = ChangeRecord{At: now, By: c.ContributorID, Note: note}
	it.Approved = &ChangeRecord{At: now, By: approverID, Note: c.ID}
	if it.Provenance.Author == "" {
		it.Provenance = Provenance{Kind: ActorHuman, Author: c.ContributorID}
	}
	if err := it.Validate(); err != nil {
		return Item{}, err
	}
	return it, nil
}
