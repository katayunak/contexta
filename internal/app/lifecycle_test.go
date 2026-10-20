package app_test

import (
	"slices"
	"strings"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
	"contexta/internal/store"
)

func TestContributionLifecycleFromDraftToApproved(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	// Daniel (Backend Developer) contributes a business rule: roles do not limit categories.
	c := draft(t, svc, "daniel", fields(domain.CategoryBusinessRule, "Duplicate window"))
	if c.ItemID != "BR-001" || c.Status != domain.StatusDraft || c.Contributor.RoleID != "backend-developer" {
		t.Fatalf("unexpected draft %+v", c.ContributionSummary)
	}
	if c.ReviewerPreview == nil || c.ReviewerPreview.ID != "maya" || !c.Permissions.CanEdit {
		t.Fatalf("business context should preview the PM as reviewer: %+v", c.ReviewerPreview)
	}

	// Drafts never appear as approved context.
	mc, _ := svc.MainContext(ctx, "bill")
	if !section(t, mc, domain.SectionBusinessRule).Missing || len(mc.Sources) != 0 {
		t.Fatalf("a draft must not influence the main context")
	}
	approved, _ := svc.ListItems(ctx, "bill", app.ItemFilter{Status: "approved"})
	drafts, _ := svc.ListItems(ctx, "bill", app.ItemFilter{Status: "draft"})
	if approved.Total != 0 || drafts.Total != 1 || drafts.Items[0].Official {
		t.Fatalf("drafts are listed only as drafts: approved=%d drafts=%+v", approved.Total, drafts.Items)
	}

	c = submit(t, svc, "daniel", c.ID)
	if c.Status != domain.StatusPendingReview || c.Reviewer.ID != "maya" || c.SubmittedAt == nil {
		t.Fatalf("submission should route to the PM: %+v", c.ContributionSummary)
	}
	mc, _ = svc.MainContext(ctx, "bill")
	if len(mc.Sources) != 0 {
		t.Fatalf("pending contributions must not influence the main context")
	}

	// Only the assigned reviewer decides.
	_, err := svc.ReviewContribution(ctx, "marcus", "bill", c.ID, app.ReviewInput{Decision: domain.DecisionApprove})
	requireErr(t, err, domain.ErrForbidden)

	c = review(t, svc, "maya", c.ID, domain.DecisionRequestChanges, "Say which payment states count.")
	if c.Status != domain.StatusChangesRequested || c.LastFeedback != "Say which payment states count." {
		t.Fatalf("expected changes requested with feedback: %+v", c.ContributionSummary)
	}

	// The contributor edits; a stale revision number is rejected.
	edit := app.ContributionInput{Item: fields(domain.CategoryBusinessRule, "Duplicate window"), Revision: c.Revision}
	edit.Item.Summary = "Payments that are submitted, processing or paid count toward the 10-minute window."
	edit.Item.Facts = []app.FactView{{Key: "duplicate.window_minutes", Value: "10"}}
	stale := edit
	stale.Revision = c.Revision - 1
	_, err = svc.UpdateContribution(ctx, "daniel", "bill", c.ID, stale)
	requireErr(t, err, domain.ErrConflict)
	_, err = svc.UpdateContribution(ctx, "amara", "bill", c.ID, edit)
	requireErr(t, err, domain.ErrForbidden)
	c, err = svc.UpdateContribution(ctx, "daniel", "bill", c.ID, edit)
	if err != nil {
		t.Fatal(err)
	}

	c = submit(t, svc, "daniel", c.ID)
	before, _ := svc.MainContext(ctx, "bill")
	c = review(t, svc, "maya", c.ID, domain.DecisionApprove, "")
	if c.Status != domain.StatusAwaitingMerge || c.DecidedBy == nil || c.DecidedBy.ID != "maya" || c.MergedBy != nil {
		t.Fatalf("expected approval by Maya, waiting for the merge: %+v", c.ContributionSummary)
	}

	// Approval alone changes nothing in main.
	mc, _ = svc.MainContext(ctx, "bill")
	if mc.Revision != before.Revision || len(mc.Sources) != 0 {
		t.Fatalf("approved contributions must not reach the main context before they are merged: r%d %v", mc.Revision, sourceIDs(mc))
	}
	waiting, err := svc.GetItem(ctx, "daniel", "bill", "BR-001", "")
	if err != nil || waiting.Official || waiting.Status != string(domain.StatusAwaitingMerge) {
		t.Fatalf("an approved new item is not official until it is merged: %v %+v", err, waiting.ItemSummary)
	}
	ov, _ := svc.Overview(ctx, "bill")
	if ov.Counts.AwaitingMerge != 1 || ov.Counts.Approved != 0 || !slices.Contains(ov.Health.Reasons, "1 approved contribution awaiting merge") {
		t.Fatalf("the overview counts the contribution as awaiting merge: %+v %v", ov.Counts, ov.Health.Reasons)
	}

	// Product context is merged by the Product Manager, never by the EM.
	if c.Merger == nil || c.Merger.ID != "maya" {
		t.Fatalf("Maya merges product context: %+v", c.Merger)
	}
	_, err = svc.MergeContribution(ctx, "marcus", "bill", c.ID)
	requireErr(t, err, domain.ErrForbidden)
	c = merge(t, svc, c.ID)
	if c.Status != domain.StatusApproved || c.MergedBy == nil || c.MergedBy.ID != "maya" || c.MergedAt == nil {
		t.Fatalf("expected the merge by Maya: %+v", c.ContributionSummary)
	}

	// The item is now official, with who approved it and when.
	item, err := svc.GetItem(ctx, "daniel", "bill", "BR-001", "")
	if err != nil {
		t.Fatal(err)
	}
	if !item.Official || item.Status != app.ItemStatusApproved || item.Version != 1 || item.Approved == nil || item.Approved.By.ID != "maya" {
		t.Fatalf("merged item not official: %+v", item.ItemSummary)
	}

	// The main context regenerated with the new source and version.
	after, _ := svc.MainContext(ctx, "bill")
	if after.Revision != before.Revision+1 || after.Trigger != c.ID+" merged" || sourceIDs(after)["BR-001"] != 1 {
		t.Fatalf("main context not regenerated from the merge: r%d→r%d %q %v", before.Revision, after.Revision, after.Trigger, sourceIDs(after))
	}
	entries := section(t, after, domain.SectionBusinessRule).Entries
	if len(entries) != 1 || entries[0].Facts[0].Value != "10" {
		t.Fatalf("business rules should contain BR-001 with its fact: %+v", entries)
	}

	kinds := activityKinds(t, svc)
	for _, k := range []domain.ActivityKind{domain.ActivityContributionCreated, domain.ActivityContributionSubmitted,
		domain.ActivityChangesRequested, domain.ActivityReviewApproved, domain.ActivityContributionMerged, domain.ActivityMainContextGenerated} {
		if !containsKind(kinds, k) {
			t.Errorf("activity missing %s", k)
		}
	}
}

