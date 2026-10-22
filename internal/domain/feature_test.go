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
		Kind:      domain.FeatureProduct,
		Status:    domain.FeatureOpen,
		CreatedBy: "dev",
		CreatedAt: t0,
	}
}

func TestFeatureValidation(t *testing.T) {
	if err := openFeature().Validate(); err != nil {
		t.Fatalf("a valid feature: %v", err)
	}
	bad := domain.Feature{ID: "Not A Slug", ProductID: "bill", Kind: "epic", Status: "paused",
		Confirmations: []domain.MergeConfirmation{{PersonID: "pm", As: "boss"}}}
	fields := fieldErrors(t, bad.Validate())
	for _, f := range []string{"id", "name", "kind", "status", "createdBy", "confirmations[0]"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("expected a validation error on %s, got %v", f, fields)
		}
	}
}

func TestFeatureMergeNeedsTheSupervisorsOfTheGroupsItChanged(t *testing.T) {
	technical := openFeature()
	technical.Kind = domain.FeatureTechnical
	cases := []struct {
		name                         string
		f                            domain.Feature
		changesProduct, changesOther bool
		want                         []domain.Confirmer
	}{
		{"a product feature changing both groups", openFeature(), true, true, []domain.Confirmer{domain.ConfirmerProductManager, domain.ConfirmerEngineeringManager}},
		{"a product feature changing only product context", openFeature(), true, false, []domain.Confirmer{domain.ConfirmerProductManager}},
		{"a product feature changing only technical context, as before kinds", openFeature(), false, true, []domain.Confirmer{domain.ConfirmerEngineeringManager}},
		{"a technical feature", technical, false, true, []domain.Confirmer{domain.ConfirmerEngineeringManager}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.f.RequiredConfirmers(tc.changesProduct, tc.changesOther)
			if len(got) != len(tc.want) {
				t.Fatalf("required %v, want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("required %v, want %v", got, tc.want)
				}
			}
		})
	}
}

func TestTheLastConfirmationMergesAProductFeature(t *testing.T) {
	p := testProduct()
	t1, t2 := t0.Add(time.Hour), t0.Add(2*time.Hour)
	f := openFeature()
	for _, actor := range []string{"dev", "qa", "designer"} {
		if _, err := f.Confirm(p, actor, true, true, t1); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("%s is not a supervisor and cannot confirm, got %v", actor, err)
		}
	}
	merged, err := f.Confirm(p, "em", true, true, t1)
	if err != nil || merged || f.Status != domain.FeatureOpen {
		t.Fatalf("the EM's confirmation alone doesn't merge a feature that changed product context: %v %v %+v", err, merged, f)
	}
	if missing := f.Missing(p, f.RequiredConfirmers(true, true)); len(missing) != 1 || missing[0] != domain.ConfirmerProductManager {
		t.Fatalf("the PM's confirmation is missing: %v", missing)
	}
	if _, err := f.Confirm(p, "em", true, true, t1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("confirming twice is refused, got %v", err)
	}
	merged, err = f.Confirm(p, "pm", true, true, t2)
	if err != nil || !merged || f.Status != domain.FeatureMerged || f.MergedBy != "pm" || f.MergedAt == nil || !f.MergedAt.Equal(t2) {
		t.Fatalf("the last confirmation merges the feature: %v %v %+v", err, merged, f)
	}
	if len(f.Confirmations) != 2 {
		t.Fatalf("both confirmations are recorded: %+v", f.Confirmations)
	}
	if _, err := f.Confirm(p, "em", true, true, t2); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a merged feature cannot be confirmed again, got %v", err)
	}
	if err := f.Close(p, "pm", 0, t2); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a merged feature cannot be closed, got %v", err)
	}
}

