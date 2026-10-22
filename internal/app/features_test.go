package app_test

import (
	"strings"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

// startFeature creates the "Scheduled payments" product feature as Daniel.
func startFeature(t *testing.T, svc *app.Service) app.FeatureDetail {
	t.Helper()
	f, err := svc.CreateFeature(ctx, "daniel", "bill", app.FeatureInput{Name: "Scheduled payments", Description: "Pay a bill on a chosen date.", Kind: domain.FeatureProduct})
	if err != nil {
		t.Fatalf("create feature: %v", err)
	}
	return f
}

// inFeature drafts a contribution in a feature.
func inFeature(t *testing.T, svc *app.Service, actor, feature string, in app.ContributionInput) app.ContributionDetail {
	t.Helper()
	in.Feature = feature
	c, err := svc.CreateContribution(ctx, actor, "bill", in)
	if err != nil {
		t.Fatalf("draft in %s: %v", feature, err)
	}
	return c
}

func feature(t *testing.T, svc *app.Service, actor, id string) app.FeatureDetail {
	t.Helper()
	f, err := svc.GetFeature(ctx, actor, "bill", id)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func changeOf(t *testing.T, f app.FeatureDetail, itemID string) app.FeatureChangeView {
	t.Helper()
	for _, c := range f.Changes {
		if c.ItemID == itemID {
			return c
		}
	}
	t.Fatalf("%s is not a change of %s: %+v", itemID, f.ID, f.Changes)
	return app.FeatureChangeView{}
}

func TestCreatingFeatureBranches(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	f := startFeature(t, svc)
	if f.ID != "scheduled-payments" || f.Status != domain.FeatureOpen || f.Kind != domain.FeatureProduct || f.CreatedBy.ID != "daniel" || !f.Permissions.CanContribute {
		t.Fatalf("unexpected feature %+v", f.FeatureSummary)
	}
	if f.Context == nil || len(f.MergeBlockers) != 1 || !strings.Contains(f.MergeBlockers[0], "no approved changes") {
		t.Fatalf("a new feature has a context and nothing to merge: %+v", f.MergeBlockers)
	}

	_, err := svc.CreateFeature(ctx, "noah", "bill", app.FeatureInput{Name: "Wallet", Kind: domain.FeatureProduct})
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.CreateFeature(ctx, "amara", "bill", app.FeatureInput{Name: "scheduled PAYMENTS", Kind: domain.FeatureProduct})
	requireErr(t, err, domain.ErrConflict)
	_, err = svc.CreateFeature(ctx, "amara", "bill", app.FeatureInput{Name: " ", Kind: domain.FeatureProduct})
	requireField(t, err, "name")
	_, err = svc.CreateFeature(ctx, "amara", "bill", app.FeatureInput{Name: "Receipts"})
	requireField(t, err, "kind") // Contexta never guesses the kind
	_, err = svc.CreateFeature(ctx, "amara", "bill", app.FeatureInput{Name: "Receipts", Kind: "epic"})
	requireField(t, err, "kind")

	list, err := svc.ListFeatures(ctx, "amara", "bill")
	if err != nil || len(list) != 1 || list[0].ID != f.ID {
		t.Fatalf("list features: %v %+v", err, list)
	}
	if p := list[0].Permissions; !p.CanContribute || p.CanMerge || p.CanChangeKind {
		t.Fatalf("the list carries the acting person's permissions: %+v", p)
	}
	ov, _ := svc.Overview(ctx, "bill")
	if ov.Counts.OpenFeatures != 1 {
		t.Fatalf("open features are counted: %+v", ov.Counts)
	}
	if !containsKind(activityKinds(t, svc), domain.ActivityFeatureCreated) {
		t.Fatalf("creating a feature must be recorded")
	}
}

func TestFeatureBranchFromContributionToMain(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	approveNew(t, svc, "daniel", fields(domain.CategoryBusinessRule, "Payment states")) // BR-001 v1
	timeouts := fields(domain.CategoryIntegration, "Provider timeouts")
	timeouts.Facts = []app.FactView{{Key: "provider.timeout_seconds", Value: "5"}}
	approveNew(t, svc, "daniel", timeouts) // INT-001 v1
	f := startFeature(t, svc)
	mainBefore, _ := svc.MainContext(ctx, "bill")

	// A new API contract, only in the feature, implementing a main item.
	api := fields(domain.CategoryAPIContract, "Schedule a payment")
	api.Platforms = []domain.Platform{domain.PlatformBackend}
	api.Relations = []app.RelationFields{{Type: domain.RelationImplements, Target: "BR-001"}}
	created := inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Item: api})
	if created.Feature == nil || created.Feature.ID != f.ID || created.ItemID != "API-001" {
		t.Fatalf("the contribution targets the feature: %+v", created.ContributionSummary)
	}
	created = submitAndApprove(t, svc, created)
	if created.Status != domain.StatusAwaitingMerge || created.Permissions.CanMerge || created.Permissions.CanSendBack {
		t.Fatalf("approved feature work waits for the feature's merge, not its own: %+v", created.Permissions)
	}
	_, err := svc.MergeContribution(ctx, "marcus", "bill", created.ID)
	requireErr(t, err, domain.ErrConflict)
	_, err = svc.MergeAll(ctx, "marcus", "bill")
	requireErr(t, err, domain.ErrConflict) // nothing on main is waiting

	// Approved feature work is in the feature's view at once, not in main.
	main, _ := svc.ListItems(ctx, "bill", app.ItemFilter{Status: "all"})
	for _, it := range main.Items {
		if it.ID == "API-001" {
			t.Fatalf("feature work is not listed in main: %+v", it)
		}
	}
	view, err := svc.ListItems(ctx, "bill", app.ItemFilter{Status: "approved", Feature: f.ID})
	if err != nil {
		t.Fatal(err)
	}
	var seen bool
	for _, it := range view.Items {
		if it.ID == "API-001" {
			seen = it.Feature != nil && !it.Official && it.Version == 1
		}
	}
	if !seen || view.Total != 3 {
		t.Fatalf("the feature view is main plus API-001: %+v", view.Items)
	}

	// Links may target items that exist only in the feature, but not on main.
	qa := fields(domain.CategoryQAScenario, "Scheduled payment scenarios")
	qa.Relations = []app.RelationFields{{Type: domain.RelationValidates, Target: "API-001"}}
	_, err = svc.CreateContribution(ctx, "amara", "bill", app.ContributionInput{Item: qa})
	requireField(t, err, "relations[0].target")
	qaCtr := submitAndApprove(t, svc, inFeature(t, svc, "amara", f.ID, app.ContributionInput{Item: qa}))
	if qaCtr.Item.Relations[0].PinnedVersion != 1 {
		t.Fatalf("links are pinned to the feature's version: %+v", qaCtr.Item.Relations)
	}

	// A revision in the feature of a main item, and of an item the feature added.
	rev := timeouts
	rev.Owner = app.OwnerFields{PersonID: "daniel", RoleID: "backend-developer"}
	rev.Facts = []app.FactView{{Key: "provider.timeout_seconds", Value: "8"}}
	intRev := inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Kind: domain.KindUpdate, ItemID: "INT-001", Item: rev, Summary: "Raise to 8 s."})
	if intRev.BaseVersion != 1 || intRev.BaseItem == nil || intRev.BaseContribution != "" {
		t.Fatalf("a revision of a main item starts from main: %+v", intRev.ContributionSummary)
	}
	_, err = svc.CreateContribution(ctx, "maya", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: "INT-001", Item: rev, Summary: "x", Feature: f.ID})
	requireErr(t, err, domain.ErrConflict) // one revision in progress per item and feature
	mainRev, err := svc.CreateContribution(ctx, "maya", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: "INT-001", Item: rev, Summary: "On main."})
	if err != nil {
		t.Fatalf("main and features are revised independently: %v", err)
	}
	if _, err := svc.ArchiveContribution(ctx, "maya", "bill", mainRev.ID); err != nil {
		t.Fatal(err)
	}
	submitAndApprove(t, svc, intRev)

	apiRevFields := api
	apiRevFields.Owner = app.OwnerFields{PersonID: "daniel", RoleID: "backend-developer"}
	apiRevFields.Summary = "Schedule a payment up to 90 days ahead."
	apiRev := inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Kind: domain.KindUpdate, ItemID: "API-001", Item: apiRevFields, Summary: "Limit to 90 days."})
	if apiRev.BaseVersion != 0 || apiRev.BaseContribution != created.ID || apiRev.BaseItem == nil || apiRev.BaseItem.Title != "Schedule a payment" {
		t.Fatalf("a revision in the feature builds on the feature's latest change: %+v", apiRev.ContributionSummary)
	}
	if _, err := svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: "API-001", Item: apiRevFields, Summary: "x"}); err == nil {
		t.Fatalf("API-001 does not exist in main")
	}

	// Open work blocks the merge and is listed.
	d := feature(t, svc, "marcus", f.ID)
	if d.Permissions.CanMerge || len(d.MergeBlockers) != 1 || !strings.Contains(d.MergeBlockers[0], apiRev.ID) {
		t.Fatalf("the draft blocks the merge: %+v", d.MergeBlockers)
	}
	_, err = svc.MergeFeature(ctx, "marcus", "bill", f.ID)
	requireErr(t, err, domain.ErrConflict)
	submitAndApprove(t, svc, apiRev)

	d = feature(t, svc, "daniel", f.ID)
	if len(d.Changes) != 3 || len(d.MergeBlockers) != 0 || d.Permissions.CanMerge || d.Permissions.CanClose || d.ChangedItems != 3 {
		t.Fatalf("three changed items, ready for the supervisor: %+v %+v", d.Changes, d.MergeBlockers)
	}
	apiChange := changeOf(t, d, "API-001")
	if !apiChange.New || apiChange.Version != 1 || len(apiChange.ContributionIDs) != 2 || apiChange.ContributionID != apiRev.ID {
		t.Fatalf("API-001 has two approved changes: %+v", apiChange)
	}
	intChange := changeOf(t, d, "INT-001")
	if intChange.New || intChange.BaseVersion != 1 || intChange.Version != 2 || len(intChange.FactChanges) != 1 || intChange.FactChanges[0].After != "8" {
		t.Fatalf("INT-001 becomes v2 with the new timeout: %+v", intChange)
	}
	if d.Context == nil || len(d.Context.Sources) != 4 {
		t.Fatalf("the feature context is main plus the feature: %+v", d.Context)
	}
	if mc, _ := svc.MainContext(ctx, "bill"); mc.Revision != mainBefore.Revision || len(mc.Sources) != 2 {
		t.Fatalf("main is unchanged until the merge")
	}
	if len(d.Activity) == 0 || d.Activity[0].Feature == nil {
		t.Fatalf("feature activity is listed on the feature: %+v", d.Activity)
	}

	// It changed no product context, so the EM alone merges it.
	if len(d.Confirmations) != 1 || d.Confirmations[0].As != domain.ConfirmerEngineeringManager || d.Confirmations[0].Confirmed {
		t.Fatalf("only the EM's confirmation is needed: %+v", d.Confirmations)
	}
	_, err = svc.MergeFeature(ctx, "maya", "bill", f.ID)
	requireErr(t, err, domain.ErrForbidden)
	if m := feature(t, svc, "marcus", f.ID); !m.Permissions.CanMerge || !m.Permissions.MergesNow {
		t.Fatalf("the EM's confirmation merges it: %+v", m.Permissions)
	}
	merged, err := svc.MergeFeature(ctx, "marcus", "bill", f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Status != domain.FeatureMerged || merged.MergedBy == nil || merged.Context != nil || merged.Counts.Merged != 4 || merged.ChangedItems != 3 {
		t.Fatalf("unexpected merged feature: %+v", merged.FeatureSummary)
	}
	for id, version := range map[string]int{"API-001": 1, "INT-001": 2, "QA-001": 1} {
		it, err := svc.GetItem(ctx, "maya", "bill", id, "")
		if err != nil || !it.Official || it.Version != version {
			t.Fatalf("%s should be official v%d: %v %+v", id, version, err, it.ItemSummary)
		}
	}
	if it, _ := svc.GetItem(ctx, "maya", "bill", "API-001", ""); it.Summary != apiRevFields.Summary {
		t.Fatalf("the latest change of API-001 reaches main: %q", it.Summary)
	}
	after, _ := svc.MainContext(ctx, "bill")
	if after.Revision != mainBefore.Revision+1 || after.Trigger != "Feature Scheduled payments merged" || len(after.Sources) != 4 {
		t.Fatalf("one regeneration for the feature: r%d %q %v", after.Revision, after.Trigger, sourceIDs(after))
	}
	_, err = svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{Item: fields(domain.CategoryBusinessRule, "Late"), Feature: f.ID})
	requireErr(t, err, domain.ErrConflict)
	if !containsKind(activityKinds(t, svc), domain.ActivityFeatureMerged) {
		t.Fatalf("the merge must be recorded")
	}
}

