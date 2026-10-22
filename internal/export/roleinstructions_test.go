package export_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"contexta/internal/domain"
	"contexta/internal/export"
)

var roleGeneration = domain.GenerationInfo{Provider: "gemini", Model: "gemini-2.5-flash", ModelVersion: "gemini-2.5-flash-001", PromptVersion: "role-instructions-v3"}

func activeMainContext() domain.GeneratedDraft {
	at := exportedAt.Add(-time.Hour)
	return domain.GeneratedDraft{
		ID: "MCD-004", Kind: domain.DraftMainContext, Status: domain.DraftApproved, ApprovedAt: &at, ContentHash: "5be1",
		Inputs:     domain.DraftInputs{SourceFingerprint: "9f2c"},
		Generation: generation,
	}
}

func roleAnswer() domain.DraftAnswer {
	a := domain.DraftAnswer{}
	for _, s := range domain.RoleInstructionSections {
		sec := domain.AnswerSection{ID: s.ID, Paragraphs: []domain.Paragraph{}}
		switch s.ID {
		case domain.RoleSectionScope:
			sec.Paragraphs = []domain.Paragraph{{Text: "Build the payments API.", Sources: []string{"API-001"}}}
		case domain.RoleSectionDependencies:
			sec.Paragraphs = []domain.Paragraph{{Text: "Ask before relying on the provider timeout: ARCH-001 and API-001 disagree.", Sources: []string{"ARCH-001", "API-001"}}}
		}
		a.Sections = append(a.Sections, sec)
	}
	return a
}

// renderRole renders the backend developer's instructions for the
// backend-only product: R is API-001 and DB-001, D is ARCH-001, which
// disagrees with API-001 on a timeout.
func renderRole(t *testing.T) (string, domain.RoleScope, []domain.DraftSource) {
	return renderRoleRevision(t, 1)
}

func renderRoleRevision(t *testing.T, revision int) (string, domain.RoleScope, []domain.DraftSource) {
	t.Helper()
	c := backendOnly()
	sc := roleScope(t, c, "backend-developer")
	var sources []domain.DraftSource
	for _, it := range sc.Context {
		sources = append(sources, domain.DraftSource{ItemID: it.ID, Version: it.Version, ContentHash: it.ContentHash(), Scope: "role"})
	}
	for _, d := range sc.Dependencies {
		sources = append(sources, domain.DraftSource{ItemID: d.Item.ID, Version: d.Item.Version, ContentHash: d.Item.ContentHash(), Scope: "dependency"})
	}
	md := export.RoleInstructionsDraft(export.RoleInstructionsDraftInput{
		Catalog: c, Scope: sc, MainContext: activeMainContext(),
		Sections: []domain.SectionHash{{ID: domain.SectionBackend, Hash: "77d0"}},
		Sources:  sources, Answer: roleAnswer(), Generation: roleGeneration, People: people,
		Approver: "Engineering Manager", Revision: revision,
	})
	return md, sc, sources
}

