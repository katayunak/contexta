package domain_test

import (
	"errors"
	"reflect"
	"testing"

	"contexta/internal/domain"
)

// impactCatalog: INT-001 ← API-002 ← WEB-001, INT-001 ← QA-003 (validates),
// INT-001 ← OPS-001 (stale pin), and a deprecated item that still points at INT-001.
func impactCatalog() *domain.Catalog {
	legacy := item("API-001", domain.CategoryAPIContract, 5, rel(domain.RelationDependsOn, "INT-001", 4))
	legacy.Lifecycle = domain.LifecycleDeprecated
	web := item("WEB-001", domain.CategoryClientBehavior, 2, rel(domain.RelationDependsOn, "API-002", 4))
	web.Owner = domain.Owner{PersonID: "designer", RoleID: "designer"}
	return domain.NewCatalog(testProduct(), []domain.Item{
		item("INT-001", domain.CategoryIntegration, 4),
		item("API-002", domain.CategoryAPIContract, 4, rel(domain.RelationDependsOn, "INT-001", 4)),
		web,
		item("QA-003", domain.CategoryQAScenario, 2, rel(domain.RelationValidates, "INT-001", 4)),
		item("OPS-001", domain.CategoryOperations, 2, rel(domain.RelationDependsOn, "INT-001", 3)),
		legacy,
	})
}

func ids(hops []domain.ImpactHop) []string {
	out := []string{}
	for _, h := range hops {
		out = append(out, h.ItemID)
	}
	return out
}

func TestImpactSeparatesDirectFromIndirectDependents(t *testing.T) {
	r, err := domain.AnalyzeImpact(impactCatalog(), "INT-001", 4)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(r.Direct); !reflect.DeepEqual(got, []string{"API-002", "OPS-001", "QA-003"}) {
		t.Fatalf("direct dependents: %v", got)
	}
	if got := ids(r.Indirect); !reflect.DeepEqual(got, []string{"WEB-001"}) {
		t.Fatalf("indirect dependents: %v", got)
	}
	if !reflect.DeepEqual(r.Indirect[0].Path, []string{"INT-001", "API-002", "WEB-001"}) {
		t.Fatalf("indirect path should explain the connection: %v", r.Indirect[0].Path)
	}
}

func TestImpactListsOwnersQAAndStaleLinks(t *testing.T) {
	r, _ := domain.AnalyzeImpact(impactCatalog(), "INT-001", 4)

	if !reflect.DeepEqual(r.QAScenarios, []string{"QA-003"}) {
		t.Fatalf("QA scenarios: %v", r.QAScenarios)
	}
	owners := map[string][]string{}
	for _, o := range r.Owners {
		owners[o.PersonID] = o.ItemIDs
	}
	if len(owners["dev"]) != 2 || len(owners["designer"]) != 1 || len(owners["qa"]) != 1 {
		t.Fatalf("owners grouped incorrectly: %v", owners)
	}
	if len(r.StaleLinks) != 1 || r.StaleLinks[0].From != "OPS-001" {
		t.Fatalf("existing stale link should be reported: %+v", r.StaleLinks)
	}
}

func TestImpactProjectsLinksThatWillGoStale(t *testing.T) {
	r, _ := domain.AnalyzeImpact(impactCatalog(), "INT-001", 4)
	projected := map[string]domain.Link{}
	for _, l := range r.ProjectedStale {
		projected[l.From] = l
	}
	// API-002 and QA-003 are pinned to v4 today and will be stale once v5 is approved.
	// OPS-001 is already stale; the deprecated API-001 makes no claims.
	if len(projected) != 2 || projected["API-002"].CurrentVersion != 5 || !projected["QA-003"].Stale {
		t.Fatalf("unexpected projected stale links: %+v", r.ProjectedStale)
	}
	if _, ok := projected["API-001"]; ok {
		t.Fatalf("deprecated items are not affected")
	}
}

func TestImpactRespectsDepthAndUnknownItems(t *testing.T) {
	r, _ := domain.AnalyzeImpact(impactCatalog(), "INT-001", 1)
	if len(r.Indirect) != 0 {
		t.Fatalf("depth 1 should only return direct dependents")
	}
	if _, err := domain.AnalyzeImpact(impactCatalog(), "INT-404", 4); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestDiffFacts(t *testing.T) {
	before := []domain.Fact{{Key: "provider.submit_timeout_seconds", Value: "5"}, {Key: "provider.max_retries", Value: "2"}, {Key: "old", Value: "x"}}
	after := []domain.Fact{{Key: "provider.submit_timeout_seconds", Value: "8"}, {Key: "provider.max_retries", Value: "2"}, {Key: "new", Value: "y"}}
	got := domain.DiffFacts(before, after)
	want := []domain.FactChange{
		{Key: "new", After: "y"},
		{Key: "old", Before: "x"},
		{Key: "provider.submit_timeout_seconds", Before: "5", After: "8"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DiffFacts = %+v, want %+v", got, want)
	}
}
