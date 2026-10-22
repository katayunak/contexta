package app_test

import (
	"slices"
	"strings"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

// The Product Manager supervises the product group of context and the
// product team; the Engineering Manager every other group and the tech team
// (docs/05-one-draft-teams-role-scope.md, section 2).

func TestTheProductManagerApprovesAndMergesTheirOwnProductContext(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	c := submit(t, svc, "maya", draft(t, svc, "maya", fields(domain.CategoryBusinessRule, "Payment states")).ID)
	if c.Reviewer == nil || c.Reviewer.ID != "maya" || !c.Permissions.CanReview {
		t.Fatalf("the PM reviews their own product context: %+v %+v", c.Reviewer, c.Permissions)
	}
	if c.Merger == nil || c.Merger.ID != "maya" {
		t.Fatalf("a contribution under review names who will merge it: %+v", c.Merger)
	}
	if em, _ := svc.GetContribution(ctx, "marcus", "bill", c.ID); em.Permissions.CanReview || em.Permissions.CanAssign {
		t.Fatalf("the EM can neither review nor reassign it: %+v", em.Permissions)
	}
	_, err := svc.ReviewContribution(ctx, "marcus", "bill", c.ID, app.ReviewInput{Decision: domain.DecisionApprove})
	requireErr(t, err, domain.ErrForbidden)

	c = review(t, svc, "maya", c.ID, domain.DecisionApprove, "")
	if len(c.Reviews) != 1 || !c.Reviews[0].ByAuthor || c.Reviews[0].Reviewer.ID != "maya" {
		t.Fatalf("the review history shows it was approved by its author: %+v", c.Reviews)
	}
	if c.Merger == nil || c.Merger.ID != "maya" || c.Merger.RoleName != "Product Manager" || !c.Permissions.CanMerge {
		t.Fatalf("the PM merges it: %+v %+v", c.Merger, c.Permissions)
	}
	technical := review(t, svc, "maya", submit(t, svc, "marcus", draft(t, svc, "marcus", fields(domain.CategoryArchitecture, "Service layout")).ID).ID, domain.DecisionApprove, "")
	products, err := svc.ListProducts(ctx)
	if err != nil || len(products) != 1 || products[0].AwaitingMerge != 2 || products[0].AwaitingMergeProduct != 1 {
		t.Fatalf("the catalog counts what each supervisor merges: %v %+v", err, products)
	}
	if _, err := svc.MergeContribution(ctx, "marcus", "bill", technical.ID); err != nil {
		t.Fatal(err)
	}
	events, err := svc.Activity(ctx, "bill", app.ActivityFilter{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if !hasSummary(events, domain.ActivityReviewApproved, "Approved by its author, the Product Manager.") {
		t.Fatalf("the activity says the author approved it: %+v", events)
	}

	if em, _ := svc.GetContribution(ctx, "marcus", "bill", c.ID); em.Permissions.CanMerge || em.Permissions.CanSendBack {
		t.Fatalf("the EM never merges or sends back product context: %+v", em.Permissions)
	}
	_, err = svc.MergeContribution(ctx, "marcus", "bill", c.ID)
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.SendBackContribution(ctx, "marcus", "bill", c.ID, app.SendBackInput{Feedback: "No."})
	requireErr(t, err, domain.ErrForbidden)
	merged, err := svc.MergeContribution(ctx, "maya", "bill", c.ID)
	if err != nil || merged.MergedBy == nil || merged.MergedBy.ID != "maya" {
		t.Fatalf("the PM merges it: %v %+v", err, merged.ContributionSummary)
	}
	if it, _ := svc.GetItem(ctx, "maya", "bill", c.ItemID, ""); !it.Official || it.Approved == nil || it.Approved.By.ID != "maya" {
		t.Fatalf("the item names its approver: %+v", it.ItemSummary)
	}
}

func TestTheEngineeringManagersOwnTechnicalContextIsStillReviewedByThePM(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	c := submit(t, svc, "marcus", draft(t, svc, "marcus", fields(domain.CategoryArchitecture, "Service layout")).ID)
	if c.Reviewer.ID != "maya" {
		t.Fatalf("the PM reviews the EM's own technical context, got %s", c.Reviewer.ID)
	}
	c = review(t, svc, "maya", c.ID, domain.DecisionApprove, "")
	if c.Merger == nil || c.Merger.ID != "marcus" {
		t.Fatalf("then the EM merges it: %+v", c.Merger)
	}
	_, err := svc.MergeContribution(ctx, "maya", "bill", c.ID)
	requireErr(t, err, domain.ErrForbidden)
	if _, err := svc.MergeContribution(ctx, "marcus", "bill", c.ID); err != nil {
		t.Fatal(err)
	}
}

func TestProductReviewsRoutedToTheEMBeforeAreHandedToThePM(t *testing.T) {
	svc, st := newService(t)
	createBill(t, svc)
	c := submit(t, svc, "daniel", draft(t, svc, "daniel", fields(domain.CategoryScope, "Bill payments only")).ID)
	stored, err := st.Contribution(ctx, "bill", c.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored.ReviewerID = "marcus" // as an older routing could have stored it
	if err := st.SaveContribution(ctx, stored); err != nil {
		t.Fatal(err)
	}

	if em, _ := svc.GetContribution(ctx, "marcus", "bill", c.ID); em.Permissions.CanReview || !em.Permissions.CanAssign {
		t.Fatalf("the EM can't review it, only hand it over: %+v", em.Permissions)
	}
	_, err = svc.ReviewContribution(ctx, "marcus", "bill", c.ID, app.ReviewInput{Decision: domain.DecisionApprove})
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.AssignReviewer(ctx, "marcus", "bill", c.ID, app.AssignInput{ReviewerID: "amara"})
	requireField(t, err, "reviewerId") // only the PM or a product-team member
	if _, err := svc.AssignReviewer(ctx, "maya", "bill", c.ID, app.AssignInput{ReviewerID: "maya"}); err != nil {
		t.Fatalf("the PM takes it over: %v", err)
	}
	if c = review(t, svc, "maya", c.ID, domain.DecisionApprove, ""); c.Status != domain.StatusAwaitingMerge {
		t.Fatalf("the PM approves it: %s", c.Status)
	}
}

// productFeature starts a product feature with an approved business rule
// (reviewed by Maya) and an approved API contract (reviewed by Marcus).
func productFeature(t *testing.T, svc *app.Service) app.FeatureDetail {
	t.Helper()
	f := startFeature(t, svc)
	submitAndApprove(t, svc, inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Item: fields(domain.CategoryBusinessRule, "Schedule window")}))
	submitAndApprove(t, svc, inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Item: fields(domain.CategoryAPIContract, "Schedule a payment")}))
	return feature(t, svc, "daniel", f.ID)
}

