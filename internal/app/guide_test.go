package app_test

import (
	"bytes"
	"strings"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
	"contexta/internal/guide"
)

func TestNewProductsStartWithTheBaseGuide(t *testing.T) {
	svc, st := newService(t)
	createBill(t, svc)

	data, err := st.ProductGuide(ctx, "bill")
	if err != nil || !bytes.Equal(data, guide.BaseFile) {
		t.Fatalf("a new product gets a copy of the base guide, never an empty one (%v)", err)
	}
	g, err := svc.Guide(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	if g.Source != app.GuideSourceProduct || len(g.Problems) != 0 || len(g.Categories) != len(domain.Categories) {
		t.Fatalf("the product's own guide is used: %s %v, %d categories", g.Source, g.Problems, len(g.Categories))
	}
	for _, r := range g.Roles {
		if r.Fallback || len(r.Categories) == 0 {
			t.Errorf("every standard role has its own guide: %+v", r)
		}
	}
}

func TestStartupGivesExistingProductsTheBaseGuide(t *testing.T) {
	svc, st := seededService(t)
	for _, id := range []string{"bill", "contexta"} {
		if data, _ := st.ProductGuide(ctx, id); !bytes.Equal(data, guide.BaseFile) {
			t.Fatalf("%s gets the base guide at startup", id)
		}
	}

	addTechLead(t, svc)
	own := []byte("categories: []\nroles:\n  - { role: tech-lead, categories: [technical_decision, architecture], start: [Record the decisions you make.] }\n")
	if err := st.SaveProductGuide(ctx, "bill", own); err != nil {
		t.Fatal(err)
	}
	if err := svc.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if data, _ := st.ProductGuide(ctx, "bill"); !bytes.Equal(data, own) {
		t.Fatal("existing guide files are never overwritten")
	}
	g, err := svc.Guide(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	if lead := roleView(t, g, "tech-lead"); lead.Fallback || lead.Start[0] != "Record the decisions you make." {
		t.Fatalf("a product's guide can describe its custom roles: %+v", lead)
	}
	if qa := roleView(t, g, "qa-engineer"); qa.Fallback {
		t.Fatalf("roles the file leaves out come from the base guide: %+v", qa)
	}

	contexta, _ := svc.Guide(ctx, "contexta")
	if contexta.Source != app.GuideSourceProduct {
		t.Fatalf("contexta uses its copy: %s", contexta.Source)
	}
}

// addTechLead adds a custom Tech Lead role to the seeded Bill and gives it
// to Daniel, besides his Backend Developer role.
func addTechLead(t *testing.T, svc *app.Service) {
	t.Helper()
	if _, err := svc.CreateRole(ctx, "maya-chen", "bill", app.RoleInput{Name: "Tech Lead", Description: "Leads Bill engineering.", Team: domain.TeamTech}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetMember(ctx, "maya-chen", "bill", "daniel-okafor", app.MemberInput{Roles: []string{"backend-developer", "tech-lead"}}); err != nil {
		t.Fatal(err)
	}
}

func TestCustomRolesWithoutAGuideUseTheGeneralGuide(t *testing.T) {
	svc, _ := seededService(t)
	addTechLead(t, svc)
	g, err := svc.Guide(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	if lead := roleView(t, g, "tech-lead"); !lead.Fallback || len(lead.Start) == 0 {
		t.Fatalf("a custom Tech Lead falls back to the general guide: %+v", lead)
	}
}

func TestAProductsOwnGuideOverridesTheBase(t *testing.T) {
	svc, st := newService(t)
	createBill(t, svc)
	own := `categories:
  - category: business_rule
    purpose: A rule Bill enforces.
    when: When the rule is decided.
    questions:
      - What is the rule?
      - Which values does it use?
      - What does the user see?
      - Who grants exceptions?
      - Which regulator requires it?
    template: "## Rule"
`
	if err := st.SaveProductGuide(ctx, "bill", []byte(own)); err != nil {
		t.Fatal(err)
	}
	g, err := svc.Guide(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	rule := categoryView(t, g, domain.CategoryBusinessRule)
	if g.Source != app.GuideSourceProduct || len(rule.Questions) != 5 || rule.Questions[4] != "Which regulator requires it?" {
		t.Fatalf("the product's questions are used: %s %v", g.Source, rule.Questions)
	}
	base, _ := guide.Base()
	baseAPI, _ := base.Category(domain.CategoryAPIContract)
	if api := categoryView(t, g, domain.CategoryAPIContract); len(api.Questions) != len(baseAPI.Questions) {
		t.Fatal("categories the file leaves out come from the base guide")
	}

	for file, want := range map[string]string{
		"categories:\n  - category: business_rule\n    purpose: Too short.\n": "categories[0].questions",
		"categories: [": "could not be read",
		"roles:\n  - { role: astronaut, categories: [scope], start: [Go.] }\n": "roles[0].role",
	} {
		if err := st.SaveProductGuide(ctx, "bill", []byte(file)); err != nil {
			t.Fatal(err)
		}
		g, err := svc.Guide(ctx, "bill")
		if err != nil {
			t.Fatal(err)
		}
		if g.Source != app.GuideSourceBase || !strings.Contains(strings.Join(g.Problems, "\n"), want) || len(g.Categories) != len(domain.Categories) {
			t.Fatalf("an invalid file is not used, and its problems are listed (%q): %s %v", want, g.Source, g.Problems)
		}
	}
}

func TestRoleGuideBuildsAgentInstructions(t *testing.T) {
	svc, _ := seededService(t)
	d, err := svc.RoleGuide(ctx, "daniel-okafor", "bill", "backend-developer")
	if err != nil {
		t.Fatal(err)
	}
	if d.Fallback || d.Categories[0] != domain.CategoryAPIContract || len(d.Guides) != len(d.Categories) || d.Guides[0].Category != domain.CategoryAPIContract {
		t.Fatalf("the role's categories in priority order, with their guides: %+v", d.RoleGuideView)
	}
	if d.FileName != "contexta-bill-backend-developer-agent-instructions.md" {
		t.Fatalf("file name: %s", d.FileName)
	}
	if len(d.Reads) == 0 || d.Reads[0] != domain.CategoryBusinessRule {
		t.Fatalf("the categories the role reads come from the base guide: %v", d.Reads)
	}
	// API-002 is the role's own, BR-001 a business rule it reads: both with
	// their summaries; other approved items get one line.
	for _, want := range []string{"Daniel Okafor, Backend Developer, on Bill", "`payments`", "- **API-002** ", "- **BR-001** ", "### Every other approved item", "`relations`"} {
		if !strings.Contains(d.Instructions, want) {
			t.Errorf("the instructions should contain %q", want)
		}
	}

	stranger, err := svc.RoleGuide(ctx, "noah-kim", "bill", "backend-developer")
	if err != nil || !strings.Contains(stranger.Instructions, "helping a Backend Developer on Bill") {
		t.Fatalf("people outside the product are not named: %v", err)
	}
	addTechLead(t, svc)
	lead, err := svc.RoleGuide(ctx, "daniel-okafor", "bill", "tech-lead")
	if err != nil || !lead.Fallback || !strings.HasPrefix(lead.Instructions, "# Write Tech Lead context for Bill") {
		t.Fatalf("custom roles get instructions from the general guide: %v %+v", err, lead.RoleGuideView)
	}
	_, err = svc.RoleGuide(ctx, "daniel-okafor", "bill", "astronaut")
	requireErr(t, err, domain.ErrNotFound)
}

func roleView(t *testing.T, g app.GuideView, id string) app.RoleGuideView {
	t.Helper()
	for _, r := range g.Roles {
		if r.Role.ID == id {
			return r
		}
	}
	t.Fatalf("role %s missing", id)
	return app.RoleGuideView{}
}

func categoryView(t *testing.T, g app.GuideView, c domain.Category) app.CategoryGuideView {
	t.Helper()
	for _, cg := range g.Categories {
		if cg.Category == c {
			return cg
		}
	}
	t.Fatalf("category %s missing", c)
	return app.CategoryGuideView{}
}
