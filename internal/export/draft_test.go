package export_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"contexta/internal/domain"
	"contexta/internal/export"
)

func draftAnswer() domain.DraftAnswer {
	return domain.DraftAnswer{
		Summary: []domain.Paragraph{{Text: "Bill pays household bills.", Sources: []string{"API-001"}}},
		Sections: []domain.AnswerSection{{ID: domain.SectionBackend, Paragraphs: []domain.Paragraph{
			{Text: "Payments are submitted through API-001, which stores them as DB-001 describes.", Sources: []string{"API-001", "DB-001"}},
		}}},
	}
}

var generation = domain.GenerationInfo{Provider: "gemini", Model: "gemini-2.5-flash", ModelVersion: "gemini-2.5-flash-001", PromptVersion: "main-context-v1"}

func renderDraft() (string, *domain.Catalog, domain.MainContext) {
	c := backendOnly()
	mc := mainContext(c)
	md := export.MainContextDraft(export.MainContextDraftInput{Catalog: c, MainContext: mc, Answer: draftAnswer(), Generation: generation, People: people})
	return md, c, mc
}

func TestMainContextDraftMarksWhatTheRulesEngineWrote(t *testing.T) {
	md, c, _ := renderDraft()
	again, _, _ := renderDraft()
	if md != again {
		t.Fatal("rendering is deterministic")
	}
	api, _ := c.Item("API-001")
	for _, want := range []string{
		"# Bill: main context\n\n> **AI-written.** gemini / gemini-2.5-flash-001 wrote the paragraphs below from 3 approved, merged items (rules-engine revision 3) with the prompt main-context-v1.",
		"Parts marked **From the rules engine** were written by Contexta without AI.",
		"## In short\n\nBill pays household bills. [API-001 v2]\n\n",
		"## Backend\n\nPayments are submitted through API-001, which stores them as DB-001 describes. [API-001 v2, DB-001 v1]\n\n",
		"## From the rules engine\n\nContexta wrote this part from the same approved items, without AI.",
		"### Capabilities\n\n- **Payments**: ",
		"### Key facts\n\n",
		"- `provider.timeout_seconds` = 3 (API-001 v2 · conflict, see below)\n",
		"- `provider.timeout_seconds` = 5 (ARCH-001 v1 · conflict, see below)\n",
		"### Conflicts\n\nApproved items state different values. Contexta does not pick one; the owners must decide.",
		"### Open questions\n\n- API-001 (API-001 title): Retry on 504? Owner: Daniel Okafor.",
		"### Not covered yet\n\nNo approved context exists for these sections. Nothing about them is inferred.\n\n- Product purpose\n",
		"### Sources\n\n| Item | Title | Version | Content hash |\n|---|---|---|---|\n",
		"| API-001 | API-001 title | 2 | `" + api.ContentHash() + "` |",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("draft must contain %q\n%s", want, md)
		}
	}
	if strings.HasPrefix(md, "---") {
		t.Fatal("the stored Markdown has no frontmatter; exports add it")
	}

	rules := export.RulesEnginePart(md)
	if !strings.HasPrefix(rules, "Contexta wrote this part from the same approved items, without AI.") ||
		!strings.HasSuffix(md, rules) || strings.Contains(rules, "## In short") || strings.Contains(rules, "## Backend") {
		t.Fatalf("the rules-engine part starts below its heading and holds nothing the AI wrote:\n%s", rules)
	}
	if export.RulesEnginePart("## In short\n\nText. [API-001 v2]\n") != "" {
		t.Fatal("a document without the heading has no rules-engine part")
	}

	revised := export.MainContextDraft(export.MainContextDraftInput{Catalog: c, MainContext: mainContext(c), Answer: draftAnswer(), Generation: generation, People: people,
		Revision: 3, BasedOn: "MCD-002"})
	for _, want := range []string{
		"> **AI-written** from 3 approved, merged items (rules-engine revision 3). The latest paragraphs were written by gemini / gemini-2.5-flash-001 with the prompt main-context-v1. ",
		"Sections whose items didn't change are copied from MCD-002. ",
		"This is revision 3: paragraphs nobody asked to change are kept exactly as they were. ",
		"## Backend\n\nPayments are submitted through API-001, which stores them as DB-001 describes. [API-001 v2, DB-001 v1]\n\n",
	} {
		if !strings.Contains(revised, want) {
			t.Errorf("a later revision must contain %q\n%s", want, revised)
		}
	}
	if export.RulesEnginePart(revised) != rules {
		t.Fatal("the rules-engine part doesn't depend on the revision")
	}
}

func approvedDraft(md string) domain.GeneratedDraft {
	approvedAt := time.Date(2026, 10, 21, 9, 30, 0, 0, time.UTC)
	d := domain.GeneratedDraft{
		ID: "MCD-004", ProductID: "bill", Kind: domain.DraftMainContext, Status: domain.DraftApproved, Revision: 2,
		Inputs:     domain.DraftInputs{SourceFingerprint: "9f2c", SourceRevision: 3},
		Sources:    []domain.DraftSource{{ItemID: "API-001", Version: 2, ContentHash: "aa"}, {ItemID: "DB-001", Version: 1, ContentHash: "bb"}},
		Sections:   []domain.SectionHash{{ID: domain.SummarySection, Hash: "77d0"}, {ID: domain.SectionBackend, Hash: "0a3f"}},
		Generation: generation,
		Markdown:   md,
		Approvals: []domain.Approval{
			{PersonID: "old-pm", As: domain.ApproverProductManager, At: approvedAt.Add(-2 * time.Hour), Revision: 1},
			{PersonID: "em", As: domain.ApproverSupervisor, At: approvedAt.Add(-time.Hour), Revision: 2},
			{PersonID: "pm", As: domain.ApproverProductManager, At: approvedAt, Revision: 2},
		},
		ApprovedAt: &approvedAt,
	}
	d.ContentHash = domain.MarkdownHash(md)
	return d
}

