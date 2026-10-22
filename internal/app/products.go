package app

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"contexta/internal/domain"
)

type BriefView struct {
	Problem     string   `json:"problem"`
	TargetUsers string   `json:"targetUsers"`
	Goals       []string `json:"goals"`
	Scope       []string `json:"scope"`
	NonGoals    []string `json:"nonGoals"`
}

type RoleView struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Custom      bool        `json:"custom"`
	Team        domain.Team `json:"team"` // "product", "tech", or "" for a custom role without a team yet
	TeamTitle   string      `json:"teamTitle"`
	MemberCount int         `json:"memberCount"`
}

// RoleTemplateView is a template role the product doesn't have yet, which a
// lead can add on Team & Roles, such as the Associate Product Manager for
// products created before it existed.
type RoleTemplateView struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Team        domain.Team `json:"team"`
	TeamTitle   string      `json:"teamTitle"`
}

type CapabilityView struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ItemCount   int    `json:"itemCount"`
}

type MemberView struct {
	Person           ActorRef  `json:"person"`
	Roles            []RoleRef `json:"roles"`
	IsProductManager bool      `json:"isProductManager"`
	IsSupervisor     bool      `json:"isSupervisor"`
	OwnedItems       int       `json:"ownedItems"`
}

type ProductDetail struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	Brief           BriefView  `json:"brief"`
	ProductManager  ActorRef   `json:"productManager"`
	Supervisor      ActorRef   `json:"supervisor"`
	SupervisorTitle string     `json:"supervisorTitle"`
	LocalOnly       bool       `json:"localOnly"`
	Roles           []RoleView `json:"roles"`
	// MissingTemplates are the template roles the product doesn't have.
	MissingTemplates []RoleTemplateView `json:"missingTemplates"`
	Capabilities     []CapabilityView   `json:"capabilities"`
	Team             []MemberView       `json:"team"`
	CreatedAt        time.Time          `json:"createdAt"`
	CreatedBy        ActorRef           `json:"createdBy"`
}

type ProductSummary struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	ProductManager  ActorRef `json:"productManager"`
	Supervisor      ActorRef `json:"supervisor"`
	LocalOnly       bool     `json:"localOnly"`
	MemberCount     int      `json:"memberCount"`
	CapabilityCount int      `json:"capabilityCount"`
	ApprovedItems   int      `json:"approvedItems"`
	PendingReviews  int      `json:"pendingReviews"`
	AwaitingMerge   int      `json:"awaitingMerge"`
	// AwaitingMergeProduct counts the product-group contributions among
	// them: the Product Manager's to merge; the rest are the Engineering
	// Manager's.
	AwaitingMergeProduct int    `json:"awaitingMergeProduct"`
	OpenFeatures         int    `json:"openFeatures"`
	Health               Health `json:"health"`
}

type PersonView struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Email    string           `json:"email,omitempty"`
	Kind     domain.ActorKind `json:"kind"`
	Products []PersonProduct  `json:"products"`
}

// PersonProduct shows a person's roles in one product.
type PersonProduct struct {
	ProductID        string    `json:"productId"`
	ProductName      string    `json:"productName"`
	Roles            []RoleRef `json:"roles"`
	IsProductManager bool      `json:"isProductManager"`
	IsSupervisor     bool      `json:"isSupervisor"`
}

