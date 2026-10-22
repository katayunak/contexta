package domain

import "time"

// ActivityKind is the kind of event recorded in a product's activity log.
type ActivityKind string

const (
	ActivityProductCreated        ActivityKind = "product_created"
	ActivityBriefUpdated          ActivityKind = "brief_updated"
	ActivityLeadershipChanged     ActivityKind = "leadership_changed"
	ActivityLocalOnlyChanged      ActivityKind = "local_only_changed"
	ActivityMemberAdded           ActivityKind = "member_added"
	ActivityMemberUpdated         ActivityKind = "member_updated"
	ActivityMemberRemoved         ActivityKind = "member_removed"
	ActivityRoleCreated           ActivityKind = "role_created"
	ActivityRoleTeamSet           ActivityKind = "role_team_set" // a lead picked the team of a custom role saved without one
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
	ActivityFeatureKindChanged    ActivityKind = "feature_kind_changed"
	ActivityFeatureMergeConfirmed ActivityKind = "feature_merge_confirmed" // a confirmation that did not merge yet
	ActivityFeatureMerged         ActivityKind = "feature_merged"
	ActivityFeatureClosed         ActivityKind = "feature_closed"
	ActivityItemArchived          ActivityKind = "item_archived"
	ActivityLinkVerified          ActivityKind = "link_verified"
	ActivityRelationshipAccepted  ActivityKind = "relationship_accepted"
	ActivityRelationshipRejected  ActivityKind = "relationship_rejected"
	ActivityRelationshipAdded     ActivityKind = "relationship_added"
	ActivityMainContextGenerated  ActivityKind = "main_context_generated"

	// AI-written documents. Draft files are authoritative; these events are
	// supplementary history and never decide a draft's state.
	ActivityDraftCreated     ActivityKind = "generated_draft_created"
	ActivityGenerationFailed ActivityKind = "generation_failed"
	ActivityDraftApproved    ActivityKind = "generated_draft_approved" // one per approval
	ActivityDraftFixed       ActivityKind = "generated_draft_fixed"    // a revision fixing or removing selected entries
	ActivityDraftUpdated     ActivityKind = "generated_draft_updated"  // a revision rewriting the sections whose sources changed
	ActivityDocumentApproved ActivityKind = "generated_document_approved"
	// ActivityRoleInstructionsGenerated is one role's draft, generated when
	// a member or the team's supervisor asked.
	ActivityRoleInstructionsGenerated ActivityKind = "role_instructions_generated"

	// Kept for events recorded before fixes replaced Reject and role
	// instructions were generated in the background.
	ActivityDraftRejected           ActivityKind = "generated_draft_rejected"
	ActivityRoleInstructionsStarted ActivityKind = "role_instructions_started"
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
	DraftID        string // the generated draft the event is about, if any
	Role           string // the role whose instructions the event is about, if any
	Summary        string
}

// ContainsKind reports whether kinds contains k.
func ContainsKind(kinds []ActivityKind, k ActivityKind) bool { return contains(kinds, k) }
