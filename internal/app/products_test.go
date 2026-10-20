package app_test

import (
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

func TestCreateProductSetsUpLeadershipRolesAndMainContext(t *testing.T) {
	svc, _ := newService(t)
	p := createBill(t, svc)

	if p.ID != "bill" || p.ProductManager.ID != "maya" || p.Supervisor.ID != "marcus" || p.SupervisorTitle != "Engineering Manager" {
		t.Fatalf("unexpected product %+v", p)
	}
	if len(p.Brief.Goals) != 1 {
		t.Fatalf("blank goals should be dropped: %v", p.Brief.Goals)
	}
	roles := map[string]bool{}
	for _, r := range p.Roles {
		roles[r.ID] = true
	}
	for _, r := range []string{domain.RoleProductManager, domain.RoleEngineeringManager, "backend-developer", "qa-engineer", "designer"} {
		if !roles[r] {
			t.Errorf("role template %s missing", r)
		}
	}
	if len(p.Team) != 5 || !p.Team[0].IsProductManager || !p.Team[1].IsSupervisor {
		t.Fatalf("team should list the PM first, then the supervisor: %+v", p.Team)
	}

	mc, err := svc.MainContext(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	if mc.Revision != 1 || len(mc.Sources) != 0 || mc.Trigger != "Product created" {
		t.Fatalf("a new product starts with an empty main context, revision 1: %+v", mc)
	}
	if !section(t, mc, domain.SectionPurpose).Missing || len(mc.Capabilities) != 2 || !mc.Capabilities[0].Missing {
		t.Fatalf("all sections and capabilities should be reported as missing")
	}
	kinds := activityKinds(t, svc)
	if !containsKind(kinds, domain.ActivityProductCreated) || !containsKind(kinds, domain.ActivityMainContextGenerated) {
		t.Fatalf("product creation and generation must be recorded: %v", kinds)
	}
}

func TestCreateProductValidation(t *testing.T) {
	svc, _ := newService(t)

	_, err := svc.CreateProduct(ctx, "", app.CreateProductInput{Name: "Bill"})
	requireErr(t, err, domain.ErrUnauthenticated)

	_, err = svc.CreateProduct(ctx, "maya", app.CreateProductInput{})
	for _, f := range []string{"name", "description", "brief.problem", "brief.targetUsers", "brief.goals", "productManagerId", "supervisorId"} {
		requireField(t, err, f)
	}

	_, err = svc.CreateProduct(ctx, "maya", app.CreateProductInput{
		Name: "Bill", Description: "d", Problem: "p", TargetUsers: "u", Goals: []string{"g"},
		ProductManagerID: "maya", SupervisorID: "maya",
	})
	requireField(t, err, "supervisorId")

	createBill(t, svc)
	_, err = svc.CreateProduct(ctx, "maya", app.CreateProductInput{
		Name: "bill", Description: "d", Problem: "p", TargetUsers: "u", Goals: []string{"g"},
		ProductManagerID: "maya", SupervisorID: "marcus",
	})
	requireErr(t, err, domain.ErrConflict)
}

func TestPeopleHoldDifferentRolesInDifferentProducts(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	wallet, err := svc.CreateProduct(ctx, "noah", app.CreateProductInput{
		Name: "Wallet", Description: "Keep cards in one place.", Problem: "Cards get lost.", TargetUsers: "Card holders.",
		Goals: []string{"Store cards"}, ProductManagerID: "noah", SupervisorID: "daniel", SupervisorTitle: "Tech Lead",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateRole(ctx, "noah", wallet.ID, app.RoleInput{Name: "Tech Lead", Description: "Leads Wallet engineering."}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetMember(ctx, "noah", wallet.ID, "daniel", app.MemberInput{Roles: []string{"tech-lead", "backend-developer"}}); err != nil {
		t.Fatal(err)
	}

	people, err := svc.ListPeople(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var daniel app.PersonView
	for _, p := range people {
		if p.ID == "daniel" {
			daniel = p
		}
	}
	roles := map[string][]string{}
	supervises := map[string]bool{}
	for _, pp := range daniel.Products {
		for _, r := range pp.Roles {
			roles[pp.ProductID] = append(roles[pp.ProductID], r.ID)
		}
		supervises[pp.ProductID] = pp.IsSupervisor
	}
	if len(roles["bill"]) != 1 || roles["bill"][0] != "backend-developer" || supervises["bill"] {
		t.Fatalf("Daniel is a Backend Developer in Bill: %+v", daniel.Products)
	}
	if len(roles["wallet"]) != 2 || !supervises["wallet"] {
		t.Fatalf("Daniel is Tech Lead and supervisor in Wallet: %+v", daniel.Products)
	}
}

func TestOnlyLeadsGovernTheTeamAndOnlyThePMOwnsTheBrief(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	_, err := svc.SetMember(ctx, "daniel", "bill", "noah", app.MemberInput{Roles: []string{"qa-engineer"}})
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.CreateRole(ctx, "daniel", "bill", app.RoleInput{Name: "Analyst"})
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.AddCapability(ctx, "amara", "bill", app.CapabilityInput{Name: "Refunds"})
	requireErr(t, err, domain.ErrForbidden)

	brief := app.BriefInput{Name: "Bill", Description: "Pay bills.", Problem: "Late fees.", TargetUsers: "Customers.", Goals: []string{"Pay on time", "Fewer calls"}}
	_, err = svc.UpdateBrief(ctx, "marcus", "bill", brief)
	requireErr(t, err, domain.ErrForbidden)
	p, err := svc.UpdateBrief(ctx, "maya", "bill", brief)
	if err != nil || len(p.Brief.Goals) != 2 {
		t.Fatalf("the PM edits the brief: %v %+v", err, p.Brief)
	}

	if _, err := svc.CreateRole(ctx, "marcus", "bill", app.RoleInput{Name: "Payments Analyst"}); err != nil {
		t.Fatalf("the supervisor can add roles: %v", err)
	}
	_, err = svc.CreateRole(ctx, "maya", "bill", app.RoleInput{Name: "payments analyst"})
	requireErr(t, err, domain.ErrConflict)
}

func TestTeamInvariants(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	_, err := svc.SetMember(ctx, "marcus", "bill", "maya", app.MemberInput{Roles: []string{"designer"}})
	requireField(t, err, "roles")
	_, err = svc.SetMember(ctx, "maya", "bill", "noah", app.MemberInput{Roles: []string{"astronaut"}})
	requireField(t, err, "roles")
	_, err = svc.RemoveMember(ctx, "maya", "bill", "marcus")
	requireErr(t, err, domain.ErrConflict)

	approveNew(t, svc, "daniel", fields(domain.CategoryArchitecture, "Payment service"))
	_, err = svc.RemoveMember(ctx, "maya", "bill", "daniel")
	requireErr(t, err, domain.ErrConflict) // still owns ARCH-001

	if _, err := svc.RemoveMember(ctx, "maya", "bill", "lena"); err != nil {
		t.Fatalf("members without responsibilities can be removed: %v", err)
	}
}

func TestLeadershipChangesKeepThePMRole(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	_, err := svc.SetLeadership(ctx, "daniel", "bill", app.LeadershipInput{ProductManagerID: "daniel", SupervisorID: "marcus"})
	requireErr(t, err, domain.ErrForbidden)

	p, err := svc.SetLeadership(ctx, "maya", "bill", app.LeadershipInput{ProductManagerID: "noah", SupervisorID: "marcus", SupervisorTitle: "Director of Engineering"})
	if err != nil {
		t.Fatal(err)
	}
	if p.ProductManager.ID != "noah" || p.SupervisorTitle != "Director of Engineering" {
		t.Fatalf("leadership not updated: %+v", p)
	}
	for _, m := range p.Team {
		if m.Person.ID == "noah" {
			if len(m.Roles) != 1 || m.Roles[0].ID != domain.RoleProductManager || !m.IsProductManager {
				t.Fatalf("the new PM joins with the Product Manager role: %+v", m)
			}
			return
		}
	}
	t.Fatalf("the new PM should be a member")
}

func TestAddingACapabilityRegeneratesTheMainContext(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	before, _ := svc.MainContext(ctx, "bill")
	if _, err := svc.AddCapability(ctx, "marcus", "bill", app.CapabilityInput{Name: "Refunds"}); err != nil {
		t.Fatal(err)
	}
	after, _ := svc.MainContext(ctx, "bill")
	if after.Revision != before.Revision+1 || len(after.Capabilities) != 3 {
		t.Fatalf("capabilities are part of the main context: before r%d after r%d %+v", before.Revision, after.Revision, after.Capabilities)
	}
}

func TestCreatePerson(t *testing.T) {
	svc, _ := newService(t)
	p, err := svc.CreatePerson(ctx, app.PersonInput{Name: "Maya Chen", Email: "maya.two@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "maya-chen" {
		t.Fatalf("ID derived from the name, got %s", p.ID)
	}
	_, err = svc.CreatePerson(ctx, app.PersonInput{Name: "Another", Email: "maya.two@example.com"})
	requireErr(t, err, domain.ErrConflict)
	_, err = svc.CreatePerson(ctx, app.PersonInput{Name: "Bad Email", Email: "not-an-email"})
	requireField(t, err, "email")
}
