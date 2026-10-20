package store_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"contexta/internal/domain"
	"contexta/internal/store"
)

func testDraft() domain.GeneratedDraft {
	t := time.Date(2026, 10, 17, 9, 0, 0, 0, time.UTC)
	d := domain.GeneratedDraft{
		ID: "MCD-001", ProductID: "bill", Kind: domain.DraftMainContext, Status: domain.DraftReady,
		CreatedAt: t, CreatedBy: "maya-chen",
		Inputs:   domain.DraftInputs{SourceFingerprint: "9f2c", SourceRevision: 3},
		Sources:  []domain.DraftSource{{ItemID: "API-001", Version: 2, ContentHash: "abc"}},
		Sections: []domain.SectionHash{{ID: domain.SummarySection, Hash: "h1"}, {ID: domain.SectionBackend, Hash: "h2"}},
		Findings: domain.DraftFindings{
			Conflicts:     []domain.FactConflict{{Key: "timeout", Claims: []domain.FactClaim{{ItemID: "API-001", Version: 2, Value: "3"}, {ItemID: "ARCH-001", Version: 1, Value: "5"}}}},
			Gaps:          []domain.Gap{{Kind: domain.GapMissingValidation, ItemID: "API-001", Message: "No QA."}},
			OpenQuestions: []domain.ContextNote{{ItemID: "API-001", ItemTitle: "Submit", OwnerID: "daniel", Text: "Retry?"}},
			StaleLinks:    []domain.Link{{From: "QA-001", To: "API-001", Type: domain.RelationValidates, PinnedVersion: 1, CurrentVersion: 2, Stale: true}},
		},
		Generation: domain.GenerationInfo{Provider: "gemini", Model: "gemini-2.5-flash", ModelVersion: "gemini-2.5-flash-001", PromptVersion: "main-context-v1",
			Usage: domain.Usage{Input: 1200, Output: 300, Thinking: 80}, DurationMs: 4200},
		Answer: domain.DraftAnswer{
			Summary:  []domain.Paragraph{{Text: "Bill pays bills.", Sources: []string{"API-001"}}},
			Sections: []domain.AnswerSection{{ID: domain.SectionBackend, Paragraphs: []domain.Paragraph{{Text: "Submit via API.", Sources: []string{"API-001"}}}}},
		},
		Warnings: []domain.DraftWarning{{Entry: "backend.1", Kind: domain.WarningUnsupportedNumber, Message: "States 30."}},
		Markdown: "# Bill: main context\n",
	}
	d.ContentHash = domain.MarkdownHash(d.Markdown)
	return d
}

func TestGeneratedDraftsRoundTrip(t *testing.T) {
	st, err := store.Open(t.TempDir(), seedDir)
	if err != nil {
		t.Fatal(err)
	}
	if drafts, err := st.GeneratedDrafts(ctx, "bill"); err != nil || len(drafts) != 0 {
		t.Fatalf("no generated/ directory until something is generated: %v %v", drafts, err)
	}
	if _, err := os.Stat(filepath.Join(st.Root(), "products", "bill", "generated")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("generated/ must not be created by reading")
	}

	d := testDraft()
	if err := st.SaveGeneratedDraft(ctx, d); err != nil {
		t.Fatal(err)
	}
	got, err := st.GeneratedDraft(ctx, "bill", "MCD-001")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, d) {
		t.Fatalf("round trip:\n got %+v\nwant %+v", got, d)
	}
	all, err := st.GeneratedDrafts(ctx, "bill")
	if err != nil || len(all) != 1 {
		t.Fatalf("list: %v %v", all, err)
	}

	approvedAt := d.CreatedAt.Add(time.Hour)
	d.Approvals = []domain.Approval{{PersonID: "maya-chen", As: domain.ApproverProductManager, At: d.CreatedAt}, {PersonID: "lucas", As: domain.ApproverSupervisor, At: approvedAt}}
	d.Status, d.ApprovedAt = domain.DraftApproved, &approvedAt
	if err := st.SaveGeneratedDraft(ctx, d); err != nil {
		t.Fatal(err)
	}
	d.Markdown += "changed"
	d.ContentHash = domain.MarkdownHash(d.Markdown)
	if err := st.SaveGeneratedDraft(ctx, d); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("an approved draft is never written again: %v", err)
	}
}

