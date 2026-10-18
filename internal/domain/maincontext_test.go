package domain_test

import (
	"testing"

	"contexta/internal/domain"
)

func generate(items ...domain.Item) domain.MainContext {
	return domain.MainContextGenerator{}.Generate(domain.NewCatalog(testProduct(), items))
}

func section(t *testing.T, mc domain.MainContext, id domain.SectionID) domain.ContextSection {
	t.Helper()
	for _, s := range mc.Sections {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("section %s missing", id)
	return domain.ContextSection{}
}

func TestMainContextUsesOnlyActiveApprovedItems(t *testing.T) {
	deprecated := item("API-001", domain.CategoryAPIContract, 5)
	deprecated.Lifecycle = domain.LifecycleDeprecated
	archived := item("BR-009", domain.CategoryBusinessRule, 2)
	archived.Lifecycle = domain.LifecycleArchived

	mc := generate(item("GOAL-001", domain.CategoryProductGoal, 1), item("BR-001", domain.CategoryBusinessRule, 3), deprecated, archived)

	if len(mc.Sources) != 2 {
		t.Fatalf("expected 2 sources, got %+v", mc.Sources)
	}
	for _, s := range mc.Sources {
		if s.ItemID == "API-001" || s.ItemID == "BR-009" {
			t.Fatalf("%s is not active and must not be a source", s.ItemID)
		}
	}
	if got := section(t, mc, domain.SectionBusinessRule).Entries; len(got) != 1 || got[0].ItemID != "BR-001" || got[0].Version != 3 {
		t.Fatalf("business rules should contain BR-001 v3 only, got %+v", got)
	}
}

func TestMainContextRecordsSourceVersionsAndHashes(t *testing.T) {
	br := item("BR-001", domain.CategoryBusinessRule, 3)
	mc := generate(br)
	if len(mc.Sources) != 1 {
		t.Fatalf("expected one source")
	}
	src := mc.Sources[0]
	if src.ItemID != "BR-001" || src.Version != 3 || src.ContentHash != br.ContentHash() {
		t.Fatalf("unexpected source %+v", src)
	}
	if mc.Generator != domain.GeneratorName {
		t.Fatalf("generator must be recorded")
	}
}

func TestMainContextMarksMissingSectionsInsteadOfInventing(t *testing.T) {
	mc := generate(item("GOAL-001", domain.CategoryProductGoal, 1))

	if section(t, mc, domain.SectionPurpose).Missing {
		t.Fatalf("purpose has an approved goal")
	}
	for _, id := range []domain.SectionID{domain.SectionUsers, domain.SectionScope, domain.SectionBusinessRule, domain.SectionEngineering, domain.SectionBackend, domain.SectionClients, domain.SectionQA} {
		s := section(t, mc, id)
		if !s.Missing || len(s.Entries) != 0 {
			t.Errorf("%s should be missing with no entries, got %+v", id, s)
		}
	}
	gaps := map[domain.SectionID]bool{}
	for _, g := range mc.Gaps {
		if g.Kind == domain.GapEmptySection {
			gaps[g.Section] = true
		}
	}
	if !gaps[domain.SectionUsers] || gaps[domain.SectionPurpose] {
		t.Fatalf("gaps should list empty sections only: %+v", mc.Gaps)
	}
}

func TestMainContextGroupsCategoriesIntoSections(t *testing.T) {
	mc := generate(
		item("USER-001", domain.CategoryUserNeed, 1),
		item("DEC-001", domain.CategoryProductDecision, 1),
		item("DES-001", domain.CategoryUXDesign, 1),
		item("CONV-001", domain.CategoryCodingConventions, 1),
		item("DB-001", domain.CategoryDatabase, 1),
		item("NAV-001", domain.CategoryNavigation, 1),
		item("REQ-001", domain.CategoryAcceptanceCriteria, 1),
		item("QA-001", domain.CategoryQAScenario, 1),
	)
	want := map[domain.SectionID]string{
		domain.SectionUsers:        "USER-001",
		domain.SectionBusinessRule: "DEC-001",
		domain.SectionUX:           "DES-001",
		domain.SectionEngineering:  "CONV-001",
		domain.SectionBackend:      "DB-001",
		domain.SectionClients:      "NAV-001",
	}
	for id, itemID := range want {
		if e := section(t, mc, id).Entries; len(e) != 1 || e[0].ItemID != itemID {
			t.Errorf("%s should contain %s, got %+v", id, itemID, e)
		}
	}
	if e := section(t, mc, domain.SectionQA).Entries; len(e) != 2 {
		t.Errorf("QA and acceptance should contain REQ-001 and QA-001, got %+v", e)
	}
}

func TestMainContextReportsConflictsWithoutResolvingThem(t *testing.T) {
	br := item("BR-002", domain.CategoryBusinessRule, 3)
	br.Facts = []domain.Fact{{Key: "duplicate.window_minutes", Value: "10"}, {Key: "payment.max_hours", Value: "24"}}
	qa := item("QA-002", domain.CategoryQAScenario, 2)
	qa.Facts = []domain.Fact{{Key: "duplicate.window_minutes", Value: "5"}}
	api := item("API-002", domain.CategoryAPIContract, 4)
	api.Facts = []domain.Fact{{Key: "payment.max_hours", Value: " 24 "}} // same value, different spacing

	mc := generate(br, qa, api)
	if len(mc.Conflicts) != 1 {
		t.Fatalf("expected exactly one conflict, got %+v", mc.Conflicts)
	}
	c := mc.Conflicts[0]
	if c.Key != "duplicate.window_minutes" || len(c.Claims) != 2 {
		t.Fatalf("unexpected conflict %+v", c)
	}
	values := map[string]string{}
	for _, cl := range c.Claims {
		values[cl.ItemID] = cl.Value
	}
	if values["BR-002"] != "10" || values["QA-002"] != "5" {
		t.Fatalf("both claims must be kept as stated: %v", values)
	}
	// Both entries keep their own facts: nothing is overwritten.
	if e := section(t, mc, domain.SectionBusinessRule).Entries[0]; e.Facts[0].Value != "10" {
		t.Fatalf("BR-002's fact must stay 10")
	}
}

func TestMainContextSurfacesAssumptionsQuestionsAndValidationGaps(t *testing.T) {
	assumption := item("INT-002", domain.CategoryIntegration, 1)
	assumption.Epistemic = domain.EpistemicAssumption
	assumption.Assumptions = []string{"The provider deduplicates requests for 24 hours."}
	question := item("DEC-001", domain.CategoryProductDecision, 1)
	question.Epistemic = domain.EpistemicUnresolved
	question.OpenQuestions = []string{"May customers retry while processing?"}

	mc := generate(
		assumption,
		question,
		item("BR-002", domain.CategoryBusinessRule, 3),
		item("QA-002", domain.CategoryQAScenario, 1, rel(domain.RelationValidates, "BR-002", 2)),
	)

	if len(mc.Assumptions) != 1 || mc.Assumptions[0].ItemID != "INT-002" {
		t.Fatalf("assumption not surfaced: %+v", mc.Assumptions)
	}
	if len(mc.OpenQuestions) != 1 || mc.OpenQuestions[0].ItemID != "DEC-001" {
		t.Fatalf("open question not surfaced: %+v", mc.OpenQuestions)
	}
	foundDecision := false
	for _, e := range section(t, mc, domain.SectionBusinessRule).Entries {
		if e.ItemID == "DEC-001" {
			foundDecision = true
			if e.Epistemic != domain.EpistemicUnresolved {
				t.Fatalf("an unresolved decision must keep its epistemic state in the entry, got %s", e.Epistemic)
			}
		}
	}
	if !foundDecision {
		t.Fatalf("DEC-001 should appear under business rules and decisions")
	}
	kinds := map[string]domain.GapKind{}
	for _, g := range mc.Gaps {
		if g.ItemID != "" {
			kinds[g.ItemID] = g.Kind
		}
	}
	if kinds["INT-002"] != domain.GapMissingValidation || kinds["BR-002"] != domain.GapOutdatedValidation {
		t.Fatalf("validation gaps missing: %v", kinds)
	}
	if len(mc.StaleLinks) != 1 || mc.StaleLinks[0].From != "QA-002" {
		t.Fatalf("stale link not surfaced: %+v", mc.StaleLinks)
	}
}

func TestMainContextReportsCapabilitiesWithoutContext(t *testing.T) {
	mc := generate(item("BR-001", domain.CategoryBusinessRule, 1)) // only "payments" has context
	var billers *domain.CapabilityCoverage
	for i := range mc.Capabilities {
		if mc.Capabilities[i].CapabilityID == "billers" {
			billers = &mc.Capabilities[i]
		}
	}
	if billers == nil || len(billers.ItemIDs) != 0 {
		t.Fatalf("billers capability should have no items: %+v", mc.Capabilities)
	}
	found := false
	for _, g := range mc.Gaps {
		found = found || (g.Kind == domain.GapCapability && g.CapabilityID == "billers")
	}
	if !found {
		t.Fatalf("capability gap missing: %+v", mc.Gaps)
	}
}

func TestMainContextFingerprintIsDeterministicAndTracksChanges(t *testing.T) {
	base := []domain.Item{
		item("BR-001", domain.CategoryBusinessRule, 3),
		item("QA-001", domain.CategoryQAScenario, 1, rel(domain.RelationValidates, "BR-001", 2)),
	}
	a, b := generate(base...), generate(base...)
	if a.Fingerprint == "" || a.Fingerprint != b.Fingerprint {
		t.Fatalf("same input must give the same fingerprint")
	}

	bumped := []domain.Item{item("BR-001", domain.CategoryBusinessRule, 4), base[1]}
	if generate(bumped...).Fingerprint == a.Fingerprint {
		t.Fatalf("a new item version must change the fingerprint")
	}

	reverified := []domain.Item{base[0], item("QA-001", domain.CategoryQAScenario, 1, rel(domain.RelationValidates, "BR-001", 3))}
	if generate(reverified...).Fingerprint == a.Fingerprint {
		t.Fatalf("re-verifying (reconnecting) a link must change the fingerprint")
	}
}

func TestCoverageCountsSectionsWithApprovedContext(t *testing.T) {
	api := item("API-001", domain.CategoryAPIContract, 1)
	api.Platforms = []domain.Platform{domain.PlatformBackend}
	cov := generate(api, item("ARCH-001", domain.CategoryArchitecture, 1)).Coverage()

	// A backend-only product with capabilities covers Backend and Capabilities.
	if cov.Covered != 2 || cov.Total != len(domain.Sections) {
		t.Fatalf("expected 2 of %d sections covered, got %+v", len(domain.Sections), cov)
	}
	want := []domain.SectionID{domain.SectionPurpose, domain.SectionUsers, domain.SectionScope, domain.SectionBusinessRule,
		domain.SectionUX, domain.SectionEngineering, domain.SectionClients, domain.SectionQA}
	if len(cov.Missing) != len(want) {
		t.Fatalf("missing sections: got %v, want %v", cov.Missing, want)
	}
	for i, id := range want {
		if cov.Missing[i] != id {
			t.Fatalf("missing sections in display order: got %v, want %v", cov.Missing, want)
		}
	}
}
