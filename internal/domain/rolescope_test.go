package domain_test

import (
	"testing"

	"contexta/internal/domain"
)

func scopeGuide() domain.Guide {
	start := []string{"Start here"}
	return domain.Guide{Roles: []domain.RoleGuide{
		{Role: "backend-developer", Categories: []domain.Category{domain.CategoryAPIContract, domain.CategoryArchitecture}, Start: start},
		{Role: "qa-engineer", Categories: []domain.Category{domain.CategoryQAScenario}, Start: start},
		{Role: domain.GeneralRole, Categories: []domain.Category{domain.CategoryTechnicalDecision}, Start: start},
	}}
}

func scopeWith(t *testing.T, p domain.Product, g domain.Guide, roleID string, items ...domain.Item) domain.RoleScope {
	t.Helper()
	c := domain.NewCatalog(p, items)
	role, ok := p.Role(roleID)
	if !ok {
		t.Fatalf("no role %s", roleID)
	}
	return domain.ScopeRole(c, domain.MainContextGenerator{}.Generate(c), g, role)
}

func scope(t *testing.T, roleID string, items ...domain.Item) domain.RoleScope {
	t.Helper()
	return scopeWith(t, testProduct(), scopeGuide(), roleID, items...)
}

// ownedBy gives an item to another person and role.
func ownedBy(it domain.Item, person, role string) domain.Item {
	it.Owner = domain.Owner{PersonID: person, RoleID: role}
	return it
}

func contextIDs(sc domain.RoleScope) []string {
	ids := make([]string, len(sc.Context))
	for i, it := range sc.Context {
		ids[i] = it.ID
	}
	return ids
}

func dependency(t *testing.T, sc domain.RoleScope, id string) domain.Dependency {
	t.Helper()
	for _, d := range sc.Dependencies {
		if d.Item.ID == id {
			return d
		}
	}
	t.Fatalf("%s is not a dependency: %+v", id, sc.Dependencies)
	return domain.Dependency{}
}

func equalIDs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestRoleContextComesFromGuidePlatformAndOwnership(t *testing.T) {
	api := ownedBy(item("API-001", domain.CategoryAPIContract, 1), "em", domain.RoleEngineeringManager)
	api.Platforms = []domain.Platform{domain.PlatformBackend}
	arch := ownedBy(item("ARCH-001", domain.CategoryArchitecture, 2), "em", domain.RoleEngineeringManager)
	iosAPI := ownedBy(item("API-002", domain.CategoryAPIContract, 1), "em", domain.RoleEngineeringManager)
	iosAPI.Platforms = []domain.Platform{domain.PlatformIOS}
	owned := item("DB-001", domain.CategoryDatabase, 1) // not in the guide, but owned by the backend developer
	archived := ownedBy(item("API-009", domain.CategoryAPIContract, 1), "em", domain.RoleEngineeringManager)
	archived.Lifecycle = domain.LifecycleArchived

	sc := scope(t, "backend-developer", owned, iosAPI, arch, api, archived, item("BR-001", domain.CategoryBusinessRule, 1))

	// Guide categories in priority order, then owned items; other platforms,
	// other categories and archived items are left out.
	if want := []string{"API-001", "ARCH-001", "DB-001"}; !equalIDs(contextIDs(sc), want) {
		t.Fatalf("role context: got %v, want %v", contextIDs(sc), want)
	}
	if sc.Platform != domain.PlatformBackend || sc.Fallback || len(sc.Categories) != 2 {
		t.Fatalf("backend developer scope: %+v", sc)
	}
}

func TestCustomRolesUseTheGeneralGuideWithoutPlatform(t *testing.T) {
	p := testProduct()
	p.Roles = append(p.Roles, domain.RoleDef{ID: "payments-ops", Name: "Payments Ops", Custom: true})
	td := ownedBy(item("TD-001", domain.CategoryTechnicalDecision, 1), "em", domain.RoleEngineeringManager)
	td.Platforms = []domain.Platform{domain.PlatformIOS}

	sc := scopeWith(t, p, scopeGuide(), "payments-ops", td, item("API-001", domain.CategoryAPIContract, 1))
	if !sc.Fallback || sc.Platform != "" || !equalIDs(contextIDs(sc), []string{"TD-001"}) {
		t.Fatalf("a custom role uses the general guide and every platform: %+v", sc)
	}
}

