package domain_test

import (
	"testing"

	"contexta/internal/domain"
)

func TestDraftValidationIsRelaxedButSubmissionIsStrict(t *testing.T) {
	draft := domain.Item{ID: "BR-004", Product: "bill", Category: domain.CategoryBusinessRule, Title: "Saved biller limit"}
	if err := draft.ValidateDraft(); err != nil {
		t.Fatalf("a titled draft should be valid, got %v", err)
	}
	fields := fieldErrors(t, draft.Validate())
	for _, f := range []string{"summary", "owner.person", "owner.role", "version", "provenance.author", "updated.at"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("strict validation should require %s, got %v", f, fields)
		}
	}
	if _, ok := fields["capability"]; ok {
		t.Errorf("a capability is optional: items without one apply to the whole product")
	}
}

func TestDraftStillNeedsIdentityAndTitle(t *testing.T) {
	err := domain.Item{ID: "not-an-id", Product: "Bill!", Category: "wish"}.ValidateDraft()
	fields := fieldErrors(t, err)
	for _, f := range []string{"id", "product", "category", "title"} {
		if _, ok := fields[f]; !ok {
			t.Errorf("expected error on %s, got %v", f, fields)
		}
	}
}

func TestEpistemicStateMustMatchQuestionsAndAssumptions(t *testing.T) {
	decidedWithQuestion := item("BR-001", domain.CategoryBusinessRule, 1)
	decidedWithQuestion.OpenQuestions = []string{"Who decides?"}
	requireField(t, decidedWithQuestion.Validate(), "epistemic")

	unresolvedWithoutQuestion := item("BR-002", domain.CategoryBusinessRule, 1)
	unresolvedWithoutQuestion.Epistemic = domain.EpistemicUnresolved
	requireField(t, unresolvedWithoutQuestion.Validate(), "openQuestions")

	assumption := item("INT-002", domain.CategoryIntegration, 1)
	assumption.Epistemic = domain.EpistemicAssumption
	requireField(t, assumption.Validate(), "assumptions")
	assumption.Assumptions = []string{"The provider deduplicates requests."}
	if err := assumption.Validate(); err != nil {
		t.Fatalf("assumption with an assumption listed should be valid, got %v", err)
	}
}

func TestReferencesOnlyAcceptHTTPLinks(t *testing.T) {
	it := item("BR-001", domain.CategoryBusinessRule, 1)
	it.References = []domain.Reference{{Label: "Spec", URL: "javascript:alert(1)"}}
	requireField(t, it.Validate(), "references[0].url")

	it.References = []domain.Reference{{Label: "Spec", URL: "https://docs.example.com/spec"}, {Label: "Meeting notes"}}
	if err := it.Validate(); err != nil {
		t.Fatalf("http links and plain labels should be valid, got %v", err)
	}
}

func TestOnlyQAScenariosCanValidate(t *testing.T) {
	it := item("API-001", domain.CategoryAPIContract, 1, rel(domain.RelationValidates, "BR-001", 1))
	requireField(t, it.Validate(), "relations[0].type")
}

func TestRelationsRejectSelfLinksAndDuplicates(t *testing.T) {
	it := item("API-001", domain.CategoryAPIContract, 1,
		rel(domain.RelationDependsOn, "API-001", 1),
		rel(domain.RelationDependsOn, "BR-001", 1),
		rel(domain.RelationDependsOn, "BR-001", 1))
	fields := fieldErrors(t, it.Validate())
	if _, ok := fields["relations[0].target"]; !ok {
		t.Errorf("self link should be rejected: %v", fields)
	}
	if _, ok := fields["relations[2]"]; !ok {
		t.Errorf("duplicate relation should be rejected: %v", fields)
	}
}

func TestFactsNeedKeysAndValues(t *testing.T) {
	it := item("INT-001", domain.CategoryIntegration, 1)
	it.Facts = []domain.Fact{{Key: "Provider Timeout", Value: "5"}, {Key: "provider.retries", Value: " "}}
	fields := fieldErrors(t, it.Validate())
	if _, ok := fields["facts[0].key"]; !ok {
		t.Errorf("keys must be lowercase dotted words: %v", fields)
	}
	if _, ok := fields["facts[1].value"]; !ok {
		t.Errorf("values are required: %v", fields)
	}
}

func TestContentHashTracksContentNotMetadata(t *testing.T) {
	a := item("INT-001", domain.CategoryIntegration, 4, rel(domain.RelationDependsOn, "INT-002", 1))
	a.Facts = []domain.Fact{{Key: "provider.submit_timeout_seconds", Value: "5"}}
	a.Body = "## Timeouts\r\n\nSubmit: 5 s"

	b := a
	b.Relations = []domain.Relation{rel(domain.RelationDependsOn, "INT-002", 2)}
	b.Owner = domain.Owner{PersonID: "em", RoleID: domain.RoleEngineeringManager}
	b.Body = "## Timeouts\n\nSubmit: 5 s\n"
	if a.ContentHash() != b.ContentHash() {
		t.Fatalf("re-pinning links, changing owners or line endings must not change the content hash")
	}

	c := a
	c.Facts = []domain.Fact{{Key: "provider.submit_timeout_seconds", Value: "8"}}
	if a.ContentHash() == c.ContentHash() {
		t.Fatalf("changing a fact must change the content hash")
	}
}

func TestValidIDsAndSlugs(t *testing.T) {
	for _, id := range []string{"BR-001", "ARCH-0012", "GOAL-123"} {
		if !domain.ValidItemID(id) {
			t.Errorf("%s should be a valid item ID", id)
		}
	}
	for _, id := range []string{"br-001", "BR-1", "B-001", "BR001", "../BR-001"} {
		if domain.ValidItemID(id) {
			t.Errorf("%s should be rejected", id)
		}
	}
	if domain.ValidSlug("../bill") || !domain.ValidSlug("bill-payments") {
		t.Errorf("slug validation must reject path traversal and accept lowercase slugs")
	}
}
