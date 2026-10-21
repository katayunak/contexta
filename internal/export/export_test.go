package export_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"contexta/internal/domain"
	"contexta/internal/export"
)

var (
	t0         = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	exportedAt = time.Date(2026, 10, 22, 8, 0, 0, 0, time.UTC)
)

func product() domain.Product {
	return domain.Product{
		ID:               "bill",
		Name:             "Bill",
		Description:      "Pay household bills.",
		ProductManagerID: "pm",
		SupervisorID:     "em",
		SupervisorTitle:  "Engineering Manager",
		Roles:            domain.RoleTemplates(),
		Capabilities:     []domain.Capability{{ID: "payments", Name: "Payments"}},
		Team: []domain.Membership{
			{PersonID: "pm", Roles: []string{domain.RoleProductManager}},
			{PersonID: "em", Roles: []string{domain.RoleEngineeringManager}},
			{PersonID: "dev", Roles: []string{"backend-developer"}},
		},
	}
}

var people = map[string]domain.Person{
	"pm":  {ID: "pm", Name: "Amara Nwosu"},
	"em":  {ID: "em", Name: "Lucas Meyer"},
	"dev": {ID: "dev", Name: "Daniel Okafor"},
}

func item(id string, cat domain.Category, version int, facts ...domain.Fact) domain.Item {
	return domain.Item{
		ID: id, Product: "bill", Capability: "payments", Category: cat, Platforms: []domain.Platform{domain.PlatformBackend},
		Title: id + " title", Summary: id + " summary.", Body: "## Body",
		Owner:     domain.Owner{PersonID: "dev", RoleID: "backend-developer"},
		Epistemic: domain.EpistemicDecided, Lifecycle: domain.LifecycleActive, Version: version, Facts: facts,
		Provenance: domain.Provenance{Kind: domain.ActorHuman, Author: "dev"},
		Updated:    domain.ChangeRecord{At: t0, By: "dev"},
		Approved:   &domain.ChangeRecord{At: t0, By: "em"},
	}
}

// backendOnly is a backend-only product: an API contract that depends on a
// database item, and an architecture item that disagrees with the API on a
// timeout. Nothing covers users, UX, clients or QA.
func backendOnly() *domain.Catalog {
	api := item("API-001", domain.CategoryAPIContract, 2, domain.Fact{Key: "provider.timeout_seconds", Value: "3"})
	api.Relations = []domain.Relation{{Type: domain.RelationDependsOn, Target: "DB-001", PinnedVersion: 1}}
	api.OpenQuestions = []string{"Retry on 504?"}
	db := item("DB-001", domain.CategoryDatabase, 1)
	db.Owner = domain.Owner{PersonID: "em", RoleID: domain.RoleEngineeringManager}
	arch := item("ARCH-001", domain.CategoryArchitecture, 1, domain.Fact{Key: "provider.timeout_seconds", Value: "5"})
	arch.Owner = domain.Owner{PersonID: "em", RoleID: domain.RoleEngineeringManager}
	arch.Platforms = nil
	return domain.NewCatalog(product(), []domain.Item{api, db, arch})
}

func mainContext(c *domain.Catalog) domain.MainContext {
	mc := domain.MainContextGenerator{}.Generate(c)
	mc.Revision = 3
	return mc
}

func baseGuide() domain.Guide {
	start := []string{"Start here"}
	return domain.Guide{Roles: []domain.RoleGuide{
		{Role: "backend-developer", Categories: []domain.Category{domain.CategoryAPIContract, domain.CategoryDatabase}, Start: start},
		{Role: domain.GeneralRole, Categories: []domain.Category{domain.CategoryTechnicalDecision}, Start: start},
	}}
}

func roleScope(t *testing.T, c *domain.Catalog, roleID string) domain.RoleScope {
	t.Helper()
	role, ok := c.Product().Role(roleID)
	if !ok {
		t.Fatalf("no role %s", roleID)
	}
	return domain.ScopeRole(c, mainContext(c), baseGuide(), role)
}