func TestDependenciesAreOneHopBothWaysPlusConflictPartners(t *testing.T) {
	api := ownedBy(item("API-001", domain.CategoryAPIContract, 1,
		rel(domain.RelationDependsOn, "DB-001", 1), rel(domain.RelationDependsOn, "DATA-009", 1)), "em", domain.RoleEngineeringManager)
	api.Facts = []domain.Fact{{Key: "provider.timeout_seconds", Value: "3"}}
	db := ownedBy(item("DB-001", domain.CategoryDatabase, 2, rel(domain.RelationDependsOn, "GOAL-001", 1)), "em", domain.RoleEngineeringManager)
	qa := item("QA-001", domain.CategoryQAScenario, 1, rel(domain.RelationValidates, "API-001", 1))
	qa.Assumptions = []string{"Sandbox data is reset nightly."}
	td := ownedBy(item("TD-001", domain.CategoryTechnicalDecision, 1), "em", domain.RoleEngineeringManager)
	td.Facts = []domain.Fact{{Key: "provider.timeout_seconds", Value: "5"}}
	goal := item("GOAL-001", domain.CategoryProductGoal, 1) // two hops away
	goal.OpenQuestions = []string{"Which markets first?"}
	archived := ownedBy(item("DATA-009", domain.CategoryDataModel, 1), "em", domain.RoleEngineeringManager)
	archived.Lifecycle = domain.LifecycleArchived

	sc := scope(t, "backend-developer", api, db, qa, td, goal, archived)

	var deps []string
	for _, d := range sc.Dependencies {
		deps = append(deps, d.Item.ID)
	}
	if want := []string{"DB-001", "QA-001", "TD-001"}; !equalIDs(deps, want) {
		t.Fatalf("dependencies: got %v, want %v", deps, want)
	}
	if d := dependency(t, sc, "DB-001"); len(d.Links) != 1 || d.Links[0].From != "API-001" || d.Links[0].Type != domain.RelationDependsOn || !d.Links[0].Stale {
		t.Fatalf("DB-001 is a stale dependency of API-001: %+v", d)
	}
	if d := dependency(t, sc, "QA-001"); len(d.Links) != 1 || d.Links[0].To != "API-001" || d.Links[0].Type != domain.RelationValidates {
		t.Fatalf("QA-001 validates API-001: %+v", d)
	}
	if d := dependency(t, sc, "TD-001"); len(d.Links) != 0 || !equalIDs(d.Conflicts, []string{"provider.timeout_seconds"}) {
		t.Fatalf("TD-001 contradicts API-001: %+v", d)
	}

	f := sc.Findings
	if len(f.Conflicts) != 1 || f.Conflicts[0].Key != "provider.timeout_seconds" {
		t.Fatalf("the conflict involves the role: %+v", f.Conflicts)
	}
	if len(f.Assumptions) != 1 || f.Assumptions[0].ItemID != "QA-001" {
		t.Fatalf("assumptions of dependencies are findings: %+v", f.Assumptions)
	}
	if len(f.OpenQuestions) != 0 {
		t.Fatalf("questions on unrelated items are not: %+v", f.OpenQuestions)
	}
	if len(f.StaleLinks) != 1 || f.StaleLinks[0].To != "DB-001" {
		t.Fatalf("stale links involving the role are findings: %+v", f.StaleLinks)
	}
}

func TestRoleFingerprintsChangeOnlyWithWhatTheRoleUses(t *testing.T) {
	api := ownedBy(item("API-001", domain.CategoryAPIContract, 1, rel(domain.RelationDependsOn, "DB-001", 1)), "em", domain.RoleEngineeringManager)
	db := ownedBy(item("DB-001", domain.CategoryDatabase, 1), "em", domain.RoleEngineeringManager)
	br := item("BR-001", domain.CategoryBusinessRule, 1)
	base := scope(t, "backend-developer", api, db, br)

	unrelated := br
	unrelated.Version, unrelated.Summary = 2, "Changed."
	if sc := scope(t, "backend-developer", api, db, unrelated); sc.RoleFingerprint != base.RoleFingerprint || sc.DependencyFingerprint != base.DependencyFingerprint {
		t.Fatalf("an unrelated change must not change the fingerprints")
	}

	changed := api
	changed.Version, changed.Summary = 2, "Changed."
	if sc := scope(t, "backend-developer", changed, db, br); sc.RoleFingerprint == base.RoleFingerprint || sc.DependencyFingerprint != base.DependencyFingerprint {
		t.Fatalf("a role-context change changes the role fingerprint only")
	}

	dep := db
	dep.Version, dep.Summary = 2, "Changed."
	if sc := scope(t, "backend-developer", api, dep, br); sc.RoleFingerprint != base.RoleFingerprint || sc.DependencyFingerprint == base.DependencyFingerprint {
		t.Fatalf("a dependency change changes the dependency fingerprint only")
	}

	g := scopeGuide()
	g.Roles[0].Categories = append(g.Roles[0].Categories, domain.CategoryCaching)
	if sc := scopeWith(t, testProduct(), g, "backend-developer", api, db, br); sc.RoleFingerprint == base.RoleFingerprint {
		t.Fatalf("a role-guide change changes the role fingerprint")
	}
}

