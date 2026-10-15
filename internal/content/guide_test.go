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
	if rg, fallback := g.Role("custom"); !fallback || rg.Start[0] != "Pick a category." {
		t.Fatalf("roles: %+v", rg)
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