func TestRejectedContributionsNeverBecomeContext(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	f := fields(domain.CategoryAPIContract, "Refund endpoint")
	f.Facts = []app.FactView{{Key: "api.refunds.timeout_seconds", Value: "3"}}
	c := submit(t, svc, "daniel", draft(t, svc, "daniel", f).ID)
	if c.Reviewer.ID != "marcus" {
		t.Fatalf("technical context goes to the supervisor, got %s", c.Reviewer.ID)
	}

	_, err := svc.ReviewContribution(ctx, "marcus", "bill", c.ID, app.ReviewInput{Decision: domain.DecisionReject})
	requireField(t, err, "feedback")
	c = review(t, svc, "marcus", c.ID, domain.DecisionReject, "Refunds are out of scope.")
	if c.Status != domain.StatusRejected {
		t.Fatalf("expected rejected, got %s", c.Status)
	}

	mc, _ := svc.MainContext(ctx, "bill")
	if !section(t, mc, domain.SectionBackend).Missing || len(mc.Sources) != 0 {
		t.Fatalf("rejected content must not enter the main context")
	}
	list, _ := svc.ListItems(ctx, "bill", app.ItemFilter{})
	if list.Total != 1 || list.Items[0].Status != string(domain.StatusRejected) || list.Items[0].Official {
		t.Fatalf("rejected items are listed with their status only: %+v", list.Items)
	}
	approved, _ := svc.ListItems(ctx, "bill", app.ItemFilter{Status: "approved"})
	if approved.Total != 0 {
		t.Fatalf("rejected items are not approved")
	}
	if _, err := svc.GetItem(ctx, "maya", "bill", c.ItemID, ""); err != nil {
		t.Fatalf("rejected items can still be inspected: %v", err)
	}

	// Rejected work can be archived by its contributor.
	archived, err := svc.ArchiveContribution(ctx, "daniel", "bill", c.ID)
	if err != nil || archived.Status != domain.StatusArchived {
		t.Fatalf("archive rejected contribution: %v %s", err, archived.Status)
	}
}

