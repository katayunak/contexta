package app_test

import (
	"reflect"
	"sort"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

// These tests load the repository's seed data, so they also guard the demo.

func TestSeededBillOverview(t *testing.T) {
	svc, _ := seededService(t)
	ov, err := svc.Overview(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	c := ov.Counts
	want := app.OverviewCounts{
		Approved: 22, Deprecated: 1, Drafts: 1, PendingReview: 1, ChangesRequested: 1, Rejected: 1,
		StaleLinks: 1, OpenQuestions: 1, Assumptions: 1, Conflicts: 2, MissingSections: 0, Gaps: 3, Issues: 0,
	}
	if c != want {
		t.Fatalf("seed counts changed:\n got %+v\nwant %+v", c, want)
	}
	if ov.Health.Level != app.HealthAttention {
		t.Fatalf("conflicts and a stale link need attention, got %s", ov.Health.Level)
	}
	if ov.Product.Name != "Bill" || ov.Product.ProductManager.ID != "maya-chen" || ov.Product.Supervisor.ID != "marcus-lee" {
		t.Fatalf("Bill is the product; its PM and supervisor are seeded: %+v", ov.Product)
	}
	if ov.MainContext.Revision != 1 || ov.MainContext.Trigger != "Initial generation" {
		t.Fatalf("the first start generates revision 1: %+v", ov.MainContext)
	}
	if len(ov.PendingReviews) != 1 || ov.PendingReviews[0].ID != "CTR-001" {
		t.Fatalf("CTR-001 is pending review: %+v", ov.PendingReviews)
	}
}

func TestSeededConflictsAreReportedNotResolved(t *testing.T) {
	svc, _ := seededService(t)
	mc, err := svc.MainContext(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]map[string]string{}
	for _, cf := range mc.Conflicts {
		keys[cf.Key] = map[string]string{}
		for _, cl := range cf.Claims {
			keys[cf.Key][cl.ItemID] = cl.Value
		}
	}
	if keys["duplicate.window_minutes"]["BR-002"] != "10" || keys["duplicate.window_minutes"]["QA-002"] != "5" {
		t.Fatalf("duplicate window conflict missing: %v", keys)
	}
	if keys["processing.retry_allowed"]["WEB-001"] != "after 30 seconds" || keys["processing.retry_allowed"]["DES-001"] != "no" {
		t.Fatalf("retry conflict missing: %v", keys)
	}
}

func TestSeededDraftsAndRejectedWorkAreExcludedFromTheMainContext(t *testing.T) {
	svc, _ := seededService(t)
	mc, _ := svc.MainContext(ctx, "bill")
	sources := sourceIDs(mc)
	for _, id := range []string{"BR-004", "CLI-001", "QA-004", "API-001"} {
		if _, ok := sources[id]; ok {
			t.Errorf("%s must not be a main-context source", id)
		}
	}
	if sources["INT-001"] != 4 {
		t.Fatalf("the pending revision must not change INT-001: got v%d", sources["INT-001"])
	}
	for _, capability := range mc.Capabilities {
		if capability.ID == "biller-management" && !capability.Missing {
			t.Fatalf("biller management only has a draft, so it must be reported as missing")
		}
	}
}

func TestSeededTimeoutChangeImpact(t *testing.T) {
	svc, _ := seededService(t)
	impact, err := svc.Impact(ctx, "bill", "", "CTR-001")
	if err != nil {
		t.Fatal(err)
	}
	if len(impact.FactChanges) != 1 || impact.FactChanges[0].Before != "5" || impact.FactChanges[0].After != "8" {
		t.Fatalf("the timeout change should be visible: %+v", impact.FactChanges)
	}
	ids := func(entries []app.ImpactEntryView) []string {
		out := []string{}
		for _, e := range entries {
			out = append(out, e.Item.ID)
		}
		return out
	}
	if got := ids(impact.Direct); !reflect.DeepEqual(got, []string{"API-002", "ARCH-001", "ARCH-002", "BR-003", "OPS-001", "QA-003"}) {
		t.Fatalf("direct dependents: %v", got)
	}
	if got := ids(impact.Indirect); !reflect.DeepEqual(got, []string{"MOB-001", "MOB-002", "QA-001", "WEB-001"}) {
		t.Fatalf("indirect dependents: %v", got)
	}
	for _, e := range impact.Indirect {
		if e.Certainty != "needs_review" {
			t.Fatalf("indirect dependents need review, got %s", e.Certainty)
		}
	}
	if len(impact.ProjectedStale) != 6 {
		t.Fatalf("six links are pinned to INT-001 v4: %+v", impact.ProjectedStale)
	}
	owners := []string{}
	for _, o := range impact.Owners {
		owners = append(owners, o.Person.ID)
	}
	sort.Strings(owners)
	wantOwners := []string{"amara-nwosu", "daniel-okafor", "kenji-watanabe", "lucas-meyer", "maya-chen", "priya-raman", "sofia-rossi"}
	if !reflect.DeepEqual(owners, wantOwners) {
		t.Fatalf("owners to involve: %v", owners)
	}
	if len(impact.OpenQuestions) != 1 || impact.OpenQuestions[0].ItemID != "BR-003" {
		t.Fatalf("BR-003's open question is in the affected area: %+v", impact.OpenQuestions)
	}
}

func TestApprovingAndMergingTheSeededTimeoutChange(t *testing.T) {
	svc, _ := seededService(t)

	_, err := svc.ReviewContribution(ctx, "maya-chen", "bill", "CTR-001", app.ReviewInput{Decision: domain.DecisionApprove})
	requireErr(t, err, domain.ErrForbidden) // technical context: Marcus reviews

	c, err := svc.ReviewContribution(ctx, "marcus-lee", "bill", "CTR-001", app.ReviewInput{Decision: domain.DecisionApprove})
	if err != nil || c.Status != domain.StatusAwaitingMerge || !c.Permissions.CanMerge {
		t.Fatalf("approve CTR-001: %v %+v", err, c.Permissions)
	}
	item, _ := svc.GetItem(ctx, "marcus-lee", "bill", "INT-001", "")
	if item.Version != 4 || item.PendingRevisionID != "CTR-001" {
		t.Fatalf("INT-001 stays v4 until the change is merged: %+v", item.ItemSummary)
	}

	if _, err := svc.MergeContribution(ctx, "marcus-lee", "bill", "CTR-001"); err != nil {
		t.Fatalf("merge CTR-001: %v", err)
	}
	item, _ = svc.GetItem(ctx, "marcus-lee", "bill", "INT-001", "")
	if item.Version != 5 || item.Facts[0].Value != "8" || item.PendingRevisionID != "" {
		t.Fatalf("INT-001 should be v5 with an 8 s timeout: %+v", item.ItemSummary)
	}
	mc, _ := svc.MainContext(ctx, "bill")
	if mc.Revision != 2 || len(mc.StaleLinks) != 7 || sourceIDs(mc)["INT-001"] != 5 {
		t.Fatalf("the merge regenerates the main context with seven stale links: r%d, %d stale", mc.Revision, len(mc.StaleLinks))
	}
}

func TestSeededContextaProduct(t *testing.T) {
	svc, st := seededService(t)
	ov, err := svc.Overview(ctx, "contexta")
	if err != nil {
		t.Fatal(err)
	}
	if ov.Counts.Approved != 0 || ov.Counts.PendingReview != 22 {
		t.Fatalf("Contexta ships its context for review, with nothing approved: %+v", ov.Counts)
	}
	cs, err := st.Contributions(ctx, "contexta")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		it := c.Item
		if p := it.Provenance; p.Kind != domain.ActorAgent || p.Author != "claude-code" || p.OnBehalfOf != "maya-chen" || c.ContributorID != "maya-chen" {
			t.Errorf("%s is written by Claude Code on behalf of the PM: %+v", it.ID, p)
		}
		reviewer := "marcus-lee"
		if it.Category.Info().Domain == domain.DomainProduct {
			reviewer = "maya-chen"
		}
		if c.Status != domain.StatusPendingReview || c.ReviewerID != reviewer {
			t.Errorf("%s waits for %s's review: %s, %s", it.ID, reviewer, c.Status, c.ReviewerID)
		}
		candidate := it
		candidate.Version = 1
		candidate.Updated = domain.ChangeRecord{At: c.UpdatedAt, By: c.ContributorID}
		if err := candidate.Validate(); err != nil {
			t.Errorf("%s must pass the checks a merge runs: %v", it.ID, err)
		}
	}

	if _, err := svc.ReviewContribution(ctx, "marcus-lee", "contexta", "CTR-013", app.ReviewInput{Decision: domain.DecisionApprove}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MergeContribution(ctx, "marcus-lee", "contexta", "CTR-013"); err != nil {
		t.Fatal(err)
	}
	mc, err := svc.MainContext(ctx, "contexta")
	if err != nil {
		t.Fatal(err)
	}
	if got := sourceIDs(mc); len(got) != 1 || got["ARCH-001"] != 1 {
		t.Fatalf("only the merged ARCH-001 v1 reaches the main context: %v", got)
	}

	// The PM approves and merges her own product context; the EM never does.
	_, err = svc.ReviewContribution(ctx, "marcus-lee", "contexta", "CTR-001", app.ReviewInput{Decision: domain.DecisionApprove})
	requireErr(t, err, domain.ErrForbidden)
	goal, err := svc.ReviewContribution(ctx, "maya-chen", "contexta", "CTR-001", app.ReviewInput{Decision: domain.DecisionApprove})
	if err != nil || len(goal.Reviews) != 1 || !goal.Reviews[0].ByAuthor {
		t.Fatalf("approved by its author, the Product Manager: %v %+v", err, goal.Reviews)
	}
	_, err = svc.MergeContribution(ctx, "marcus-lee", "contexta", "CTR-001")
	requireErr(t, err, domain.ErrForbidden)
	if _, err := svc.MergeContribution(ctx, "maya-chen", "contexta", "CTR-001"); err != nil {
		t.Fatal(err)
	}
	if mc, _ := svc.MainContext(ctx, "contexta"); len(mc.Sources) != 2 {
		t.Fatalf("GOAL-001 reaches the main context: %v", sourceIDs(mc))
	}
}
