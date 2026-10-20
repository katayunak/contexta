package domain

import (
	"fmt"
	"strings"
	"time"
)

// Capability is a functional area within a product, e.g. Payments within Bill.
type Capability struct {
	ID          string
	Name        string
	Description string
}

// Membership assigns a person one or more of the product's roles.
type Membership struct {
	PersonID string
	Roles    []string
}

// Brief is the product definition maintained by the Product Manager.
type Brief struct {
	Problem     string
	TargetUsers string
	Goals       []string
	Scope       []string
	NonGoals    []string
}

// Product is the root entity. Everything else (team, roles, capabilities,
// context items, reviews and the main context) belongs to one product.
type Product struct {
	ID               string
	Name             string
	Description      string
	Brief            Brief
	ProductManagerID string // owns product direction and reviews business context
	SupervisorID     string // governs context and reviews technical context
	SupervisorTitle  string // e.g. "Engineering Manager"
	// LocalOnly keeps the product on this machine: it is never sent to an
	// AI provider, and the server refuses to listen beyond loopback.
	LocalOnly    bool
	Roles        []RoleDef
	Capabilities []Capability
	Team         []Membership
	CreatedAt    time.Time
	CreatedBy    string
}

func (p Product) Member(personID string) (Membership, bool) {
	for _, m := range p.Team {
		if m.PersonID == personID {
			return m, true
		}
	}
	return Membership{}, false
}

func (p Product) IsMember(personID string) bool {
	_, ok := p.Member(personID)
	return ok
}

// HasRole reports whether the person holds the role in this product.
func (p Product) HasRole(personID, roleID string) bool {
	m, ok := p.Member(personID)
	return ok && contains(m.Roles, roleID)
}

func (p Product) Role(id string) (RoleDef, bool) {
	for _, r := range p.Roles {
		if r.ID == id {
			return r, true
		}
	}
	return RoleDef{}, false
}

func (p Product) Capability(id string) (Capability, bool) {
	for _, c := range p.Capabilities {
		if c.ID == id {
			return c, true
		}
	}
	return Capability{}, false
}

func (p Product) IsProductManager(personID string) bool {
	return personID != "" && personID == p.ProductManagerID
}

func (p Product) IsSupervisor(personID string) bool {
	return personID != "" && personID == p.SupervisorID
}

// IsLead reports whether the person governs the product (PM or supervisor).
func (p Product) IsLead(personID string) bool {
	return p.IsProductManager(personID) || p.IsSupervisor(personID)
}

// Validate checks the product definition and its governance invariants.
func (p Product) Validate() error {
	var errs ValidationError
	if !ValidSlug(p.ID) {
		errs.Add("id", "must be a lowercase slug")
	}
	requireText(&errs, "name", p.Name, 80)
	requireText(&errs, "description", p.Description, 500)
	requireText(&errs, "brief.problem", p.Brief.Problem, 1000)
	requireText(&errs, "brief.targetUsers", p.Brief.TargetUsers, 1000)
	if len(nonBlank(p.Brief.Goals)) == 0 {
		errs.Add("brief.goals", "at least one goal is required")
	}
	for field, list := range map[string][]string{"brief.goals": p.Brief.Goals, "brief.scope": p.Brief.Scope, "brief.nonGoals": p.Brief.NonGoals} {
		for _, v := range list {
			if len(v) > 300 {
				errs.Add(field, "entries must be at most 300 characters")
				break
			}
		}
	}

	roleIDs := map[string]bool{}
	for i, r := range p.Roles {
		if !ValidSlug(r.ID) {
			errs.Add(fmt.Sprintf("roles[%d].id", i), "must be a lowercase slug")
		}
		if roleIDs[r.ID] {
			errs.Add(fmt.Sprintf("roles[%d].id", i), "is duplicated")
		}
		roleIDs[r.ID] = true
		requireText(&errs, fmt.Sprintf("roles[%d].name", i), r.Name, 60)
	}
	if !roleIDs[RoleProductManager] {
		errs.Add("roles", "the Product Manager role is required")
	}

	capIDs := map[string]bool{}
	for i, c := range p.Capabilities {
		if !ValidSlug(c.ID) {
			errs.Add(fmt.Sprintf("capabilities[%d].id", i), "must be a lowercase slug")
		}
		if capIDs[c.ID] {
			errs.Add(fmt.Sprintf("capabilities[%d].id", i), "is duplicated")
		}
		capIDs[c.ID] = true
		requireText(&errs, fmt.Sprintf("capabilities[%d].name", i), c.Name, 60)
	}

	members := map[string]bool{}
	for i, m := range p.Team {
		if members[m.PersonID] {
			errs.Addf(fmt.Sprintf("team[%d]", i), "lists %s twice", m.PersonID)
		}
		members[m.PersonID] = true
		if len(m.Roles) == 0 {
			errs.Add(fmt.Sprintf("team[%d].roles", i), "at least one role is required")
		}
		for _, r := range m.Roles {
			if !roleIDs[r] {
				errs.Addf(fmt.Sprintf("team[%d].roles", i), "role %q is not defined for this product", r)
			}
		}
	}

	switch {
	case p.ProductManagerID == "":
		errs.Add("productManagerId", "a Product Manager is required")
	case !p.HasRole(p.ProductManagerID, RoleProductManager):
		errs.Add("productManagerId", "the Product Manager must be a member with the Product Manager role")
	}
	switch {
	case p.SupervisorID == "":
		errs.Add("supervisorId", "a supervisor is required")
	case p.SupervisorID == p.ProductManagerID:
		errs.Add("supervisorId", "the supervisor must be a different person from the Product Manager")
	case !p.IsMember(p.SupervisorID):
		errs.Add("supervisorId", "the supervisor must be a member of the product")
	}
	requireText(&errs, "supervisorTitle", p.SupervisorTitle, 60)
	return errs.OrNil()
}

func requireText(errs *ValidationError, field, value string, max int) {
	v := strings.TrimSpace(value)
	switch {
	case v == "":
		errs.Add(field, "is required")
	case len(v) > max:
		errs.Addf(field, "must be at most %d characters", max)
	}
}
