package domain_test

import (
	"errors"
	"testing"

	"contexta/internal/domain"
)

func draftContribution(contributor, role string, it domain.Item) domain.Contribution {
	it.Version = 0
	it.Approved = nil
	return domain.Contribution{
		ID:              "CTR-001",
		ProductID:       "bill",
		Kind:            domain.KindCreate,
		ItemID:          it.ID,
		ContributorID:   contributor,
		ContributorRole: role,
		Status:          domain.StatusDraft,
		Item:            it,
		CreatedAt:       t0,
		UpdatedAt:       t0,
	}
}

func TestRouteReviewerByCategory(t *testing.T) {
	p := testProduct()
	cases := []struct {
		name        string
		category    domain.Category
		contributor string
		requested   string
		want        string
	}{
		{"business context goes to the PM", domain.CategoryBusinessRule, "dev", "", "pm"},
		{"technical context goes to the supervisor", domain.CategoryAPIContract, "dev", "", "em"},
		{"other context defaults to the supervisor", domain.CategoryQAScenario, "qa", "", "em"},
		{"other context goes to the requested reviewer", domain.CategoryQAScenario, "qa", "pm", "pm"},
		{"the PM's own business context goes to the supervisor", domain.CategoryBusinessRule, "pm", "", "em"},
		{"the supervisor's own technical context goes to the PM", domain.CategoryArchitecture, "em", "", "pm"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			route, err := domain.RouteReviewer(p, tc.category, tc.contributor, tc.requested)
			if err != nil {
				t.Fatal(err)
			}
			if route.ReviewerID != tc.want {
				t.Fatalf("reviewer %s, want %s (%s)", route.ReviewerID, tc.want, route.Reason)
			}
			if route.Reason == "" {
				t.Fatalf("a routing reason must be recorded")
			}
		})
	}
}

func TestRouteReviewerRejectsNonMembers(t *testing.T) {
	_, err := domain.RouteReviewer(testProduct(), domain.CategoryQAScenario, "qa", "outsider")
	requireField(t, err, "reviewerId")
}

func TestSubmitValidatesAndRoutes(t *testing.T) {
	p := testProduct()
	c := draftContribution("dev", "backend-developer", item("API-001", domain.CategoryAPIContract, 0))

	if err := c.Submit(p, "qa", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("only the contributor can submit, got %v", err)
	}

	incomplete := c
	incomplete.Item.Summary = ""
	requireField(t, incomplete.Submit(p, "dev", t0), "summary")
	if incomplete.Status != domain.StatusDraft {
		t.Fatalf("a failed submission must leave the draft unchanged")
	}

	if err := c.Submit(p, "dev", t0); err != nil {
		t.Fatalf("submit: %v", err)
	}
	if c.Status != domain.StatusPendingReview || c.ReviewerID != "em" || c.SubmittedAt == nil {
		t.Fatalf("unexpected state after submit: %+v", c)
	}
	if err := c.Submit(p, "dev", t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a pending contribution cannot be submitted again, got %v", err)
	}
}

func TestRevisionsNeedAChangeSummary(t *testing.T) {
	c := draftContribution("dev", "backend-developer", item("INT-001", domain.CategoryIntegration, 0))
	c.Kind, c.BaseVersion = domain.KindUpdate, 4
	requireField(t, c.Submit(testProduct(), "dev", t0), "changeSummary")
}

func TestSubmitRequiresOwnerToHoldTheRole(t *testing.T) {
	it := item("API-001", domain.CategoryAPIContract, 0)
	it.Owner = domain.Owner{PersonID: "dev", RoleID: "qa-engineer"}
	c := draftContribution("dev", "backend-developer", it)
	requireField(t, c.Submit(testProduct(), "dev", t0), "owner.role")
}