func readingIDs(sc domain.RoleScope) []string {
	ids := make([]string, len(sc.Reading))
	for i, d := range sc.Reading {
		ids[i] = d.Item.ID
	}
	return ids
}

// readsGuide lets the backend developer read business rules and screen
// behavior, and lists the API contract it already writes.
func readsGuide() domain.Guide {
	g := scopeGuide()
	g.Roles[0].Reads = []domain.Category{domain.CategoryBusinessRule, domain.CategoryClientBehavior, domain.CategoryAPIContract}
	return g
}

func TestWhatARoleReadsIsKeptApartFromItsDependencies(t *testing.T) {
	api := ownedBy(item("API-001", domain.CategoryAPIContract, 1, rel(domain.RelationDependsOn, "BR-001", 1)), "em", domain.RoleEngineeringManager)
	api.Platforms = []domain.Platform{domain.PlatformBackend}
	br := item("BR-001", domain.CategoryBusinessRule, 1)
	iosRule := item("BR-002", domain.CategoryBusinessRule, 1)
	iosRule.Platforms = []domain.Platform{domain.PlatformIOS}
	iosRule.OpenQuestions = []string{"Does iOS round amounts?"}
	screen := ownedBy(item("CLI-001", domain.CategoryClientBehavior, 1), "android-dev", "android-developer")
	screen.Platforms = []domain.Platform{domain.PlatformAndroid}
	qa := item("QA-001", domain.CategoryQAScenario, 1, rel(domain.RelationValidates, "API-001", 1))
	design := item("DES-001", domain.CategoryUXDesign, 1)
	iosAPI := ownedBy(item("API-002", domain.CategoryAPIContract, 1), "em", domain.RoleEngineeringManager)
	iosAPI.Platforms = []domain.Platform{domain.PlatformIOS}

	sc := scopeWith(t, testProduct(), readsGuide(), "backend-developer", api, br, iosRule, screen, qa, design, iosAPI)

	if !equalIDs(contextIDs(sc), []string{"API-001"}) {
		t.Fatalf("R is unchanged: %v", contextIDs(sc))
	}
	// N: every platform, in the order the guide lists the categories; a
	// category the role writes is never read, so iOS's API-002 stays out.
	if want := []string{"BR-001", "BR-002", "CLI-001"}; !equalIDs(readingIDs(sc), want) {
		t.Fatalf("N: got %v, want %v", readingIDs(sc), want)
	}
	if len(sc.Reads) != 3 || sc.Reading[0].Item.ID != "BR-001" || len(sc.Reading[0].Links) != 1 || sc.Reading[0].Links[0].From != "API-001" {
		t.Fatalf("an item the role reads keeps its link to R: %+v", sc.Reading)
	}
	var deps []string
	for _, d := range sc.Dependencies {
		deps = append(deps, d.Item.ID)
	}
	if !equalIDs(deps, []string{"QA-001"}) {
		t.Fatalf("D leaves out R and N: %v", deps)
	}
	var summarized []string
	for _, d := range sc.Summarized() {
		summarized = append(summarized, d.Item.ID)
	}
	if !equalIDs(summarized, []string{"BR-001", "BR-002", "CLI-001", "QA-001"}) {
		t.Fatalf("N, then D: %v", summarized)
	}
	if q := sc.Findings.OpenQuestions; len(q) != 1 || q[0].ItemID != "BR-002" {
		t.Fatalf("findings about N are included: %+v", q)
	}

	// Each group has its own fingerprint.
	changed := iosRule
	changed.Version, changed.Summary = 2, "Changed."
	next := scopeWith(t, testProduct(), readsGuide(), "backend-developer", api, br, changed, screen, qa, design, iosAPI)
	if next.ReadingFingerprint == sc.ReadingFingerprint || next.RoleFingerprint != sc.RoleFingerprint || next.DependencyFingerprint != sc.DependencyFingerprint {
		t.Fatal("a change to an item the role reads changes the reading fingerprint only")
	}
	unrelated := design
	unrelated.Version, unrelated.Summary = 2, "Changed."
	if again := scopeWith(t, testProduct(), readsGuide(), "backend-developer", api, br, iosRule, screen, qa, unrelated, iosAPI); again.ReadingFingerprint != sc.ReadingFingerprint {
		t.Fatal("an item outside the scope doesn't change it")
	}
	if none := scope(t, "backend-developer", api, br, qa); len(none.Reading) != 0 || len(none.Dependencies) != 2 {
		t.Fatalf("without reads, a linked business rule is a dependency, as before: %+v", none.Dependencies)
	}
}
