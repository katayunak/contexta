package domain

import (
	"strings"
	"time"
)

// FeatureStatus is where a feature branch is in its lifecycle:
//
//	open → merged (into main by the supervisor)
//	open → closed (abandoned; nothing reaches main)
type FeatureStatus string

const (
	FeatureOpen   FeatureStatus = "open"
	FeatureMerged FeatureStatus = "merged"
	FeatureClosed FeatureStatus = "closed"
)

func (s FeatureStatus) Valid() bool {
	return s == FeatureOpen || s == FeatureMerged || s == FeatureClosed
}

// Feature is a feature branch: a separate line of product context, started
// from main, that the whole team adds to while a feature is built. It is not
// a Git branch. Its changes live in the contributions that target it, and
// its approved contributions become part of the feature's context at once.
// They reach main only when the supervisor merges the feature.
type Feature struct {
	ID          string
	ProductID   string
	Name        string
	Description string
	Status      FeatureStatus
	CreatedBy   string
	CreatedAt   time.Time
	MergedBy    string
	MergedAt    *time.Time
	ClosedBy    string
	ClosedAt    *time.Time
}

// Validate checks a feature's structure.
func (f Feature) Validate() error {
	var errs ValidationError
	if !ValidSlug(f.ID) {
		errs.Add("id", "must be a lowercase slug such as scheduled-payments")
	}
	if !ValidSlug(f.ProductID) {
		errs.Add("productId", "must be a lowercase slug")
	}
	name := strings.TrimSpace(f.Name)
	switch {
	case name == "":
		errs.Add("name", "is required")
	case len(name) > 80:
		errs.Add("name", "must be at most 80 characters")
	}
	if len(f.Description) > 2000 {
		errs.Add("description", "must be at most 2,000 characters")
	}
	if !f.Status.Valid() {
		errs.Add("status", "must be open, merged or closed")
	}
	if f.CreatedBy == "" {
		errs.Add("createdBy", "is required")
	}
	return errs.OrNil()
}

// Merge records that the supervisor merged the feature into main. The
// caller writes the feature's changes to main.
func (f *Feature) Merge(p Product, actorID string, now time.Time) error {
	if err := requireSupervisor(p, actorID, "merge", f.Name); err != nil {
		return err
	}
	if f.Status != FeatureOpen {
		return conflict("%s is %s and can no longer be merged", f.Name, f.Status)
	}
	f.Status = FeatureMerged
	f.MergedAt, f.MergedBy = &now, actorID
	return nil
}

// Close abandons the feature: nothing reaches main. The supervisor can close
// any open feature; its creator only while nobody has contributed to it.
func (f *Feature) Close(p Product, actorID string, contributions int, now time.Time) error {
	switch {
	case p.IsSupervisor(actorID):
	case actorID == f.CreatedBy && contributions == 0:
	case actorID == f.CreatedBy:
		return forbidden("%s has contributions; only the %s can close it now", f.Name, p.SupervisorTitle)
	default:
		return forbidden("only the %s or the feature's creator can close %s", p.SupervisorTitle, f.Name)
	}
	if f.Status != FeatureOpen {
		return conflict("%s is already %s", f.Name, f.Status)
	}
	f.Status = FeatureClosed
	f.ClosedAt, f.ClosedBy = &now, actorID
	return nil
}
