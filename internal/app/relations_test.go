package app_test

import (
	"reflect"
	"strings"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

// billWithTargets creates Bill with an approved API contract (API-001) and
// business rule (BR-001) that new context can relate to.
func billWithTargets(t *testing.T) *app.Service {
	t.Helper()
	svc, _ := newService(t)
	createBill(t, svc)
	if id := approveNew(t, svc, "daniel", fields(domain.CategoryAPIContract, "Submit payment")); id != "API-001" {
		t.Fatalf("expected API-001, got %s", id)
	}
	rule := fields(domain.CategoryBusinessRule, "Duplicate window")
	rule.Facts = []app.FactView{{Key: "duplicate.window_minutes", Value: "10"}}
	if id := approveNew(t, svc, "maya", rule); id != "BR-001" {
		t.Fatalf("expected BR-001, got %s", id)
	}
	return svc
}

func proposalTargets(ps []app.RelationProposalView) map[string]domain.ProposalStatus {
	out := map[string]domain.ProposalStatus{}
	for _, p := range ps {
		out[p.Target] = p.Status
	}
	return out
}

func decide(t *testing.T, svc *app.Service, actor, id string, in app.RelationDecisionInput) app.ContributionDetail {
	t.Helper()
	c, err := svc.DecideRelations(ctx, actor, "bill", id, in)
	if err != nil {
		t.Fatalf("decide on %s: %v", id, err)
	}
	return c
}

const clientFile = `---
title: Payment client
category: client_networking
capability: payments
relations:
  - { type: depends_on, target: API-001 }
  - { type: depends_on, target: API-404 }
---
Duplicates follow BR-001. Tickets like PAY-512 are not items.`

func TestImportedFilesProposeRelationshipsForTheLeads(t *testing.T) {
	svc := billWithTargets(t)
	preview, err := svc.PreviewImport(ctx, "daniel", "bill", app.ImportPreviewInput{Files: []app.ImportFile{{Name: "client.md", Content: clientFile}}})
	if err != nil {
		t.Fatal(err)
	}
	d := preview.Drafts[0]
	if got := proposalTargets(d.FoundRelations); !reflect.DeepEqual(got, map[string]domain.ProposalStatus{"API-001": "proposed", "BR-001": "proposed"}) {
		t.Fatalf("relationships declared or mentioned in the file are found: %v", got)
	}
	if d.FoundRelations[0].TargetItem == nil || d.FoundRelations[0].TargetItem.Title != "Submit payment" || d.FoundRelations[0].Types[0] != domain.RelationDependsOn {
		t.Fatalf("found relationships name their target and types: %+v", d.FoundRelations[0])
	}
	if len(d.RelationWarnings) != 1 || !strings.Contains(d.RelationWarnings[0], "API-404") || len(d.DeclaredRelations) != 2 {
		t.Fatalf("unknown targets become warnings: %v, declared %v", d.RelationWarnings, d.DeclaredRelations)
	}

	res, err := svc.Import(ctx, "daniel", "bill", app.ImportInput{
		Submit: true,
		Drafts: []app.ImportDraftInput{{FileName: "client.md", Item: d.Item, DeclaredRelations: d.DeclaredRelations}},
	})
	if err != nil {
		t.Fatal(err)
	}
	id := res.Contributions[0].ID
	if res.Contributions[0].UndecidedRelations != 2 {
		t.Fatalf("both wait for a decision: %+v", res.Contributions[0])
	}
	c, _ := svc.GetContribution(ctx, "marcus", "bill", id)
	if len(c.Item.Relations) != 0 || !c.Permissions.CanDecideRelations {
		t.Fatalf("found relationships are not relationships until accepted: %+v %+v", c.Item.Relations, c.Permissions)
	}
	if own, _ := svc.GetContribution(ctx, "daniel", "bill", id); own.Permissions.CanDecideRelations {
		t.Fatal("the contributor does not decide")
	}

	// Approved content still waits for the relationships.
	review(t, svc, "marcus", id, domain.DecisionApprove, "")
	_, err = svc.MergeContribution(ctx, "marcus", "bill", id)
	requireErr(t, err, domain.ErrConflict)
	if !strings.Contains(err.Error(), "2 relationships wait") {
		t.Fatalf("the merge says why: %v", err)
	}
	_, err = svc.MergeAll(ctx, "marcus", "bill")
	if err == nil || !strings.Contains(err.Error(), "relationships waiting for a decision") {
		t.Fatalf("merge all lists it: %v", err)
	}
	if c, _ := svc.GetContribution(ctx, "marcus", "bill", id); c.Permissions.CanMerge {
		t.Fatal("merging is unavailable while relationships are undecided")
	}

	decide(t, svc, "maya", id, app.RelationDecisionInput{Decision: app.RelationAccept, Target: "API-001"})
	c = decide(t, svc, "marcus", id, app.RelationDecisionInput{Decision: app.RelationReject, Target: "BR-001"})
	if got := proposalTargets(c.RelationProposals); !reflect.DeepEqual(got, map[string]domain.ProposalStatus{"API-001": "accepted", "BR-001": "rejected"}) {
		t.Fatalf("decisions are recorded: %v", got)
	}
	if c.RelationProposals[0].DecidedBy == nil || c.RelationProposals[0].DecidedBy.ID != "maya" {
		t.Fatalf("with who decided: %+v", c.RelationProposals[0])
	}
	merged := merge(t, svc, id)
	item, err := svc.GetItem(ctx, "maya", "bill", merged.ItemID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(item.Outgoing) != 1 || item.Outgoing[0].To != "API-001" || item.Outgoing[0].PinnedVersion != 1 {
		t.Fatalf("only the accepted relationship reaches main, pinned by the server: %+v", item.Outgoing)
	}
	kinds := activityKinds(t, svc)
	if !containsKind(kinds, domain.ActivityRelationshipAccepted) || !containsKind(kinds, domain.ActivityRelationshipRejected) {
		t.Fatalf("decisions are in the activity log: %v", kinds)
	}
}

func TestOnlyTheOtherProductLeadDecidesRelationships(t *testing.T) {
	svc := billWithTargets(t)
	f := fields(domain.CategoryClientNetworking, "Payment client")
	f.Body = "Calls API-001."
	c := draft(t, svc, "daniel", f)

	_, err := svc.DecideRelations(ctx, "maya", "bill", c.ID, app.RelationDecisionInput{Decision: app.RelationAcceptAll})
	requireErr(t, err, domain.ErrConflict) // drafts are decided once submitted
	c = submit(t, svc, "daniel", c.ID)
	if c.UndecidedRelations != 1 {
		t.Fatalf("submitting finds the mention: %+v", c.RelationProposals)
	}
	for _, actor := range []string{"amara", "daniel"} {
		_, err := svc.DecideRelations(ctx, actor, "bill", c.ID, app.RelationDecisionInput{Decision: app.RelationAcceptAll})
		requireErr(t, err, domain.ErrForbidden)
	}

	// Leads add their own relationships, to approved items only.
	c, err = svc.AddRelation(ctx, "maya", "bill", c.ID, app.RelationInput{Type: domain.RelationDependsOn, Target: "br-001"})
	if err != nil {
		t.Fatal(err)
	}
	if got := proposalTargets(c.RelationProposals); got["BR-001"] != domain.ProposalAccepted || c.RelationProposals[1].Sources[0] != domain.SourceLead {
		t.Fatalf("a lead's own relationship is recorded as added by them: %+v", c.RelationProposals)
	}
	_, err = svc.AddRelation(ctx, "maya", "bill", c.ID, app.RelationInput{Type: domain.RelationDependsOn, Target: "API-999"})
	requireField(t, err, "target")
	_, err = svc.AddRelation(ctx, "maya", "bill", c.ID, app.RelationInput{Type: domain.RelationValidates, Target: "API-001"})
	requireField(t, err, "type")

	c = decide(t, svc, "marcus", c.ID, app.RelationDecisionInput{Decision: app.RelationAcceptAll})
	if c.UndecidedRelations != 0 || len(c.Item.Relations) != 2 {
		t.Fatalf("accept all accepts what is left: %+v", c.Item.Relations)
	}
	_, err = svc.DecideRelations(ctx, "marcus", "bill", c.ID, app.RelationDecisionInput{Decision: app.RelationAcceptAll})
	requireErr(t, err, domain.ErrConflict)
	_, err = svc.DecideRelations(ctx, "marcus", "bill", c.ID, app.RelationDecisionInput{Decision: "maybe"})
	requireField(t, err, "decision")
}

func TestResubmittingKeepsDecisionsAndFindsNewMentions(t *testing.T) {
	svc := billWithTargets(t)
	f := fields(domain.CategoryClientNetworking, "Payment client")
	f.Body = "Calls API-001."
	c := submit(t, svc, "daniel", draft(t, svc, "daniel", f).ID)
	decide(t, svc, "maya", c.ID, app.RelationDecisionInput{Decision: app.RelationReject, Target: "API-001"})
	review(t, svc, "marcus", c.ID, domain.DecisionRequestChanges, "Say how duplicates are handled.")

	f.Body = "Calls API-001. Duplicates follow BR-001."
	current, _ := svc.GetContribution(ctx, "daniel", "bill", c.ID)
	if _, err := svc.UpdateContribution(ctx, "daniel", "bill", c.ID, app.ContributionInput{Item: f, Revision: current.Revision}); err != nil {
		t.Fatal(err)
	}
	c = submit(t, svc, "daniel", c.ID)
	if got := proposalTargets(c.RelationProposals); !reflect.DeepEqual(got, map[string]domain.ProposalStatus{"API-001": "rejected", "BR-001": "proposed"}) {
		t.Fatalf("a rejected relationship is not proposed again; new mentions are: %v", got)
	}
}

func TestRevisionsProposeOnlyTheMentionsTheyAdd(t *testing.T) {
	svc := billWithTargets(t)
	api, err := svc.GetItem(ctx, "daniel", "bill", "API-001", "")
	if err != nil {
		t.Fatal(err)
	}
	rev := fields(domain.CategoryAPIContract, "Submit payment")
	rev.Body = api.Body + "\n\nRejects duplicates as BR-001 says."
	c, err := svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: "API-001", Item: rev, Summary: "Duplicates."})
	if err != nil {
		t.Fatal(err)
	}
	c = submit(t, svc, "daniel", c.ID)
	if got := proposalTargets(c.RelationProposals); !reflect.DeepEqual(got, map[string]domain.ProposalStatus{"BR-001": "proposed"}) {
		t.Fatalf("the revision's new mention is proposed: %v", got)
	}
	if c.RelationProposals[0].Type != domain.RelationImplements {
		t.Fatalf("the guide pairs API contracts with the rules they implement: %+v", c.RelationProposals[0])
	}
}

