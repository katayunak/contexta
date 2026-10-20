package domain_test

import (
	"testing"

	"contexta/internal/domain"
)

func categoryGuide(c domain.Category, pairings ...domain.GuidePairing) domain.CategoryGuide {
	return domain.CategoryGuide{
		Category:  c,
		Purpose:   "What it is for.",
		When:      "When to write one.",
		Questions: []string{"One?", "Two?", "Three?", "Four?"},
		Template:  "## Rule\n## Why",
		Facts:     []string{"limit.max_amount"},
		Relations: pairings,
	}
}

func TestGuideValidationChecksEachCategoryGuide(t *testing.T) {
	g := domain.Guide{
		Categories: []domain.CategoryGuide{
			categoryGuide(domain.CategoryBusinessRule),
			{Category: "rule", Purpose: " ", Questions: []string{"Only one?"}, Template: "No headings", Facts: []string{"Bad Key"}},
			categoryGuide(domain.CategoryAPIContract, domain.GuidePairing{Type: domain.RelationValidates, Targets: []domain.Category{"nope"}}),
			categoryGuide(domain.CategoryBusinessRule),
		},
	}
	fields := fieldErrors(t, g.Validate(nil, false))
	for _, f := range []string{
		"categories[1].category", "categories[1].purpose", "categories[1].when", "categories[1].questions",
		"categories[1].template", "categories[1].facts[0]",
		"categories[2].relations[0].type", "categories[2].relations[0].targets[0]", "categories[2].relations[0].why",
		"categories[3].category",
	} {
		if _, ok := fields[f]; !ok {
			t.Errorf("expected a problem with %s, got %v", f, fields)
		}
	}
	if _, ok := fields["categories[0].category"]; ok {
		t.Fatalf("a complete guide is valid: %v", fields)
	}
}

func TestGuideValidationOfRolesAndCompleteness(t *testing.T) {
	g := domain.Guide{
		Categories: []domain.CategoryGuide{categoryGuide(domain.CategoryBusinessRule)},
		Roles: []domain.RoleGuide{
			{Role: "backend-developer", Categories: []domain.Category{domain.CategoryAPIContract, domain.CategoryAPIContract}, Start: []string{"Start here."}},
			{Role: "astronaut", Categories: []domain.Category{"nope"}},
			{Role: domain.GeneralRole, Categories: []domain.Category{domain.CategoryKnownIssue}, Start: []string{"Pick a category."}},
		},
	}
	fields := fieldErrors(t, g.Validate([]string{"backend-developer"}, false))
	for _, f := range []string{"roles[0].categories[1]", "roles[1].role", "roles[1].categories[0]", "roles[1].start"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("expected a problem with %s, got %v", f, fields)
		}
	}

	// A complete guide, such as the base guide, needs every category and role.
	partial := domain.Guide{Categories: []domain.CategoryGuide{categoryGuide(domain.CategoryBusinessRule)}}
	fields = fieldErrors(t, partial.Validate([]string{"qa-engineer"}, true))
	if fields["categories"] == "" || fields["roles"] == "" {
		t.Fatalf("missing categories and roles are reported: %v", fields)
	}
	if err := partial.Validate([]string{"qa-engineer"}, false); err != nil {
		t.Fatalf("a product's guide may leave entries to the base guide: %v", err)
	}
}