// split returns an export's frontmatter, decoded, and its Markdown body.
func split(t *testing.T, data []byte) (map[string]any, string) {
	t.Helper()
	rest, ok := bytes.CutPrefix(data, []byte("---\n"))
	if !ok {
		t.Fatalf("an export starts with frontmatter:\n%s", data)
	}
	header, body, ok := bytes.Cut(rest, []byte("\n---\n\n"))
	if !ok {
		t.Fatalf("frontmatter is closed by ---:\n%s", data)
	}
	fm := map[string]any{}
	if err := yaml.Unmarshal(header, &fm); err != nil {
		t.Fatalf("frontmatter is YAML: %v\n%s", err, header)
	}
	return fm, string(body)
}

func requireValue(t *testing.T, fm map[string]any, key string, want any) {
	t.Helper()
	if got := fm[key]; got != want {
		t.Errorf("frontmatter %s: got %#v, want %#v", key, got, want)
	}
}

func requireContains(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(body, p) {
			t.Errorf("export should contain %q:\n%s", p, body)
		}
	}
}

func requireNotContains(t *testing.T, body string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(body, p) {
			t.Errorf("export must not contain %q:\n%s", p, body)
		}
	}
}

func TestMainContextExportIsTheLabelledRulesEngineView(t *testing.T) {
	c := backendOnly()
	mc := mainContext(c)
	data, err := export.MainContext(export.MainContextInput{Catalog: c, MainContext: mc, People: people, ExportedAt: exportedAt})
	if err != nil {
		t.Fatal(err)
	}
	fm, body := split(t, data)

	requireValue(t, fm, "contexta", "main-context")
	requireValue(t, fm, "format", 2)
	requireValue(t, fm, "product", "bill")
	requireValue(t, fm, "source", "rules-engine")
	requireValue(t, fm, "freshness", "current")
	requireValue(t, fm, "identity", "simulated")
	requireValue(t, fm, "source_revision", 3)
	requireValue(t, fm, "source_fingerprint", mc.Fingerprint)
	requireValue(t, fm, "written_by", "rules-engine / deterministic-v1")
	if reasons, ok := fm["outdated_reasons"].([]any); !ok || len(reasons) != 0 {
		t.Errorf("outdated_reasons is an empty list: %#v", fm["outdated_reasons"])
	}
	if cov, ok := fm["coverage"].(map[string]any); !ok || cov["covered"] != 2 || cov["total"] != 10 {
		t.Errorf("coverage: %#v", fm["coverage"])
	}
	if sources, ok := fm["sources"].([]any); !ok || len(sources) != 3 || sources[0] != "API-001@2" {
		t.Errorf("sources: %#v", fm["sources"])
	}
	if !bytes.Contains(data, []byte("exported_at: 2026-10-22T08:00:00Z\n")) {
		t.Errorf("exported_at is the export time in UTC:\n%s", data)
	}

	requireContains(t, body,
		"# Bill: main context\n",
		"Rules-engine view (not an approved AI document)",
		"2 of 10 sections covered",
		// Covered sections only, with their items.
		"## Capabilities\n\n- **Payments**: API-001, ARCH-001, DB-001\n",
		"## Backend\n\n### API-001",
		"### ARCH-001 · ARCH-001 title (v1)\n\nARCH-001 summary.\n\n- Category: Architecture · Capability: Payments · Platforms: shared by every platform\n",
		"### API-001 · API-001 title (v2)\n\nAPI-001 summary.\n",
		"- Category: API contract · Capability: Payments · Platforms: Backend\n",
		"  - `provider.timeout_seconds` = 3\n",
		// Conflicts are listed, never resolved.
		"## Conflicts\n\nApproved items state different values.",
		"- `provider.timeout_seconds`: \"3\" in API-001 v2 (API-001 title); \"5\" in ARCH-001 v1 (ARCH-001 title)\n",
		"## Open questions\n\n- API-001 (API-001 title): Retry on 504? Owner: Daniel Okafor.\n",
		"## Assumptions\n\nNone.\n",
		// Uncovered sections are listed once, not as problems.
		"## Not covered yet\n\nNo approved context exists for these sections. Nothing about them is inferred.\n\n- Product purpose\n",
		"| API-001 | API-001 title | 2 | `"+c.ActiveItems()[0].ContentHash()+"` |\n",
	)
	requireNotContains(t, body, "## Users and needs", "## Engineering practices", "## Frontend and mobile", "No approved context for", "regenerat", "AI-written")
}

