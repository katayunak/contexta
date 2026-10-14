package domain_test

import (
	"errors"
	"testing"
	"time"

	"contexta/internal/domain"
)

var t0 = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

// testProduct returns a valid product with a PM, a supervisor and a few members.
func testProduct() domain.Product {
	return domain.Product{
		ID:               "bill",
		Name:             "Bill",
		Description:      "Pay bills from one place.",
		Brief:            domain.Brief{Problem: "Late fees.", TargetUsers: "Retail customers.", Goals: []string{"Pay on time"}},
		ProductManagerID: "pm",
		SupervisorID:     "em",
		SupervisorTitle:  "Engineering Manager",
		Roles:            domain.RoleTemplates(),
		Capabilities: []domain.Capability{
			{ID: "payments", Name: "Payments"},
			{ID: "billers", Name: "Biller management"},
		},
		Team: []domain.Membership{
			{PersonID: "pm", Roles: []string{domain.RoleProductManager}},
			{PersonID: "em", Roles: []string{domain.RoleEngineeringManager}},
			{PersonID: "dev", Roles: []string{"backend-developer"}},
			{PersonID: "qa", Roles: []string{"qa-engineer"}},
			{PersonID: "designer", Roles: []string{"designer"}},
		},
	}
}

func ownerFor(c domain.Category) domain.Owner {
	switch {
	case c == domain.CategoryQAScenario:
		return domain.Owner{PersonID: "qa", RoleID: "qa-engineer"}
	case c.Info().Domain == domain.DomainProduct:
		return domain.Owner{PersonID: "pm", RoleID: domain.RoleProductManager}
	default:
		return domain.Owner{PersonID: "dev", RoleID: "backend-developer"}
	}
}

// item builds a valid, active, approved item.
func item(id string, cat domain.Category, version int, rels ...domain.Relation) domain.Item {
	owner := ownerFor(cat)
	return domain.Item{
		ID:         id,
		Product:    "bill",
		Capability: "payments",
		Category:   cat,
		Title:      id + " title",
		Summary:    id + " summary",
		Owner:      owner,
		Epistemic:  domain.EpistemicDecided,
		Lifecycle:  domain.LifecycleActive,
		Version:    version,
		Provenance: domain.Provenance{Kind: domain.ActorHuman, Author: owner.PersonID},
		Relations:  rels,
		Updated:    domain.ChangeRecord{At: t0, By: owner.PersonID},
		Approved:   &domain.ChangeRecord{At: t0, By: "em"},
	}
}

func rel(t domain.RelationType, target string, pinned int) domain.Relation {
	return domain.Relation{Type: t, Target: target, PinnedVersion: pinned}
}

// fieldErrors returns the field names of a validation error, or fails.
func fieldErrors(t *testing.T, err error) map[string]string {
	t.Helper()
	var verr *domain.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected a validation error, got %v", err)
	}
	out := map[string]string{}
	for _, f := range verr.Fields {
		out[f.Field] = f.Message
	}
	return out
}

func requireField(t *testing.T, err error, field string) {
	t.Helper()
	fields := fieldErrors(t, err)
	if _, ok := fields[field]; !ok {
		t.Fatalf("expected a validation error on %q, got %v", field, fields)
	}
}