func TestGuideFallsBackToTheBaseAndTheGeneralRole(t *testing.T) {
	base := domain.Guide{
		Categories: []domain.CategoryGuide{categoryGuide(domain.CategoryBusinessRule), categoryGuide(domain.CategoryQAScenario,
			domain.GuidePairing{Type: domain.RelationValidates, Targets: []domain.Category{domain.CategoryBusinessRule}, Why: "Checks it."})},
		Roles: []domain.RoleGuide{
			{Role: "qa-engineer", Categories: []domain.Category{domain.CategoryQAScenario}, Start: []string{"Base start."}},
			{Role: domain.GeneralRole, Categories: []domain.Category{domain.CategoryKnownIssue}, Start: []string{"General start."}},
		},
	}
	own := categoryGuide(domain.CategoryBusinessRule)
	own.Questions = append(own.Questions, "Which regulator requires it?")
	product := domain.Guide{
		Categories: []domain.CategoryGuide{own},
		Roles:      []domain.RoleGuide{{Role: "tech-lead", Categories: []domain.Category{domain.CategoryTechnicalDecision}, Start: []string{"Own start."}}},
	}
	g := product.Over(base)

	if cg, _ := g.Category(domain.CategoryBusinessRule); len(cg.Questions) != 5 {
		t.Fatalf("the product's own guide wins: %v", cg.Questions)
	}
	if _, ok := g.Category(domain.CategoryQAScenario); !ok {
		t.Fatal("categories the product leaves out come from the base guide")
	}
	if g.Categories[0].Category != domain.CategoryBusinessRule || g.Categories[1].Category != domain.CategoryQAScenario {
		t.Fatalf("categories follow the display order: %v", g.Categories)
	}
	if rg, fallback := g.Role("tech-lead"); fallback || rg.Start[0] != "Own start." {
		t.Fatalf("a custom role can have its own guide: %+v %v", rg, fallback)
	}
	if rg, fallback := g.Role("designer"); !fallback || rg.Role != domain.GeneralRole {
		t.Fatalf("roles without a guide use the general guide: %+v %v", rg, fallback)
	}
	if typ, ok := g.PairingType(domain.CategoryQAScenario, domain.CategoryBusinessRule); !ok || typ != domain.RelationValidates {
		t.Fatalf("pairing: %v %v", typ, ok)
	}
	if _, ok := g.PairingType(domain.CategoryBusinessRule, domain.CategoryQAScenario); ok {
		t.Fatal("pairings have a direction")
	}
}

func TestRoleGuidesInheritWhatTheBaseRoleReads(t *testing.T) {
	start := []string{"Start."}
	base := domain.Guide{Roles: []domain.RoleGuide{
		{Role: "backend-developer", Categories: []domain.Category{domain.CategoryAPIContract}, Reads: []domain.Category{domain.CategoryBusinessRule, domain.CategoryDatabase}, Start: start},
		{Role: "qa-engineer", Categories: []domain.Category{domain.CategoryQAScenario}, Reads: []domain.Category{domain.CategoryAPIContract}, Start: start},
		{Role: "designer", Categories: []domain.Category{domain.CategoryUXDesign}, Reads: []domain.Category{domain.CategoryScope}, Start: start},
	}}
	product := domain.Guide{Roles: []domain.RoleGuide{
		// An older copy of the base guide: no reads, and the database written here.
		{Role: "backend-developer", Categories: []domain.Category{domain.CategoryAPIContract, domain.CategoryDatabase}, Start: start},
		{Role: "qa-engineer", Categories: []domain.Category{domain.CategoryQAScenario}, Reads: []domain.Category{}, Start: start},
	}}
	g := product.Over(base)
	if rg, _ := g.Role("backend-developer"); len(rg.Reads) != 1 || rg.Reads[0] != domain.CategoryBusinessRule {
		t.Fatalf("a guide that leaves reads out gets the base's, minus what the role writes: %v", rg.Reads)
	}
	if rg, _ := g.Role("qa-engineer"); rg.Reads == nil || len(rg.Reads) != 0 {
		t.Fatalf("an empty list means the role reads nothing: %v", rg.Reads)
	}
	if rg, _ := g.Role("designer"); len(rg.Reads) != 1 {
		t.Fatalf("roles the product leaves out come from the base: %v", rg.Reads)
	}
}

func TestGuideValidationOfReads(t *testing.T) {
	g := domain.Guide{Roles: []domain.RoleGuide{{
		Role:       "backend-developer",
		Categories: []domain.Category{domain.CategoryAPIContract},
		Reads:      []domain.Category{"nonsense", domain.CategoryBusinessRule, domain.CategoryBusinessRule, domain.CategoryAPIContract},
		Start:      []string{"Start."},
	}}}
	fields := fieldErrors(t, g.Validate([]string{"backend-developer"}, false))
	for _, f := range []string{"roles[0].reads[0]", "roles[0].reads[2]", "roles[0].reads[3]"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("%s should be invalid: %v", f, fields)
		}
	}
	if _, ok := fields["roles[0].reads[1]"]; ok {
		t.Errorf("a valid read is accepted: %v", fields)
	}
}