func TestReviewerRoutingAndReassignment(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	qa := fields(domain.CategoryQAScenario, "Duplicate scenarios")
	c, err := svc.CreateContribution(ctx, "amara", "bill", app.ContributionInput{Item: qa, RequestedReviewerID: "lena"})
	if err != nil {
		t.Fatal(err)
	}
	if c = submit(t, svc, "amara", c.ID); c.Reviewer.ID != "lena" {
		t.Fatalf("other context goes to the requested reviewer, got %s", c.Reviewer.ID)
	}

	arch := submit(t, svc, "marcus", draft(t, svc, "marcus", fields(domain.CategoryArchitecture, "Service layout")).ID)
	if arch.Reviewer.ID != "maya" {
		t.Fatalf("the supervisor's own technical context goes to the PM, got %s", arch.Reviewer.ID)
	}
	goal := submit(t, svc, "maya", draft(t, svc, "maya", fields(domain.CategoryProductGoal, "Pay on time")).ID)
	if goal.Reviewer.ID != "maya" || goal.ReviewerReason != "Product Manager reviews product context, their own included" {
		t.Fatalf("the PM's own product context goes to the PM, got %s (%s)", goal.Reviewer.ID, goal.ReviewerReason)
	}
	if !goal.Permissions.CanReview {
		t.Fatalf("the PM reviews it")
	}

	_, err = svc.AssignReviewer(ctx, "amara", "bill", goal.ID, app.AssignInput{ReviewerID: "lena"})
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.AssignReviewer(ctx, "marcus", "bill", goal.ID, app.AssignInput{ReviewerID: "lena"})
	requireErr(t, err, domain.ErrForbidden) // the EM doesn't reassign product context
	_, err = svc.AssignReviewer(ctx, "maya", "bill", goal.ID, app.AssignInput{ReviewerID: "marcus"})
	requireField(t, err, "reviewerId") // the EM never reviews product context
	_, err = svc.AssignReviewer(ctx, "maya", "bill", goal.ID, app.AssignInput{ReviewerID: "amara"})
	requireField(t, err, "reviewerId") // only the PM or a product-team member
	reassigned, err := svc.AssignReviewer(ctx, "maya", "bill", goal.ID, app.AssignInput{ReviewerID: "lena"})
	if err != nil || reassigned.Reviewer.ID != "lena" {
		t.Fatalf("the current reviewer can hand off to a product-team member: %v %+v", err, reassigned.Reviewer)
	}
	if !containsKind(activityKinds(t, svc), domain.ActivityReviewerAssigned) {
		t.Fatalf("reassignment must be recorded")
	}
}

func TestContributionsRequireMembership(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	_, err := svc.CreateContribution(ctx, "noah", "bill", app.ContributionInput{Item: fields(domain.CategoryBusinessRule, "Rule")})
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.CreateContribution(ctx, "ghost", "bill", app.ContributionInput{Item: fields(domain.CategoryBusinessRule, "Rule")})
	requireErr(t, err, domain.ErrUnauthenticated)
	_, err = svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{Item: fields("", "No category")})
	requireField(t, err, "category")
	bad := fields(domain.CategoryBusinessRule, "Rule")
	bad.Capability = "refunds"
	bad.References = []app.ReferenceView{{Label: "x", URL: "javascript:alert(1)"}}
	_, err = svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{Item: bad})
	requireField(t, err, "capability")
	requireField(t, err, "references[0].url")
}

