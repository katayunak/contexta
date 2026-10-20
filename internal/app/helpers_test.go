package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"contexta/internal/app"
	"contexta/internal/domain"
	"contexta/internal/store"
)

var ctx = context.Background()

// testClock advances one minute per call, so every event has a distinct,
// deterministic timestamp.
type testClock struct{ t time.Time }

func (c *testClock) now() time.Time {
	c.t = c.t.Add(time.Minute)
	return c.t
}

func newClock() *testClock {
	return &testClock{t: time.Date(2026, 10, 14, 9, 0, 0, 0, time.UTC)}
}

// newService returns a service over an empty data directory with a few people.
func newService(t *testing.T) (*app.Service, *store.FS) {
	t.Helper()
	return newServiceWith(t)
}

// newServiceWith is newService with more options, such as AI.
func newServiceWith(t *testing.T, opts ...app.Option) (*app.Service, *store.FS) {
	t.Helper()
	st, err := store.Open(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	people := []domain.Person{
		{ID: "maya", Name: "Maya Chen", Kind: domain.ActorHuman},
		{ID: "marcus", Name: "Marcus Lee", Kind: domain.ActorHuman},
		{ID: "daniel", Name: "Daniel Okafor", Kind: domain.ActorHuman},
		{ID: "amara", Name: "Amara Nwosu", Kind: domain.ActorHuman},
		{ID: "lena", Name: "Lena Park", Kind: domain.ActorHuman},
		{ID: "noah", Name: "Noah Kim", Kind: domain.ActorHuman},
	}
	if err := st.SavePeople(ctx, people); err != nil {
		t.Fatal(err)
	}
	svc := app.NewService(st, append([]app.Option{app.WithClock(newClock().now)}, opts...)...)
	// Background role instructions stop before the data directory is removed.
	t.Cleanup(svc.Close)
	return svc, st
}

// seededService returns a service over a copy of the repository's seed data.
func seededService(t *testing.T) (*app.Service, *store.FS) {
	t.Helper()
	st, err := store.Open(t.TempDir(), "../../seed")
	if err != nil {
		t.Fatal(err)
	}
	svc := app.NewService(st, app.WithClock(newClock().now))
	t.Cleanup(svc.Close)
	if err := svc.Check(ctx); err != nil {
		t.Fatalf("seed data must load cleanly: %v", err)
	}
	return svc, st
}

// createBill creates the Bill product with Maya as PM, Marcus as supervisor
// and Daniel, Amara and Lena as members.
func createBill(t *testing.T, svc *app.Service) app.ProductDetail {
	t.Helper()
	p, err := svc.CreateProduct(ctx, "maya", app.CreateProductInput{
		Name:             "Bill",
		Description:      "Pay bills from one place.",
		Problem:          "Customers pay late fees.",
		TargetUsers:      "Retail banking customers.",
		Goals:            []string{"Pay bills on time", " "},
		ProductManagerID: "maya",
		SupervisorID:     "marcus",
		Capabilities:     []app.CapabilityInput{{Name: "Payments"}, {Name: "Biller management"}},
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	members := map[string]string{"daniel": "backend-developer", "amara": "qa-engineer", "lena": "designer"}
	for person, role := range members {
		if _, err := svc.SetMember(ctx, "maya", p.ID, person, app.MemberInput{Roles: []string{role}}); err != nil {
			t.Fatalf("add %s: %v", person, err)
		}
	}
	p, err = svc.GetProduct(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func fields(category domain.Category, title string) app.ItemFields {
	return app.ItemFields{
		Title:      title,
		Summary:    title + ".",
		Body:       "## " + title,
		Capability: "payments",
		Category:   category,
	}
}

// draft creates a draft contribution for a new item.
func draft(t *testing.T, svc *app.Service, actor string, f app.ItemFields) app.ContributionDetail {
	t.Helper()
	c, err := svc.CreateContribution(ctx, actor, "bill", app.ContributionInput{Item: f})
	if err != nil {
		t.Fatalf("create draft: %v", err)
	}
	return c
}

func submit(t *testing.T, svc *app.Service, actor, id string) app.ContributionDetail {
	t.Helper()
	c, err := svc.SubmitContribution(ctx, actor, "bill", id)
	if err != nil {
		t.Fatalf("submit %s: %v", id, err)
	}
	return c
}

func review(t *testing.T, svc *app.Service, actor, id string, decision domain.ReviewDecision, feedback string) app.ContributionDetail {
	t.Helper()
	c, err := svc.ReviewContribution(ctx, actor, "bill", id, app.ReviewInput{Decision: decision, Feedback: feedback})
	if err != nil {
		t.Fatalf("review %s: %v", id, err)
	}
	return c
}

// merge merges an approved contribution into main as its group's
// supervisor: Maya (PM) for product context, Marcus (EM) otherwise.
func merge(t *testing.T, svc *app.Service, id string) app.ContributionDetail {
	t.Helper()
	ct, err := svc.GetContribution(ctx, "marcus", "bill", id)
	if err != nil {
		t.Fatal(err)
	}
	merger := "marcus"
	if ct.Merger != nil {
		merger = ct.Merger.ID
	}
	c, err := svc.MergeContribution(ctx, merger, "bill", id)
	if err != nil {
		t.Fatalf("merge %s as %s: %v", id, merger, err)
	}
	return c
}

// approveAndMerge approves a submitted contribution as its reviewer, then
// merges it into main.
func approveAndMerge(t *testing.T, svc *app.Service, c app.ContributionDetail) app.ContributionDetail {
	t.Helper()
	review(t, svc, c.Reviewer.ID, c.ID, domain.DecisionApprove, "")
	return merge(t, svc, c.ID)
}

// approveNew drafts, submits, approves and merges a new item, returning its ID.
func approveNew(t *testing.T, svc *app.Service, actor string, f app.ItemFields) string {
	t.Helper()
	c := draft(t, svc, actor, f)
	return approveAndMerge(t, svc, submit(t, svc, actor, c.ID)).ItemID
}

func section(t *testing.T, mc app.MainContextView, id domain.SectionID) app.SectionView {
	t.Helper()
	for _, s := range mc.Sections {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("section %s missing", id)
	return app.SectionView{}
}

func sourceIDs(mc app.MainContextView) map[string]int {
	out := map[string]int{}
	for _, s := range mc.Sources {
		out[s.ItemID] = s.Version
	}
	return out
}

func requireErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("expected %v, got %v", want, err)
	}
}

func requireField(t *testing.T, err error, field string) {
	t.Helper()
	var verr *domain.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected a validation error on %s, got %v", field, err)
	}
	for _, f := range verr.Fields {
		if f.Field == field {
			return
		}
	}
	t.Fatalf("expected a validation error on %s, got %+v", field, verr.Fields)
}

func activityKinds(t *testing.T, svc *app.Service) []domain.ActivityKind {
	t.Helper()
	events, err := svc.Activity(ctx, "bill", app.ActivityFilter{})
	if err != nil {
		t.Fatal(err)
	}
	kinds := make([]domain.ActivityKind, len(events))
	for i, e := range events {
		kinds[i] = e.Kind
	}
	return kinds
}

func containsKind(kinds []domain.ActivityKind, k domain.ActivityKind) bool {
	for _, x := range kinds {
		if x == k {
			return true
		}
	}
	return false
}
