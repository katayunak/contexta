package domain

import (
	"net/mail"
	"strings"
)

// ActorKind distinguishes people from AI agents.
type ActorKind string

const (
	ActorHuman ActorKind = "human"
	ActorAgent ActorKind = "agent"
)

func (k ActorKind) Valid() bool { return k == ActorHuman || k == ActorAgent }

// Person is someone (or an agent) known to Contexta. People exist once and
// can be members of several products with different roles in each.
type Person struct {
	ID    string
	Name  string
	Email string
	Kind  ActorKind
}

func (p Person) Validate() error {
	var errs ValidationError
	if !ValidSlug(p.ID) {
		errs.Add("id", "must be a lowercase slug such as maya-chen")
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		errs.Add("name", "is required")
	} else if len(name) > 80 {
		errs.Add("name", "must be at most 80 characters")
	}
	if p.Email != "" {
		if _, err := mail.ParseAddress(p.Email); err != nil {
			errs.Add("email", "is not a valid email address")
		}
	}
	if !p.Kind.Valid() {
		errs.Add("kind", "must be human or agent")
	}
	return errs.OrNil()
}