func TestFeatureConflictsAreResolvedByRebasingInTheFeature(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	timeouts := fields(domain.CategoryIntegration, "Provider timeouts")
	approveNew(t, svc, "daniel", timeouts) // INT-001 v1
	f := startFeature(t, svc)
	rev := timeouts
	rev.Owner = app.OwnerFields{PersonID: "daniel", RoleID: "backend-developer"}
	rev.Summary = "Feature timeouts."
	submitAndApprove(t, svc, inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Kind: domain.KindUpdate, ItemID: "INT-001", Item: rev, Summary: "Feature."}))

	// Main moves on: INT-001 becomes v2.
	mainRev, err := svc.CreateContribution(ctx, "amara", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: "INT-001", Item: rev, Summary: "Main."})
	if err != nil {
		t.Fatal(err)
	}
	approveAndMerge(t, svc, submit(t, svc, "amara", mainRev.ID))

	d := feature(t, svc, "marcus", f.ID)
	c := changeOf(t, d, "INT-001")
	if d.Conflicts != 1 || !strings.Contains(c.Conflict, "changed in main to v2") || c.MainVersion != 2 || d.Permissions.CanMerge {
		t.Fatalf("the feature conflicts with main: %+v %+v", c, d.MergeBlockers)
	}
	_, err = svc.MergeFeature(ctx, "marcus", "bill", f.ID)
	requireErr(t, err, domain.ErrConflict)

	// Revise in the feature: it starts outdated, and rebasing resolves it.
	fix := inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Kind: domain.KindUpdate, ItemID: "INT-001", Item: rev, Summary: "Rebase."})
	if !fix.Outdated || fix.BaseVersion != 1 || fix.CurrentVersion != 2 {
		t.Fatalf("the revision starts from the feature's v1 base: %+v", fix.ContributionSummary)
	}
	_, err = svc.SubmitContribution(ctx, "daniel", "bill", fix.ID)
	requireErr(t, err, domain.ErrConflict)
	fix, err = svc.UpdateContribution(ctx, "daniel", "bill", fix.ID, app.ContributionInput{Item: rev, Summary: "Rebase onto v2.", Revision: fix.Revision, Rebase: true})
	if err != nil || fix.BaseVersion != 2 || fix.Outdated {
		t.Fatalf("rebase onto main's v2: %v %+v", err, fix.ContributionSummary)
	}
	submitAndApprove(t, svc, fix)

	if d = feature(t, svc, "marcus", f.ID); d.Conflicts != 0 || !d.Permissions.CanMerge {
		t.Fatalf("the conflict is resolved: %+v", d.MergeBlockers)
	}
	if _, err := svc.MergeFeature(ctx, "marcus", "bill", f.ID); err != nil {
		t.Fatal(err)
	}
	if it, _ := svc.GetItem(ctx, "maya", "bill", "INT-001", ""); it.Version != 3 {
		t.Fatalf("INT-001 becomes v3, got v%d", it.Version)
	}
}