func TestFeatureMergeWaitsForRelationshipDecisions(t *testing.T) {
	svc := billWithTargets(t)
	f := startFeature(t, svc)
	in := fields(domain.CategoryClientNetworking, "Scheduled payment client")
	in.Body = "Schedules through API-001."
	c := inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Item: in})
	c = submit(t, svc, "daniel", c.ID)
	review(t, svc, "marcus", c.ID, domain.DecisionApprove, "")

	detail := feature(t, svc, "marcus", f.ID)
	if detail.Permissions.CanMerge || !strings.Contains(strings.Join(detail.MergeBlockers, " "), "Relationships to decide: "+c.ID) {
		t.Fatalf("the feature waits for the decision: %v", detail.MergeBlockers)
	}
	_, err := svc.MergeFeature(ctx, "marcus", "bill", f.ID)
	requireErr(t, err, domain.ErrConflict)

	decide(t, svc, "maya", c.ID, app.RelationDecisionInput{Decision: app.RelationAccept, Target: "API-001"})
	if _, err := svc.MergeFeature(ctx, "marcus", "bill", f.ID); err != nil {
		t.Fatalf("once decided, the feature merges: %v", err)
	}
	item, _ := svc.GetItem(ctx, "maya", "bill", c.ItemID, "")
	if len(item.Outgoing) != 1 || item.Outgoing[0].To != "API-001" {
		t.Fatalf("the accepted relationship reaches main with the feature: %+v", item.Outgoing)
	}
}