func (v views) productDetail() ProductDetail {
	p := v.snap.product
	d := ProductDetail{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		Brief: BriefView{
			Problem:     p.Brief.Problem,
			TargetUsers: p.Brief.TargetUsers,
			Goals:       orEmpty(p.Brief.Goals),
			Scope:       orEmpty(p.Brief.Scope),
			NonGoals:    orEmpty(p.Brief.NonGoals),
		},
		ProductManager:   v.personInRole(p.ProductManagerID, domain.RoleProductManager),
		Supervisor:       v.person(p.SupervisorID),
		SupervisorTitle:  p.SupervisorTitle,
		LocalOnly:        p.LocalOnly,
		Roles:            []RoleView{},
		MissingTemplates: []RoleTemplateView{},
		Capabilities:     []CapabilityView{},
		Team:             []MemberView{},
		CreatedAt:        p.CreatedAt,
		CreatedBy:        v.person(p.CreatedBy),
	}
	d.Supervisor.RoleName = p.SupervisorTitle

	owned := map[string]int{}
	capItems := map[string]int{}
	for _, it := range v.snap.catalog.ActiveItems() {
		owned[it.Owner.PersonID]++
		capItems[it.Capability]++
	}
	for _, r := range p.Roles {
		count := 0
		for _, m := range p.Team {
			if domain.ContainsString(m.Roles, r.ID) {
				count++
			}
		}
		team := p.RoleTeam(r.ID)
		d.Roles = append(d.Roles, RoleView{ID: r.ID, Name: r.Name, Description: r.Description, Custom: r.Custom, Team: team, TeamTitle: team.Title(), MemberCount: count})
	}
	for _, t := range domain.RoleTemplates() {
		if _, ok := p.Role(t.ID); !ok {
			d.MissingTemplates = append(d.MissingTemplates, RoleTemplateView{ID: t.ID, Name: t.Name, Description: t.Description, Team: t.Team, TeamTitle: t.Team.Title()})
		}
	}
	for _, c := range p.Capabilities {
		d.Capabilities = append(d.Capabilities, CapabilityView{ID: c.ID, Name: c.Name, Description: c.Description, ItemCount: capItems[c.ID]})
	}
	for _, m := range p.Team {
		mv := MemberView{
			Person:           v.person(m.PersonID),
			Roles:            []RoleRef{},
			IsProductManager: p.IsProductManager(m.PersonID),
			IsSupervisor:     p.IsSupervisor(m.PersonID),
			OwnedItems:       owned[m.PersonID],
		}
		for _, rid := range m.Roles {
			if r, ok := p.Role(rid); ok {
				mv.Roles = append(mv.Roles, RoleRef{ID: r.ID, Name: r.Name})
			}
		}
		d.Team = append(d.Team, mv)
	}
	sort.SliceStable(d.Team, func(i, j int) bool {
		rank := func(m MemberView) int {
			switch {
			case m.IsProductManager:
				return 0
			case m.IsSupervisor:
				return 1
			}
			return 2
		}
		if ri, rj := rank(d.Team[i]), rank(d.Team[j]); ri != rj {
			return ri < rj
		}
		return d.Team[i].Person.Name < d.Team[j].Person.Name
	})
	return d
}

// ListProducts summarizes every product for the catalog.
func (s *Service) ListProducts(ctx context.Context) ([]ProductSummary, error) {
	products, err := s.store.Products(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ProductSummary, 0, len(products))
	for _, p := range products {
		snap, err := s.load(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		v := views{snap}
		counts := countItems(snap, s.gen.Generate(snap.catalog))
		sup := v.person(p.SupervisorID)
		sup.RoleName = p.SupervisorTitle
		out = append(out, ProductSummary{
			ID:                   p.ID,
			Name:                 p.Name,
			Description:          p.Description,
			ProductManager:       v.personInRole(p.ProductManagerID, domain.RoleProductManager),
			Supervisor:           sup,
			LocalOnly:            p.LocalOnly,
			MemberCount:          len(p.Team),
			CapabilityCount:      len(p.Capabilities),
			ApprovedItems:        counts.Approved,
			PendingReviews:       counts.PendingReview,
			AwaitingMerge:        counts.AwaitingMerge,
			AwaitingMergeProduct: counts.AwaitingMergeProduct,
			OpenFeatures:         counts.OpenFeatures,
			Health:               assessHealth(counts),
		})
	}
	return out, nil
}

// GetProduct returns the product brief, leadership, roles, capabilities and team.
func (s *Service) GetProduct(ctx context.Context, productID string) (ProductDetail, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ProductDetail{}, err
	}
	return views{snap}.productDetail(), nil
}

type CapabilityInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type CreateProductInput struct {
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	Problem          string            `json:"problem"`
	TargetUsers      string            `json:"targetUsers"`
	Goals            []string          `json:"goals"`
	Scope            []string          `json:"scope"`
	NonGoals         []string          `json:"nonGoals"`
	ProductManagerID string            `json:"productManagerId"`
	SupervisorID     string            `json:"supervisorId"`
	SupervisorTitle  string            `json:"supervisorTitle"`
	Capabilities     []CapabilityInput `json:"capabilities"`
}

// CreateProduct creates a product with the standard role templates, its
// Product Manager and supervisor as the first members, a copy of the base
// context guide and an initial (empty) main context.
func (s *Service) CreateProduct(ctx context.Context, actorID string, in CreateProductInput) (ProductDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return ProductDetail{}, err
	}
	people, err := s.peopleIndex(ctx)
	if err != nil {
		return ProductDetail{}, err
	}
	var errs domain.ValidationError
	if _, ok := people[in.ProductManagerID]; !ok {
		errs.Add("productManagerId", "choose an existing person as Product Manager")
	}
	if _, ok := people[in.SupervisorID]; !ok {
		errs.Add("supervisorId", "choose an existing person as supervisor")
	}
	id := domain.Slugify(in.Name)
	if id == "" {
		errs.Add("name", "must contain letters or digits")
	}

	title := strings.TrimSpace(in.SupervisorTitle)
	if title == "" {
		title = "Engineering Manager"
	}
	p := domain.Product{
		ID:          id,
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		Brief: domain.Brief{
			Problem:     strings.TrimSpace(in.Problem),
			TargetUsers: strings.TrimSpace(in.TargetUsers),
			Goals:       cleanList(in.Goals),
			Scope:       cleanList(in.Scope),
			NonGoals:    cleanList(in.NonGoals),
		},
		ProductManagerID: in.ProductManagerID,
		SupervisorID:     in.SupervisorID,
		SupervisorTitle:  title,
		Roles:            domain.RoleTemplates(),
		CreatedAt:        s.now(),
		CreatedBy:        actorID,
	}
	p.Team = []domain.Membership{{PersonID: in.ProductManagerID, Roles: []string{domain.RoleProductManager}}}
	if in.SupervisorID != in.ProductManagerID {
		p.Team = append(p.Team, domain.Membership{PersonID: in.SupervisorID, Roles: []string{domain.RoleEngineeringManager}})
	}
	for i, c := range in.Capabilities {
		capID := domain.Slugify(c.Name)
		if capID == "" {
			errs.Add(fmt.Sprintf("capabilities[%d].name", i), "is required")
			continue
		}
		if _, dup := p.Capability(capID); dup {
			errs.Add(fmt.Sprintf("capabilities[%d].name", i), "is listed twice")
			continue
		}
		p.Capabilities = append(p.Capabilities, domain.Capability{ID: capID, Name: strings.TrimSpace(c.Name), Description: strings.TrimSpace(c.Description)})
	}
	if err := p.Validate(); err != nil {
		if verr, ok := err.(*domain.ValidationError); ok {
			for _, f := range verr.Fields {
				if f.Field != "id" { // reported as a name problem above
					errs.Fields = append(errs.Fields, f)
				}
			}
		}
	}
	if err := errs.OrNil(); err != nil {
		return ProductDetail{}, err
	}

	existing, err := s.store.Products(ctx)
	if err != nil {
		return ProductDetail{}, err
	}
	taken := map[string]bool{}
	for _, e := range existing {
		taken[e.ID] = true
		if strings.EqualFold(e.Name, p.Name) {
			return ProductDetail{}, fmt.Errorf("%w: a product named %q already exists", domain.ErrConflict, e.Name)
		}
	}
	for n := 2; taken[p.ID]; n++ {
		p.ID = fmt.Sprintf("%s-%d", id, n)
	}

	if err := s.store.SaveProduct(ctx, p); err != nil {
		return ProductDetail{}, err
	}
	if err := s.ensureProductGuide(ctx, p.ID); err != nil {
		return ProductDetail{}, err
	}
	if err := s.record(ctx, p.ID, actorID, domain.ActivityProductCreated, "", "",
		fmt.Sprintf("Created %s with %s as Product Manager and %s as %s.", p.Name, people[p.ProductManagerID].Name, people[p.SupervisorID].Name, title)); err != nil {
		return ProductDetail{}, err
	}
	snap, err := s.load(ctx, p.ID)
	if err != nil {
		return ProductDetail{}, err
	}
	if _, err := s.refreshMainContextLocked(ctx, snap.catalog, actorID, "Product created"); err != nil {
		return ProductDetail{}, err
	}
	return views{snap}.productDetail(), nil
}