func TestClosingAFeatureArchivesItsWork(t *testing.T) {
	svc, st := newService(t)
	createBill(t, svc)

	empty, err := svc.CreateFeature(ctx, "amara", "bill", app.FeatureInput{Name: "Dark mode", Kind: domain.FeatureProduct})
	if err != nil {
		t.Fatal(err)
	}
	if !empty.Permissions.CanClose {
		t.Fatalf("the creator can close an empty feature")
	}
	if closed, err := svc.CloseFeature(ctx, "amara", "bill", empty.ID); err != nil || closed.Status != domain.FeatureClosed {
		t.Fatalf("close empty feature: %v", err)
	}

	f := startFeature(t, svc)
	draftCtr := inFeature(t, svc, "amara", f.ID, app.ContributionInput{Item: fields(domain.CategoryQAScenario, "Scenarios")})
	approvedCtr := submitAndApprove(t, svc, inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Item: fields(domain.CategoryBusinessRule, "Schedule window")}))

	_, err = svc.CloseFeature(ctx, "daniel", "bill", f.ID)
	requireErr(t, err, domain.ErrForbidden) // the creator, but it has contributions
	_, err = svc.CloseFeature(ctx, "amara", "bill", f.ID)
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.CloseFeature(ctx, "marcus", "bill", f.ID)
	requireErr(t, err, domain.ErrForbidden) // the PM closes a product feature
	closed, err := svc.CloseFeature(ctx, "maya", "bill", f.ID)
	if err != nil || closed.Status != domain.FeatureClosed || closed.Counts.Archived != 2 || closed.ClosedBy.ID != "maya" {
		t.Fatalf("close by the Product Manager: %v %+v", err, closed.FeatureSummary)
	}
	for _, id := range []string{draftCtr.ID, approvedCtr.ID} {
		if c, _ := svc.GetContribution(ctx, "marcus", "bill", id); c.Status != domain.StatusArchived {
			t.Fatalf("%s should be archived, got %s", id, c.Status)
		}
	}
	if items, _ := st.Items(ctx, "bill"); len(items) != 0 {
		t.Fatalf("nothing reaches main: %+v", items)
	}
	_, err = svc.MergeFeature(ctx, "marcus", "bill", f.ID)
	requireErr(t, err, domain.ErrConflict)
	if !containsKind(activityKinds(t, svc), domain.ActivityFeatureClosed) {
		t.Fatalf("closing must be recorded")
	}

	// The persisted feature reloads.
	reloaded, err := st.Feature(ctx, "bill", f.ID)
	if err != nil || reloaded.Status != domain.FeatureClosed || reloaded.ClosedAt == nil {
		t.Fatalf("closed feature not persisted: %v %+v", err, reloaded)
	}
}