func pending(t *testing.T) domain.Contribution {
	t.Helper()
	c := draftContribution("dev", "backend-developer", item("API-001", domain.CategoryAPIContract, 0))
	if err := c.Submit(testProduct(), "dev", t0); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestOnlyTheAssignedReviewerDecides(t *testing.T) {
	c := pending(t)
	if err := c.Decide("pm", domain.DecisionApprove, "", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the PM is not the reviewer of technical context, got %v", err)
	}
	if err := c.Decide("dev", domain.DecisionApprove, "", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("contributors cannot approve their own work, got %v", err)
	}
}

func TestRejectAndRequestChangesNeedFeedback(t *testing.T) {
	c := pending(t)
	requireField(t, c.Decide("em", domain.DecisionReject, "  ", t0), "feedback")
	requireField(t, c.Decide("em", domain.DecisionRequestChanges, "", t0), "feedback")
	requireField(t, c.Decide("em", "maybe", "", t0), "decision")
	if c.Status != domain.StatusPendingReview {
		t.Fatalf("invalid decisions must not change the status")
	}
}

func TestRequestChangesReturnsTheContributionToTheContributor(t *testing.T) {
	c := pending(t)
	if err := c.Decide("em", domain.DecisionRequestChanges, "Add the error responses.", t0); err != nil {
		t.Fatal(err)
	}
	if c.Status != domain.StatusChangesRequested || !c.Editable() || c.DecidedAt != nil {
		t.Fatalf("changes requested should be editable and undecided: %+v", c)
	}
	if err := c.CheckEdit("dev"); err != nil {
		t.Fatalf("the contributor can edit again: %v", err)
	}
	if err := c.Submit(testProduct(), "dev", t0); err != nil {
		t.Fatalf("the contributor can resubmit: %v", err)
	}
	if len(c.Reviews) != 1 || c.Reviews[0].Feedback != "Add the error responses." {
		t.Fatalf("review feedback must be kept: %+v", c.Reviews)
	}
}

func TestApproveAndRejectAreFinal(t *testing.T) {
	approved := pending(t)
	if err := approved.Decide("em", domain.DecisionApprove, "", t0); err != nil {
		t.Fatal(err)
	}
	if approved.Status != domain.StatusApproved || approved.DecidedBy != "em" {
		t.Fatalf("unexpected approval state: %+v", approved)
	}
	if err := approved.Decide("em", domain.DecisionReject, "late", t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("decided contributions cannot be reviewed again, got %v", err)
	}
	if err := approved.CheckEdit("dev"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("approved contributions cannot be edited, got %v", err)
	}

	rejected := pending(t)
	if err := rejected.Decide("em", domain.DecisionReject, "Duplicates API-002.", t0); err != nil {
		t.Fatal(err)
	}
	if rejected.Status != domain.StatusRejected {
		t.Fatalf("expected rejected, got %s", rejected.Status)
	}
}

func TestAssignReviewer(t *testing.T) {
	p := testProduct()
	c := pending(t)
	if err := c.AssignReviewer(p, "qa", "pm", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("members who are not leads or the reviewer cannot reassign, got %v", err)
	}
	requireField(t, c.AssignReviewer(p, "em", "dev", t0), "reviewerId")
	if err := c.AssignReviewer(p, "em", "designer", t0); err != nil {
		t.Fatalf("the current reviewer can hand off: %v", err)
	}
	if c.ReviewerID != "designer" {
		t.Fatalf("reviewer not reassigned")
	}
	if err := c.AssignReviewer(p, "pm", "qa", t0); err != nil {
		t.Fatalf("the PM can reassign: %v", err)
	}

	draft := draftContribution("dev", "backend-developer", item("API-002", domain.CategoryAPIContract, 0))
	if err := draft.AssignReviewer(p, "pm", "qa", t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("drafts are not assigned, got %v", err)
	}
}

func TestArchiveContribution(t *testing.T) {
	p := testProduct()
	draft := draftContribution("dev", "backend-developer", item("API-002", domain.CategoryAPIContract, 0))
	if err := draft.Archive(p, "qa", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("other members cannot archive someone's draft, got %v", err)
	}
	if err := draft.Archive(p, "dev", t0); err != nil || draft.Status != domain.StatusArchived {
		t.Fatalf("the contributor can archive a draft: %v", err)
	}
	c := pending(t)
	if err := c.Archive(p, "dev", t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("pending contributions cannot be archived, got %v", err)
	}
}

func TestApprovedItemVersionsAndConflicts(t *testing.T) {
	created := pending(t)
	it, err := created.ApprovedItem(nil, "em", t0)
	if err != nil {
		t.Fatal(err)
	}
	if it.Version != 1 || it.Approved == nil || it.Approved.By != "em" || it.Updated.By != "dev" {
		t.Fatalf("unexpected approved item: %+v", it)
	}
	existing := item("API-001", domain.CategoryAPIContract, 1)
	if _, err := created.ApprovedItem(&existing, "em", t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("creating an existing item is a conflict, got %v", err)
	}

	current := item("INT-001", domain.CategoryIntegration, 4)
	revision := draftContribution("dev", "backend-developer", item("INT-001", domain.CategoryIntegration, 0))
	revision.Kind, revision.BaseVersion, revision.Summary = domain.KindUpdate, 4, "Raise the timeout."
	approved, err := revision.ApprovedItem(&current, "em", t0)
	if err != nil {
		t.Fatal(err)
	}
	if approved.Version != 5 || approved.Updated.Note != "Raise the timeout." {
		t.Fatalf("revision should become v5 with the change note, got v%d %q", approved.Version, approved.Updated.Note)
	}

	current.Version = 5 // someone else's revision was approved first
	if _, err := revision.ApprovedItem(&current, "em", t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("an outdated revision must not overwrite a newer version, got %v", err)
	}
}