type BriefInput struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Problem     string   `json:"problem"`
	TargetUsers string   `json:"targetUsers"`
	Goals       []string `json:"goals"`
	Scope       []string `json:"scope"`
	NonGoals    []string `json:"nonGoals"`
}

// UpdateBrief changes the product definition. Only the Product Manager owns it.
func (s *Service) UpdateBrief(ctx context.Context, actorID, productID string, in BriefInput) (ProductDetail, error) {
	return s.mutateProduct(ctx, actorID, productID, func(p *domain.Product) (domain.ActivityKind, string, string, error) {
		if !p.IsProductManager(actorID) {
			return "", "", "", fmt.Errorf("%w: only the Product Manager can edit the product brief", domain.ErrForbidden)
		}
		p.Name = strings.TrimSpace(in.Name)
		p.Description = strings.TrimSpace(in.Description)
		p.Brief = domain.Brief{
			Problem:     strings.TrimSpace(in.Problem),
			TargetUsers: strings.TrimSpace(in.TargetUsers),
			Goals:       cleanList(in.Goals),
			Scope:       cleanList(in.Scope),
			NonGoals:    cleanList(in.NonGoals),
		}
		return domain.ActivityBriefUpdated, "Updated the product brief.", "", nil
	})
}

type LeadershipInput struct {
	ProductManagerID string `json:"productManagerId"`
	SupervisorID     string `json:"supervisorId"`
	SupervisorTitle  string `json:"supervisorTitle"`
}

// SetLeadership designates the Product Manager and the supervisor. New leads
// join the team if needed; the Product Manager always holds the Product
// Manager role and the supervisor the Engineering Manager role.
func (s *Service) SetLeadership(ctx context.Context, actorID, productID string, in LeadershipInput) (ProductDetail, error) {
	people, err := s.peopleIndex(ctx)
	if err != nil {
		return ProductDetail{}, err
	}
	return s.mutateProduct(ctx, actorID, productID, func(p *domain.Product) (domain.ActivityKind, string, string, error) {
		if err := requireLead(*p, actorID, "change product leadership"); err != nil {
			return "", "", "", err
		}
		var errs domain.ValidationError
		if _, ok := people[in.ProductManagerID]; !ok {
			errs.Add("productManagerId", "choose an existing person")
		}
		if _, ok := people[in.SupervisorID]; !ok {
			errs.Add("supervisorId", "choose an existing person")
		}
		if err := errs.OrNil(); err != nil {
			return "", "", "", err
		}
		ensureRole(p, in.ProductManagerID, domain.RoleProductManager)
		if in.SupervisorID != in.ProductManagerID {
			ensureRole(p, in.SupervisorID, domain.RoleEngineeringManager)
		}
		p.ProductManagerID = in.ProductManagerID
		p.SupervisorID = in.SupervisorID
		if t := strings.TrimSpace(in.SupervisorTitle); t != "" {
			p.SupervisorTitle = t
		}
		return domain.ActivityLeadershipChanged,
			fmt.Sprintf("Product Manager: %s. %s: %s.", people[p.ProductManagerID].Name, p.SupervisorTitle, people[p.SupervisorID].Name), "", nil
	})
}