func TestExportsAreDeterministic(t *testing.T) {
	c := backendOnly()
	in := export.MainContextInput{Catalog: c, MainContext: mainContext(c), People: people, ExportedAt: exportedAt}
	a, _ := export.MainContext(in)
	b, _ := export.MainContext(in)
	if !bytes.Equal(a, b) {
		t.Fatalf("the same input must give the same bytes")
	}
	sc := roleScope(t, c, "backend-developer")
	r1, _ := export.Role(export.RoleInput{Catalog: c, MainContext: mainContext(c), Scope: sc, People: people, ExportedAt: exportedAt})
	r2, _ := export.Role(export.RoleInput{Catalog: c, MainContext: mainContext(c), Scope: sc, People: people, ExportedAt: exportedAt})
	if !bytes.Equal(r1, r2) {
		t.Fatalf("the same input must give the same role view")
	}
}

func TestRoleViewListsContextDependenciesAndFindings(t *testing.T) {
	c := backendOnly()
	sc := roleScope(t, c, "backend-developer")
	data, err := export.Role(export.RoleInput{Catalog: c, MainContext: mainContext(c), Scope: sc, People: people, ExportedAt: exportedAt})
	if err != nil {
		t.Fatal(err)
	}
	fm, body := split(t, data)

	requireValue(t, fm, "contexta", "role-instructions")
	requireValue(t, fm, "product", "bill")
	requireValue(t, fm, "role", "backend-developer")
	requireValue(t, fm, "source", "rules-engine")
	requireValue(t, fm, "identity", "simulated")
	rc, _ := fm["role_context"].(map[string]any)
	if rc["fingerprint"] != sc.RoleFingerprint || len(rc["items"].([]any)) != 2 {
		t.Errorf("role_context: %#v", fm["role_context"])
	}
	deps, _ := fm["dependencies"].(map[string]any)
	if deps["fingerprint"] != sc.DependencyFingerprint || len(deps["items"].([]any)) != 1 || deps["items"].([]any)[0] != "ARCH-001@1" {
		t.Errorf("dependencies: %#v", fm["dependencies"])
	}

	requireContains(t, body,
		"# Bill: Backend Developer context\n",
		"Rules-engine view (not an approved AI document)",
		"it is not a set of instructions written for the role",
		"The Backend Developer guide selects: API contract, Database and migrations. Only items shared by every platform or specific to Backend are included.",
		"## Role context\n\n### API-001 · API-001 title (v2)\n",
		"- Owner: Daniel Okafor (Backend Developer)\n",
		"### DB-001 · DB-001 title (v1)\n",
		"## Dependencies\n\n### ARCH-001 · ARCH-001 title (v1)\n",
		"- Why it is here: states a different value for `provider.timeout_seconds`\n",
		"- Owner: Lucas Meyer (Engineering Manager)\n",
		"## Conflicts, assumptions and open questions\n\n### Conflicts\n",
		"### Open questions\n\n- API-001 (API-001 title): Retry on 504? Owner: Daniel Okafor.\n",
		"## When information is missing, ambiguous or contradictory\n\n"+export.MissingInformationRule+"\n",
		"| ARCH-001 | ARCH-001 title | 1 | `",
		"| Lucas Meyer (Engineering Manager) | dependency |\n",
	)
}

