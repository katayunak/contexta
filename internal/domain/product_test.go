package domain_test

import (
	"strconv"
	"testing"

	"contexta/internal/domain"
)

func TestProductValidates(t *testing.T) {
	if err := testProduct().Validate(); err != nil {
		t.Fatalf("test product should be valid, got %v", err)
	}
}

func TestProductManagerMustHoldTheProductManagerRole(t *testing.T) {
	p := testProduct()
	p.ProductManagerID = "dev" // a member, but a Backend Developer
	requireField(t, p.Validate(), "productManagerId")

	p.ProductManagerID = ""
	requireField(t, p.Validate(), "productManagerId")
}

func TestSupervisorMustBeAnotherMember(t *testing.T) {
	p := testProduct()
	p.SupervisorID = "pm"
	requireField(t, p.Validate(), "supervisorId")

	p = testProduct()
	p.SupervisorID = "outsider"
	requireField(t, p.Validate(), "supervisorId")
}

func TestSupervisorMustHoldTheEngineeringManagerRole(t *testing.T) {
	p := testProduct()
	p.SupervisorID = "dev" // a member, but a Backend Developer
	requireField(t, p.Validate(), "supervisorId")
}

func TestRoleTeams(t *testing.T) {
	p := testProduct()
	p.Roles = append(p.Roles,
		domain.RoleDef{ID: "tech-lead", Name: "Tech Lead", Custom: true, Team: domain.TeamTech},
		domain.RoleDef{ID: "analyst", Name: "Analyst", Custom: true}, // saved before teams existed
	)
	for role, want := range map[string]domain.Team{
		domain.RoleProductManager: domain.TeamProduct, domain.RoleAssociateProductManager: domain.TeamProduct, "designer": domain.TeamProduct,
		domain.RoleEngineeringManager: domain.TeamTech, "backend-developer": domain.TeamTech, "qa-engineer": domain.TeamTech, "devops-engineer": domain.TeamTech,
		"tech-lead": domain.TeamTech, "analyst": domain.TeamNone, "unknown": domain.TeamNone,
	} {
		if got := p.RoleTeam(role); got != want {
			t.Errorf("RoleTeam(%s) = %q, want %q", role, got, want)
		}
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("a custom role without a team is still valid: %v", err)
	}
	p.Roles[len(p.Roles)-1].Team = "design"
	requireField(t, p.Validate(), "roles["+itoa(len(p.Roles)-1)+"].team")
	if p.TeamSupervisor(domain.TeamProduct) != "pm" || p.TeamSupervisor(domain.TeamTech) != "em" || p.TeamSupervisor(domain.TeamNone) != "" {
		t.Fatalf("the PM supervises the product team, the EM the tech team")
	}
}

func TestGroupSupervisors(t *testing.T) {
	p := testProduct()
	if p.GroupSupervisor(domain.CategoryUXDesign) != "pm" || p.GroupSupervisor(domain.CategoryAPIContract) != "em" || p.GroupSupervisor(domain.CategoryQAScenario) != "em" {
		t.Fatalf("the PM supervises product-group context, the EM every other group")
	}
	if p.SupervisesGroup("em", domain.CategoryBusinessRule) || !p.SupervisesGroup("pm", domain.CategoryBusinessRule) || p.SupervisesGroup("", domain.CategoryAPIContract) {
		t.Fatalf("SupervisesGroup follows GroupSupervisor")
	}
}

func TestWhoSeesRoleInstructions(t *testing.T) {
	p := testProduct()
	p.Roles = append(p.Roles, domain.RoleDef{ID: "analyst", Name: "Analyst", Custom: true})
	p.Team = append(p.Team, domain.Membership{PersonID: "ana", Roles: []string{"analyst"}})
	cases := []struct {
		person, role string
		want         bool
	}{
		{"dev", "backend-developer", true},
		{"dev", "qa-engineer", false},
		{"em", "backend-developer", true},
		{"em", "designer", false},
		{"em", domain.RoleProductManager, false},
		{"pm", "designer", true},
		{"pm", domain.RoleAssociateProductManager, true},
		{"pm", "backend-developer", false},
		{"designer", domain.RoleProductManager, false},
		{"ana", "analyst", true},
		{"pm", "analyst", false}, // a role without a team has no supervisor
		{"em", "analyst", false},
	}
	for _, tc := range cases {
		if got := p.CanSeeRoleInstructions(tc.person, tc.role); got != tc.want {
			t.Errorf("CanSeeRoleInstructions(%s, %s) = %v, want %v", tc.person, tc.role, got, tc.want)
		}
	}
}

func TestProductRequiresBriefAndKnownRoles(t *testing.T) {
	p := testProduct()
	p.Brief.Goals = nil
	p.Brief.Problem = ""
	p.Team = append(p.Team, domain.Membership{PersonID: "ghost", Roles: []string{"astronaut"}})
	fields := fieldErrors(t, p.Validate())
	for _, f := range []string{"brief.goals", "brief.problem", "team[5].roles"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("expected error on %s, got %v", f, fields)
		}
	}
}

func TestLeadsAndMembership(t *testing.T) {
	p := testProduct()
	if !p.IsLead("pm") || !p.IsLead("em") || p.IsLead("dev") {
		t.Fatalf("only the PM and the supervisor are product leads")
	}
	if !p.HasRole("dev", "backend-developer") || p.HasRole("dev", domain.RoleProductManager) {
		t.Fatalf("roles are product-specific memberships")
	}
}

func TestRoleTemplatesIncludeProductManagerAndSupervisor(t *testing.T) {
	ids := map[string]bool{}
	for _, r := range domain.RoleTemplates() {
		ids[r.ID] = true
	}
	if !ids[domain.RoleProductManager] || !ids[domain.RoleAssociateProductManager] || !ids[domain.RoleEngineeringManager] || !ids["qa-engineer"] {
		t.Fatalf("templates are missing standard roles: %v", ids)
	}
	for _, r := range domain.RoleTemplates() {
		if !r.Team.Valid() || domain.TemplateTeam(r.ID) != r.Team || r.Custom {
			t.Errorf("template %s needs a fixed team: %+v", r.ID, r)
		}
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{"Bill": "bill", "  Payments Ops!  ": "payments-ops", "Tech Lead (Wallet)": "tech-lead-wallet", "!!!": ""}
	for in, want := range cases {
		if got := domain.Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func itoa(i int) string { return strconv.Itoa(i) }
