package domain_test

import (
	"strings"
	"testing"

	"contexta/internal/domain"
)

func TestCatalogFlagsStaleLinkWhenTargetMovesPastPin(t *testing.T) {
	c := domain.NewCatalog(testProduct(), []domain.Item{
		item("BR-001", domain.CategoryBusinessRule, 3),
		item("QA-001", domain.CategoryQAScenario, 1, rel(domain.RelationValidates, "BR-001", 2)),
	})

	stale := c.StaleLinks()
	if len(stale) != 1 {
		t.Fatalf("expected 1 stale link, got %d", len(stale))
	}
	l := stale[0]
	if l.From != "QA-001" || l.To != "BR-001" || l.PinnedVersion != 2 || l.CurrentVersion != 3 {
		t.Fatalf("unexpected stale link %+v", l)
	}
	if !strings.Contains(l.StaleReason(), "changed from v2 to v3") {
		t.Fatalf("stale reason should explain the version change, got %q", l.StaleReason())
	}
	if c.StaleCount("QA-001") != 1 {
		t.Fatalf("QA-001 should have one stale link")
	}
}

func TestCatalogCurrentPinIsNotStale(t *testing.T) {
	c := domain.NewCatalog(testProduct(), []domain.Item{
		item("BR-001", domain.CategoryBusinessRule, 3),
		item("QA-001", domain.CategoryQAScenario, 1, rel(domain.RelationValidates, "BR-001", 3)),
	})
	if n := len(c.StaleLinks()); n != 0 {
		t.Fatalf("expected no stale links, got %d", n)
	}
}

func TestCatalogDeprecatedDependentsNeverGoStale(t *testing.T) {
	legacy := item("API-001", domain.CategoryAPIContract, 5, rel(domain.RelationImplements, "BR-001", 1))
	legacy.Lifecycle = domain.LifecycleDeprecated
	c := domain.NewCatalog(testProduct(), []domain.Item{item("BR-001", domain.CategoryBusinessRule, 3), legacy})
	if n := len(c.StaleLinks()); n != 0 {
		t.Fatalf("deprecated items make no claims and must not go stale, got %d stale links", n)
	}
}

func TestCatalogReportsIssuesInsteadOfFailing(t *testing.T) {
	archived := item("BR-009", domain.CategoryBusinessRule, 1)
	archived.Lifecycle = domain.LifecycleArchived
	outsider := item("ARCH-001", domain.CategoryArchitecture, 1)
	outsider.Owner = domain.Owner{PersonID: "stranger", RoleID: "backend-developer"}

	c := domain.NewCatalog(testProduct(), []domain.Item{
		item("API-001", domain.CategoryAPIContract, 1,
			rel(domain.RelationDependsOn, "INT-404", 1), // broken
			rel(domain.RelationDependsOn, "BR-009", 1),  // archived target
		),
		item("API-002", domain.CategoryAPIContract, 1, rel(domain.RelationDependsOn, "API-001", 7)), // pin from the future
		archived,
		outsider,
	})

	kinds := map[domain.IssueKind]string{}
	for _, is := range c.Issues() {
		kinds[is.Kind] = is.ItemID
	}
	for kind, itemID := range map[domain.IssueKind]string{
		domain.IssueBrokenLink:     "API-001",
		domain.IssueInactiveTarget: "API-001",
		domain.IssueInvalidPin:     "API-002",
		domain.IssueOwnerNotMember: "ARCH-001",
	} {
		if kinds[kind] != itemID {
			t.Errorf("expected %s issue on %s, got issues %v", kind, itemID, c.Issues())
		}
	}
	if len(c.Items()) != 4 {
		t.Fatalf("items with issues must stay in the catalog, got %d", len(c.Items()))
	}
}

func TestCatalogValidationIsDerivedFromQAScenarios(t *testing.T) {
	c := domain.NewCatalog(testProduct(), []domain.Item{
		item("BR-001", domain.CategoryBusinessRule, 2),
		item("BR-002", domain.CategoryBusinessRule, 3),
		item("BR-003", domain.CategoryBusinessRule, 1),
		item("ARCH-001", domain.CategoryArchitecture, 1),
		item("QA-001", domain.CategoryQAScenario, 1, rel(domain.RelationValidates, "BR-001", 2)),
		item("QA-002", domain.CategoryQAScenario, 1, rel(domain.RelationValidates, "BR-002", 2)),
	})
	cases := map[string]domain.ValidationState{
		"BR-001":   domain.ValidationValidated,
		"BR-002":   domain.ValidationOutdated,
		"BR-003":   domain.ValidationUnvalidated,
		"ARCH-001": domain.ValidationNotApplicable,
	}
	for id, want := range cases {
		if got := c.Validation(id).State; got != want {
			t.Errorf("%s: validation %s, want %s", id, got, want)
		}
	}
	if got := c.Validation("BR-002").OutdatedBy; len(got) != 1 || got[0] != "QA-002" {
		t.Errorf("BR-002 should be outdated by QA-002, got %v", got)
	}
}

func TestCheckRelationTargetsRequiresApprovedActiveItems(t *testing.T) {
	archived := item("BR-009", domain.CategoryBusinessRule, 1)
	archived.Lifecycle = domain.LifecycleArchived
	c := domain.NewCatalog(testProduct(), []domain.Item{item("BR-001", domain.CategoryBusinessRule, 1), archived})

	ok := item("API-001", domain.CategoryAPIContract, 1, rel(domain.RelationImplements, "BR-001", 1))
	if err := c.CheckRelationTargets(ok); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	bad := item("API-001", domain.CategoryAPIContract, 1,
		rel(domain.RelationImplements, "BR-404", 1),
		rel(domain.RelationDependsOn, "BR-009", 1))
	fields := fieldErrors(t, c.CheckRelationTargets(bad))
	if _, ok := fields["relations[0].target"]; !ok {
		t.Errorf("unknown target should be rejected: %v", fields)
	}
	if _, ok := fields["relations[1].target"]; !ok {
		t.Errorf("archived target should be rejected: %v", fields)
	}
}