func TestRoleViewListsWhatTheRoleReads(t *testing.T) {
	c := backendOnly()
	g := baseGuide()
	g.Roles[0].Reads = []domain.Category{domain.CategoryArchitecture}
	role, _ := c.Product().Role("backend-developer")
	sc := domain.ScopeRole(c, mainContext(c), g, role)
	data, err := export.Role(export.RoleInput{Catalog: c, MainContext: mainContext(c), Scope: sc, People: people, ExportedAt: exportedAt})
	if err != nil {
		t.Fatal(err)
	}
	fm, body := split(t, data)
	reads, _ := fm["reads"].(map[string]any)
	if reads["fingerprint"] != sc.ReadingFingerprint || len(reads["items"].([]any)) != 1 || reads["items"].([]any)[0] != "ARCH-001@1" {
		t.Errorf("reads: %#v", fm["reads"])
	}
	if deps, _ := fm["dependencies"].(map[string]any); len(deps["items"].([]any)) != 0 {
		t.Errorf("an item the role reads is not also a dependency: %#v", fm["dependencies"])
	}
	requireContains(t, body,
		"It also reads, for every platform: Architecture.",
		"## What the role reads\n\n### ARCH-001 · ARCH-001 title (v1)\n",
		"- Why it is here: the role reads Architecture; states a different value for `provider.timeout_seconds`\n",
		"## Dependencies\n\nNone: no other approved item outside the role's context relates to it.",
		"| Lucas Meyer (Engineering Manager) | reads |\n",
	)
	requireNotContains(t, body, "ARCH-001 body")
}

func TestRoleViewWithoutContextSaysSo(t *testing.T) {
	c := backendOnly()
	sc := roleScope(t, c, "designer") // falls back to the general guide: no technical decisions here
	data, err := export.Role(export.RoleInput{Catalog: c, MainContext: mainContext(c), Scope: sc, People: people, ExportedAt: exportedAt})
	if err != nil {
		t.Fatal(err)
	}
	_, body := split(t, data)
	requireContains(t, body,
		"This role has no guide of its own, so the general guide selects: Technical decision.",
		"No approved context for Product Designer yet.",
		"## When information is missing, ambiguous or contradictory",
		"## Sources\n\nNone: no approved context for this role yet.\n",
	)
}

func TestManifestListsEveryDocumentAsNotApproved(t *testing.T) {
	c := backendOnly()
	mc := mainContext(c)
	var scopes []domain.RoleScope
	for _, r := range c.Product().Roles {
		scopes = append(scopes, domain.ScopeRole(c, mc, baseGuide(), r))
	}
	data, err := export.BuildManifest(export.ManifestInput{Catalog: c, MainContext: mc, Roles: scopes, ExportedAt: exportedAt})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("manifest is JSON: %v", err)
	}
	if m["contexta"] != "manifest" || m["product"] != "bill" || m["identity"] != "simulated" || m["exported_at"] != "2026-10-22T08:00:00Z" {
		t.Fatalf("manifest header: %v", m)
	}
	docs := m["documents"].([]any)
	if len(docs) != 1+len(c.Product().Roles) {
		t.Fatalf("one document for the main context and one per role, got %d", len(docs))
	}
	main := docs[0].(map[string]any)
	if main["kind"] != "main_context" || main["file"] != "bill-main-context.md" || main["status"] != "none" ||
		main["source"] != "rules-engine" || main["active"] != nil || main["open_draft"] != nil || main["source_fingerprint"] != mc.Fingerprint {
		t.Fatalf("main context entry: %v", main)
	}
	byRole := map[string]map[string]any{}
	for _, d := range docs[1:] {
		doc := d.(map[string]any)
		if doc["kind"] != "role_instructions" || doc["status"] != "none" || doc["active"] != nil {
			t.Fatalf("role entry: %v", doc)
		}
		byRole[doc["role"].(string)] = doc
	}
	if be := byRole["backend-developer"]; be["has_context"] != true || be["file"] != "bill-backend-developer-instructions.md" {
		t.Fatalf("backend developer entry: %v", be)
	}
	if byRole["designer"]["has_context"] != false {
		t.Fatalf("designer has no context: %v", byRole["designer"])
	}
}