func TestRelationshipsArePinnedAndGoStaleWhenTheTargetChanges(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	ruleFields := fields(domain.CategoryBusinessRule, "Payment states")
	approveNew(t, svc, "daniel", ruleFields) // BR-001 v1

	qa := fields(domain.CategoryQAScenario, "Payment state scenarios")
	qa.Relations = []app.RelationFields{{Type: domain.RelationValidates, Target: "BR-001", PinnedVersion: 99}} // client pins are ignored
	qaID := approveNew(t, svc, "amara", qa)
	item, _ := svc.GetItem(ctx, "amara", "bill", qaID, "")
	if len(item.Outgoing) != 1 || item.Outgoing[0].PinnedVersion != 1 || item.Outgoing[0].Stale {
		t.Fatalf("new relationships are pinned to the target's current version: %+v", item.Outgoing)
	}
	rule, _ := svc.GetItem(ctx, "maya", "bill", "BR-001", "")
	if rule.Validation.State != domain.ValidationValidated || len(rule.Incoming) != 1 {
		t.Fatalf("BR-001 should be validated by %s: %+v", qaID, rule.Validation)
	}

	// Revise BR-001: v1 → v2.
	revised := ruleFields
	revised.Owner = app.OwnerFields{PersonID: "daniel", RoleID: "backend-developer"}
	revised.Summary = "Payments end paid or failed; timeouts stay processing."
	rev, err := svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: "BR-001", Item: revised})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.CreateContribution(ctx, "maya", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: "BR-001", Item: revised})
	requireErr(t, err, domain.ErrConflict) // one open revision per item
	_, err = svc.SubmitContribution(ctx, "daniel", "bill", rev.ID)
	requireField(t, err, "changeSummary")
	rev, err = svc.UpdateContribution(ctx, "daniel", "bill", rev.ID, app.ContributionInput{Item: revised, Summary: "Clarify timeouts.", Revision: rev.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if len(rev.FactChanges) != 0 || rev.BaseItem == nil {
		t.Fatalf("revisions carry their base item: %+v", rev)
	}
	approveAndMerge(t, svc, submit(t, svc, "daniel", rev.ID))

	rule, _ = svc.GetItem(ctx, "maya", "bill", "BR-001", "")
	if rule.Version != 2 || rule.Validation.State != domain.ValidationOutdated {
		t.Fatalf("BR-001 v2 should have outdated validation: v%d %s", rule.Version, rule.Validation.State)
	}
	item, _ = svc.GetItem(ctx, "amara", "bill", qaID, "")
	l := item.Outgoing[0]
	if !l.Stale || l.PinnedVersion != 1 || l.CurrentVersion != 2 || !strings.Contains(l.StaleReason, "changed from v1 to v2") {
		t.Fatalf("the link should be stale with a clear reason: %+v", l)
	}
	mc, _ := svc.MainContext(ctx, "bill")
	if len(mc.StaleLinks) != 1 {
		t.Fatalf("stale link should be surfaced in the main context")
	}

	// Impact of BR-001 reaches the QA scenario through an explicit link.
	impact, err := svc.Impact(ctx, "bill", "BR-001", "")
	if err != nil || len(impact.Direct) != 1 || impact.Direct[0].Item.ID != qaID || impact.Direct[0].Certainty != "explicit" || len(impact.QAScenarios) != 1 {
		t.Fatalf("unexpected impact %+v (%v)", impact, err)
	}

	// Only the owner or a lead can re-verify; re-verifying reconnects and regenerates.
	_, err = svc.VerifyLink(ctx, "lena", "bill", qaID, app.VerifyLinkInput{Target: "BR-001", Type: domain.RelationValidates})
	requireErr(t, err, domain.ErrForbidden)
	item, err = svc.VerifyLink(ctx, "amara", "bill", qaID, app.VerifyLinkInput{Target: "BR-001", Type: domain.RelationValidates})
	if err != nil || item.Outgoing[0].Stale || item.Version != 1 {
		t.Fatalf("re-verified link should be current without a version bump: %+v (%v)", item.Outgoing, err)
	}
	after, _ := svc.MainContext(ctx, "bill")
	if after.Revision != mc.Revision+1 || len(after.StaleLinks) != 0 || !strings.Contains(after.Trigger, "re-verified") {
		t.Fatalf("re-verification should regenerate the main context: %+v", after)
	}
}

func TestOutdatedRevisionsCannotOverwriteNewerVersions(t *testing.T) {
	svc, st := newService(t)
	createBill(t, svc)
	approveNew(t, svc, "daniel", fields(domain.CategoryIntegration, "Provider timeouts"))

	f := fields(domain.CategoryIntegration, "Provider timeouts")
	f.Owner = app.OwnerFields{PersonID: "daniel", RoleID: "backend-developer"}
	rev, err := svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: "INT-001", Item: f, Summary: "Raise to 8 s."})
	if err != nil {
		t.Fatal(err)
	}
	rev = submit(t, svc, "daniel", rev.ID)

	// Someone changes INT-001 outside this revision (e.g. an edit in the repository).
	items, _ := st.Items(ctx, "bill")
	changed := items[0]
	changed.Version = 2
	changed.Summary = "Changed elsewhere."
	if err := st.SaveItem(ctx, changed); err != nil {
		t.Fatal(err)
	}

	_, err = svc.ReviewContribution(ctx, "marcus", "bill", rev.ID, app.ReviewInput{Decision: domain.DecisionApprove})
	requireErr(t, err, domain.ErrConflict)
	got, _ := svc.GetItem(ctx, "marcus", "bill", "INT-001", "")
	if got.Version != 2 || got.Summary != "Changed elsewhere." {
		t.Fatalf("the newer version must be kept: %+v", got.ItemSummary)
	}
	detail, _ := svc.GetContribution(ctx, "daniel", "bill", rev.ID)
	if !detail.Outdated || detail.CurrentVersion != 2 || detail.Status != domain.StatusPendingReview {
		t.Fatalf("the contribution should be flagged as outdated: %+v", detail)
	}

	// The reviewer requests changes; the contributor rebases and resubmits.
	review(t, svc, "marcus", rev.ID, domain.DecisionRequestChanges, "Rebase onto v2.")
	rebased, err := svc.UpdateContribution(ctx, "daniel", "bill", rev.ID, app.ContributionInput{Item: f, Summary: "Raise to 8 s.", Revision: detail.Revision + 1, Rebase: true})
	if err != nil {
		t.Fatal(err)
	}
	if rebased.BaseVersion != 2 || rebased.Outdated {
		t.Fatalf("rebase should move the base to v2: %+v", rebased.ContributionSummary)
	}
	approveAndMerge(t, svc, submit(t, svc, "daniel", rev.ID))
	got, _ = svc.GetItem(ctx, "marcus", "bill", "INT-001", "")
	if got.Version != 3 {
		t.Fatalf("the rebased revision becomes v3, got v%d", got.Version)
	}
}

