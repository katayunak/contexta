package domain

import "time"

// ActivityKind is the kind of event recorded in a product's activity log.
type ActivityKind string

const (
	ActivityProductCreated        ActivityKind = "product_created"
	ActivityBriefUpdated          ActivityKind = "brief_updated"
	ActivityLeadershipChanged     ActivityKind = "leadership_changed"
	ActivityMemberAdded           ActivityKind = "member_added"
	ActivityMemberUpdated         ActivityKind = "member_updated"
	ActivityMemberRemoved         ActivityKind = "member_removed"
	ActivityRoleCreated           ActivityKind = "role_created"
	ActivityCapabilityAdded       ActivityKind = "capability_added"
	ActivityContributionCreated   ActivityKind = "contribution_created"
	ActivityContributionSubmitted ActivityKind = "contribution_submitted"
	ActivityContributionArchived  ActivityKind = "contribution_archived"
	ActivityReviewerAssigned      ActivityKind = "reviewer_assigned"
	ActivityReviewApproved        ActivityKind = "review_approved"
	ActivityReviewRejected        ActivityKind = "review_rejected"
	ActivityChangesRequested      ActivityKind = "review_changes_requested"
	ActivityContributionMerged    ActivityKind = "contribution_merged"
	ActivityContributionSentBack  ActivityKind = "contribution_sent_back"
	ActivityFeatureCreated        ActivityKind = "feature_created"
	ActivityFeatureMerged         ActivityKind = "feature_merged"
	ActivityFeatureClosed         ActivityKind = "feature_closed"
	ActivityItemArchived          ActivityKind = "item_archived"
	ActivityLinkVerified          ActivityKind = "link_verified"
	ActivityRelationshipAccepted  ActivityKind = "relationship_accepted"
	ActivityRelationshipRejected  ActivityKind = "relationship_rejected"
	ActivityRelationshipAdded     ActivityKind = "relationship_added"
	ActivityMainContextGenerated  ActivityKind = "main_context_generated"
)

// ActivityEvent records something that happened in a product.
type ActivityEvent struct {
	ID             string
	ProductID      string
	At             time.Time
	ActorID        string
	Kind           ActivityKind
	ItemID         string
	ContributionID string
	FeatureID      string // the feature branch the event belongs to, if any
	Summary        string
}

// ContainsKind reports whether kinds contains k.
func ContainsKind(kinds []ActivityKind, k ActivityKind) bool { return contains(kinds, k) }
