package content_test

import (
	"strings"
	"testing"

	"contexta/internal/content"
	"contexta/internal/domain"
)

func TestParseGuide(t *testing.T) {
	g, err := content.ParseGuide([]byte(`
categories:
  - category: business_rule
    purpose: >
      A rule the product
      must enforce.
    when: When it is decided.
    questions: ["One?", "Two?", " ", "Three?", "Four?"]
    template: |
      ## Rule
    facts: [limit.max_amount]
    relations:
      - { type: implements, targets: [product_decision], why: It puts a decision into practice. }
roles:
  - { role: general, categories: [known_issue], start: [Pick a category.] }
  - { role: qa-engineer, categories: [qa_scenario], reads: [], start: [Write scenarios.] }
  - { role: designer, categories: [ux_design], reads: [ business_rule ], start: [Draw flows.] }
`))
	if err != nil {
		t.Fatal(err)
	}
	cg, ok := g.Category(domain.CategoryBusinessRule)
	if !ok || cg.Purpose != "A rule the product must enforce." || len(cg.Questions) != 4 || cg.Template != "## Rule" {
		t.Fatalf("parsed guide: %+v", cg)
	}
	if cg.Relations[0].Type != domain.RelationImplements || cg.Relations[0].Targets[0] != domain.CategoryProductDecision {
		t.Fatalf("pairings: %+v", cg.Relations)
	}
	if rg, fallback := g.Role("custom"); !fallback || rg.Start[0] != "Pick a category." || rg.Reads != nil {
		t.Fatalf("roles: %+v", rg)
	}
	if rg, _ := g.Role("qa-engineer"); rg.Reads == nil || len(rg.Reads) != 0 {
		t.Fatalf("reads: [] means the role reads nothing, unlike leaving it out: %+v", rg)
	}
	if rg, _ := g.Role("designer"); len(rg.Reads) != 1 || rg.Reads[0] != domain.CategoryBusinessRule {
		t.Fatalf("reads: %+v", rg)
	}
}

func TestParseGuideIsStrict(t *testing.T) {
	if _, err := content.ParseGuide([]byte("categories:\n  - category: scope\n    colour: blue\n")); err == nil || !strings.Contains(err.Error(), "colour") {
		t.Fatalf("unknown keys are errors: %v", err)
	}
	if _, err := content.ParseGuide([]byte("")); err == nil {
		t.Fatal("an empty guide file is an error")
	}
}
