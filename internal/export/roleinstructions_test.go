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

var roleGeneration = domain.GenerationInfo{Provider: "gemini", Model: "gemini-2.5-flash", ModelVersion: "gemini-2.5-flash-001", PromptVersion: "role-instructions-v1"}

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
			sec.Paragraphs = []domain.Paragraph{{Text: "Build the top-up API.", Sources: []string{"API-001"}}}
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
		"# Recharge: Backend Developer instructions\n\n",
		"> **AI-written from the approved main context MCD-004; not reviewed by a person.** gemini / gemini-2.5-flash-001 wrote the entries below with the prompt role-instructions-v1, from 3 approved, merged items selected for this role. Regenerated automatically when a new main context becomes active.",
		"## Role and scope\n\n- Build the top-up API. [API-001 v2]\n\n",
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
	requireNotContains(t, md, "approved by", "approval")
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

func generatedRole(t *testing.T) domain.GeneratedDraft {
	t.Helper()
	md, sc, sources := renderRole(t)
	d := domain.GeneratedDraft{
		ID: "RID-002", ProductID: "recharge", Kind: domain.DraftRoleInstructions, Role: "backend-developer", Status: domain.DraftGenerated,
		Inputs: domain.DraftInputs{
			MainContext:         &domain.MainContextRef{Draft: "MCD-004", ContentHash: "5be1", SourceFingerprint: "9f2c", PromptVersion: "main-context-v1"},
			MainContextSections: []domain.SectionHash{{ID: domain.SectionBackend, Hash: "77d0"}},
			RoleFingerprint:     sc.RoleFingerprint, DependencyFingerprint: sc.DependencyFingerprint,
		},
		Sources: sources, Generation: roleGeneration, Answer: roleAnswer(), Markdown: md,
		Trigger: &domain.RoleTrigger{MainContextDraft: "MCD-004", ApprovedBy: "em", StartedAt: exportedAt},
	}
	d.ContentHash = domain.MarkdownHash(md)
	return d
}

func TestGeneratedRoleInstructionsExport(t *testing.T) {
	d := generatedRole(t)
	data, err := export.GeneratedRoleInstructions(export.RoleDocumentInput{
		Product: product(), Draft: d, Freshness: domain.Freshness{Current: true}, MainContextFreshness: domain.Freshness{Current: true}, ExportedAt: exportedAt,
	})
	if err != nil {
		t.Fatal(err)
	}
	fm, body := split(t, data)
	for key, want := range map[string]any{
		"contexta": "role-instructions", "format": 1, "product": "recharge", "role": "backend-developer", "source": "ai-generated",
		"draft": "RID-002", "reviewed": false, "generated_from": "MCD-004", "freshness": "current", "main_context_freshness": "current",
		"identity": "simulated", "content_hash": d.ContentHash, "written_by": "gemini / gemini-2.5-flash-001 / role-instructions-v1",
	} {
		requireValue(t, fm, key, want)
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
	for _, absent := range []string{"active", "approved_by", "approved_at", "main_context_outdated_reasons"} {
		if _, ok := fm[absent]; ok {
			t.Errorf("role instructions have no %s", absent)
		}
	}
	if len(fm["outdated_reasons"].([]any)) != 0 || body != d.Markdown {
		t.Fatalf("current: no warning, the Markdown exactly as generated:\n%s", body)
	}

	data, _ = export.GeneratedRoleInstructions(export.RoleDocumentInput{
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
		t.Fatalf("a warning line, then the Markdown as generated:\n%s", body)
	}

	data, _ = export.GeneratedRoleInstructions(export.RoleDocumentInput{
		Product: product(), Draft: d, Freshness: domain.Freshness{Reasons: []string{"Built from MCD-004; MCD-005 is now the active main context"}},
		MainContextFreshness: domain.Freshness{Reasons: []string{"API-007 added"}}, ExportedAt: exportedAt,
	})
	fm, body = split(t, data)
	requireValue(t, fm, "freshness", "outdated")
	if !strings.HasPrefix(body, "> **Outdated.** Built from MCD-004; MCD-005 is now the active main context. These instructions follow an earlier main context") ||
		strings.Contains(body, "The main context is outdated") {
		t.Fatalf("an earlier version names the main context it was built from:\n%s", body)
	}

	notGenerated := d
	notGenerated.Status = domain.DraftReady
	if _, err := export.GeneratedRoleInstructions(export.RoleDocumentInput{Product: product(), Draft: notGenerated}); err == nil {
		t.Fatal("only generated role instructions are exported as such")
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
	cur := generatedRole(t)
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
			st.State = domain.RoleState{Status: domain.RoleCurrent, Current: &cur, Latest: &cur}
			st.Freshness = domain.Freshness{Current: true}
		case r.ID == domain.RoleEngineeringManager:
			st.State = domain.RoleState{Status: domain.RoleFailed, Failure: "rate_limited"}
		case len(sc.Context) == 0:
			st.State = domain.RoleState{Status: domain.RoleNoContext}
		default:
			st.State = domain.RoleState{Status: domain.RoleGenerating}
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
	if be.Status != "current" || be.Source != "ai-generated" || be.Active == nil || *be.Active != "RID-002" || be.Reviewed == nil || *be.Reviewed ||
		be.GeneratedFrom != "MCD-004" || be.Freshness != "current" || be.MainContextFreshness != "outdated" || be.MainContextOutdatedReasons[0] != "API-007 added" ||
		be.MainContext == nil || len(be.MainContextSections) != 1 || be.WrittenBy != "gemini / gemini-2.5-flash-001 / role-instructions-v1" ||
		fmt.Sprint(be.RoleContext.Items) != "[API-001@2 DB-001@1]" {
		t.Fatalf("current role instructions: %+v", be)
	}
	if em := byRole[domain.RoleEngineeringManager]; em.Status != "failed" || em.Failure != "rate_limited" || em.Source != "rules-engine" || em.Active != nil {
		t.Fatalf("a failed role: %+v", em)
	}
	if d := byRole["designer"]; d.Status != "no_context" || d.Source != "rules-engine" || d.HasContext == nil || *d.HasContext {
		t.Fatalf("a role without context: %+v", d)
	}
	if !strings.Contains(string(data), `"reviewed": false`) {
		t.Fatal("the manifest says role instructions are not reviewed")
	}
}