type LocalOnlyInput struct {
	LocalOnly bool `json:"localOnly"`
}

// SetLocalOnly marks a product local-only, or clears the mark. A local-only
// product is never sent to an AI provider, and the server refuses to listen
// beyond this machine while one exists. Only product leads change it.
func (s *Service) SetLocalOnly(ctx context.Context, actorID, productID string, in LocalOnlyInput) (ProductDetail, error) {
	return s.mutateProduct(ctx, actorID, productID, func(p *domain.Product) (domain.ActivityKind, string, string, error) {
		if err := requireLead(*p, actorID, "change whether the product is local-only"); err != nil {
			return "", "", "", err
		}
		if in.LocalOnly && s.nonLoopback {
			return "", "", "", fmt.Errorf("%w: the server listens beyond this machine; restart it on a loopback address before making %s local-only", domain.ErrConflict, p.Name)
		}
		if _, running := s.runningLocked(p.ID); in.LocalOnly && running {
			return "", "", "", fmt.Errorf("%w: a generation is running for %s; wait for it to finish or cancel it", domain.ErrConflict, p.Name)
		}
		p.LocalOnly = in.LocalOnly
		if in.LocalOnly {
			return domain.ActivityLocalOnlyChanged, "Made the product local-only: it is never sent to an AI provider.", "", nil
		}
		return domain.ActivityLocalOnlyChanged, "The product is no longer local-only.", "", nil
	})
}

// CheckListener refuses a server that listens beyond this machine while a
// product is local-only. The server calls it at startup, after Check.
func (s *Service) CheckListener(ctx context.Context) error {
	if !s.nonLoopback {
		return nil
	}
	products, err := s.store.Products(ctx)
	if err != nil {
		return err
	}
	var names []string
	for _, p := range products {
		if p.LocalOnly {
			names = append(names, p.Name)
		}
	}
	if len(names) > 0 {
		return fmt.Errorf("%s must stay on this machine (local-only); use a loopback address such as 127.0.0.1:8080", strings.Join(names, ", "))
	}
	return nil
}

type MemberInput struct {
	Roles []string `json:"roles"`
}

// SetMember adds a person to the team or changes their roles.
func (s *Service) SetMember(ctx context.Context, actorID, productID, personID string, in MemberInput) (ProductDetail, error) {
	people, err := s.peopleIndex(ctx)
	if err != nil {
		return ProductDetail{}, err
	}
	return s.mutateProduct(ctx, actorID, productID, func(p *domain.Product) (domain.ActivityKind, string, string, error) {
		if err := requireLead(*p, actorID, "manage the team"); err != nil {
			return "", "", "", err
		}
		person, ok := people[personID]
		if !ok {
			return "", "", "", fmt.Errorf("person %q: %w", personID, domain.ErrNotFound)
		}
		roles := dedupe(in.Roles)
		if len(roles) == 0 {
			return "", "", "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "roles", Message: "choose at least one role"}}}
		}
		for _, r := range roles {
			if _, ok := p.Role(r); !ok {
				return "", "", "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "roles", Message: fmt.Sprintf("role %q is not defined for %s", r, p.Name)}}}
			}
		}
		if p.IsProductManager(personID) && !domain.ContainsString(roles, domain.RoleProductManager) {
			return "", "", "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "roles", Message: "the Product Manager must keep the Product Manager role; designate another PM first"}}}
		}
		if p.IsSupervisor(personID) && !domain.ContainsString(roles, domain.RoleEngineeringManager) {
			return "", "", "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "roles", Message: fmt.Sprintf("the %s must keep the Engineering Manager role; designate another supervisor first", p.SupervisorTitle)}}}
		}
		names := roleNames(*p, roles)
		for i := range p.Team {
			if p.Team[i].PersonID == personID {
				p.Team[i].Roles = roles
				return domain.ActivityMemberUpdated, fmt.Sprintf("%s now holds: %s.", person.Name, names), "", nil
			}
		}
		p.Team = append(p.Team, domain.Membership{PersonID: personID, Roles: roles})
		return domain.ActivityMemberAdded, fmt.Sprintf("Added %s as %s.", person.Name, names), "", nil
	})
}

