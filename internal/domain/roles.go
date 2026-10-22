package domain

import (
	"regexp"
	"strings"
)

// Role IDs with special meaning. Every product has a Product Manager role,
// and the supervisor holds the Engineering Manager role.
const (
	RoleProductManager          = "product-manager"
	RoleAssociateProductManager = "associate-product-manager"
	RoleEngineeringManager      = "engineering-manager"
)

// Team is the part of a product's team a role belongs to. The Product
// Manager supervises the product team, the Engineering Manager the tech
// team. Template roles have a fixed team; a custom role gets the team a lead
// picks when creating it. Custom roles saved before teams existed have none.
type Team string

const (
	TeamNone    Team = ""
	TeamProduct Team = "product"
	TeamTech    Team = "tech"
)

func (t Team) Valid() bool { return t == TeamProduct || t == TeamTech }

// Title is the team's display name.
func (t Team) Title() string {
	switch t {
	case TeamProduct:
		return "Product team"
	case TeamTech:
		return "Tech team"
	}
	return "No team"
}

// RoleDef is a role defined for one product. Roles describe responsibilities,
// not what a person may contribute.
type RoleDef struct {
	ID          string
	Name        string
	Description string
	Custom      bool
	Team        Team
}

// RoleTemplates are the standard roles every new product starts with.
func RoleTemplates() []RoleDef {
	return []RoleDef{
		{ID: RoleProductManager, Name: "Product Manager", Team: TeamProduct, Description: "Owns product direction: goals, users, scope, business rules and acceptance criteria."},
		{ID: RoleAssociateProductManager, Name: "Associate Product Manager", Team: TeamProduct, Description: "User needs, acceptance criteria and feature-level scope, under the Product Manager."},
		{ID: RoleEngineeringManager, Name: "Engineering Manager", Team: TeamTech, Description: "Supervises the tech team, and reviews and merges technical context."},
		{ID: "backend-developer", Name: "Backend Developer", Team: TeamTech, Description: "Architecture, APIs, data models and implementation constraints."},
		{ID: "frontend-developer", Name: "Frontend Developer", Team: TeamTech, Description: "Web interfaces, user flows and client contracts."},
		{ID: "ios-developer", Name: "iOS Developer", Team: TeamTech, Description: "iOS behavior and platform constraints."},
		{ID: "android-developer", Name: "Android Developer", Team: TeamTech, Description: "Android behavior and platform constraints."},
		{ID: "qa-engineer", Name: "QA Engineer", Team: TeamTech, Description: "Test scenarios, validation rules and acceptance coverage."},
		{ID: "designer", Name: "Product Designer", Team: TeamProduct, Description: "UX decisions and design specifications."},
		{ID: "devops-engineer", Name: "DevOps Engineer", Team: TeamTech, Description: "Deployment, observability, reliability and operational constraints."},
	}
}

// RoleTemplate returns the standard role with the given ID.
func RoleTemplate(id string) (RoleDef, bool) {
	for _, r := range RoleTemplates() {
		if r.ID == id {
			return r, true
		}
	}
	return RoleDef{}, false
}

// TemplateTeam is the fixed team of a template role, or TeamNone for any
// other role ID.
func TemplateTeam(roleID string) Team {
	if r, ok := RoleTemplate(roleID); ok {
		return r.Team
	}
	return TeamNone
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
