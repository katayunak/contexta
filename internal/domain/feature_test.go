package domain_test

import (
	"errors"
	"testing"
	"time"

	"contexta/internal/domain"
)

func openFeature() domain.Feature {
	return domain.Feature{
		ID:        "scheduled-payments",
		ProductID: "bill",
		Name:      "Scheduled payments",
		Status:    domain.FeatureOpen,
		CreatedBy: "dev",
		CreatedAt: t0,
	}
}

func TestFeatureValidation(t *testing.T) {
	if err := openFeature().Validate(); err != nil {
		t.Fatalf("a valid feature: %v", err)
	}
	bad := domain.Feature{ID: "Not A Slug", ProductID: "bill", Status: "paused"}
	fields := fieldErrors(t, bad.Validate())
	for _, f := range []string{"id", "name", "status", "createdBy"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("expected a validation error on %s, got %v", f, fields)
		}
	}
}

func TestOnlyTheSupervisorMergesAFeature(t *testing.T) {
	p := testProduct()
	t1 := t0.Add(time.Hour)
	f := openFeature()
	for _, actor := range []string{"pm", "dev"} {
		if err := f.Merge(p, actor, t1); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("%s cannot merge a feature, got %v", actor, err)
		}
	}
	if err := f.Merge(p, "em", t1); err != nil {
		t.Fatal(err)
	}
	if f.Status != domain.FeatureMerged || f.MergedBy != "em" || f.MergedAt == nil {
		t.Fatalf("unexpected merge state: %+v", f)
	}
	if err := f.Merge(p, "em", t1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a merged feature cannot be merged again, got %v", err)
	}
	if err := f.Close(p, "em", 0, t1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a merged feature cannot be closed, got %v", err)
	}
}

func TestClosingAFeature(t *testing.T) {
	p := testProduct()
	empty := openFeature()
	if err := empty.Close(p, "qa", 0, t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("other members cannot close a feature, got %v", err)
	}
	if err := empty.Close(p, "dev", 0, t0); err != nil || empty.Status != domain.FeatureClosed || empty.ClosedBy != "dev" {
		t.Fatalf("the creator can close a feature nobody contributed to: %v %+v", err, empty)
	}

	used := openFeature()
	if err := used.Close(p, "dev", 2, t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the creator cannot close a feature with contributions, got %v", err)
	}
	if err := used.Close(p, "em", 2, t0); err != nil || used.Status != domain.FeatureClosed {
		t.Fatalf("the supervisor can close any open feature: %v", err)
	}
}

func TestWithdrawArchivesWorkInProgress(t *testing.T) {
	approved := approvedContribution(t)
	approved.Withdraw(t0)
	if approved.Status != domain.StatusArchived {
		t.Fatalf("approved but unmerged work is withdrawn with its feature, got %s", approved.Status)
	}
	rejected := pending(t)
	if err := rejected.Decide("em", domain.DecisionReject, "No.", t0); err != nil {
		t.Fatal(err)
	}
	rejected.Withdraw(t0)
	if rejected.Status != domain.StatusRejected {
		t.Fatalf("decided contributions keep their status, got %s", rejected.Status)
	}
}

func TestMergeConflictFollowsTheMainVersionAContributionStartedFrom(t *testing.T) {
	// A revision, in a feature, of an item the same feature created: the item
	// is not in main, so it must still not be.
	featureOnly := draftContribution("dev", "backend-developer", item("API-009", domain.CategoryAPIContract, 0))
	featureOnly.Kind, featureOnly.Feature, featureOnly.BaseContributionID = domain.KindUpdate, "scheduled-payments", "CTR-001"
	featureOnly.DecidedAt, featureOnly.DecidedBy = &t0, "em"
	if err := featureOnly.MergeConflict(nil); err != nil {
		t.Fatalf("an item new to main can be merged: %v", err)
	}
	it, err := featureOnly.MergedItem(nil, t0)
	if err != nil || it.Version != 1 {
		t.Fatalf("it enters main as v1: %v %+v", err, it)
	}
	existing := item("API-009", domain.CategoryAPIContract, 1)
	if err := featureOnly.MergeConflict(&existing); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("it conflicts if main has the item meanwhile, got %v", err)
	}
}
