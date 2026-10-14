package domain_test

import (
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
	if !ids[domain.RoleProductManager] || !ids[domain.RoleEngineeringManager] || !ids["qa-engineer"] {
		t.Fatalf("templates are missing standard roles: %v", ids)
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{"Bill": "bill", "  Payments Ops!  ": "payments-ops", "Tech Lead (Rewards)": "tech-lead-rewards", "!!!": ""}
	for in, want := range cases {
		if got := domain.Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}
