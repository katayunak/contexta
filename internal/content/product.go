package content

import (
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"contexta/internal/domain"
)

type productDoc struct {
	ID              string          `yaml:"id"`
	Name            string          `yaml:"name"`
	Description     string          `yaml:"description"`
	Brief           briefDoc        `yaml:"brief"`
	ProductManager  string          `yaml:"product_manager"`
	Supervisor      string          `yaml:"supervisor"`
	SupervisorTitle string          `yaml:"supervisor_title"`
	LocalOnly       bool            `yaml:"local_only,omitempty"`
	Roles           []roleDoc       `yaml:"roles"`
	Capabilities    []capabilityDoc `yaml:"capabilities,omitempty"`
	Team            []memberDoc     `yaml:"team"`
	CreatedAt       time.Time       `yaml:"created_at"`
	CreatedBy       string          `yaml:"created_by"`
}

type briefDoc struct {
	Problem     string   `yaml:"problem"`
	TargetUsers string   `yaml:"target_users"`
	Goals       []string `yaml:"goals"`
	Scope       []string `yaml:"scope,omitempty"`
	NonGoals    []string `yaml:"non_goals,omitempty"`
}

type roleDoc struct {
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
	Custom      bool   `yaml:"custom,omitempty"`
	Team        string `yaml:"team,omitempty"` // custom roles only; template roles have a fixed team
}

type capabilityDoc struct {
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
}

type memberDoc struct {
	Person string   `yaml:"person"`
	Roles  []string `yaml:"roles"`
}

type peopleDoc struct {
	People []personDoc `yaml:"people"`
}

type personDoc struct {
	ID    string `yaml:"id"`
	Name  string `yaml:"name"`
	Email string `yaml:"email,omitempty"`
	Kind  string `yaml:"kind,omitempty"` // defaults to human
}

// ParseProduct parses and validates a product.yaml file.
func ParseProduct(data []byte) (domain.Product, error) {
	var doc productDoc
	if err := decodeStrict(data, &doc); err != nil {
		return domain.Product{}, err
	}
	p := domain.Product{
		ID:          doc.ID,
		Name:        doc.Name,
		Description: strings.TrimSpace(doc.Description),
		Brief: domain.Brief{
			Problem:     strings.TrimSpace(doc.Brief.Problem),
			TargetUsers: strings.TrimSpace(doc.Brief.TargetUsers),
			Goals:       doc.Brief.Goals,
			Scope:       doc.Brief.Scope,
			NonGoals:    doc.Brief.NonGoals,
		},
		ProductManagerID: doc.ProductManager,
		SupervisorID:     doc.Supervisor,
		SupervisorTitle:  doc.SupervisorTitle,
		LocalOnly:        doc.LocalOnly,
		CreatedAt:        doc.CreatedAt,
		CreatedBy:        doc.CreatedBy,
	}
	for _, r := range doc.Roles {
		team := domain.Team(r.Team)
		if t := domain.TemplateTeam(r.ID); !r.Custom && t != domain.TeamNone {
			team = t
		}
		p.Roles = append(p.Roles, domain.RoleDef{ID: r.ID, Name: r.Name, Description: r.Description, Custom: r.Custom, Team: team})
	}
	for _, c := range doc.Capabilities {
		p.Capabilities = append(p.Capabilities, domain.Capability{ID: c.ID, Name: c.Name, Description: c.Description})
	}
	for _, m := range doc.Team {
		p.Team = append(p.Team, domain.Membership{PersonID: m.Person, Roles: m.Roles})
	}
	if err := p.Validate(); err != nil {
		return domain.Product{}, err
	}
	return p, nil
}

// RenderProduct serializes a product as product.yaml.
func RenderProduct(p domain.Product) ([]byte, error) {
	doc := productDoc{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Brief: briefDoc{
			Problem:     p.Brief.Problem,
			TargetUsers: p.Brief.TargetUsers,
			Goals:       p.Brief.Goals,
			Scope:       p.Brief.Scope,
			NonGoals:    p.Brief.NonGoals,
		},
		ProductManager:  p.ProductManagerID,
		Supervisor:      p.SupervisorID,
		SupervisorTitle: p.SupervisorTitle,
		LocalOnly:       p.LocalOnly,
		CreatedAt:       p.CreatedAt.UTC(),
		CreatedBy:       p.CreatedBy,
	}
	for _, r := range p.Roles {
		d := roleDoc{ID: r.ID, Name: r.Name, Description: r.Description, Custom: r.Custom}
		if r.Custom {
			d.Team = string(r.Team)
		}
		doc.Roles = append(doc.Roles, d)
	}
	for _, c := range p.Capabilities {
		doc.Capabilities = append(doc.Capabilities, capabilityDoc{ID: c.ID, Name: c.Name, Description: c.Description})
	}
	for _, m := range p.Team {
		doc.Team = append(doc.Team, memberDoc{Person: m.PersonID, Roles: m.Roles})
	}
	return yaml.Marshal(doc)
}

// ParsePeople parses and validates the people directory.
func ParsePeople(data []byte) ([]domain.Person, error) {
	var doc peopleDoc
	if err := decodeStrict(data, &doc); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	people := make([]domain.Person, 0, len(doc.People))
	for _, d := range doc.People {
		kind := domain.ActorKind(d.Kind)
		if kind == "" {
			kind = domain.ActorHuman
		}
		p := domain.Person{ID: d.ID, Name: d.Name, Email: d.Email, Kind: kind}
		if err := p.Validate(); err != nil {
			return nil, err
		}
		if seen[p.ID] {
			return nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "people", Message: "lists " + p.ID + " twice"}}}
		}
		seen[p.ID] = true
		people = append(people, p)
	}
	return people, nil
}

// RenderPeople serializes the people directory.
func RenderPeople(people []domain.Person) ([]byte, error) {
	doc := peopleDoc{People: []personDoc{}}
	for _, p := range people {
		d := personDoc{ID: p.ID, Name: p.Name, Email: p.Email}
		if p.Kind == domain.ActorAgent {
			d.Kind = string(domain.ActorAgent)
		}
		doc.People = append(doc.People, d)
	}
	return yaml.Marshal(doc)
}
