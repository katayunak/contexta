package app

import (
	"context"

	"contexta/internal/domain"
)

// Activity groups for filtering the activity log.
var activityGroups = map[string][]domain.ActivityKind{
	"contributions": {domain.ActivityContributionCreated, domain.ActivityContributionSubmitted, domain.ActivityContributionArchived},
	"reviews": {domain.ActivityReviewerAssigned, domain.ActivityReviewApproved, domain.ActivityReviewRejected, domain.ActivityChangesRequested,
		domain.ActivityContributionMerged, domain.ActivityContributionSentBack,
		domain.ActivityRelationshipAccepted, domain.ActivityRelationshipRejected, domain.ActivityRelationshipAdded},
	"features": {domain.ActivityFeatureCreated, domain.ActivityFeatureKindChanged, domain.ActivityFeatureMergeConfirmed, domain.ActivityFeatureMerged, domain.ActivityFeatureClosed},
	"context": {domain.ActivityItemArchived, domain.ActivityLinkVerified, domain.ActivityMainContextGenerated,
		domain.ActivityDraftCreated, domain.ActivityGenerationFailed, domain.ActivityDraftApproved, domain.ActivityDraftFixed, domain.ActivityDraftUpdated,
		domain.ActivityDraftRejected, domain.ActivityDocumentApproved, domain.ActivityRoleInstructionsStarted, domain.ActivityRoleInstructionsGenerated},
	"team": {domain.ActivityProductCreated, domain.ActivityBriefUpdated, domain.ActivityLeadershipChanged, domain.ActivityLocalOnlyChanged, domain.ActivityMemberAdded,
		domain.ActivityMemberUpdated, domain.ActivityMemberRemoved, domain.ActivityRoleCreated, domain.ActivityCapabilityAdded},
}

type ActivityFilter struct {
	Group     string // contributions, reviews, features, context or team
	ActorID   string
	ItemID    string
	FeatureID string
	Limit     int
}

const (
	defaultActivityLimit = 100
	maxActivityLimit     = 500
)

// Activity returns the product's events, newest first.
func (s *Service) Activity(ctx context.Context, productID string, f ActivityFilter) ([]ActivityView, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return nil, err
	}
	if _, ok := activityGroups[f.Group]; f.Group != "" && !ok {
		return nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "group", Message: "must be contributions, reviews, features, context or team"}}}
	}
	events, err := s.store.Events(ctx, productID)
	if err != nil {
		return nil, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = defaultActivityLimit
	}
	if limit > maxActivityLimit {
		limit = maxActivityLimit
	}
	v := views{snap}
	out := []ActivityView{}
	for i := len(events) - 1; i >= 0 && len(out) < limit; i-- {
		e := events[i]
		if (f.Group != "" && !domain.ContainsKind(activityGroups[f.Group], e.Kind)) ||
			(f.ActorID != "" && e.ActorID != f.ActorID) ||
			(f.ItemID != "" && e.ItemID != f.ItemID) ||
			(f.FeatureID != "" && e.FeatureID != f.FeatureID) {
			continue
		}
		out = append(out, v.activity(e))
	}
	return out, nil
}
