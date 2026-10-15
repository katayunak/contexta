package domain_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"contexta/internal/domain"
)

// relationGuide pairs networking with API contracts and QA scenarios with
// business rules, as the base guide does.
func relationGuide() domain.Guide {
	return domain.Guide{Categories: []domain.CategoryGuide{
		categoryGuide(domain.CategoryClientNetworking,
			domain.GuidePairing{Type: domain.RelationDependsOn, Targets: []domain.Category{domain.CategoryAPIContract}, Why: "The client calls the API."}),
		categoryGuide(domain.CategoryQAScenario,
			domain.GuidePairing{Type: domain.RelationValidates, Targets: []domain.Category{domain.CategoryBusinessRule}, Why: "It checks the rule."}),
	}}
}

func relationCatalog() *domain.Catalog {
	archived := item("BR-009", domain.CategoryBusinessRule, 1)
	archived.Lifecycle = domain.LifecycleArchived
	api := item("API-002", domain.CategoryAPIContract, 3)
	api.Facts = []domain.Fact{{Key: "payment.timeout_seconds", Value: "5"}}
	other := item("API-007", domain.CategoryAPIContract, 1)
	other.Capability = "billers"
	return domain.NewCatalog(testProduct(), []domain.Item{
		item("BR-002", domain.CategoryBusinessRule, 2),
		api,
		other,
		archived,
	})
}

func draftItem(id string, c domain.Category, summary, body string) domain.Item {
	it := item(id, c, 0)
	it.Summary, it.Body = summary, body
	return it
}

func targets(ps []domain.RelationProposal) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = string(p.Type) + " " + p.Target
	}
	return out
}

func TestFindRelationsFromTheFileAndTheText(t *testing.T) {
	it := draftItem("NET-004", domain.CategoryClientNetworking,
		"Calls API-002 with a 5 second timeout.",
		"See BR-002, INC-2291 and BR-009. API-002 again. NET-004 is this item.")
	declared := []domain.Relation{
		{Type: domain.RelationImplements, Target: "br-002"},
		{Type: "extends", Target: "API-002"},
		{Type: domain.RelationValidates, Target: "API-002"},
		{Type: domain.RelationDependsOn, Target: "API-404"},
		{Type: domain.RelationDependsOn, Target: "BR-009"},
		{Type: domain.RelationDependsOn, Target: "BR-002"},
	}
	found, warnings := domain.FindRelations(it, nil, declared, relationCatalog(), relationGuide())

	if got, want := targets(found), []string{"implements BR-002", "depends_on API-002"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("found %v, want %v", got, want)
	}
	br := found[0]
	if !reflect.DeepEqual(br.Sources, []domain.ProposalSource{domain.SourceDeclared, domain.SourceMentioned}) || len(br.Reasons) != 2 {
		t.Fatalf("a declared relation that is also mentioned lists both reasons: %+v", br)
	}
	if found[1].Reasons[0] != "Mentions API-002 in the summary" || found[1].Status != domain.ProposalProposed {
		t.Fatalf("mentions take the guide's pairing type and say where they were found: %+v", found[1])
	}
	for _, w := range []string{`type "extends"`, "Only QA scenarios can validate", "API-404 is not an approved item in Bill", "BR-009 is archived", "BR-002 is declared more than once"} {
		if !containsText(warnings, w) {
			t.Errorf("expected a warning containing %q, got %v", w, warnings)
		}
	}
	if containsText(warnings, "INC-2291") {
		t.Fatalf("mentions of things that are not items, such as tickets, are ignored silently: %v", warnings)
	}
}

func TestFindRelationsSkipsExistingRelations(t *testing.T) {
	it := draftItem("QA-005", domain.CategoryQAScenario, "Checks BR-002.", "Uses API-002.")
	it.Relations = []domain.Relation{rel(domain.RelationDependsOn, "API-002", 3)}
	found, _ := domain.FindRelations(it, nil, nil, relationCatalog(), relationGuide())
	if got, want := targets(found), []string{"validates BR-002"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("found %v, want %v", got, want)
	}
}

func TestRevisionsOnlyProposeTheMentionsTheyAdd(t *testing.T) {
	base := item("NET-004", domain.CategoryClientNetworking, 2)
	base.Body = "Calls API-002."
	rev := base
	rev.Body = "Calls API-002. Duplicates follow BR-002."
	found, _ := domain.FindRelations(rev, &base, nil, relationCatalog(), relationGuide())
	if got, want := targets(found), []string{"depends_on BR-002"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("the approved version's mentions are not proposed again: %v", got)
	}
}

