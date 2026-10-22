package guide_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"contexta/internal/content"
	"contexta/internal/domain"
	"contexta/internal/guide"
)

func TestBaseGuideCoversEveryCategoryAndRole(t *testing.T) {
	g, err := guide.Base()
	if err != nil {
		t.Fatalf("the base guide must be valid: %v", err)
	}
	if len(g.Categories) != len(domain.Categories) {
		t.Fatalf("one guide per category: %d of %d", len(g.Categories), len(domain.Categories))
	}
	for _, c := range domain.Categories {
		cg, ok := g.Category(c)
		if !ok {
			t.Errorf("%s has no guide", c)
			continue
		}
		if n := len(cg.Questions); n < 4 || n > 8 {
			t.Errorf("%s has %d questions", c, n)
		}
	}
	for _, r := range domain.RoleTemplates() {
		rg, fallback := g.Role(r.ID)
		if fallback || len(rg.Categories) == 0 || len(rg.Start) == 0 {
			t.Errorf("%s needs its own guide: %+v", r.ID, rg)
		}
		for _, c := range rg.Categories {
			if _, ok := g.Category(c); !ok {
				t.Errorf("%s lists %s, which has no guide", r.ID, c)
			}
		}
	}
	if rg, fallback := g.Role("tech-lead"); !fallback || len(rg.Start) == 0 {
		t.Fatalf("custom roles fall back to the general guide: %+v", rg)
	}
}

func TestBaseGuidePairsTheItemsTheBriefNames(t *testing.T) {
	g, err := guide.Base()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		from, to domain.Category
		typ      domain.RelationType
	}{
		{domain.CategoryClientNetworking, domain.CategoryAPIContract, domain.RelationDependsOn},
		{domain.CategoryQAScenario, domain.CategoryBusinessRule, domain.RelationValidates},
		{domain.CategoryQAScenario, domain.CategoryAcceptanceCriteria, domain.RelationValidates},
		{domain.CategoryQAScenario, domain.CategoryAPIContract, domain.RelationValidates},
		{domain.CategoryDatabase, domain.CategoryDataModel, domain.RelationDependsOn},
	} {
		if typ, ok := g.PairingType(want.from, want.to); !ok || typ != want.typ {
			t.Errorf("%s → %s: got %q %v, want %s", want.from, want.to, typ, ok, want.typ)
		}
	}
	db, _ := g.Category(domain.CategoryDatabase)
	if !strings.Contains(strings.Join(db.Questions, " "), "migrations") {
		t.Fatalf("the database guide asks about migrations: %v", db.Questions)
	}
}

// TestWebLabelsMatchTheCategoryTable keeps web/src/lib/labels.ts and
// web/src/api/types.ts in sync with internal/domain/category.go.
func TestWebLabelsMatchTheCategoryTable(t *testing.T) {
	labels, err := os.ReadFile("../../web/src/lib/labels.ts")
	if err != nil {
		t.Fatal(err)
	}
	groupOf := map[string]domain.CategoryGroup{"P": domain.GroupProduct, "E": domain.GroupEngineering, "B": domain.GroupBackend, "C": domain.GroupClient, "Q": domain.GroupQA}
	defs := regexp.MustCompile(`(?m)^\s*([PEBCQ])\('([a-z_]+)', '([^']+)'`).FindAllStringSubmatch(string(labels), -1)
	if len(defs) != len(domain.Categories) {
		t.Fatalf("labels.ts defines %d categories, category.go %d", len(defs), len(domain.Categories))
	}
	for i, d := range defs {
		c := domain.Categories[i]
		if d[2] != string(c) || d[3] != c.Info().Label || groupOf[d[1]] != c.Info().Group {
			t.Errorf("labels.ts entry %d is %s %q (%s); category.go has %s %q (%s)", i, d[2], d[3], groupOf[d[1]], c, c.Info().Label, c.Info().Group)
		}
	}

	groups := regexp.MustCompile(`\{ id: '([a-z]+)', label: '([^']+)' \}`).FindAllStringSubmatch(string(labels), -1)
	if len(groups) < len(domain.CategoryGroups) {
		t.Fatalf("labels.ts lists %d category groups", len(groups))
	}
	for i, g := range domain.CategoryGroups {
		if groups[i][1] != string(g.ID) || groups[i][2] != g.Title {
			t.Errorf("group %d: labels.ts has %s %q, category.go %s %q", i, groups[i][1], groups[i][2], g.ID, g.Title)
		}
	}

	types, err := os.ReadFile("../../web/src/api/types.ts")
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(types), "export type Category =")
	end := strings.Index(string(types)[start:], ";")
	union := regexp.MustCompile(`'([a-z_]+)'`).FindAllStringSubmatch(string(types)[start:start+end], -1)
	if len(union) != len(domain.Categories) {
		t.Fatalf("types.ts Category has %d members, category.go %d", len(union), len(domain.Categories))
	}
	for i, m := range union {
		if m[1] != string(domain.Categories[i]) {
			t.Errorf("types.ts Category member %d is %s, category.go has %s", i, m[1], domain.Categories[i])
		}
	}
}

func instructionsInput(t *testing.T, role string) guide.InstructionsInput {
	t.Helper()
	g, err := guide.Base()
	if err != nil {
		t.Fatal(err)
	}
	var def domain.RoleDef
	for _, r := range domain.RoleTemplates() {
		if r.ID == role {
			def = r
		}
	}
	rg, _ := g.Role(role)
	var guides []domain.CategoryGuide
	for _, c := range rg.Categories {
		cg, _ := g.Category(c)
		guides = append(guides, cg)
	}
	return guide.InstructionsInput{
		Product: domain.Product{
			ID: "bill", Name: "Bill", Description: "Pay bills from one place.",
			Brief:        domain.Brief{Problem: "Late fees.", TargetUsers: "Retail customers."},
			Capabilities: []domain.Capability{{ID: "payments", Name: "Payments", Description: "Paying bills."}, {ID: "billers", Name: "Biller management"}},
		},
		Role:       def,
		PersonName: "Daniel Okafor",
		Categories: guides,
		Items:      items,
		// R and N of the backend developer: its API contract and data
		// model, and the business rule it reads.
		Linked: []domain.Item{items[1], items[2], items[0]},
	}
}