func TestRoleInstructionsMarkdown(t *testing.T) {
	md, sc, _ := renderRole(t)
	again, _, _ := renderRole(t)
	if md != again {
		t.Fatal("rendering is deterministic")
	}
	if fmt.Sprint(contextIDsOf(sc)) != "[API-001 DB-001]" || len(sc.Dependencies) != 1 || sc.Dependencies[0].Item.ID != "ARCH-001" {
		t.Fatalf("fixture: R %v, D %+v", contextIDsOf(sc), sc.Dependencies)
	}
	c := backendOnly()
	api, _ := c.Item("API-001")
	arch, _ := c.Item("ARCH-001")
	requireContains(t, md,
		"# Bill: Backend Developer instructions\n\n",
		"> **AI-written from the approved main context MCD-004; approved by the Engineering Manager before it is exported.** gemini / gemini-2.5-flash-001 wrote the entries below with the prompt role-instructions-v3, from 3 approved, merged items selected for this role. Each entry ends with the items it comes from. ",
		"The frontmatter says who approved these instructions and whether they are current.",
		"## Role and scope\n\n- Build the payments API. [API-001 v2]\n\n",
		"## Requirements and decisions\n\nNothing in the approved context for this role.\n\n",
		"## Dependencies and contracts\n\n- Ask before relying on the provider timeout: ARCH-001 and API-001 disagree. [ARCH-001 v1, API-001 v2]\n\n",
		"## Tests and acceptance criteria\n\n",
		"## From the rules engine\n\nContexta wrote this part from the same approved items, without AI.",
		"### Conflicts, assumptions and open questions\n\n#### Conflicts\n\n",
		"- `provider.timeout_seconds`: ",
		"#### Open questions\n\n- API-001 (API-001 title): Retry on 504? Owner: Daniel Okafor.",
		"### When information is missing, ambiguous or contradictory\n\n"+export.MissingInformationRule+"\n\n",
		"### Sources\n\nBuilt from the main context MCD-004 (content hash `5be1`). Sections used: Backend `77d0`.\n\n",
		"| Item | Title | Version | Content hash | Owner | Scope |\n",
		"| API-001 | API-001 title | 2 | `"+api.ContentHash()+"` | Daniel Okafor (Backend Developer) | role |",
		"| ARCH-001 | ARCH-001 title | 1 | `"+arch.ContentHash()+"` | Lucas Meyer (Engineering Manager) | dependency |",
	)
	requireNotContains(t, md, "not reviewed", "automatically", "This is revision")
	revised, _, _ := renderRoleRevision(t, 2)
	requireContains(t, revised, "This is revision 2: entries nobody asked to change are kept exactly as they were. ",
		"## Role and scope\n\n- Build the payments API. [API-001 v2]\n\n")
	if part := export.RulesEnginePart(md); !strings.HasPrefix(part, "Contexta wrote this part") || !strings.HasSuffix(md, part) {
		t.Fatalf("the rules engine's part can be shown on its own: %q", part)
	}
	if strings.HasPrefix(md, "---") {
		t.Fatal("the stored Markdown has no frontmatter; exports add it")
	}
}

func contextIDsOf(sc domain.RoleScope) []string {
	ids := make([]string, len(sc.Context))
	for i, it := range sc.Context {
		ids[i] = it.ID
	}
	return ids
}

// approvedRole is the backend developer's instructions, built from
// MCD-004 and approved by the Engineering Manager at revision 2.
func approvedRole(t *testing.T) domain.GeneratedDraft {
	t.Helper()
	md, sc, sources := renderRoleRevision(t, 2)
	approvedAt := exportedAt.Add(-30 * time.Minute)
	d := domain.GeneratedDraft{
		ID: "RID-002", ProductID: "bill", Kind: domain.DraftRoleInstructions, Role: "backend-developer", Status: domain.DraftApproved, Revision: 2,
		Inputs: domain.DraftInputs{
			MainContext:         &domain.MainContextRef{Draft: "MCD-004", ContentHash: "5be1", SourceFingerprint: "9f2c", PromptVersion: "main-context-v2"},
			MainContextSections: []domain.SectionHash{{ID: domain.SectionBackend, Hash: "77d0"}},
			RoleFingerprint:     sc.RoleFingerprint, DependencyFingerprint: sc.DependencyFingerprint,
		},
		Sources: sources, Generation: roleGeneration, Answer: roleAnswer(), Markdown: md,
		Approvals: []domain.Approval{
			{PersonID: "pm", As: domain.ApproverProductManager, At: approvedAt.Add(-time.Hour), Revision: 1},
			{PersonID: "em", As: domain.ApproverSupervisor, At: approvedAt, Revision: 2},
		},
		ApprovedAt: &approvedAt,
	}
	d.ContentHash = domain.MarkdownHash(md)
	return d
}

