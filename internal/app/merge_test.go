package app_test

import (
	"strings"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

// submitAndApprove submits a contribution and approves it as its reviewer,
// leaving it awaiting merge.
func submitAndApprove(t *testing.T, svc *app.Service, c app.ContributionDetail) app.ContributionDetail {
	t.Helper()
	c = submit(t, svc, c.Contributor.ID, c.ID)
	return review(t, svc, c.Reviewer.ID, c.ID, domain.DecisionApprove, "")
}

// approved drafts, submits and approves a new item without merging it.
func approved(t *testing.T, svc *app.Service, actor string, f app.ItemFields) app.ContributionDetail {
	t.Helper()
	return submitAndApprove(t, svc, draft(t, svc, actor, f))
}

func TestSendBackReturnsApprovedWorkToTheContributor(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	c := approved(t, svc, "daniel", fields(domain.CategoryBusinessRule, "Duplicate window"))

	_, err := svc.SendBackContribution(ctx, "maya", "bill", c.ID, app.SendBackInput{Feedback: "Not yet."})
	requireErr(t, err, domain.ErrForbidden)
	_, err = svc.SendBackContribution(ctx, "marcus", "bill", c.ID, app.SendBackInput{})
	requireField(t, err, "feedback")

	c, err = svc.SendBackContribution(ctx, "marcus", "bill", c.ID, app.SendBackInput{Feedback: "Name the payment states."})
	if err != nil {
		t.Fatal(err)
	}
	if c.Status != domain.StatusChangesRequested || c.LastFeedback != "Name the payment states." || c.DecidedBy != nil {
		t.Fatalf("sent back with feedback: %+v", c.ContributionSummary)
	}
	if last := c.Reviews[len(c.Reviews)-1]; last.Decision != domain.DecisionSendBack || last.Reviewer.ID != "marcus" {
		t.Fatalf("the send back is part of the review history: %+v", c.Reviews)
	}
	if mine, _ := svc.GetContribution(ctx, "daniel", "bill", c.ID); !mine.Permissions.CanEdit {
		t.Fatalf("the contributor can edit again")
	}
	if !containsKind(activityKinds(t, svc), domain.ActivityContributionSentBack) {
		t.Fatalf("sending back must be recorded")
	}

	// Resubmitting goes through review again before it can be merged.
	c = submit(t, svc, "daniel", c.ID)
	if c.Status != domain.StatusPendingReview || c.Reviewer.ID != "maya" {
		t.Fatalf("resubmission is routed to the reviewer again: %+v", c.ContributionSummary)
	}
	c = approveAndMerge(t, svc, c)
	if c.Status != domain.StatusApproved {
		t.Fatalf("expected merged, got %s", c.Status)
	}
}

func TestMergeAllMergesEveryApprovedContributionOnce(t *testing.T) {
	svc, _ := newService(t)
	createBill(t, svc)
	rule := approved(t, svc, "daniel", fields(domain.CategoryBusinessRule, "Payment states"))
	api := approved(t, svc, "daniel", fields(domain.CategoryAPIContract, "Submit payment"))
	if rule.Reviewer.ID != "maya" || api.Reviewer.ID != "marcus" {
		t.Fatalf("routing: %s, %s", rule.Reviewer.ID, api.Reviewer.ID)
	}
	before, _ := svc.MainContext(ctx, "bill")

	_, err := svc.MergeAll(ctx, "maya", "bill")
	requireErr(t, err, domain.ErrForbidden)

	res, err := svc.MergeAll(ctx, "marcus", "bill")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Merged) != 2 || res.Merged[0].Status != domain.StatusApproved || res.MainContextRevision != before.Revision+1 {
		t.Fatalf("both contributions merge with one regeneration: %+v", res)
	}
	after, _ := svc.MainContext(ctx, "bill")
	if after.Revision != before.Revision+1 || after.Trigger != "Merged "+rule.ID+", "+api.ID || len(after.Sources) != 2 {
		t.Fatalf("one main-context revision for the batch: r%d %q %v", after.Revision, after.Trigger, sourceIDs(after))
	}
	for _, id := range []string{rule.ItemID, api.ItemID} {
		if it, err := svc.GetItem(ctx, "maya", "bill", id, ""); err != nil || !it.Official || it.Version != 1 {
			t.Fatalf("%s should be official: %v %+v", id, err, it.ItemSummary)
		}
	}

	_, err = svc.MergeAll(ctx, "marcus", "bill")
	requireErr(t, err, domain.ErrConflict) // nothing is waiting
}