func TestArchivingRemovesItemsFromTheMainContext(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	goalID := approveNew(t, svc, "daniel", fields(domain.CategoryProductGoal, "Pay on time"))
	before, _ := svc.MainContext(ctx, "bill")
	if section(t, before, domain.SectionPurpose).Missing {
		t.Fatalf("the approved goal should fill the purpose section")
	}

	_, err := svc.ArchiveItem(ctx, "daniel", "bill", goalID, app.ArchiveInput{Reason: "Superseded"})
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.ArchiveItem(ctx, "maya", "bill", goalID, app.ArchiveInput{})
	requireField(t, err, "reason")
	item, err := svc.ArchiveItem(ctx, "maya", "bill", goalID, app.ArchiveInput{Reason: "Superseded by the new strategy"})
	if err != nil || item.Status != app.ItemStatusArchived || item.Archived == nil {
		t.Fatalf("archive: %v %+v", err, item.ItemSummary)
	}

	after, _ := svc.MainContext(ctx, "bill")
	if !section(t, after, domain.SectionPurpose).Missing || after.Revision != before.Revision+1 || !strings.Contains(after.Trigger, "archived") {
		t.Fatalf("archived items leave the main context: %+v", after)
	}
	list, _ := svc.ListItems(ctx, "bill", app.ItemFilter{})
	if list.Total != 0 {
		t.Fatalf("archived items are hidden by default")
	}
	_, err = svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: goalID, Item: fields(domain.CategoryProductGoal, "x")})
	requireErr(t, err, domain.ErrConflict)
}