func TestRefreshProposalsKeepsDecisions(t *testing.T) {
	cat, g := relationCatalog(), relationGuide()
	it := draftItem("NET-004", domain.CategoryClientNetworking, "Calls API-002.", "See BR-002.")
	declared := []domain.Relation{{Type: domain.RelationImplements, Target: "BR-002"}}
	found, _ := domain.FindRelations(it, nil, declared, cat, g)
	proposals := domain.RefreshProposals(nil, found, it)
	proposals[1].Status, proposals[1].DecidedBy = domain.ProposalRejected, "pm"

	// The contributor edits: API-002 is no longer mentioned, BR-002 still is.
	it.Summary, it.Body = "Calls the payments API.", "See BR-002 and API-007."
	found, _ = domain.FindRelations(it, nil, domain.DeclaredRelations(proposals), cat, g)
	refreshed := domain.RefreshProposals(proposals, found, it)
	got := map[string]domain.ProposalStatus{}
	for _, p := range refreshed {
		got[p.Target] = p.Status
	}
	want := map[string]domain.ProposalStatus{
		"API-002": domain.ProposalRejected, // decisions are kept, and never proposed again
		"BR-002":  domain.ProposalProposed, // declared in the file, so it stays
		"API-007": domain.ProposalProposed, // newly mentioned
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("refreshed %v, want %v", got, want)
	}

	// Once the contributor links BR-002 themselves, it is no longer proposed.
	it.Relations = []domain.Relation{rel(domain.RelationImplements, "BR-002", 2)}
	found, _ = domain.FindRelations(it, nil, domain.DeclaredRelations(refreshed), cat, g)
	for _, p := range domain.RefreshProposals(refreshed, found, it) {
		if p.Target == "BR-002" {
			t.Fatalf("existing relations are not proposed: %+v", p)
		}
	}
}

func TestSuggestRelationsFromSharedFactsAndPairings(t *testing.T) {
	cat, g := relationCatalog(), relationGuide()
	it := draftItem("NET-004", domain.CategoryClientNetworking, "Calls the API.", "")
	it.Facts = []domain.Fact{{Key: "payment.timeout_seconds", Value: "10"}}

	got := domain.SuggestRelations(it, cat, g, nil)
	if len(got) != 1 || got[0].Target != "API-002" {
		t.Fatalf("only items in the same capability are paired: %+v", got)
	}
	if len(got[0].Reasons) != 2 || !strings.Contains(got[0].Reasons[0], "payment.timeout_seconds") ||
		!strings.Contains(got[0].Reasons[1], "usually depends on api contract in Payments") {
		t.Fatalf("each reason is listed: %v", got[0].Reasons)
	}
	if !reflect.DeepEqual(got[0].Types, []domain.RelationType{domain.RelationDependsOn, domain.RelationImplements}) {
		t.Fatalf("the guide's type comes first, and only QA scenarios validate: %v", got[0].Types)
	}
	if len(domain.SuggestRelations(it, cat, g, map[string]bool{"API-002": true})) != 0 {
		t.Fatal("found relationships are not suggested again")
	}

	qa := draftItem("QA-005", domain.CategoryQAScenario, "", "")
	qaSuggestions := domain.SuggestRelations(qa, cat, g, nil)
	if len(qaSuggestions) != 1 || qaSuggestions[0].Target != "BR-002" || qaSuggestions[0].Types[0] != domain.RelationValidates {
		t.Fatalf("QA scenarios are paired with rules, archived items never: %+v", qaSuggestions)
	}
}

func TestSuggestRelationsAreCappedAndOrdered(t *testing.T) {
	var items []domain.Item
	for _, id := range []string{"API-013", "API-012", "API-011", "API-010", "API-009", "API-008", "API-007", "API-006", "API-005", "API-004", "API-003", "API-001"} {
		items = append(items, item(id, domain.CategoryAPIContract, 1))
	}
	items[5].Facts = []domain.Fact{{Key: "http.timeout_seconds", Value: "5"}}
	cat := domain.NewCatalog(testProduct(), items)
	it := draftItem("NET-004", domain.CategoryClientNetworking, "", "")
	it.Facts = []domain.Fact{{Key: "http.timeout_seconds", Value: "10"}}

	got := domain.SuggestRelations(it, cat, relationGuide(), nil)
	if len(got) != domain.MaxSuggestions {
		t.Fatalf("at most %d suggestions, got %d", domain.MaxSuggestions, len(got))
	}
	if got[0].Target != "API-008" || got[1].Target != "API-001" || got[2].Target != "API-003" {
		t.Fatalf("most reasons first, then by ID: %s %s %s", got[0].Target, got[1].Target, got[2].Target)
	}
}