func TestOneConfirmationMergesAFeatureThatChangedOneGroup(t *testing.T) {
	p := testProduct()
	product := openFeature()
	if _, err := product.Confirm(p, "em", true, false, t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the EM doesn't confirm a feature that changed only product context, got %v", err)
	}
	if merged, err := product.Confirm(p, "pm", true, false, t0); err != nil || !merged {
		t.Fatalf("the PM alone merges it: %v %v", err, merged)
	}

	technical := openFeature()
	technical.Kind = domain.FeatureTechnical
	if _, err := technical.Confirm(p, "pm", false, true, t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the PM doesn't merge a technical feature, got %v", err)
	}
	if merged, err := technical.Confirm(p, "em", false, true, t0); err != nil || !merged || technical.MergedBy != "em" {
		t.Fatalf("the EM merges a technical feature: %v %v", err, merged)
	}
}

func TestConfirmationsCountOnlyForWhoHoldsThePositionNow(t *testing.T) {
	p := testProduct()
	f := openFeature()
	if _, err := f.Confirm(p, "pm", true, true, t0); err != nil {
		t.Fatal(err)
	}
	p.ProductManagerID = "designer"
	if _, ok := f.Confirmed(p, domain.ConfirmerProductManager); ok {
		t.Fatalf("a former PM's confirmation no longer counts")
	}
	if !f.ClearConfirmations() || len(f.Confirmations) != 0 || f.ClearConfirmations() {
		t.Fatalf("clearing drops every confirmation and reports whether there were any")
	}
}

func TestTechnicalFeaturesRefuseProductContext(t *testing.T) {
	technical := openFeature()
	technical.Kind = domain.FeatureTechnical
	requireField(t, technical.Allows(domain.CategoryBusinessRule), "category")
	if err := technical.Allows(domain.CategoryAPIContract); err != nil {
		t.Fatalf("technical context is allowed: %v", err)
	}
	if err := openFeature().Allows(domain.CategoryBusinessRule); err != nil {
		t.Fatalf("a product feature may change product context: %v", err)
	}
}

func TestChangingAFeaturesKind(t *testing.T) {
	p := testProduct()
	f := openFeature()
	f.Kind = domain.FeatureTechnical
	if err := f.SetKind(p, "dev", domain.FeatureProduct, 0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("only product leads change the kind, got %v", err)
	}
	requireField(t, f.SetKind(p, "em", "epic", 0), "kind")
	if err := f.SetKind(p, "em", domain.FeatureProduct, 0); err != nil || f.Kind != domain.FeatureProduct {
		t.Fatalf("a technical feature can become a product feature at any time: %v", err)
	}
	if err := f.SetKind(p, "pm", domain.FeatureTechnical, 1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a feature holding product context can't become technical, got %v", err)
	}
	if err := f.SetKind(p, "pm", domain.FeatureTechnical, 0); err != nil || f.Kind != domain.FeatureTechnical {
		t.Fatalf("without product contributions it can: %v", err)
	}
	if err := f.SetKind(p, "pm", domain.FeatureTechnical, 0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("setting the same kind is refused, got %v", err)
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
	if err := used.Close(p, "em", 2, t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the EM doesn't close a product feature, got %v", err)
	}
	if err := used.Close(p, "pm", 2, t0); err != nil || used.Status != domain.FeatureClosed {
		t.Fatalf("the PM closes a product feature: %v", err)
	}

	technical := openFeature()
	technical.Kind = domain.FeatureTechnical
	if err := technical.Close(p, "pm", 2, t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the PM doesn't close a technical feature, got %v", err)
	}
	if err := technical.Close(p, "em", 2, t0); err != nil || technical.Status != domain.FeatureClosed {
		t.Fatalf("the EM closes a technical feature: %v", err)
	}
}

func TestWithdrawArchivesWorkInProgress(t *testing.T) {
	approved := approvedContribution(t)
	approved.Withdraw(t0)
	if approved.Status != domain.StatusArchived {
		t.Fatalf("approved but unmerged work is withdrawn with its feature, got %s", approved.Status)
	}
	rejected := pending(t)
	if err := rejected.Decide(testProduct(), "em", domain.DecisionReject, "No.", t0); err != nil {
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
