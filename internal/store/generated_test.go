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
		Revision: 1,
		Inputs: domain.DraftInputs{SourceFingerprint: "9f2c", SourceRevision: 3,
			SectionInputs: []domain.SectionHash{{ID: domain.SectionBackend, Hash: "i1"}}},
		Sources:  []domain.DraftSource{{ItemID: "API-001", Version: 2, ContentHash: "abc", Section: domain.SectionBackend}},
		Sections: []domain.SectionHash{{ID: domain.SummarySection, Hash: "h1"}, {ID: domain.SectionBackend, Hash: "h2"}},
		Findings: domain.DraftFindings{
			Conflicts:     []domain.FactConflict{{Key: "timeout", Claims: []domain.FactClaim{{ItemID: "API-001", Version: 2, Value: "3"}, {ItemID: "ARCH-001", Version: 1, Value: "5"}}}},
			Gaps:          []domain.Gap{{Kind: domain.GapMissingValidation, ItemID: "API-001", Message: "No QA."}},
			OpenQuestions: []domain.ContextNote{{ItemID: "API-001", ItemTitle: "Submit", OwnerID: "daniel", Text: "Retry?"}},
			StaleLinks:    []domain.Link{{From: "QA-001", To: "API-001", Type: domain.RelationValidates, PinnedVersion: 1, CurrentVersion: 2, Stale: true}},
		},
		Generation: domain.GenerationInfo{Provider: "gemini", Model: "gemini-2.5-flash", ModelVersion: "gemini-2.5-flash-001", PromptVersion: "main-context-v2",
			Usage: domain.Usage{Input: 1200, Output: 300, Thinking: 80}, DurationMs: 4200},
		Answer: domain.DraftAnswer{
			Summary:  []domain.Paragraph{{Text: "Bill pays bills.", Sources: []string{"API-001"}}},
			Sections: []domain.AnswerSection{{ID: domain.SectionBackend, Paragraphs: []domain.Paragraph{{Text: "Submit via API.", Sources: []string{"API-001"}}}}},
		},
		Warnings: []domain.DraftWarning{{Entry: "backend.1", Kind: domain.WarningUnsupportedNumber, Message: "States 30."}},
		Markdown: "# Bill: main context\n",
	}
	g := d.Generation
	d.Revisions = []domain.Revision{{Revision: 1, Kind: domain.RevisionGenerated, At: t, By: "maya-chen", BasedOn: "MCD-000",
		Sections: []domain.SectionID{domain.SummarySection, domain.SectionBackend}, Dropped: []domain.SectionID{domain.SectionQA}, Generation: &g}}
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

	// A fix: the next revision, with the entries it changed as they were
	// and an approval of the revision before.
	d.Approvals = []domain.Approval{{PersonID: "maya-chen", As: domain.ApproverProductManager, At: d.CreatedAt, Revision: 1}}
	fixGen := domain.GenerationInfo{Provider: "gemini", Model: "gemini-2.5-flash", ModelVersion: "gemini-2.5-flash-001", PromptVersion: "main-context-fix-v1"}
	d = d.NextRevision(domain.Revision{Kind: domain.RevisionFix, At: d.CreatedAt.Add(time.Minute), By: "marcus-lee", Generation: &fixGen, Entries: []domain.RevisionEntry{
		{Ref: "backend.1", Action: domain.EntryFix, Note: "Say which API.", Before: domain.Paragraph{Text: "Submit.", Sources: []string{"API-001"}}},
		{Ref: "backend.2", Action: domain.EntryRemove, Before: domain.Paragraph{Text: "Retry.", Sources: []string{"API-001"}}},
	}})
	if err := st.SaveGeneratedDraft(ctx, d); err != nil {
		t.Fatal(err)
	}
	if got, err := st.GeneratedDraft(ctx, "bill", "MCD-001"); err != nil || !reflect.DeepEqual(got, d) {
		t.Fatalf("revisions round trip:\n got %+v\nwant %+v (%v)", got, d, err)
	}

	approvedAt := d.CreatedAt.Add(time.Hour)
	d.Approvals = append(d.Approvals, domain.Approval{PersonID: "maya-chen", As: domain.ApproverProductManager, At: approvedAt, Revision: 2},
		domain.Approval{PersonID: "lucas", As: domain.ApproverSupervisor, At: approvedAt, Revision: 2})
	d.Status, d.ApprovedAt = domain.DraftApproved, &approvedAt
	if err := st.SaveGeneratedDraft(ctx, d); err != nil {
		t.Fatal(err)
	}
	if got, err := st.GeneratedDraft(ctx, "bill", "MCD-001"); err != nil || !reflect.DeepEqual(got, d) {
		t.Fatalf("approvals keep their revision:\n got %+v\nwant %+v (%v)", got, d, err)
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
		ID: "RID-001", ProductID: "bill", Kind: domain.DraftRoleInstructions, Role: "backend-developer", Status: domain.DraftReady,
		CreatedAt: t, CreatedBy: "daniel-okafor", Revision: 1,
		Inputs: domain.DraftInputs{
			MainContext:           &domain.MainContextRef{Draft: "MCD-001", ContentHash: "5be1", SourceFingerprint: "9f2c", PromptVersion: "main-context-v2"},
			MainContextSections:   []domain.SectionHash{{ID: domain.SectionBackend, Hash: "77d0"}},
			RoleFingerprint:       "41ab",
			ReadingFingerprint:    "9a9a",
			DependencyFingerprint: "c07e",
		},
		Sources: []domain.DraftSource{
			{ItemID: "API-001", Version: 2, ContentHash: "abc", Scope: "role"},
			{ItemID: "QA-001", Version: 1, ContentHash: "def", Scope: "dependency"},
		},
		Generation: domain.GenerationInfo{Provider: "fake", Model: "fake-echo", ModelVersion: "fake-echo-1", PromptVersion: "role-instructions-v3"},
		Answer: domain.DraftAnswer{Sections: []domain.AnswerSection{
			{ID: domain.RoleSectionScope, Paragraphs: []domain.Paragraph{{Text: "Build the API.", Sources: []string{"API-001"}}}},
		}},
		Markdown: "# Bill: Backend Developer instructions\n",
	}
	g := d.Generation
	d.Revisions = []domain.Revision{{Revision: 1, Kind: domain.RevisionGenerated, At: t, By: "daniel-okafor", Generation: &g}}
	d.ContentHash = domain.MarkdownHash(d.Markdown)
	return d
}

