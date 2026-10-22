package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"contexta/internal/domain"
	"contexta/internal/store"
)

var ctx = context.Background()

const seedDir = "../../seed"

func TestOpenSeedsAnEmptyDataDirectory(t *testing.T) {
	st, err := store.Open(t.TempDir(), seedDir)
	if err != nil {
		t.Fatal(err)
	}
	people, err := st.People(ctx)
	if err != nil || len(people) == 0 {
		t.Fatalf("seeded people expected, got %d (%v)", len(people), err)
	}
	products, err := st.Products(ctx)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, p := range products {
		names = append(names, p.ID)
	}
	if len(products) != 2 || products[0].ID != "bill" || products[1].ID != "contexta" {
		t.Fatalf("expected bill and contexta, got %v", names)
	}
}

func TestOpenNeverOverwritesExistingData(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(dir, seedDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SavePeople(ctx, []domain.Person{{ID: "solo", Name: "Solo", Kind: domain.ActorHuman}}); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Open(dir, seedDir)
	if err != nil {
		t.Fatal(err)
	}
	people, _ := reopened.People(ctx)
	if len(people) != 1 || people[0].ID != "solo" {
		t.Fatalf("re-opening must keep existing data, got %+v", people)
	}
}

func TestOpenWithoutSeedStartsEmpty(t *testing.T) {
	st, err := store.Open(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	people, err := st.People(ctx)
	if err != nil || len(people) != 0 {
		t.Fatalf("expected no people, got %v (%v)", people, err)
	}
	products, err := st.Products(ctx)
	if err != nil || len(products) != 0 {
		t.Fatalf("expected no products, got %v (%v)", products, err)
	}
}

func emptyStore(t *testing.T) (*store.FS, domain.Product) {
	t.Helper()
	st, err := store.Open(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	p := domain.Product{
		ID: "bill", Name: "Bill", Description: "Pay bills.",
		Brief:            domain.Brief{Problem: "Late fees.", TargetUsers: "Customers.", Goals: []string{"Pay on time"}},
		ProductManagerID: "pm", SupervisorID: "em", SupervisorTitle: "Engineering Manager",
		Roles:        domain.RoleTemplates(),
		Capabilities: []domain.Capability{{ID: "payments", Name: "Payments"}},
		Team: []domain.Membership{
			{PersonID: "pm", Roles: []string{domain.RoleProductManager}},
			{PersonID: "em", Roles: []string{domain.RoleEngineeringManager}},
		},
		CreatedAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), CreatedBy: "pm",
	}
	if err := st.SaveProduct(ctx, p); err != nil {
		t.Fatal(err)
	}
	return st, p
}

func approvedItem() domain.Item {
	at := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	return domain.Item{
		ID: "BR-001", Product: "bill", Capability: "payments", Category: domain.CategoryBusinessRule,
		Title: "Payment states", Summary: "Payments end paid or failed.", Body: "Body",
		Owner:     domain.Owner{PersonID: "pm", RoleID: domain.RoleProductManager},
		Epistemic: domain.EpistemicDecided, Lifecycle: domain.LifecycleActive, Version: 3,
		Provenance: domain.Provenance{Kind: domain.ActorHuman, Author: "pm"},
		Updated:    domain.ChangeRecord{At: at, By: "pm"},
		Approved:   &domain.ChangeRecord{At: at, By: "em"},
	}
}

func TestItemsPersistAsMarkdownFiles(t *testing.T) {
	st, _ := emptyStore(t)
	if err := st.SaveItem(ctx, approvedItem()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(st.Root(), "products", "bill", "items", "BR-001.md")); err != nil {
		t.Fatalf("item file missing: %v", err)
	}
	items, err := st.Items(ctx, "bill")
	if err != nil || len(items) != 1 || items[0].Version != 3 {
		t.Fatalf("unexpected items %+v (%v)", items, err)
	}
}

func TestItemFilesAreReadAsStored(t *testing.T) {
	st, _ := emptyStore(t)
	file := []byte("---\n# edited by hand\nid: BR-001\n---\n\nBody\n")
	path := filepath.Join(st.Root(), "products", "bill", "items", "BR-001.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, file, 0o644); err != nil {
		t.Fatal(err)
	}
	if data, err := st.ItemFile(ctx, "bill", "BR-001"); err != nil || string(data) != string(file) {
		t.Fatalf("the file is returned verbatim: %q %v", data, err)
	}
	for _, id := range []string{"BR-002", "../people", "br-001", ""} {
		if _, err := st.ItemFile(ctx, "bill", id); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("item %q: expected not found, got %v", id, err)
		}
	}
	if _, err := st.ItemFile(ctx, "../etc", "BR-001"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("product IDs are checked: %v", err)
	}
}

func TestInvalidProductIDsAreNotFound(t *testing.T) {
	st, _ := emptyStore(t)
	for _, id := range []string{"../etc", "Bill", "missing"} {
		if _, err := st.Product(ctx, id); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("product %q: expected not found, got %v", id, err)
		}
	}
}