func TestApprovedRoleInstructionsExport(t *testing.T) {
	d := approvedRole(t)
	data, err := export.ApprovedRoleInstructions(export.RoleDocumentInput{
		Product: product(), Draft: d, Freshness: domain.Freshness{Current: true}, MainContextFreshness: domain.Freshness{Current: true}, ExportedAt: exportedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	fm, body := split(t, data)
	for key, want := range map[string]any{
		"contexta": "role-instructions", "format": 2, "product": "bill", "role": "backend-developer", "source": "ai-approved",
		"draft": "RID-002", "revision": 2, "generated_from": "MCD-004", "freshness": "current", "main_context_freshness": "current",
		"identity": "simulated", "content_hash": d.ContentHash, "written_by": "gemini / gemini-2.5-flash-001 / role-instructions-v3",
	} {
		requireValue(t, fm, key, want)
	}
	by, ok := fm["approved_by"].(map[string]any)
	if !ok || by["person"] != "em" || by["as"] != "engineering_manager" || !strings.HasPrefix(fmt.Sprint(by["at"]), "2026-10-22") || !strings.Contains(fmt.Sprint(by["at"]), "07:30:00") {
		t.Fatalf("approved_by names the approval of the current revision: %#v", fm["approved_by"])
	}
	if mc := fm["main_context"].(map[string]any); mc["draft"] != "MCD-004" || mc["content_hash"] != "5be1" || mc["source_fingerprint"] != "9f2c" {
		t.Fatalf("main_context: %v", mc)
	}
	if s := fm["main_context_sections"].([]any); len(s) != 1 || s[0].(map[string]any)["id"] != "backend" || s[0].(map[string]any)["hash"] != "77d0" {
		t.Fatalf("main_context_sections: %v", s)
	}
	rc := fm["role_context"].(map[string]any)
	deps := fm["dependencies"].(map[string]any)
	if fmt.Sprint(rc["items"]) != "[API-001@2 DB-001@1]" || fmt.Sprint(deps["items"]) != "[ARCH-001@1]" || rc["fingerprint"] != d.Inputs.RoleFingerprint {
		t.Fatalf("what they were built from: %v %v", rc, deps)
	}
	for _, absent := range []string{"active", "reviewed", "main_context_outdated_reasons", "source_revision"} {
		if _, ok := fm[absent]; ok {
			t.Errorf("role instructions have no %s", absent)
		}
	}
	if len(fm["outdated_reasons"].([]any)) != 0 || body != d.Markdown {
		t.Fatalf("current: no warning, the Markdown exactly as approved:\n%s", body)
	}

	data, _ = export.ApprovedRoleInstructions(export.RoleDocumentInput{
		Product: product(), Draft: d, Freshness: domain.Freshness{Current: true},
		MainContextFreshness: domain.Freshness{Reasons: []string{"API-007 added"}}, ExportedAt: exportedAt,
	})
	fm, body = split(t, data)
	requireValue(t, fm, "freshness", "current")
	requireValue(t, fm, "main_context_freshness", "outdated")
	if r := fm["main_context_outdated_reasons"].([]any); len(r) != 1 || r[0] != "API-007 added" {
		t.Fatalf("the main context's reasons: %v", r)
	}
	if !strings.HasPrefix(body, "> **The main context is outdated.** Approved context changed after MCD-004 was generated: API-007 added. These instructions follow MCD-004;") ||
		!strings.HasSuffix(body, d.Markdown) {
		t.Fatalf("a warning line, then the Markdown as approved:\n%s", body)
	}

	data, _ = export.ApprovedRoleInstructions(export.RoleDocumentInput{
		Product: product(), Draft: d, Freshness: domain.Freshness{Reasons: []string{"Built from MCD-004; MCD-005 is now the active main context"}},
		MainContextFreshness: domain.Freshness{Reasons: []string{"API-007 added"}}, ExportedAt: exportedAt,
	})
	fm, body = split(t, data)
	requireValue(t, fm, "freshness", "outdated")
	if !strings.HasPrefix(body, "> **Outdated.** Built from MCD-004; MCD-005 is now the active main context. These instructions follow an earlier main context") ||
		strings.Contains(body, "The main context is outdated") {
		t.Fatalf("an earlier version names the main context it was built from:\n%s", body)
	}

	waiting := d
	waiting.Status, waiting.ApprovedAt = domain.DraftReady, nil
	waiting.Approvals = waiting.Approvals[:1]
	if _, err := export.ApprovedRoleInstructions(export.RoleDocumentInput{Product: product(), Draft: waiting}); err == nil {
		t.Fatal("only approved role instructions are exported")
	}
}

func TestRulesEngineRoleViewSaysWhy(t *testing.T) {
	c := backendOnly()
	data, err := export.Role(export.RoleInput{
		Catalog: c, MainContext: mainContext(c), Scope: roleScope(t, c, "backend-developer"), People: people,
		Reason: "No main context has been approved yet.", ExportedAt: exportedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	fm, body := split(t, data)
	requireValue(t, fm, "source", "rules-engine")
	requireContains(t, body, export.RulesEngineTitle, "\n\nWhy you get this view: No main context has been approved yet.\n\n")
}

func TestManifestDescribesRoleInstructions(t *testing.T) {
	c := backendOnly()
	mc := mainContext(c)
	cur := approvedRole(t)
	waiting := cur
	waiting.ID, waiting.Role, waiting.Status, waiting.ApprovedAt, waiting.Approvals = "RID-003", domain.RoleEngineeringManager, domain.DraftReady, nil, nil
	active := activeMainContext()
	outdated := domain.Freshness{Reasons: []string{"API-007 added"}}
	var scopes []domain.RoleScope
	var docs []export.RoleDocState
	for _, r := range c.Product().Roles {
		sc := domain.ScopeRole(c, mc, baseGuide(), r)
		scopes = append(scopes, sc)
		st := export.RoleDocState{MainContextFreshness: &outdated}
		switch {
		case r.ID == "backend-developer":
			st.State = domain.RoleState{Status: domain.RoleApprovedCurrent, Draft: &cur, Approved: &cur, Latest: &cur}
			st.Freshness = domain.Freshness{Current: true}
		case r.ID == domain.RoleEngineeringManager:
			st.State = domain.RoleState{Status: domain.RoleWaitingForApproval, Draft: &waiting, Latest: &waiting}
		case len(sc.Context) == 0:
			st.State = domain.RoleState{Status: domain.RoleNoContext}
		default:
			st.State = domain.RoleState{Status: domain.RoleNewMainContext}
		}
		docs = append(docs, st)
	}
	data, err := export.BuildManifest(export.ManifestInput{
		Catalog: c, MainContext: mc, MainDoc: export.DocumentState{Active: &active, ActiveFreshness: outdated},
		Roles: scopes, RoleDocs: docs, ExportedAt: exportedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	var m export.Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	byRole := map[string]export.Document{}
	for _, d := range m.Documents[1:] {
		byRole[d.Role] = d
	}
	be := byRole["backend-developer"]
	by, _ := be.ApprovedBy.(map[string]any)
	if be.Status != "approved_current" || be.Source != "ai-approved" || be.Active == nil || *be.Active != "RID-002" || be.Revision != 2 ||
		by["person"] != "em" || by["as"] != "engineering_manager" || be.ApprovedAt == nil || be.OpenDraft != nil ||
		be.GeneratedFrom != "MCD-004" || be.Freshness != "current" || be.MainContextFreshness != "outdated" || be.MainContextOutdatedReasons[0] != "API-007 added" ||
		be.MainContext == nil || len(be.MainContextSections) != 1 || be.WrittenBy != "gemini / gemini-2.5-flash-001 / role-instructions-v3" ||
		fmt.Sprint(be.RoleContext.Items) != "[API-001@2 DB-001@1]" {
		t.Fatalf("approved, current role instructions: %+v", be)
	}
	em := byRole[domain.RoleEngineeringManager]
	if em.Status != "waiting_for_approval" || em.Source != "rules-engine" || em.Active != nil || em.OpenDraft == nil || em.OpenDraft.ID != "RID-003" ||
		em.OpenDraft.Revision != 2 || len(em.OpenDraft.Missing) != 1 || em.OpenDraft.Missing[0] != "engineering_manager" {
		t.Fatalf("a role waiting for approval exports the rules-engine view and names the open draft: %+v %+v", em, em.OpenDraft)
	}
	if d := byRole["designer"]; d.Status != "no_context" || d.Source != "rules-engine" || d.HasContext == nil || *d.HasContext {
		t.Fatalf("a role without context: %+v", d)
	}
	if strings.Contains(string(data), `"reviewed"`) || strings.Contains(string(data), `"failure"`) {
		t.Fatal("the manifest no longer says role instructions are unreviewed or failed")
	}
}
