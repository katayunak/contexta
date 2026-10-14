package domain

import (
	"regexp"
	"strings"
)

// Role IDs with special meaning. Every product has a Product Manager role;
// the Engineering Manager template is the default for the supervisor.
const (
	RoleProductManager     = "product-manager"
	RoleEngineeringManager = "engineering-manager"
)

// RoleDef is a role defined for one product. Roles describe responsibilities,
// not what a person may contribute.
type RoleDef struct {
	ID          string
	Name        string
	Description string
	Custom      bool
}

// RoleTemplates are the standard roles every new product starts with.
func RoleTemplates() []RoleDef {
	return []RoleDef{
		{ID: RoleProductManager, Name: "Product Manager", Description: "Owns product direction: goals, users, scope, business rules and acceptance criteria."},
		{ID: RoleEngineeringManager, Name: "Engineering Manager", Description: "Supervises context governance and reviews technical context."},
		{ID: "backend-developer", Name: "Backend Developer", Description: "Architecture, APIs, data models and implementation constraints."},
		{ID: "frontend-developer", Name: "Frontend Developer", Description: "Web interfaces, user flows and client contracts."},
		{ID: "ios-developer", Name: "iOS Developer", Description: "iOS behavior and platform constraints."},
		{ID: "android-developer", Name: "Android Developer", Description: "Android behavior and platform constraints."},
		{ID: "qa-engineer", Name: "QA Engineer", Description: "Test scenarios, validation rules and acceptance coverage."},
		{ID: "designer", Name: "Product Designer", Description: "UX decisions and design specifications."},
		{ID: "devops-engineer", Name: "DevOps Engineer", Description: "Deployment, observability, reliability and operational constraints."},
	}
}

var nonSlugChars = regexp.MustCompile(`[^a-z0-9]+`)

// Slugify turns a display name into a slug, e.g. "Payments Ops" → "payments-ops".
func Slugify(name string) string {
	s := nonSlugChars.ReplaceAllString(strings.ToLower(strings.TrimSpace(name)), "-")
	s = strings.Trim(s, "-")
	if len(s) > 48 {
		s = strings.TrimRight(s[:48], "-")
	}
	return s
}