func confirmations(f app.FeatureDetail) string {
	var out []string
	for _, c := range f.Confirmations {
		state := "waiting"
		if c.Confirmed {
			state = "confirmed"
		}
		person := ""
		if c.Person != nil {
			person = c.Person.ID
		}
		out = append(out, string(c.As)+"="+person+":"+state)
	}
	return strings.Join(out, " ")
}

func TestAProductFeatureMergesWithTheLastSupervisorsConfirmation(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	f := productFeature(t, svc)
	if got := confirmations(f); got != "product_manager=maya:waiting engineering_manager=marcus:waiting" {
		t.Fatalf("it changed both groups, so both supervisors confirm: %s", got)
	}
	if em := feature(t, svc, "marcus", f.ID); !em.Permissions.CanMerge || em.Permissions.MergesNow {
		t.Fatalf("the EM may confirm, but that doesn't merge it yet: %+v", em.Permissions)
	}
	_, err := svc.MergeFeature(ctx, "daniel", "bill", f.ID)
	requireErr(t, err, domain.ErrForbidden)

	waiting, err := svc.MergeFeature(ctx, "marcus", "bill", f.ID)
	if err != nil || waiting.Status != domain.FeatureOpen || confirmations(waiting) != "product_manager=maya:waiting engineering_manager=marcus:confirmed" {
		t.Fatalf("the EM's confirmation is recorded: %v %s", err, confirmations(waiting))
	}
	if items, _ := svc.ListItems(ctx, "bill", app.ItemFilter{Status: "approved"}); items.Total != 0 {
		t.Fatalf("nothing reaches main before the last confirmation: %+v", items.Items)
	}
	if !containsKind(activityKinds(t, svc), domain.ActivityFeatureMergeConfirmed) {
		t.Fatal("the confirmation is recorded in the activity")
	}
	_, err = svc.MergeFeature(ctx, "marcus", "bill", f.ID)
	requireErr(t, err, domain.ErrConflict) // already confirmed

	// A new approved change clears the confirmations.
	submitAndApprove(t, svc, inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Item: fields(domain.CategoryAPIContract, "Cancel a schedule")}))
	if got := confirmations(feature(t, svc, "maya", f.ID)); got != "product_manager=maya:waiting engineering_manager=marcus:waiting" {
		t.Fatalf("the feature changed after the EM confirmed: %s", got)
	}
	if _, err := svc.MergeFeature(ctx, "marcus", "bill", f.ID); err != nil {
		t.Fatal(err)
	}
	if pm := feature(t, svc, "maya", f.ID); !pm.Permissions.CanMerge || !pm.Permissions.MergesNow {
		t.Fatalf("the PM's confirmation is the last one: %+v", pm.Permissions)
	}
	merged, err := svc.MergeFeature(ctx, "maya", "bill", f.ID)
	if err != nil || merged.Status != domain.FeatureMerged || merged.MergedBy == nil || merged.MergedBy.ID != "maya" || merged.Counts.Merged != 3 {
		t.Fatalf("the last confirmation merges the whole feature: %v %+v", err, merged.FeatureSummary)
	}
	if got := confirmations(merged); got != "engineering_manager=marcus:confirmed product_manager=maya:confirmed" {
		t.Fatalf("the merged feature lists the confirmations that merged it: %s", got)
	}
	if items, _ := svc.ListItems(ctx, "bill", app.ItemFilter{Status: "approved"}); items.Total != 3 {
		t.Fatalf("every change reaches main at once: %+v", items.Items)
	}
}

