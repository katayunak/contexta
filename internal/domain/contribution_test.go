package domain_test

import (
	"errors"
	"testing"
	"time"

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
		{"the PM's own product context goes to the PM", domain.CategoryBusinessRule, "pm", "", "pm"},
		{"product context from the EM goes to the PM", domain.CategoryScope, "em", "", "pm"},
		{"the supervisor's own technical context goes to the PM", domain.CategoryArchitecture, "em", "", "pm"},
		{"the PM's own technical context goes to the supervisor", domain.CategoryTechnicalConstraint, "pm", "", "em"},
		{"the supervisor's own QA context goes to the PM", domain.CategoryKnownIssue, "em", "", "pm"},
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

func TestTheProductManagerReviewsTheirOwnProductContext(t *testing.T) {
	p := testProduct()
	route, err := domain.RouteReviewer(p, domain.CategoryAcceptanceCriteria, "pm", "")
	if err != nil || route.ReviewerID != "pm" || route.Reason != "Product Manager reviews product context, their own included" {
		t.Fatalf("the PM reviews their own product context: %+v %v", route, err)
	}
	c := draftContribution("pm", domain.RoleProductManager, item("BR-009", domain.CategoryBusinessRule, 0))
	if err := c.Submit(p, "pm", t0); err != nil || c.ReviewerID != "pm" {
		t.Fatalf("submit routes it to the PM: %v %+v", err, c)
	}
	if err := c.Decide(p, "pm", domain.DecisionApprove, "", t0); err != nil || c.Status != domain.StatusAwaitingMerge || c.DecidedBy != "pm" {
		t.Fatalf("the PM approves it: %v %+v", err, c)
	}
	if err := c.Merge(p, "em", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the EM never merges product context, got %v", err)
	}
	if err := c.Merge(p, "pm", t0); err != nil || c.MergedBy != "pm" {
		t.Fatalf("the PM merges product context: %v %+v", err, c)
	}
}

func TestOnlyTheProductManagerSelfReviews(t *testing.T) {
	p := testProduct()
	for _, tc := range []struct {
		category    domain.Category
		contributor string
	}{
		{domain.CategoryArchitecture, "em"},
		{domain.CategoryUXDesign, "designer"},
		{domain.CategoryBusinessRule, "dev"},
	} {
		requireField(t, domain.CheckReviewer(p, tc.category, tc.contributor, tc.contributor), "reviewerId")
	}
	if err := domain.CheckReviewer(p, domain.CategoryBusinessRule, "pm", "pm"); err != nil {
		t.Fatalf("the PM may review their own product context: %v", err)
	}
}

func TestTheEngineeringManagerNeverReviewsProductContext(t *testing.T) {
	p := testProduct()
	requireField(t, domain.CheckReviewer(p, domain.CategoryBusinessRule, "dev", "em"), "reviewerId")
	requireField(t, domain.CheckReviewer(p, domain.CategoryBusinessRule, "dev", "qa"), "reviewerId") // not on the product team
	if err := domain.CheckReviewer(p, domain.CategoryBusinessRule, "dev", "designer"); err != nil {
		t.Fatalf("a product-team member may review product context: %v", err)
	}

	// A product contribution routed to the EM before this rule existed.
	legacy := draftContribution("dev", "backend-developer", item("BR-009", domain.CategoryBusinessRule, 0))
	legacy.Status, legacy.ReviewerID = domain.StatusPendingReview, "em"
	if err := legacy.Decide(p, "em", domain.DecisionApprove, "", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the EM can't approve it, got %v", err)
	}
	if err := legacy.AssignReviewer(p, "em", "pm", t0); err != nil || legacy.ReviewerID != "pm" {
		t.Fatalf("as its current reviewer, the EM can hand it to the PM: %v", err)
	}
	if err := legacy.AssignReviewer(p, "em", "designer", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("otherwise the EM doesn't reassign product context, got %v", err)
	}
	requireField(t, legacy.AssignReviewer(p, "pm", "em", t0), "reviewerId")
	requireField(t, legacy.AssignReviewer(p, "pm", "qa", t0), "reviewerId")
	if err := legacy.AssignReviewer(p, "pm", "designer", t0); err != nil || legacy.ReviewerID != "designer" {
		t.Fatalf("the PM can hand it to a product-team member: %v", err)
	}

	approved := legacy
	approved.Status = domain.StatusAwaitingMerge
	if err := approved.SendBack(p, "em", "No.", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the EM never sends back product context, got %v", err)
	}
	if err := approved.SendBack(p, "pm", "Add the limit as a fact.", t0); err != nil {
		t.Fatalf("the PM sends back product context: %v", err)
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
	if err := c.Decide(testProduct(), "pm", domain.DecisionApprove, "", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the PM is not the reviewer of technical context, got %v", err)
	}
	if err := c.Decide(testProduct(), "dev", domain.DecisionApprove, "", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("contributors cannot approve their own work, got %v", err)
	}
}

func TestRejectAndRequestChangesNeedFeedback(t *testing.T) {
	c := pending(t)
	requireField(t, c.Decide(testProduct(), "em", domain.DecisionReject, "  ", t0), "feedback")
	requireField(t, c.Decide(testProduct(), "em", domain.DecisionRequestChanges, "", t0), "feedback")
	requireField(t, c.Decide(testProduct(), "em", "maybe", "", t0), "decision")
	if c.Status != domain.StatusPendingReview {
		t.Fatalf("invalid decisions must not change the status")
	}
}

func TestRequestChangesReturnsTheContributionToTheContributor(t *testing.T) {
	c := pending(t)
	if err := c.Decide(testProduct(), "em", domain.DecisionRequestChanges, "Add the error responses.", t0); err != nil {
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

func TestApprovalWaitsForMergeAndRejectionIsFinal(t *testing.T) {
	approved := pending(t)
	if err := approved.Decide(testProduct(), "em", domain.DecisionApprove, "", t0); err != nil {
		t.Fatal(err)
	}
	if approved.Status != domain.StatusAwaitingMerge || approved.DecidedBy != "em" || approved.MergedAt != nil {
		t.Fatalf("approval should wait for the merge: %+v", approved)
	}
	if !approved.Status.Open() {
		t.Fatalf("a contribution awaiting merge is still in progress")
	}
	if err := approved.Decide(testProduct(), "em", domain.DecisionReject, "late", t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("approved contributions cannot be reviewed again, got %v", err)
	}
	if err := approved.CheckEdit("dev"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("approved contributions cannot be edited, got %v", err)
	}
	if err := approved.Archive(testProduct(), "dev", t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("approved contributions cannot be archived before they are sent back, got %v", err)
	}

	rejected := pending(t)
	if err := rejected.Decide(testProduct(), "em", domain.DecisionReject, "Duplicates API-002.", t0); err != nil {
		t.Fatal(err)
	}
	if rejected.Status != domain.StatusRejected || rejected.Status.Open() {
		t.Fatalf("expected a closed rejection, got %s", rejected.Status)
	}
}

func approvedContribution(t *testing.T) domain.Contribution {
	t.Helper()
	c := pending(t)
	if err := c.Decide(testProduct(), "em", domain.DecisionApprove, "", t0); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestOnlyTheSupervisorMergesTechnicalContext(t *testing.T) {
	p := testProduct()
	t1 := t0.Add(time.Hour)
	c := approvedContribution(t)
	for _, actor := range []string{"pm", "dev", "qa"} {
		if err := c.Merge(p, actor, t1); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("%s is not the supervisor and cannot merge technical context, got %v", actor, err)
		}
	}
	if err := c.Merge(p, "em", t1); err != nil {
		t.Fatal(err)
	}
	if c.Status != domain.StatusApproved || c.MergedBy != "em" || c.MergedAt == nil || !c.MergedAt.Equal(t1) || c.Status.Open() {
		t.Fatalf("unexpected merge state: %+v", c)
	}
	if err := c.Merge(p, "em", t1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a merged contribution cannot be merged again, got %v", err)
	}
	notApproved := pending(t)
	if err := notApproved.Merge(p, "em", t1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("contributions pending review cannot be merged, got %v", err)
	}
}

func TestSendBackReturnsTheContributionToTheContributor(t *testing.T) {
	p := testProduct()
	c := approvedContribution(t)
	if err := c.SendBack(p, "pm", "Rebase first.", t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("only the supervisor sends back, got %v", err)
	}
	requireField(t, c.SendBack(p, "em", "  ", t0), "feedback")
	if c.Status != domain.StatusAwaitingMerge {
		t.Fatalf("a failed send back must not change the status")
	}
	if err := c.SendBack(p, "em", "INT-001 changed; rebase onto v5.", t0); err != nil {
		t.Fatal(err)
	}
	if c.Status != domain.StatusChangesRequested || c.DecidedAt != nil || c.DecidedBy != "" || !c.Editable() {
		t.Fatalf("a sent-back contribution is editable and undecided: %+v", c)
	}
	last := c.Reviews[len(c.Reviews)-1]
	if last.Decision != domain.DecisionSendBack || last.ReviewerID != "em" || last.Feedback != "INT-001 changed; rebase onto v5." {
		t.Fatalf("the send back must be recorded with its feedback: %+v", c.Reviews)
	}
	if err := c.Submit(p, "dev", t0); err != nil || c.Status != domain.StatusPendingReview {
		t.Fatalf("the contributor can resubmit: %v", err)
	}
	if err := c.SendBack(p, "em", "again", t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("only contributions awaiting merge can be sent back, got %v", err)
	}
}

func TestDecideOnlyAcceptsReviewDecisions(t *testing.T) {
	c := pending(t)
	requireField(t, c.Decide(testProduct(), "em", domain.DecisionSendBack, "x", t0), "decision")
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

func TestMergedItemVersionsAndConflicts(t *testing.T) {
	t1 := t0.Add(time.Hour)
	if _, err := pending(t).MergedItem(nil, t1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("contributions that were not approved cannot be merged, got %v", err)
	}

	created := approvedContribution(t)
	it, err := created.MergedItem(nil, t1)
	if err != nil {
		t.Fatal(err)
	}
	if it.Version != 1 || it.Approved == nil || it.Approved.By != "em" || !it.Approved.At.Equal(t0) || it.Updated.By != "dev" || !it.Updated.At.Equal(t1) {
		t.Fatalf("the approval names the reviewer; the update is the merge: %+v", it)
	}
	existing := item("API-001", domain.CategoryAPIContract, 1)
	if _, err := created.MergedItem(&existing, t1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("creating an existing item is a conflict, got %v", err)
	}

	current := item("INT-001", domain.CategoryIntegration, 4)
	revision := draftContribution("dev", "backend-developer", item("INT-001", domain.CategoryIntegration, 0))
	revision.Kind, revision.BaseVersion, revision.Summary = domain.KindUpdate, 4, "Raise the timeout."
	revision.DecidedAt, revision.DecidedBy = &t0, "em"
	if err := revision.MergeConflict(&current); err != nil {
		t.Fatalf("a revision of the current version can be merged: %v", err)
	}
	merged, err := revision.MergedItem(&current, t1)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Version != 5 || merged.Updated.Note != "Raise the timeout." || merged.Approved.Note != revision.ID {
		t.Fatalf("revision should become v5 with the change note, got v%d %q", merged.Version, merged.Updated.Note)
	}

	current.Version = 5 // another change reached main first
	if err := revision.MergeConflict(&current); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("an outdated revision conflicts with main, got %v", err)
	}
	if _, err := revision.MergedItem(&current, t1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("an outdated revision must not overwrite a newer version, got %v", err)
	}
	if err := revision.MergeConflict(nil); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a revision of a missing item conflicts, got %v", err)
	}
}