func TestContributionsPersistWithReviews(t *testing.T) {
	st, _ := emptyStore(t)
	submitted := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	draft := approvedItem()
	draft.ID, draft.Version, draft.Approved = "BR-002", 0, nil
	c := domain.Contribution{
		ID: "CTR-001", ProductID: "bill", Kind: domain.KindCreate, ItemID: "BR-002",
		ContributorID: "pm", ContributorRole: domain.RoleProductManager,
		ReviewerID: "em", ReviewerReason: "routed", Status: domain.StatusChangesRequested,
		Item:     draft,
		Reviews:  []domain.Review{{ReviewerID: "em", Decision: domain.DecisionRequestChanges, Feedback: "Add examples.", At: submitted}},
		Revision: 3, CreatedAt: submitted, UpdatedAt: submitted, SubmittedAt: &submitted,
	}
	if err := st.SaveContribution(ctx, c); err != nil {
		t.Fatal(err)
	}
	got, err := st.Contribution(ctx, "bill", "CTR-001")
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.StatusChangesRequested || len(got.Reviews) != 1 || got.Reviews[0].Feedback != "Add examples." || got.Item.Title != draft.Title {
		t.Fatalf("contribution not persisted faithfully: %+v", got)
	}

	merged := time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC)
	c.Status, c.DecidedAt, c.DecidedBy, c.MergedAt, c.MergedBy = domain.StatusApproved, &submitted, "em", &merged, "em"
	if err := st.SaveContribution(ctx, c); err != nil {
		t.Fatal(err)
	}
	got, _ = st.Contribution(ctx, "bill", "CTR-001")
	if got.MergedBy != "em" || got.MergedAt == nil || !got.MergedAt.Equal(merged) || got.DecidedBy != "em" {
		t.Fatalf("merge details not persisted: %+v", got)
	}
	all, _ := st.Contributions(ctx, "bill")
	if len(all) != 1 {
		t.Fatalf("expected one contribution, got %d", len(all))
	}
	if _, err := st.Contribution(ctx, "bill", "CTR-404"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestEventsAreAppendedAndReadInOrder(t *testing.T) {
	st, _ := emptyStore(t)
	base := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	for i, kind := range []domain.ActivityKind{domain.ActivityContributionCreated, domain.ActivityContributionSubmitted, domain.ActivityReviewApproved} {
		e := domain.ActivityEvent{ID: string(kind), At: base.Add(time.Duration(i) * time.Minute), ActorID: "pm", Kind: kind, Summary: "s"}
		if err := st.AppendEvent(ctx, "bill", e); err != nil {
			t.Fatal(err)
		}
	}
	events, err := st.Events(ctx, "bill")
	if err != nil || len(events) != 3 || events[2].Kind != domain.ActivityReviewApproved {
		t.Fatalf("unexpected events %+v (%v)", events, err)
	}
}

func TestGenerationRecordPersists(t *testing.T) {
	st, _ := emptyStore(t)
	rec, err := st.GenerationRecord(ctx, "bill")
	if err != nil || rec != nil {
		t.Fatalf("no record expected before the first generation, got %+v (%v)", rec, err)
	}
	want := domain.GenerationRecord{
		Revision: 2, Fingerprint: "abc", GeneratedAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
		Trigger: "CTR-001 approved", Sources: []domain.SourceRef{{ItemID: "BR-001", Version: 3, ContentHash: "h"}},
	}
	if err := st.SaveGenerationRecord(ctx, "bill", want); err != nil {
		t.Fatal(err)
	}
	got, err := st.GenerationRecord(ctx, "bill")
	if err != nil || got == nil || got.Revision != 2 || got.Sources[0].Version != 3 || got.Trigger != want.Trigger {
		t.Fatalf("unexpected record %+v (%v)", got, err)
	}
}

func TestFeaturesPersistAsYAMLFiles(t *testing.T) {
	st, p := emptyStore(t)
	if list, err := st.Features(ctx, p.ID); err != nil || len(list) != 0 {
		t.Fatalf("a product starts without features: %v %v", list, err)
	}
	created := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	merged := created.Add(48 * time.Hour)
	f := domain.Feature{
		ID: "scheduled-payments", ProductID: p.ID, Name: "Scheduled payments", Description: "Pay on a chosen date.", Kind: domain.FeatureProduct,
		Status: domain.FeatureMerged, CreatedBy: "dev", CreatedAt: created, MergedBy: "em", MergedAt: &merged,
		Confirmations: []domain.MergeConfirmation{
			{PersonID: "pm", As: domain.ConfirmerProductManager, At: created.Add(time.Hour)},
			{PersonID: "em", As: domain.ConfirmerEngineeringManager, At: merged},
		},
	}
	if err := st.SaveFeature(ctx, f); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(st.Root(), "products", p.ID, "features", "scheduled-payments.yaml")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("features are stored as YAML files: %v", err)
	}
	got, err := st.Feature(ctx, p.ID, f.ID)
	if err != nil || got.Name != f.Name || got.Status != domain.FeatureMerged || got.MergedAt == nil || !got.MergedAt.Equal(merged) || got.ClosedAt != nil {
		t.Fatalf("feature not persisted faithfully: %v %+v", err, got)
	}
	if got.Kind != domain.FeatureProduct || len(got.Confirmations) != 2 || got.Confirmations[1].As != domain.ConfirmerEngineeringManager || !got.Confirmations[1].At.Equal(merged) {
		t.Fatalf("the kind and the merge confirmations are kept: %+v", got)
	}

	// A feature file written before kinds existed is a product feature.
	legacy := "id: dark-mode\nproduct: " + p.ID + "\nname: Dark mode\nstatus: open\ncreated_by: dev\ncreated_at: 2026-10-01T09:00:00Z\n"
	if err := os.WriteFile(filepath.Join(st.Root(), "products", p.ID, "features", "dark-mode.yaml"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	if old, err := st.Feature(ctx, p.ID, "dark-mode"); err != nil || old.Kind != domain.FeatureProduct || len(old.Confirmations) != 0 {
		t.Fatalf("a feature without a kind reads as a product feature: %v %+v", err, old)
	}
	if err := os.Remove(filepath.Join(st.Root(), "products", p.ID, "features", "dark-mode.yaml")); err != nil {
		t.Fatal(err)
	}
	if list, _ := st.Features(ctx, p.ID); len(list) != 1 {
		t.Fatalf("expected one feature, got %d", len(list))
	}
	for _, id := range []string{"missing", "../bill", "Not-A-Slug"} {
		if _, err := st.Feature(ctx, p.ID, id); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("feature %q: expected not found, got %v", id, err)
		}
	}
	bad := f
	bad.Name = ""
	if err := st.SaveFeature(ctx, bad); err == nil {
		t.Fatalf("invalid features are not saved")
	}

	draft := approvedItem()
	draft.ID, draft.Version, draft.Approved = "API-009", 0, nil
	c := domain.Contribution{
		ID: "CTR-009", ProductID: p.ID, Kind: domain.KindUpdate, ItemID: "API-009", Feature: f.ID, BaseContributionID: "CTR-008",
		ContributorID: "pm", ContributorRole: domain.RoleProductManager, Status: domain.StatusDraft, Item: draft, Revision: 1,
		CreatedAt: created, UpdatedAt: created,
	}
	if err := st.SaveContribution(ctx, c); err != nil {
		t.Fatal(err)
	}
	gotC, err := st.Contribution(ctx, p.ID, c.ID)
	if err != nil || gotC.Feature != f.ID || gotC.BaseContributionID != "CTR-008" {
		t.Fatalf("the contribution's feature is persisted: %v %+v", err, gotC)
	}
}

func TestProductGuideFilesAreKeptAsWritten(t *testing.T) {
	st, p := emptyStore(t)
	if data, err := st.ProductGuide(ctx, p.ID); err != nil || data != nil {
		t.Fatalf("a product without a guide file has none: %q %v", data, err)
	}
	file := []byte("# Our guide\ncategories: []\n")
	if err := st.SaveProductGuide(ctx, p.ID, file); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(st.Root(), "products", "bill", "guide.yaml")); err != nil || string(data) != string(file) {
		t.Fatalf("guide.yaml is written verbatim: %q %v", data, err)
	}
	if data, _ := st.ProductGuide(ctx, p.ID); string(data) != string(file) {
		t.Fatalf("read back: %q", data)
	}
	if _, err := st.ProductGuide(ctx, "../etc"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("product IDs are checked: %v", err)
	}
}