func submitted(contributor string, c domain.Category) domain.Contribution {
	it := draftItem("NET-004", c, "", "")
	return domain.Contribution{
		ID: "CTR-001", ProductID: "bill", Kind: domain.KindCreate, ItemID: it.ID, ContributorID: contributor,
		Status: domain.StatusPendingReview, Item: it,
		RelationProposals: []domain.RelationProposal{
			{Type: domain.RelationDependsOn, Target: "API-002", Sources: []domain.ProposalSource{domain.SourceMentioned}, Status: domain.ProposalProposed},
			{Type: domain.RelationImplements, Target: "BR-002", Sources: []domain.ProposalSource{domain.SourceDeclared}, Status: domain.ProposalProposed},
		},
	}
}

func TestOnlyTheOtherLeadDecidesRelationships(t *testing.T) {
	p := testProduct()
	ct := submitted("dev", domain.CategoryClientNetworking)
	if err := ct.DecideRelation(p, "qa", "API-002", true, "", 3, t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("members who are not leads cannot decide: %v", err)
	}
	own := submitted("em", domain.CategoryClientNetworking)
	if err := own.DecideRelation(p, "em", "API-002", true, "", 3, t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("nobody decides on their own contribution: %v", err)
	}
	if err := own.DecideRelation(p, "pm", "API-002", true, "", 3, t0); err != nil {
		t.Fatalf("the other lead decides: %v", err)
	}
	draft := submitted("dev", domain.CategoryClientNetworking)
	draft.Status = domain.StatusDraft
	if err := draft.DecideRelation(p, "pm", "API-002", true, "", 3, t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("drafts are decided once submitted: %v", err)
	}
}

func TestAcceptingAddsAPinnedRelationship(t *testing.T) {
	p := testProduct()
	ct := submitted("dev", domain.CategoryClientNetworking)
	if ct.UndecidedRelations() != 2 {
		t.Fatalf("two to decide, got %d", ct.UndecidedRelations())
	}
	if err := ct.DecideRelation(p, "pm", "API-002", true, domain.RelationValidates, 3, t0); err == nil {
		t.Fatal("only QA scenarios validate")
	}
	if err := ct.DecideRelation(p, "pm", "API-002", true, domain.RelationImplements, 3, t0); err != nil {
		t.Fatal(err)
	}
	if err := ct.DecideRelation(p, "em", "BR-002", false, "", 0, t0); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ct.Item.Relations, []domain.Relation{rel(domain.RelationImplements, "API-002", 3)}) {
		t.Fatalf("accepted with the chosen type and pinned version; rejected ones are not added: %+v", ct.Item.Relations)
	}
	if ct.UndecidedRelations() != 0 || ct.RelationProposals[0].DecidedBy != "pm" || ct.RelationProposals[1].Status != domain.ProposalRejected {
		t.Fatalf("decisions are recorded: %+v", ct.RelationProposals)
	}
	if err := ct.DecideRelation(p, "em", "API-002", false, "", 0, t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a decision is final: %v", err)
	}
	if err := ct.DecideRelation(p, "em", "API-404", true, "", 1, t0); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("only proposed relationships can be decided: %v", err)
	}
}

func TestLeadsAddTheirOwnRelationships(t *testing.T) {
	p := testProduct()
	ct := submitted("dev", domain.CategoryClientNetworking)
	if err := ct.AddLeadRelation(p, "pm", rel(domain.RelationDependsOn, "API-002", 3), t0); err != nil {
		t.Fatal(err)
	}
	if ct.RelationProposals[0].Status != domain.ProposalAccepted || !domain.ContainsSource(ct.RelationProposals[0].Sources, domain.SourceLead) {
		t.Fatalf("adding a proposed relationship accepts it: %+v", ct.RelationProposals[0])
	}
	if err := ct.AddLeadRelation(p, "pm", rel(domain.RelationDependsOn, "ARCH-001", 1), t0); err != nil {
		t.Fatal(err)
	}
	last := ct.RelationProposals[len(ct.RelationProposals)-1]
	if last.Target != "ARCH-001" || last.Status != domain.ProposalAccepted || last.DecidedBy != "pm" {
		t.Fatalf("a new relationship is recorded as added by the lead: %+v", last)
	}
	if len(ct.Item.Relations) != 2 {
		t.Fatalf("both are relationships now: %+v", ct.Item.Relations)
	}
	if err := ct.AddLeadRelation(p, "pm", rel(domain.RelationDependsOn, "ARCH-001", 1), t0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("no duplicates: %v", err)
	}
	if err := ct.AddLeadRelation(p, "pm", rel(domain.RelationDependsOn, "NET-004", 1), t0); err == nil {
		t.Fatal("an item cannot relate to itself")
	}
	if err := ct.AddLeadRelation(p, "dev", rel(domain.RelationDependsOn, "ARCH-002", 1), t0); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("contributors cannot add relationships for the leads: %v", err)
	}
}

func containsText(values []string, part string) bool {
	for _, v := range values {
		if strings.Contains(v, part) {
			return true
		}
	}
	return false
}