func TestImportingIntoAFeature(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	f := startFeature(t, svc)
	item := fields(domain.CategoryClientBehavior, "Schedule screen")
	item.Platforms = []domain.Platform{domain.PlatformIOS}
	res, err := svc.Import(ctx, "daniel", "bill", app.ImportInput{Feature: f.ID, Drafts: []app.ImportDraftInput{{FileName: "schedule.md", Item: item}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Contributions) != 1 || res.Contributions[0].Feature == nil || res.Contributions[0].Feature.ID != f.ID {
		t.Fatalf("imported drafts target the feature: %+v", res.Contributions)
	}
	list, _ := svc.ListContributions(ctx, "bill", app.ContributionFilter{Feature: "main"})
	if len(list) != 0 {
		t.Fatalf("feature work is not main work: %+v", list)
	}
	if d := feature(t, svc, "daniel", f.ID); len(d.Contributions) != 1 || len(d.Platforms) != 1 || d.Platforms[0] != domain.PlatformIOS {
		t.Fatalf("the feature lists the import and its platform: %+v", d.FeatureSummary)
	}
	_, err = svc.Import(ctx, "daniel", "bill", app.ImportInput{Feature: "missing", Drafts: []app.ImportDraftInput{{Item: item}}})
	requireErr(t, err, domain.ErrNotFound)
}