// RemoveMember removes a person from the team when they hold no
// responsibilities that would be left without an owner.
func (s *Service) RemoveMember(ctx context.Context, actorID, productID, personID string) (ProductDetail, error) {
	return s.mutateProduct(ctx, actorID, productID, func(p *domain.Product) (domain.ActivityKind, string, string, error) {
		if err := requireLead(*p, actorID, "manage the team"); err != nil {
			return "", "", "", err
		}
		if !p.IsMember(personID) {
			return "", "", "", fmt.Errorf("member %q: %w", personID, domain.ErrNotFound)
		}
		snap, err := s.load(ctx, productID) // safe: mutateProduct holds the write lock
		if err != nil {
			return "", "", "", err
		}
		var owned, reviewing []string
		for _, it := range snap.catalog.ActiveItems() {
			if it.Owner.PersonID == personID {
				owned = append(owned, it.ID)
			}
		}
		for _, c := range snap.contributions {
			if c.Status == domain.StatusPendingReview && c.ReviewerID == personID {
				reviewing = append(reviewing, c.ID)
			}
		}
		switch {
		case p.IsLead(personID):
			return "", "", "", fmt.Errorf("%w: designate a new Product Manager or supervisor before removing %s", domain.ErrConflict, personID)
		case len(owned) > 0:
			return "", "", "", fmt.Errorf("%w: %s still owns %s; reassign ownership first", domain.ErrConflict, personID, strings.Join(owned, ", "))
		case len(reviewing) > 0:
			return "", "", "", fmt.Errorf("%w: %s is reviewing %s; reassign the review first", domain.ErrConflict, personID, strings.Join(reviewing, ", "))
		}
		team := make([]domain.Membership, 0, len(p.Team))
		for _, m := range p.Team {
			if m.PersonID != personID {
				team = append(team, m)
			}
		}
		p.Team = team
		return domain.ActivityMemberRemoved, fmt.Sprintf("Removed %s from the team.", snap.people[personID].Name), "", nil
	})
}