func TestApprovedMainContextIsExportedExactlyAsApproved(t *testing.T) {
	md, _, _ := renderDraft()
	d := approvedDraft(md)
	data, err := export.ApprovedMainContext(export.DocumentInput{
		Product: product(), Draft: d, ActiveID: "MCD-004", Freshness: domain.Freshness{Current: true}, ExportedAt: exportedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	header := "---\ncontexta: main-context\nformat: 2\nproduct: bill\nsource: ai-approved\ndraft: MCD-004\nrevision: 2\nactive: true\nfreshness: current\noutdated_reasons: []\n" +
		"approved_by: [em (supervisor), pm (Product Manager)]\napproved_at: 2026-10-21T09:30:00Z\nidentity: simulated\nsource_revision: 3\nsource_fingerprint: 9f2c\n" +
		"content_hash: " + d.ContentHash + "\nsections: [{id: summary, hash: 77d0}, {id: backend, hash: 0a3f}]\nsources: [API-001@2, DB-001@1]\n" +
		"written_by: gemini / gemini-2.5-flash-001 / main-context-v1\nexported_at: 2026-10-22T08:00:00Z\n---\n\n"
	if string(data) != header+md {
		t.Fatalf("export:\n%s", data)
	}

	outdated, _ := export.ApprovedMainContext(export.DocumentInput{
		Product: product(), Draft: d, ActiveID: "MCD-004", Freshness: domain.Freshness{Reasons: []string{"DB-001 v1 → v2", "API-007 added"}}, ExportedAt: exportedAt,
	})
	fm := frontmatter(t, outdated)
	if fm["freshness"] != "outdated" || len(fm["outdated_reasons"].([]any)) != 2 {
		t.Fatalf("outdated: %v", fm)
	}
	if !strings.Contains(string(outdated), "---\n\n> **Outdated.** Approved context changed after this version was generated: DB-001 v1 → v2; API-007 added. Ask for a current version before relying on it.\n\n"+md) {
		t.Fatalf("a warning line is added above the approved Markdown:\n%s", outdated)
	}

	superseded, _ := export.ApprovedMainContext(export.DocumentInput{
		Product: product(), Draft: d, ActiveID: "MCD-006", Freshness: domain.Freshness{Current: true}, ExportedAt: exportedAt,
	})
	if fm := frontmatter(t, superseded); fm["active"] != false {
		t.Fatalf("an earlier version is not active: %v", fm)
	}
	if !strings.Contains(string(superseded), "> **Superseded.** This is MCD-004, approved 2026-10-21. The active version is MCD-006") {
		t.Fatalf("superseded warning:\n%s", superseded)
	}

	ready := d
	ready.Status, ready.ApprovedAt = domain.DraftReady, nil
	if _, err := export.ApprovedMainContext(export.DocumentInput{Product: product(), Draft: ready, ActiveID: "MCD-004"}); err == nil {
		t.Fatal("only approved versions are exported")
	}
}

func frontmatter(t *testing.T, data []byte) map[string]any {
	t.Helper()
	parts := strings.SplitN(string(data), "---\n", 3)
	var fm map[string]any
	if len(parts) != 3 || yaml.Unmarshal([]byte(parts[1]), &fm) != nil {
		t.Fatalf("no frontmatter in %s", data)
	}
	return fm
}

func TestManifestListsTheActiveVersionAndTheOpenDraft(t *testing.T) {
	md, c, mc := renderDraft()
	active := approvedDraft(md)
	open := domain.GeneratedDraft{ID: "MCD-005", Kind: domain.DraftMainContext, Status: domain.DraftReady, Revision: 2,
		Approvals: []domain.Approval{{PersonID: "em", As: domain.ApproverSupervisor, At: exportedAt, Revision: 1}, {PersonID: "pm", As: domain.ApproverProductManager, At: exportedAt, Revision: 2}}}
	data, err := export.BuildManifest(export.ManifestInput{
		Catalog: c, MainContext: mc, ExportedAt: exportedAt,
		MainDoc: export.DocumentState{
			Active: &active, ActiveFreshness: domain.Freshness{Reasons: []string{"API-007 added"}},
			OpenDraft: &open, OpenLabel: domain.LabelDraftOutdated,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var m export.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	doc := m.Documents[0]
	if doc.Status != "active" || doc.Source != "ai-approved" || *doc.Active != "MCD-004" || doc.Freshness != "outdated" ||
		doc.OutdatedReasons[0] != "API-007 added" || doc.ContentHash != active.ContentHash || len(doc.Sections) != 2 ||
		doc.SourceFingerprint != "9f2c" || doc.WrittenBy != "gemini / gemini-2.5-flash-001 / main-context-v1" || doc.Revision != 2 || doc.SourceRevision != 3 {
		t.Fatalf("the active version: %+v", doc)
	}
	if by, ok := doc.ApprovedBy.([]any); !ok || len(by) != 2 || by[0] != "em (supervisor)" {
		t.Fatalf("the approvals of the approved revision only: %#v", doc.ApprovedBy)
	}
	od := doc.OpenDraft
	if od == nil || od.ID != "MCD-005" || od.Revision != 2 || od.Label != domain.LabelDraftOutdated || len(od.Approvals) != 1 || od.Approvals[0].As != "Product Manager" ||
		len(od.Missing) != 1 || od.Missing[0] != "supervisor" {
		t.Fatalf("the open draft with its current revision's approvals and who is missing: %+v", od)
	}
	if m.Format != 2 {
		t.Fatal("format 2")
	}
	if m.Identity != "simulated" {
		t.Fatal("identity: simulated")
	}
}