func TestAFeatureThatChangedOneGroupNeedsOneConfirmation(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	f := startFeature(t, svc)
	submitAndApprove(t, svc, inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Item: fields(domain.CategoryBusinessRule, "Schedule window")}))
	if got := confirmations(feature(t, svc, "maya", f.ID)); got != "product_manager=maya:waiting" {
		t.Fatalf("only product context changed: %s", got)
	}
	_, err := svc.MergeFeature(ctx, "marcus", "bill", f.ID)
	requireErr(t, err, domain.ErrForbidden)
	merged, err := svc.MergeFeature(ctx, "maya", "bill", f.ID)
	if err != nil || merged.Status != domain.FeatureMerged {
		t.Fatalf("the PM's confirmation alone merges it: %v %+v", err, merged.FeatureSummary)
	}
}

func TestTechnicalFeaturesNeverChangeProductContext(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	f, err := svc.CreateFeature(ctx, "daniel", "bill", app.FeatureInput{Name: "Payment retries", Kind: domain.FeatureTechnical})
	if err != nil || f.Kind != domain.FeatureTechnical || confirmations(f) != "engineering_manager=marcus:waiting" {
		t.Fatalf("a technical feature, merged by the EM: %v %+v", err, f.FeatureSummary)
	}

	_, err = svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{Feature: f.ID, Item: fields(domain.CategoryBusinessRule, "Retry limit")})
	requireField(t, err, "category")
	_, err = svc.Import(ctx, "daniel", "bill", app.ImportInput{Feature: f.ID, Drafts: []app.ImportDraftInput{{Item: fields(domain.CategoryAcceptanceCriteria, "Retries")}}})
	requireField(t, err, "drafts[0].category")
	c := inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Item: fields(domain.CategoryIntegration, "Retry policy")})
	_, err = svc.UpdateContribution(ctx, "daniel", "bill", c.ID, app.ContributionInput{Item: fields(domain.CategoryBusinessRule, "Retry policy"), Revision: c.Revision})
	requireField(t, err, "category")

	// A lead turns it into a product feature; back only without product context.
	_, err = svc.SetFeatureKind(ctx, "daniel", "bill", f.ID, app.FeatureKindInput{Kind: domain.FeatureProduct})
	requireErr(t, err, domain.ErrForbidden)
	if f, err = svc.SetFeatureKind(ctx, "marcus", "bill", f.ID, app.FeatureKindInput{Kind: domain.FeatureProduct}); err != nil || f.Kind != domain.FeatureProduct {
		t.Fatalf("a technical feature becomes a product feature: %v", err)
	}
	inFeature(t, svc, "daniel", f.ID, app.ContributionInput{Item: fields(domain.CategoryBusinessRule, "Retry limit")})
	if d := feature(t, svc, "maya", f.ID); d.Permissions.CanChangeKind {
		t.Fatal("a product feature with product context can't become technical")
	}
	_, err = svc.SetFeatureKind(ctx, "maya", "bill", f.ID, app.FeatureKindInput{Kind: domain.FeatureTechnical})
	requireErr(t, err, domain.ErrConflict)
	if !containsKind(activityKinds(t, svc), domain.ActivityFeatureKindChanged) {
		t.Fatal("changing the kind is recorded")
	}

	// The EM closes a technical feature, the PM a product one.
	tech, err := svc.CreateFeature(ctx, "amara", "bill", app.FeatureInput{Name: "Test data", Kind: domain.FeatureTechnical})
	if err != nil {
		t.Fatal(err)
	}
	inFeature(t, svc, "amara", tech.ID, app.ContributionInput{Item: fields(domain.CategoryTestEnvironment, "Sandbox accounts")})
	_, err = svc.CloseFeature(ctx, "maya", "bill", tech.ID)
	requireErr(t, err, domain.ErrForbidden)
	if closed, err := svc.CloseFeature(ctx, "marcus", "bill", tech.ID); err != nil || closed.Status != domain.FeatureClosed {
		t.Fatalf("the EM closes a technical feature: %v", err)
	}
}

