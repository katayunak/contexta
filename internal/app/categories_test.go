package app_test

import (
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

func TestWholeProductEngineeringContext(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	conventions := fields(domain.CategoryCodingConventions, "Naming conventions")
	conventions.Capability = ""
	id := approveNew(t, svc, "daniel", conventions)
	if id != "CONV-001" {
		t.Fatalf("coding conventions use the CONV prefix, got %s", id)
	}

	mc, err := svc.MainContext(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	eng := section(t, mc, domain.SectionEngineering)
	if eng.Missing || len(eng.Entries) != 1 || eng.Entries[0].ItemID != id || eng.Entries[0].Capability != "" {
		t.Fatalf("whole-product conventions belong in engineering practices: %+v", eng)
	}
	for _, c := range mc.Capabilities {
		for _, itemID := range c.ItemIDs {
			if itemID == id {
				t.Fatalf("a whole-product item does not count toward capability %s", c.ID)
			}
		}
	}

	whole, _ := svc.ListItems(ctx, "bill", app.ItemFilter{Capability: "_none"})
	payments, _ := svc.ListItems(ctx, "bill", app.ItemFilter{Capability: "payments"})
	if whole.Total != 1 || whole.Items[0].ID != id || payments.Total != 0 {
		t.Fatalf("capability filter: whole=%+v payments=%+v", whole.Items, payments.Items)
	}
	ov, _ := svc.Overview(ctx, "bill")
	if len(ov.Issues) != 0 {
		t.Fatalf("no capability is not an unknown capability: %+v", ov.Issues)
	}
}

func TestCategoryGroupsRouteReviews(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)

	ux := submit(t, svc, "lena", draft(t, svc, "lena", fields(domain.CategoryUXDesign, "Outcome screens")).ID)
	if ux.Reviewer == nil || ux.Reviewer.ID != "maya" {
		t.Fatalf("UI/UX design is product context, reviewed by the PM: %+v", ux.Reviewer)
	}
	db := submit(t, svc, "daniel", draft(t, svc, "daniel", fields(domain.CategoryDatabase, "Payments schema")).ID)
	if db.Reviewer == nil || db.Reviewer.ID != "marcus" || db.ItemID != "DB-001" {
		t.Fatalf("database context is technical, reviewed by the supervisor: %s %+v", db.ItemID, db.Reviewer)
	}
	plan := fields(domain.CategoryTestPlan, "Release 1 test plan")
	c, err := svc.CreateContribution(ctx, "amara", "bill", app.ContributionInput{Item: plan, RequestedReviewerID: "daniel"})
	if err != nil {
		t.Fatal(err)
	}
	c = submit(t, svc, "amara", c.ID)
	if c.Reviewer == nil || c.Reviewer.ID != "daniel" {
		t.Fatalf("QA context goes to the requested reviewer: %+v", c.Reviewer)
	}
}