func TestMergeRefusesChangesThatConflictWithMain(t *testing.T) {
	svc, st := newService(t)
	createBill(t, svc)
	approveNew(t, svc, "daniel", fields(domain.CategoryBusinessRule, "Payment states"))                // BR-001
	approveNew(t, svc, "daniel", fields(domain.CategoryIntegration, "Provider timeouts"))              // INT-001
	ready := approved(t, svc, "daniel", fields(domain.CategoryProductDecision, "No partial payments")) // reviewed by Maya

	// An API contract implements BR-001, which is archived after the approval.
	f := fields(domain.CategoryAPIContract, "Submit payment")
	f.Relations = []app.RelationFields{{Type: domain.RelationImplements, Target: "BR-001"}}
	linked := approved(t, svc, "daniel", f)
	if _, err := svc.ArchiveItem(ctx, "maya", "bill", "BR-001", app.ArchiveInput{Reason: "Replaced"}); err != nil {
		t.Fatal(err)
	}

	// A revision of INT-001 whose base moves on after the approval.
	rf := fields(domain.CategoryIntegration, "Provider timeouts")
	rf.Owner = app.OwnerFields{PersonID: "daniel", RoleID: "backend-developer"}
	rev, err := svc.CreateContribution(ctx, "daniel", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: "INT-001", Item: rf, Summary: "Raise to 8 s."})
	if err != nil {
		t.Fatal(err)
	}
	rev = submitAndApprove(t, svc, rev)

	// One revision at a time: an approved revision is still in progress.
	_, err = svc.CreateContribution(ctx, "maya", "bill", app.ContributionInput{Kind: domain.KindUpdate, ItemID: "INT-001", Item: rf, Summary: "Other."})
	requireErr(t, err, domain.ErrConflict)
	_, err = svc.ArchiveItem(ctx, "maya", "bill", "INT-001", app.ArchiveInput{Reason: "Gone"})
	requireErr(t, err, domain.ErrConflict)

	items, _ := st.Items(ctx, "bill")
	for _, it := range items {
		if it.ID == "INT-001" {
			it.Version = 2 // changed in the repository, outside Contexta
			if err := st.SaveItem(ctx, it); err != nil {
				t.Fatal(err)
			}
		}
	}

	for id, want := range map[string]string{linked.ID: "BR-001 is archived", rev.ID: "changed to v2"} {
		d, err := svc.GetContribution(ctx, "marcus", "bill", id)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(d.MergeConflict, want) || d.Permissions.CanMerge || !d.Permissions.CanSendBack {
			t.Fatalf("%s should show its conflict (%q): %q %+v", id, want, d.MergeConflict, d.Permissions)
		}
		_, err = svc.MergeContribution(ctx, "marcus", "bill", id)
		requireErr(t, err, domain.ErrConflict)
	}

	// Merge all is all or nothing.
	before, _ := svc.MainContext(ctx, "bill")
	_, err = svc.MergeAll(ctx, "marcus", "bill")
	requireErr(t, err, domain.ErrConflict)
	if !strings.Contains(err.Error(), linked.ID) || !strings.Contains(err.Error(), rev.ID) {
		t.Fatalf("every conflict is listed: %v", err)
	}
	if d, _ := svc.GetContribution(ctx, "marcus", "bill", ready.ID); d.Status != domain.StatusAwaitingMerge {
		t.Fatalf("nothing is merged when one contribution conflicts, got %s", d.Status)
	}
	if after, _ := svc.MainContext(ctx, "bill"); after.Revision != before.Revision {
		t.Fatalf("the main context must not change")
	}

	// The supervisor sends the conflicting ones back and merges the rest.
	for _, id := range []string{linked.ID, rev.ID} {
		if _, err := svc.SendBackContribution(ctx, "marcus", "bill", id, app.SendBackInput{Feedback: "Update it against main."}); err != nil {
			t.Fatal(err)
		}
	}
	res, err := svc.MergeAll(ctx, "marcus", "bill")
	if err != nil || len(res.Merged) != 1 || res.Merged[0].ID != ready.ID {
		t.Fatalf("the remaining contribution merges: %v %+v", err, res)
	}
	if d, _ := svc.GetContribution(ctx, "daniel", "bill", rev.ID); !d.Outdated || !d.Permissions.CanEdit {
		t.Fatalf("the contributor can rebase the sent-back revision: %+v", d)
	}
}