func TestContributionsPersistRelationProposals(t *testing.T) {
	st, _ := emptyStore(t)
	at := time.Date(2026, 10, 3, 9, 0, 0, 0, time.UTC)
	draft := approvedItem()
	draft.ID, draft.Version, draft.Approved = "BR-002", 0, nil
	proposals := []domain.RelationProposal{
		{Type: domain.RelationImplements, Target: "DEC-001", Sources: []domain.ProposalSource{domain.SourceDeclared, domain.SourceMentioned},
			Reasons: []string{"Declared in the file", "Mentions DEC-001 in the body"}, Status: domain.ProposalAccepted, DecidedBy: "em", DecidedAt: &at},
		{Type: domain.RelationDependsOn, Target: "GOAL-001", Sources: []domain.ProposalSource{domain.SourceMentioned}, Status: domain.ProposalProposed},
	}
	c := domain.Contribution{
		ID: "CTR-002", ProductID: "bill", Kind: domain.KindCreate, ItemID: "BR-002", ContributorID: "pm",
		Status: domain.StatusPendingReview, Item: draft, Revision: 2, CreatedAt: at, UpdatedAt: at, RelationProposals: proposals,
	}
	if err := st.SaveContribution(ctx, c); err != nil {
		t.Fatal(err)
	}
	got, err := st.Contribution(ctx, "bill", "CTR-002")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.RelationProposals) != 2 || got.RelationProposals[0].DecidedAt == nil || !got.RelationProposals[0].DecidedAt.Equal(at) ||
		got.RelationProposals[0].Sources[1] != domain.SourceMentioned || got.RelationProposals[1].Status != domain.ProposalProposed ||
		got.UndecidedRelations() != 1 {
		t.Fatalf("proposals are persisted faithfully: %+v", got.RelationProposals)
	}
}