func TestRoleInstructionsRoundTripAndApprovedNeverChange(t *testing.T) {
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
	approvedAt := d.CreatedAt.Add(time.Hour)
	d.Status, d.ApprovedAt = domain.DraftApproved, &approvedAt
	d.Approvals = []domain.Approval{{PersonID: "marcus-lee", As: domain.ApproverSupervisor, At: approvedAt, Revision: 1}}
	if err := st.SaveGeneratedDraft(ctx, d); err != nil {
		t.Fatalf("a ready role draft is approved: %v", err)
	}
	d.Markdown += "changed"
	d.ContentHash = domain.MarkdownHash(d.Markdown)
	if err := st.SaveGeneratedDraft(ctx, d); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("approved role instructions are never written again: %v", err)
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

// TestFilesWrittenBeforeRevisionsStillLoad reads drafts as earlier versions
// wrote them: no revision, approvals without one, and role instructions
// stored as generated, with the trigger of their background batch. A batch
// file is ignored.
func TestFilesWrittenBeforeRevisionsStillLoad(t *testing.T) {
	st, err := store.Open(t.TempDir(), seedDir)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(st.Root(), "products", "bill", "generated")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	md := "# Bill\n"
	hash := domain.MarkdownHash(md)
	files := map[string]string{
		"MCD-001.json": `{"id": "MCD-001", "productId": "bill", "kind": "main_context", "status": "approved", "createdAt": "2026-10-17T09:00:00Z", "createdBy": "maya-chen",
			"inputs": {"sourceFingerprint": "9f2c", "sourceRevision": 3}, "sources": [], "sections": [], "contentHash": "` + hash + `",
			"generation": {"provider": "gemini", "model": "m", "modelVersion": "m-1", "promptVersion": "main-context-v1"},
			"answer": {"summary": [], "sections": []}, "warnings": [], "markdown": "# Bill\n",
			"approvals": [{"personId": "maya-chen", "as": "product_manager", "at": "2026-10-17T10:00:00Z"}, {"personId": "marcus-lee", "as": "supervisor", "at": "2026-10-17T11:00:00Z"}],
			"approvedAt": "2026-10-17T11:00:00Z"}`,
		"RID-001.json": `{"id": "RID-001", "productId": "bill", "kind": "role_instructions", "role": "backend-developer", "status": "generated",
			"createdAt": "2026-10-19T09:00:00Z", "createdBy": "contexta",
			"inputs": {"sourceFingerprint": "", "sourceRevision": 0, "mainContext": {"draft": "MCD-001", "contentHash": "5be1", "sourceFingerprint": "9f2c", "promptVersion": "main-context-v1"}},
			"sources": [], "sections": [], "contentHash": "` + hash + `", "generation": {"provider": "fake", "model": "fake-echo", "modelVersion": "fake-echo-1", "promptVersion": "role-instructions-v2"},
			"answer": {"summary": [], "sections": []}, "warnings": [], "markdown": "# Bill\n", "approvals": [],
			"trigger": {"mainContextDraft": "MCD-001", "approvedBy": "marcus-lee", "startedAt": "2026-10-19T08:59:00Z"}}`,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	batch := filepath.Join(st.Root(), "products", "bill", "role-instructions.json")
	if err := os.WriteFile(batch, []byte(`{"mainContextDraft": "MCD-001", "roles": [{"role": "qa-engineer", "status": "maybe"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	drafts, err := st.GeneratedDrafts(ctx, "bill")
	if err != nil || len(drafts) != 2 {
		t.Fatalf("both drafts load and the batch file is ignored: %v %v", drafts, err)
	}
	mc, rid := drafts[0], drafts[1]
	if mc.Revision != 1 || len(mc.Revisions) != 1 || mc.Revisions[0].Kind != domain.RevisionGenerated || mc.Revisions[0].By != "maya-chen" ||
		mc.Revisions[0].Generation == nil || mc.Revisions[0].Generation.PromptVersion != "main-context-v1" {
		t.Fatalf("a draft without revisions is revision 1, generated by its creator: %+v", mc.Revisions)
	}
	if len(mc.CurrentApprovals()) != 2 || mc.CurrentApprovals()[0].Revision != 1 {
		t.Fatalf("approvals recorded before revisions approve revision 1: %+v", mc.Approvals)
	}
	if rid.Status != domain.DraftReady || rid.Revision != 1 || rid.BuiltFrom() != "MCD-001" {
		t.Fatalf("role instructions stored as generated read as ready: %+v", rid)
	}
	if err := st.SaveGeneratedDraft(ctx, rid); err != nil {
		t.Fatalf("they can be approved and written again: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "RID-001.json"))
	if strings.Contains(string(data), "trigger") || !strings.Contains(string(data), `"status": "ready"`) || !strings.Contains(string(data), `"revision": 1`) {
		t.Fatalf("written again, they have the current shape:\n%s", data)
	}
}