func TestSuggestRelationsWhileWriting(t *testing.T) {
	svc := billWithTargets(t)
	in := fields(domain.CategoryClientNetworking, "Payment client")
	in.Body = "Calls API-001."
	in.Facts = []app.FactView{{Key: "duplicate.window_minutes", Value: "10"}}

	s, err := svc.SuggestRelations(ctx, "daniel", "bill", app.RelationSuggestionInput{Item: in})
	if err != nil {
		t.Fatal(err)
	}
	if got := proposalTargets(s.Found); !reflect.DeepEqual(got, map[string]domain.ProposalStatus{"API-001": "proposed"}) {
		t.Fatalf("found: %v", got)
	}
	if len(s.Suggestions) != 1 || s.Suggestions[0].Target != "BR-001" || !strings.Contains(s.Suggestions[0].Reasons[0], "duplicate.window_minutes") {
		t.Fatalf("an item that shares a fact key is suggested; found ones are not repeated: %+v", s.Suggestions)
	}

	s, err = svc.SuggestRelations(ctx, "daniel", "bill", app.RelationSuggestionInput{
		Item:     in,
		Declared: []app.RelationFields{{Type: domain.RelationDependsOn, Target: "BR-001"}, {Type: domain.RelationDependsOn, Target: "NOPE-001"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Found) != 2 || len(s.Suggestions) != 0 || len(s.Warnings) != 1 {
		t.Fatalf("declared relations are found, with warnings for the unusable ones: %+v", s)
	}

	_, err = svc.SuggestRelations(ctx, "noah", "bill", app.RelationSuggestionInput{Item: in})
	requireErr(t, err, domain.ErrForbidden)
}