// moveTo starts a revision of an item that gives it another category.
func moveTo(t *testing.T, svc *app.Service, feature, itemID string, category domain.Category) (app.ContributionDetail, error) {
	t.Helper()
	return svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{
		Kind: domain.KindUpdate, ItemID: itemID, Feature: feature, Summary: "Recategorized.", Item: fields(category, "Retry limit"),
	})
}

func TestMovingAnItemOutOfProductContextStaysWithThePM(t *testing.T) {
	svc, st := newService(t)
	createBill(t, svc)
	br := approveNew(t, svc, "daniel", fields(domain.CategoryBusinessRule, "Retry limit"))

	c, err := moveTo(t, svc, "", br, domain.CategoryTechnicalConstraint)
	if err != nil {
		t.Fatal(err)
	}
	if c = submit(t, svc, "daniel", c.ID); c.Reviewer.ID != "maya" {
		t.Fatalf("the PM reviews a business rule becoming a technical constraint, got %s", c.Reviewer.ID)
	}
	if em, _ := svc.GetContribution(ctx, "marcus", "bill", c.ID); em.Permissions.CanReview || em.Permissions.CanAssign {
		t.Fatalf("the EM can neither review nor reassign it: %+v", em.Permissions)
	}
	if c = review(t, svc, "maya", c.ID, domain.DecisionApprove, ""); c.Merger == nil || c.Merger.ID != "maya" {
		t.Fatalf("the PM merges it: %+v", c.Merger)
	}
	_, err = svc.MergeContribution(ctx, "marcus", "bill", c.ID)
	requireErr(t, err, domain.ErrForbidden)
	if stored, err := st.Contribution(ctx, "bill", c.ID); err != nil || stored.BaseCategory != domain.CategoryBusinessRule {
		t.Fatalf("the revision records the category it started from: %v %q", err, stored.BaseCategory)
	}
	merge(t, svc, c.ID)

	// Now technical context: an edit that keeps it technical is the EM's,
	// moving it back into the product group is the PM's.
	tech, err := moveTo(t, svc, "", br, domain.CategoryTechnicalConstraint)
	if err != nil {
		t.Fatal(err)
	}
	if tech = submit(t, svc, "daniel", tech.ID); tech.Reviewer.ID != "marcus" {
		t.Fatalf("the EM reviews technical context, got %s", tech.Reviewer.ID)
	}
	tech = review(t, svc, "marcus", tech.ID, domain.DecisionRequestChanges, "Make it a business rule again.")
	back, err := svc.UpdateContribution(ctx, "daniel", "bill", tech.ID, app.ContributionInput{Summary: "Back.", Item: fields(domain.CategoryBusinessRule, "Retry limit"), Revision: tech.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if back = submit(t, svc, "daniel", back.ID); back.Reviewer.ID != "maya" {
		t.Fatalf("the PM reviews technical context becoming product context, got %s", back.Reviewer.ID)
	}
}

func TestFeaturesCantMoveItemsOutOfProductContextUnseen(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	br := approveNew(t, svc, "daniel", fields(domain.CategoryBusinessRule, "Retry limit"))

	tech, err := svc.CreateFeature(ctx, "daniel", "bill", app.FeatureInput{Name: "Payment retries", Kind: domain.FeatureTechnical})
	if err != nil {
		t.Fatal(err)
	}
	_, err = moveTo(t, svc, tech.ID, br, domain.CategoryTechnicalConstraint)
	requireField(t, err, "category")

	// In a product feature, the PM confirms even when a later change in the
	// chain keeps the item technical.
	f := startFeature(t, svc)
	c, err := moveTo(t, svc, f.ID, br, domain.CategoryTechnicalConstraint)
	if err != nil {
		t.Fatal(err)
	}
	if c = submitAndApprove(t, svc, c); c.Reviews[0].Reviewer.ID != "maya" {
		t.Fatalf("the PM approved the move: %+v", c.Reviews)
	}
	again, err := moveTo(t, svc, f.ID, br, domain.CategoryTechnicalConstraint)
	if err != nil {
		t.Fatal(err)
	}
	if again = submitAndApprove(t, svc, again); again.Reviews[0].Reviewer.ID != "marcus" {
		t.Fatalf("an edit that stays technical is the EM's: %+v", again.Reviews)
	}
	if got := confirmations(feature(t, svc, "maya", f.ID)); got != "product_manager=maya:waiting" {
		t.Fatalf("the feature changed a business rule in main, so the PM confirms: %s", got)
	}
}

func roleIDs(v app.RoleInstructionsView) string {
	var out []string
	for _, r := range v.Roles {
		out = append(out, r.Role)
	}
	return strings.Join(out, " ")
}

func TestRoleInstructionsAreShownToTheRolesMembersAndTheirTeamsSupervisor(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	approveNew(t, svc, "daniel", fields(domain.CategoryAPIContract, "Submit payment"))

	for actor, want := range map[string]string{
		"daniel": "backend-developer",
		"lena":   "designer",
		"maya":   "product-manager associate-product-manager designer",
		"marcus": "engineering-manager backend-developer frontend-developer ios-developer android-developer qa-engineer devops-engineer",
	} {
		v, err := svc.RoleInstructions(ctx, actor, "bill")
		if err != nil {
			t.Fatal(err)
		}
		if got := roleIDs(v); got != want {
			t.Errorf("%s is shown %q, want %q", actor, got, want)
		}
		if !strings.Contains(v.Visibility, "only decides what each person is shown") {
			t.Errorf("the page says this isn't access control: %q", v.Visibility)
		}
	}

	_, err := svc.ExportRole(ctx, "lena", "bill", "backend-developer", "")
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.ExportRole(ctx, "maya", "bill", "qa-engineer", "")
	requireErr(t, err, domain.ErrForbidden)
	if _, err := svc.ExportRole(ctx, "maya", "bill", "designer", ""); err != nil {
		t.Fatalf("the PM exports a product-team role: %v", err)
	}
	if _, err := svc.ExportRole(ctx, "marcus", "bill", "qa-engineer", ""); err != nil {
		t.Fatalf("the EM exports a tech-team role: %v", err)
	}
	_, err = svc.Drafts(ctx, "lena", "bill", app.DraftFilter{Kind: domain.DraftRoleInstructions, Role: "backend-developer"})
	requireErr(t, err, domain.ErrForbidden)
	if mc, err := svc.ExportMainContext(ctx, "lena", "bill", ""); err != nil || len(mc.Data) == 0 {
		t.Fatalf("the main context stays visible to every member: %v", err)
	}

	// A custom role is shown to its team's supervisor.
	if _, err := svc.CreateRole(ctx, "maya", "bill", app.RoleInput{Name: "Payments Analyst", Team: domain.TeamProduct}); err != nil {
		t.Fatal(err)
	}
	if v, _ := svc.RoleInstructions(ctx, "maya", "bill"); !strings.HasSuffix(roleIDs(v), "payments-analyst") {
		t.Fatalf("the PM is shown the product team's custom role: %s", roleIDs(v))
	}
	if v, _ := svc.RoleInstructions(ctx, "marcus", "bill"); strings.Contains(roleIDs(v), "payments-analyst") {
		t.Fatalf("the EM isn't: %s", roleIDs(v))
	}
}

func hasSummary(events []app.ActivityView, kind domain.ActivityKind, text string) bool {
	for _, e := range events {
		if e.Kind == kind && strings.Contains(e.Summary, text) {
			return true
		}
	}
	return false
}

func TestReviewerCandidatesNeverIncludeTheEMForProductContext(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	ids := func(c app.ContributionDetail) []string {
		var out []string
		for _, r := range c.ReviewerCandidates {
			out = append(out, r.ID)
		}
		return out
	}

	product := submit(t, svc, "daniel", draft(t, svc, "daniel", fields(domain.CategoryScope, "Bill payments only")).ID)
	asPM, err := svc.GetContribution(ctx, "maya", "bill", product.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ids(asPM), ","); !asPM.Permissions.CanAssign || got != "lena" {
		t.Fatalf("product context goes to the PM or a product-team member, never the EM, the contributor or the current reviewer: %q", got)
	}
	if asEM, _ := svc.GetContribution(ctx, "marcus", "bill", product.ID); len(asEM.ReviewerCandidates) != 0 {
		t.Fatalf("the EM may not reassign product context, so no candidates: %+v", asEM.ReviewerCandidates)
	}

	technical := submit(t, svc, "daniel", draft(t, svc, "daniel", fields(domain.CategoryArchitecture, "Service layout")).ID)
	asEM, err := svc.GetContribution(ctx, "marcus", "bill", technical.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := ids(asEM)
	slices.Sort(got)
	if strings.Join(got, ",") != "amara,lena,maya" {
		t.Fatalf("technical context goes to any other member: %v", got)
	}
	if asDaniel, _ := svc.GetContribution(ctx, "daniel", "bill", technical.ID); len(asDaniel.ReviewerCandidates) != 0 {
		t.Fatalf("only those who may reassign get candidates: %+v", asDaniel.ReviewerCandidates)
	}
}
