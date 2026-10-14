package app_test

import (
	"reflect"
	"strings"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

// addNoah makes Noah a member who works on both the backend and iOS.
func addNoah(t *testing.T, svc *app.Service) {
	t.Helper()
	if _, err := svc.SetMember(ctx, "maya", "bill", "noah", app.MemberInput{Roles: []string{"backend-developer", "ios-developer"}}); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewImportTurnsEachFileIntoADraft(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	addNoah(t, svc)

	preview, err := svc.PreviewImport(ctx, "noah", "bill", app.ImportPreviewInput{
		Platforms: []domain.Platform{domain.PlatformIOS},
		Files: []app.ImportFile{
			{Name: "submit.md", Content: "# Submitting on iOS\n\nThe app sends the payment with a 10 second timeout."},
			{Name: "rule.md", Content: "---\ntitle: Saved biller limit\ncategory: business_rule\ncapability: nope\nplatforms: []\nassumptions: [Customers rarely save more than 20]\n---\nAt most 50 billers."},
			{Name: "diagram.png", Content: "PNG"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Drafts) != 3 {
		t.Fatalf("one draft per file, got %d", len(preview.Drafts))
	}

	ios := preview.Drafts[0]
	if ios.Item.Title != "Submitting on iOS" || ios.Item.Summary != "The app sends the payment with a 10 second timeout." {
		t.Fatalf("title and summary from the text: %+v", ios.Item)
	}
	if !reflect.DeepEqual(ios.Item.Platforms, []domain.Platform{domain.PlatformIOS}) {
		t.Fatalf("files without platforms take the section's: %v", ios.Item.Platforms)
	}
	if ios.Item.Owner.PersonID != "noah" || ios.Item.Owner.RoleID != "ios-developer" {
		t.Fatalf("iOS context is owned in the iOS role: %+v", ios.Item.Owner)
	}
	if ios.Item.Category != "" || ios.Item.Epistemic != domain.EpistemicDecided || ios.Item.Lifecycle != domain.LifecycleActive {
		t.Fatalf("defaults: %+v", ios.Item)
	}

	rule := preview.Drafts[1]
	if rule.Item.Category != domain.CategoryBusinessRule || rule.Item.Capability != "" {
		t.Fatalf("unknown capabilities are cleared: %+v", rule.Item)
	}
	if len(rule.Item.Platforms) != 0 || rule.Item.Owner.RoleID != "backend-developer" {
		t.Fatalf("an empty platform list falls back to the section only when unset: %v, owner %+v", rule.Item.Platforms, rule.Item.Owner)
	}
	if rule.Item.Epistemic != domain.EpistemicAssumption {
		t.Fatalf("assumptions make the default state assumption: %s", rule.Item.Epistemic)
	}
	if !containsText(rule.Warnings, `Capability "nope" is not defined for Bill`) {
		t.Fatalf("warnings: %v", rule.Warnings)
	}

	if preview.Drafts[2].Error == "" || preview.Drafts[2].Item.Title != "" {
		t.Fatalf("unusable files are reported, not dropped: %+v", preview.Drafts[2])
	}

	list, _ := svc.ListContributions(ctx, "bill", app.ContributionFilter{})
	if len(list) != 0 {
		t.Fatalf("a preview saves nothing")
	}
}

func TestImportCreatesAllDraftsOrNone(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	rule := fields(domain.CategoryBusinessRule, "Saved biller limit")
	api := fields(domain.CategoryAPIContract, "List billers")
	api.Platforms = []domain.Platform{domain.PlatformIOS, domain.PlatformBackend, domain.PlatformIOS}
	missing := fields("", "No category")

	_, err := svc.Import(ctx, "daniel", "bill", app.ImportInput{Drafts: []app.ImportDraftInput{{FileName: "rule.md", Item: rule}, {Item: missing}}})
	requireField(t, err, "drafts[1].category")
	if list, _ := svc.ListContributions(ctx, "bill", app.ContributionFilter{}); len(list) != 0 {
		t.Fatalf("an invalid draft means nothing is created, got %d", len(list))
	}

	res, err := svc.Import(ctx, "daniel", "bill", app.ImportInput{Drafts: []app.ImportDraftInput{{FileName: "rule.md", Item: rule}, {FileName: "", Item: api}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Contributions) != 2 {
		t.Fatalf("expected two drafts, got %d", len(res.Contributions))
	}
	first, second := res.Contributions[0], res.Contributions[1]
	if first.ID != "CTR-001" || first.ItemID != "BR-001" || second.ID != "CTR-002" || second.ItemID != "API-001" {
		t.Fatalf("IDs are allocated in order: %s/%s, %s/%s", first.ID, first.ItemID, second.ID, second.ItemID)
	}
	if first.Status != domain.StatusDraft || first.Contributor.RoleID != "backend-developer" {
		t.Fatalf("imports create drafts: %+v", first)
	}
	if !reflect.DeepEqual(second.Platforms, []domain.Platform{domain.PlatformBackend, domain.PlatformIOS}) {
		t.Fatalf("platforms are normalized: %v", second.Platforms)
	}

	events, _ := svc.Activity(ctx, "bill", app.ActivityFilter{Group: "contributions"})
	var summaries []string
	for _, e := range events {
		summaries = append(summaries, e.Summary)
	}
	if !containsText(summaries, "Imported rule.md as a draft for new business rule BR-001") || !containsText(summaries, "Imported pasted text") {
		t.Fatalf("imports are recorded with their source: %v", summaries)
	}

	ios, _ := svc.ListItems(ctx, "bill", app.ItemFilter{Status: "draft", Platform: "ios"})
	shared, _ := svc.ListItems(ctx, "bill", app.ItemFilter{Status: "draft", Platform: "shared"})
	if ios.Total != 1 || ios.Items[0].ID != "API-001" || shared.Total != 1 || shared.Items[0].ID != "BR-001" {
		t.Fatalf("explorer platform filter: ios=%+v shared=%+v", ios.Items, shared.Items)
	}
}

func TestImportCanSubmitEveryDraftForReview(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	incomplete := fields(domain.CategoryAPIContract, "List billers")
	incomplete.Summary = ""
	_, err := svc.Import(ctx, "daniel", "bill", app.ImportInput{Submit: true, Drafts: []app.ImportDraftInput{{Item: incomplete}}})
	requireField(t, err, "drafts[0].summary")

	res, err := svc.Import(ctx, "daniel", "bill", app.ImportInput{Submit: true, Drafts: []app.ImportDraftInput{
		{Item: fields(domain.CategoryAPIContract, "List billers")},
		{Item: fields(domain.CategoryBusinessRule, "Saved biller limit")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	api, rule := res.Contributions[0], res.Contributions[1]
	if api.Status != domain.StatusPendingReview || api.Reviewer == nil || api.Reviewer.ID != "marcus" {
		t.Fatalf("technical context goes to the supervisor: %+v", api)
	}
	if rule.Reviewer == nil || rule.Reviewer.ID != "maya" {
		t.Fatalf("business context goes to the PM: %+v", rule.Reviewer)
	}
	if !containsKind(activityKinds(t, svc), domain.ActivityContributionSubmitted) {
		t.Fatalf("submissions are recorded")
	}
	mc, _ := svc.MainContext(ctx, "bill")
	if len(mc.Sources) != 0 {
		t.Fatalf("imported content is not official until approved")
	}
}

func TestImportRequiresMembershipAndLimits(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	_, err := svc.PreviewImport(ctx, "noah", "bill", app.ImportPreviewInput{Files: []app.ImportFile{{Name: "a.md", Content: "x"}}})
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.Import(ctx, "noah", "bill", app.ImportInput{Drafts: []app.ImportDraftInput{{Item: fields(domain.CategoryBusinessRule, "x")}}})
	requireErr(t, err, domain.ErrForbidden)

	_, err = svc.PreviewImport(ctx, "daniel", "bill", app.ImportPreviewInput{})
	requireField(t, err, "files")
	tooMany := make([]app.ImportFile, app.MaxImportFiles+1)
	_, err = svc.PreviewImport(ctx, "daniel", "bill", app.ImportPreviewInput{Files: tooMany})
	requireField(t, err, "files")
	_, err = svc.PreviewImport(ctx, "daniel", "bill", app.ImportPreviewInput{Files: []app.ImportFile{{Content: "x"}}, Platforms: []domain.Platform{"watch"}})
	requireField(t, err, "platforms[0]")
}

func containsText(values []string, part string) bool {
	for _, v := range values {
		if strings.Contains(v, part) {
			return true
		}
	}
	return false
}
