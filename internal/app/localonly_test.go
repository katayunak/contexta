package app_test

import (
	"strings"
	"testing"

	"contexta/internal/app"
	"contexta/internal/domain"
)

const localOnlyReason = "This product is local-only: it is never sent to an AI provider."

func TestLocalOnlyProductsAreNeverSentToAProvider(t *testing.T) {
	f := aiBill(t)
	d := generate(t, f.svc, "maya")
	sent := len(f.fake.Completions())

	_, err := f.svc.SetLocalOnly(ctx, "daniel", "bill", app.LocalOnlyInput{LocalOnly: true})
	requireErr(t, err, domain.ErrForbidden)
	p, err := f.svc.SetLocalOnly(ctx, "maya", "bill", app.LocalOnlyInput{LocalOnly: true})
	if err != nil || !p.LocalOnly {
		t.Fatalf("a lead makes the product local-only: %v %+v", err, p.LocalOnly)
	}
	if stored, _ := f.st.Product(ctx, "bill"); !stored.LocalOnly {
		t.Fatal("product.yaml records local_only")
	}
	if !containsKind(activityKinds(t, f.svc), domain.ActivityLocalOnlyChanged) {
		t.Fatal("the change is in the activity log")
	}

	_, err = awaitRun(f.svc, "maya")(f.svc.GenerateMainContext(ctx, "maya", "bill"))
	requireErr(t, err, domain.ErrConflict)
	if g := mainContextFor(t, f.svc, "maya").Generate; g.Allowed || g.Reason != localOnlyReason {
		t.Fatalf("leads see why they can't generate: %+v", g)
	}

	// A main context generated before the change can be fixed only by
	// removing entries, and its role instructions can't be generated.
	_, err = awaitFix(f.svc, "maya")(f.svc.FixDraft(ctx, "maya", "bill", d.ID, app.FixInput{Revision: 1, Entries: []app.FixEntryInput{{Ref: "backend.1", Action: domain.EntryFix, Note: "Shorter."}}}))
	requireErr(t, err, domain.ErrConflict)
	if p := mainContextFor(t, f.svc, "maya").OpenDraft.Permissions; !p.CanFix || !strings.Contains(p.AIReason, "local-only") {
		t.Fatalf("leads see that they can only remove entries: %+v", p)
	}
	approve(t, f.svc, "maya", d.ID)
	approve(t, f.svc, "marcus", d.ID)
	_, err = awaitRun(f.svc, "daniel")(f.svc.GenerateRoleInstructions(ctx, "daniel", "bill", "backend-developer"))
	requireErr(t, err, domain.ErrConflict)
	if row := roleRow(t, instructionsView(t, f.svc, "daniel"), "backend-developer"); row.Generate.Allowed || !strings.Contains(row.Generate.Reason, "local-only") ||
		row.Status != domain.RoleNone || !strings.Contains(row.Note, localOnlyReason) {
		t.Fatalf("no role instructions for a local-only product: %+v", row)
	}
	if got := len(f.fake.Completions()); got != sent {
		t.Fatalf("nothing is sent to the provider once the product is local-only: %d requests, want %d", got, sent)
	}

	if _, err := f.svc.SetLocalOnly(ctx, "marcus", "bill", app.LocalOnlyInput{LocalOnly: false}); err != nil {
		t.Fatal(err)
	}
	if g := mainContextFor(t, f.svc, "maya").Generate; g.Reason == localOnlyReason {
		t.Fatalf("clearing the mark allows generating again: %+v", g)
	}
}

func TestLocalOnlyKeepsTheServerOnThisMachine(t *testing.T) {
	wide, st := newServiceWith(t, app.WithNonLoopbackListener())
	createBill(t, wide)
	if err := wide.CheckListener(ctx); err != nil {
		t.Fatalf("no local-only product, no refusal: %v", err)
	}
	_, err := wide.SetLocalOnly(ctx, "maya", "bill", app.LocalOnlyInput{LocalOnly: true})
	requireErr(t, err, domain.ErrConflict)

	p, err := st.Product(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	p.LocalOnly = true
	if err := st.SaveProduct(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := wide.CheckListener(ctx); err == nil || !strings.Contains(err.Error(), "Bill must stay on this machine") {
		t.Fatalf("a local-only product keeps the server on loopback: %v", err)
	}

	local, _ := newService(t)
	createBill(t, local)
	if _, err := local.SetLocalOnly(ctx, "maya", "bill", app.LocalOnlyInput{LocalOnly: true}); err != nil {
		t.Fatal(err)
	}
	if err := local.CheckListener(ctx); err != nil {
		t.Fatalf("on loopback, local-only products are fine: %v", err)
	}
}