func TestGeneratedDraftFilesAreChecked(t *testing.T) {
	st, err := store.Open(t.TempDir(), seedDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.GeneratedDraft(ctx, "bill", "../../people"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("path-safe IDs: %v", err)
	}
	if _, err := st.GeneratedDraft(ctx, "bill", "MCD-404"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing draft: %v", err)
	}
	d := testDraft()
	if err := st.SaveGeneratedDraft(ctx, d); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(st.Root(), "products", "bill", "generated", "MCD-001.json")
	data, _ := os.ReadFile(path)
	// Changing the Markdown without its hash is reported.
	edited := []byte(strings.Replace(string(data), "# Bill: main context", "# Bill: edited", 1))
	if err := os.WriteFile(path, edited, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GeneratedDrafts(ctx, "bill"); err == nil {
		t.Fatal("a draft whose Markdown no longer matches its hash must not load")
	}
}

func testRoleDraft() domain.GeneratedDraft {
	t := time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)
	d := domain.GeneratedDraft{
		ID: "RID-001", ProductID: "bill", Kind: domain.DraftRoleInstructions, Role: "backend-developer", Status: domain.DraftGenerated,
		CreatedAt: t, CreatedBy: "contexta",
		Inputs: domain.DraftInputs{
			MainContext:           &domain.MainContextRef{Draft: "MCD-001", ContentHash: "5be1", SourceFingerprint: "9f2c", PromptVersion: "main-context-v1"},
			MainContextSections:   []domain.SectionHash{{ID: domain.SectionBackend, Hash: "77d0"}},
			RoleFingerprint:       "41ab",
			DependencyFingerprint: "c07e",
		},
		Sources: []domain.DraftSource{
			{ItemID: "API-001", Version: 2, ContentHash: "abc", Scope: "role"},
			{ItemID: "QA-001", Version: 1, ContentHash: "def", Scope: "dependency"},
		},
		Generation: domain.GenerationInfo{Provider: "fake", Model: "fake-echo", ModelVersion: "fake-echo-1", PromptVersion: "role-instructions-v1"},
		Answer: domain.DraftAnswer{Sections: []domain.AnswerSection{
			{ID: domain.RoleSectionScope, Paragraphs: []domain.Paragraph{{Text: "Build the API.", Sources: []string{"API-001"}}}},
		}},
		Markdown: "# Bill: Backend Developer instructions\n",
		Trigger:  &domain.RoleTrigger{MainContextDraft: "MCD-001", ApprovedBy: "lucas", StartedAt: t.Add(-time.Minute)},
	}
	d.ContentHash = domain.MarkdownHash(d.Markdown)
	return d
}

func TestRoleInstructionsRoundTripAndNeverChange(t *testing.T) {
	st, err := store.Open(t.TempDir(), seedDir)
	if err != nil {
		t.Fatal(err)
	}
	d := testRoleDraft()
	if err := st.SaveGeneratedDraft(ctx, d); err != nil {
		t.Fatal(err)
	}
	got, err := st.GeneratedDraft(ctx, "bill", "RID-001")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, d) {
		t.Fatalf("round trip:\n got %+v\nwant %+v", got, d)
	}
	d.Markdown += "changed"
	d.ContentHash = domain.MarkdownHash(d.Markdown)
	if err := st.SaveGeneratedDraft(ctx, d); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("generated role instructions are never written again: %v", err)
	}

	// Main-context drafts keep their stored shape.
	mc := testDraft()
	if err := st.SaveGeneratedDraft(ctx, mc); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(st.Root(), "products", "bill", "generated", "MCD-001.json"))
	if strings.Contains(string(data), "mainContext") || strings.Contains(string(data), "trigger") || !strings.Contains(string(data), `"sourceRevision": 3`) {
		t.Fatalf("main-context drafts carry no role-instruction fields:\n%s", data)
	}
}

func TestRoleBatchPersists(t *testing.T) {
	st, err := store.Open(t.TempDir(), seedDir)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := st.RoleBatch(ctx, "bill"); err != nil || b != nil {
		t.Fatalf("no batch before the first activation: %v %v", b, err)
	}
	at := time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)
	b := domain.RoleBatch{MainContextDraft: "MCD-001", StartedAt: at, StartedBy: "lucas", Roles: []domain.RoleBatchEntry{
		{Role: "engineering-manager", Status: domain.RoleBatchGenerated, Draft: "RID-001", At: &at},
		{Role: "backend-developer", Status: domain.RoleBatchFailed, Kind: "rate_limited", At: &at},
		{Role: "qa-engineer", Status: domain.RoleBatchPending},
	}}
	if err := st.SaveRoleBatch(ctx, "bill", b); err != nil {
		t.Fatal(err)
	}
	got, err := st.RoleBatch(ctx, "bill")
	if err != nil || got == nil || !reflect.DeepEqual(*got, b) {
		t.Fatalf("round trip:\n got %+v\nwant %+v (%v)", got, b, err)
	}
	if err := st.SaveRoleBatch(ctx, "bill", domain.RoleBatch{MainContextDraft: "nope"}); err == nil {
		t.Fatal("an invalid batch is refused")
	}
	path := filepath.Join(st.Root(), "products", "bill", "role-instructions.json")
	if err := os.WriteFile(path, []byte(`{"mainContextDraft": "MCD-001", "roles": [{"role": "qa-engineer", "status": "maybe"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := st.RoleBatch(ctx, "bill"); err == nil {
		t.Fatal("an invalid batch file must not load")
	}
}