var items = []domain.Item{
	{ID: "BR-002", Title: "Duplicate payment window", Summary: "A second payment within 10 minutes needs confirmation.", Category: domain.CategoryBusinessRule, Capability: "payments"},
	{ID: "API-002", Title: "Submit payment", Summary: "Submits one payment to the provider.", Category: domain.CategoryAPIContract, Capability: "payments", Platforms: []domain.Platform{domain.PlatformBackend}},
	{ID: "DATA-001", Title: "Payment", Summary: "A payment and its states.", Category: domain.CategoryDataModel},
	{ID: "DES-001", Title: "Checkout screen", Summary: "DESIGN-SUMMARY-TEXT", Category: domain.CategoryUXDesign},
}

func TestAgentInstructionsAreBuiltFromData(t *testing.T) {
	in := instructionsInput(t, "backend-developer")
	text := guide.Instructions(in)

	for _, want := range []string{
		"# Write Backend Developer context for Bill",
		"Daniel Okafor, Backend Developer,",
		// Every frontmatter key the importer accepts.
		"`title`", "`summary`", "`category`", "`capability`", "`platforms`", "`facts`", "`references`",
		"`assumptions`", "`open_questions`", "`epistemic`", "`relations`",
		// The product's capabilities.
		"- `payments`: Payments. Paying bills.", "- `billers`: Biller management",
		// The role's categories, in priority order, with their questions.
		"### 1. API contract (`api_contract`)", "Which errors can it return, with status codes and error codes?",
		"### 4. Third-party integration (`integration`)",
		// The items the role links to, with their summaries; every other item on one line.
		"### Link your items to these",
		"- **API-002** Submit payment (`api_contract`, payments, backend): Submits one payment to the provider.",
		"- **DATA-001** Payment (`data_model`, whole product, shared): A payment and its states.",
		"- **BR-002** Duplicate payment window (`business_rule`, payments, shared): A second payment within 10 minutes needs confirmation.",
		"### Every other approved item\n\n- DES-001 Checkout screen\n",
		// The rules.
		"One rule, endpoint, screen, decision or scenario per file", "Never invent values", "open question",
		"stable, lowercase key",
		"one `- item` per line",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the instructions should contain %q", want)
		}
	}
	if strings.Index(text, "### 1. API contract") > strings.Index(text, "### 2. Data model") {
		t.Fatal("categories follow the role's priority order")
	}
	if strings.Contains(text, "DESIGN-SUMMARY-TEXT") {
		t.Fatal("items the role neither writes nor reads are listed by ID and title only")
	}
	if guide.Instructions(in) != text {
		t.Fatal("the same data always gives the same instructions")
	}
}

func TestAgentInstructionsExampleCanBeImported(t *testing.T) {
	for _, role := range []string{"backend-developer", "product-manager", "ios-developer", "qa-engineer", "devops-engineer"} {
		text := guide.Instructions(instructionsInput(t, role))
		start := strings.Index(text, "````markdown\n---\n")
		if start < 0 {
			t.Fatalf("%s: no example file", role)
		}
		file := text[start+len("````markdown\n"):]
		file = file[:strings.Index(file, "\n````")]
		d, err := content.ParseImport("example.md", file)
		if err != nil {
			t.Fatalf("%s: the example must import: %v", role, err)
		}
		if len(d.Warnings) > 0 || d.Title == "" || !d.Category.Valid() || len(d.Facts) != 1 || len(d.OpenQuestions) != 1 {
			t.Fatalf("%s: the example uses the format without warnings: %+v", role, d)
		}
		if len(d.Relations) != 1 || !domain.ValidItemID(d.Relations[0].Target) {
			t.Fatalf("%s: the example declares a relation to an approved item: %+v", role, d.Relations)
		}
	}
}

func TestAgentInstructionsWithoutApprovedItems(t *testing.T) {
	in := instructionsInput(t, "qa-engineer")
	in.Items, in.Linked, in.PersonName, in.Product.Capabilities = nil, nil, "", nil
	text := guide.Instructions(in)
	for _, want := range []string{"a QA Engineer on Bill", "Bill has no approved items yet", "The product has no capabilities yet"} {
		if !strings.Contains(text, want) {
			t.Errorf("the instructions should contain %q", want)
		}
	}
}

func TestAgentInstructionsWithNothingToLinkTo(t *testing.T) {
	in := instructionsInput(t, "designer")
	in.Linked = nil
	text := guide.Instructions(in)
	if !strings.Contains(text, "None yet: no approved item is in this role's categories or what it reads.") || !strings.Contains(text, "- DES-001 Checkout screen") {
		t.Fatalf("every approved item is still listed on one line:\n%s", text[strings.Index(text, "## Approved items"):])
	}
}

func TestBaseRoleGuidesSayWhatEachRoleReads(t *testing.T) {
	g, err := guide.Base()
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range append(guide.TemplateRoles(), domain.GeneralRole) {
		if rg, _ := g.Role(role); len(rg.Reads) == 0 {
			t.Errorf("%s reads nothing in the base guide", role)
		}
	}
	if rg, _ := g.Role("backend-developer"); rg.Reads[0] != domain.CategoryBusinessRule {
		t.Errorf("the backend developer reads business rules first: %v", rg.Reads)
	}
}