func TestRegenerationOnlyCreatesARevisionWhenSourcesChange(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	before, _ := svc.MainContext(ctx, "bill")
	res, err := svc.RegenerateMainContext(ctx, "amara", "bill")
	if err != nil {
		t.Fatal(err)
	}
	if res.Changed || res.MainContext.Revision != before.Revision {
		t.Fatalf("nothing changed, so the revision must stay: %+v", res)
	}
	_, err = svc.RegenerateMainContext(ctx, "noah", "bill")
	requireErr(t, err, domain.ErrForbidden)
}

func TestExplorerFilters(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	approveNew(t, svc, "daniel", fields(domain.CategoryBusinessRule, "Payment states"))
	api := fields(domain.CategoryAPIContract, "Submit payment")
	api.Capability = "biller-management"
	api.Relations = []app.RelationFields{{Type: domain.RelationImplements, Target: "BR-001"}}
	approveNew(t, svc, "daniel", api)
	draft(t, svc, "amara", fields(domain.CategoryQAScenario, "Scenarios"))

	check := func(f app.ItemFilter, want ...string) {
		t.Helper()
		list, err := svc.ListItems(ctx, "bill", f)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, it := range list.Items {
			got[it.ID] = true
		}
		if len(got) != len(want) {
			t.Fatalf("filter %+v: got %v, want %v", f, got, want)
		}
		for _, w := range want {
			if !got[w] {
				t.Fatalf("filter %+v: missing %s in %v", f, w, got)
			}
		}
	}
	check(app.ItemFilter{}, "BR-001", "API-001", "QA-001")
	check(app.ItemFilter{Status: "approved"}, "BR-001", "API-001")
	check(app.ItemFilter{Capability: "biller-management"}, "API-001")
	check(app.ItemFilter{Category: "qa_scenario"}, "QA-001")
	check(app.ItemFilter{Role: "qa-engineer"}, "QA-001")
	check(app.ItemFilter{Relation: "implements"}, "BR-001", "API-001")
	check(app.ItemFilter{Relation: "none"}, "QA-001")
	check(app.ItemFilter{RelatedTo: "BR-001"}, "API-001")
	check(app.ItemFilter{Text: "submit"}, "API-001")
}

func TestDataPersistsAcrossServiceInstances(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SavePeople(ctx, []domain.Person{
		{ID: "maya", Name: "Maya", Kind: domain.ActorHuman},
		{ID: "marcus", Name: "Marcus", Kind: domain.ActorHuman},
		{ID: "daniel", Name: "Daniel", Kind: domain.ActorHuman},
		{ID: "amara", Name: "Amara", Kind: domain.ActorHuman},
		{ID: "lena", Name: "Lena", Kind: domain.ActorHuman},
	}); err != nil {
		t.Fatal(err)
	}
	first := app.NewService(st, app.WithClock(newClock().now))
	createBill(t, first)
	approveNew(t, first, "daniel", fields(domain.CategoryBusinessRule, "Payment states"))
	pending := submit(t, first, "daniel", draft(t, first, "daniel", fields(domain.CategoryAPIContract, "Submit payment")).ID)
	firstMC, _ := first.MainContext(ctx, "bill")

	reopened, err := store.Open(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	second := app.NewService(reopened, app.WithClock(newClock().now))
	if err := second.Check(ctx); err != nil {
		t.Fatal(err)
	}
	item, err := second.GetItem(ctx, "maya", "bill", "BR-001", "")
	if err != nil || !item.Official || item.Approved == nil {
		t.Fatalf("approved item lost: %v", err)
	}
	c, err := second.GetContribution(ctx, "marcus", "bill", pending.ID)
	if err != nil || c.Status != domain.StatusPendingReview || !c.Permissions.CanReview {
		t.Fatalf("pending contribution lost: %v %+v", err, c.ContributionSummary)
	}
	mc, _ := second.MainContext(ctx, "bill")
	if mc.Revision != firstMC.Revision || mc.Fingerprint != firstMC.Fingerprint {
		t.Fatalf("restarting must not create a new revision: r%d vs r%d", mc.Revision, firstMC.Revision)
	}
}