// RoleInput adds a role: a template role by its ID (Template), such as the
// Associate Product Manager for a product created before it existed, or a
// custom role with a name and the team it belongs to.
type RoleInput struct {
	Template    string      `json:"template"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Team        domain.Team `json:"team"` // custom roles: product or tech
}

// CreateRole adds a template role the product doesn't have yet, or a custom
// role in the team a lead picks. Contexta never guesses a custom role's team.
func (s *Service) CreateRole(ctx context.Context, actorID, productID string, in RoleInput) (ProductDetail, error) {
	return s.mutateProduct(ctx, actorID, productID, func(p *domain.Product) (domain.ActivityKind, string, string, error) {
		if err := requireLead(*p, actorID, "define roles"); err != nil {
			return "", "", "", err
		}
		if id := strings.TrimSpace(in.Template); id != "" {
			t, ok := domain.RoleTemplate(id)
			if !ok {
				return "", "", "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "template", Message: fmt.Sprintf("%q is not a template role", id)}}}
			}
			if _, exists := p.Role(t.ID); exists {
				return "", "", "", fmt.Errorf("%w: %s already has the %s role", domain.ErrConflict, p.Name, t.Name)
			}
			p.Roles = append(p.Roles, t)
			return domain.ActivityRoleCreated, fmt.Sprintf("Added the %s role (%s).", t.Name, strings.ToLower(t.Team.Title())), "", nil
		}
		var errs domain.ValidationError
		id := domain.Slugify(in.Name)
		if id == "" {
			errs.Add("name", "is required")
		}
		if !in.Team.Valid() {
			errs.Add("team", "choose the product team or the tech team")
		}
		if err := errs.OrNil(); err != nil {
			return "", "", "", err
		}
		if _, exists := p.Role(id); exists {
			return "", "", "", fmt.Errorf("%w: a role named %q already exists", domain.ErrConflict, in.Name)
		}
		if _, template := domain.RoleTemplate(id); template {
			return "", "", "", fmt.Errorf("%w: %q is a template role; add it as a template instead", domain.ErrConflict, strings.TrimSpace(in.Name))
		}
		name := strings.TrimSpace(in.Name)
		p.Roles = append(p.Roles, domain.RoleDef{ID: id, Name: name, Description: strings.TrimSpace(in.Description), Custom: true, Team: in.Team})
		return domain.ActivityRoleCreated, fmt.Sprintf("Added custom role %s (%s).", name, strings.ToLower(in.Team.Title())), "", nil
	})
}

// RoleTeamInput is the team a lead picks for a custom role.
type RoleTeamInput struct {
	Team domain.Team `json:"team"`
}

// SetRoleTeam puts a custom role saved before teams existed in the team a
// lead picks, so its instructions can be generated and approved by that
// team's supervisor. A team is picked once: template roles have a fixed
// team, and a custom role keeps the team it was given, since its approved
// instructions name that team's supervisor.
func (s *Service) SetRoleTeam(ctx context.Context, actorID, productID, roleID string, in RoleTeamInput) (ProductDetail, error) {
	return s.mutateProduct(ctx, actorID, productID, func(p *domain.Product) (domain.ActivityKind, string, string, error) {
		if err := requireLead(*p, actorID, "pick a role's team"); err != nil {
			return "", "", "", err
		}
		i := slices.IndexFunc(p.Roles, func(r domain.RoleDef) bool { return r.ID == roleID })
		if i < 0 {
			return "", "", "", fmt.Errorf("role %q of %s: %w", roleID, p.Name, domain.ErrNotFound)
		}
		r := &p.Roles[i]
		if team := p.RoleTeam(r.ID); team != domain.TeamNone {
			return "", "", "", fmt.Errorf("%w: the %s role is already in the %s", domain.ErrConflict, r.Name, strings.ToLower(team.Title()))
		}
		if !in.Team.Valid() {
			return "", "", "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "team", Message: "choose the product team or the tech team"}}}
		}
		r.Team = in.Team
		return domain.ActivityRoleTeamSet, fmt.Sprintf("Put the %s role in the %s.", r.Name, strings.ToLower(in.Team.Title())), "", nil
	})
}

// AddCapability adds a capability and regenerates the main context, whose
// capabilities section depends on it.
func (s *Service) AddCapability(ctx context.Context, actorID, productID string, in CapabilityInput) (ProductDetail, error) {
	return s.mutateProduct(ctx, actorID, productID, func(p *domain.Product) (domain.ActivityKind, string, string, error) {
		if err := requireLead(*p, actorID, "add capabilities"); err != nil {
			return "", "", "", err
		}
		id := domain.Slugify(in.Name)
		if id == "" {
			return "", "", "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "name", Message: "is required"}}}
		}
		if _, exists := p.Capability(id); exists {
			return "", "", "", fmt.Errorf("%w: a capability named %q already exists", domain.ErrConflict, in.Name)
		}
		name := strings.TrimSpace(in.Name)
		p.Capabilities = append(p.Capabilities, domain.Capability{ID: id, Name: name, Description: strings.TrimSpace(in.Description)})
		return domain.ActivityCapabilityAdded, fmt.Sprintf("Added capability %s.", name), "Capability " + name + " added", nil
	})
}

// mutateProduct applies a change to product.yaml under the write lock,
// validates the result, records an event and, when trigger is set,
// regenerates the main context.
func (s *Service) mutateProduct(ctx context.Context, actorID, productID string,
	change func(p *domain.Product) (kind domain.ActivityKind, summary, trigger string, err error)) (ProductDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return ProductDetail{}, err
	}
	p, err := s.store.Product(ctx, productID)
	if err != nil {
		return ProductDetail{}, err
	}
	kind, summary, trigger, err := change(&p)
	if err != nil {
		return ProductDetail{}, err
	}
	if err := p.Validate(); err != nil {
		return ProductDetail{}, err
	}
	if err := s.store.SaveProduct(ctx, p); err != nil {
		return ProductDetail{}, err
	}
	if err := s.record(ctx, productID, actorID, kind, "", "", summary); err != nil {
		return ProductDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ProductDetail{}, err
	}
	if trigger != "" {
		if _, err := s.refreshMainContextLocked(ctx, snap.catalog, actorID, trigger); err != nil {
			return ProductDetail{}, err
		}
	}
	return views{snap}.productDetail(), nil
}

// ListPeople returns everyone with their roles across products.
func (s *Service) ListPeople(ctx context.Context) ([]PersonView, error) {
	people, err := s.store.People(ctx)
	if err != nil {
		return nil, err
	}
	products, err := s.store.Products(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PersonView, 0, len(people))
	for _, person := range people {
		pv := PersonView{ID: person.ID, Name: person.Name, Email: person.Email, Kind: person.Kind, Products: []PersonProduct{}}
		for _, p := range products {
			m, ok := p.Member(person.ID)
			if !ok {
				continue
			}
			pp := PersonProduct{ProductID: p.ID, ProductName: p.Name, Roles: []RoleRef{}, IsProductManager: p.IsProductManager(person.ID), IsSupervisor: p.IsSupervisor(person.ID)}
			for _, rid := range m.Roles {
				if r, ok := p.Role(rid); ok {
					pp.Roles = append(pp.Roles, RoleRef{ID: r.ID, Name: r.Name})
				}
			}
			pv.Products = append(pv.Products, pp)
		}
		out = append(out, pv)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

type PersonInput struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// CreatePerson adds someone to the people directory so they can join products.
func (s *Service) CreatePerson(ctx context.Context, in PersonInput) (PersonView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	people, err := s.store.People(ctx)
	if err != nil {
		return PersonView{}, err
	}
	base := domain.Slugify(in.Name)
	person := domain.Person{ID: base, Name: strings.TrimSpace(in.Name), Email: strings.TrimSpace(in.Email), Kind: domain.ActorHuman}
	taken := map[string]bool{}
	for _, p := range people {
		taken[p.ID] = true
		if person.Email != "" && strings.EqualFold(p.Email, person.Email) {
			return PersonView{}, fmt.Errorf("%w: %s already uses %s", domain.ErrConflict, p.Name, person.Email)
		}
	}
	for n := 2; base != "" && taken[person.ID]; n++ {
		person.ID = fmt.Sprintf("%s-%d", base, n)
	}
	if err := person.Validate(); err != nil {
		return PersonView{}, err
	}
	if err := s.store.SavePeople(ctx, append(people, person)); err != nil {
		return PersonView{}, err
	}
	return PersonView{ID: person.ID, Name: person.Name, Email: person.Email, Kind: person.Kind, Products: []PersonProduct{}}, nil
}

func ensureRole(p *domain.Product, personID, roleID string) {
	for i := range p.Team {
		if p.Team[i].PersonID == personID {
			if !domain.ContainsString(p.Team[i].Roles, roleID) {
				p.Team[i].Roles = append(p.Team[i].Roles, roleID)
			}
			return
		}
	}
	p.Team = append(p.Team, domain.Membership{PersonID: personID, Roles: []string{roleID}})
}

func roleNames(p domain.Product, roles []string) string {
	names := make([]string, 0, len(roles))
	for _, r := range roles {
		if def, ok := p.Role(r); ok {
			names = append(names, def.Name)
		}
	}
	return strings.Join(names, ", ")
}

func cleanList(values []string) []string {
	var out []string
	for _, v := range values {
		if t := strings.TrimSpace(v); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func dedupe(values []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
