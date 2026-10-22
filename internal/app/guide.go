package app

import (
	"context"
	"errors"
	"fmt"

	"contexta/internal/content"
	"contexta/internal/domain"
	"contexta/internal/guide"
)

// Where a product's guide comes from.
const (
	GuideSourceProduct = "product" // the product's guide.yaml
	GuideSourceBase    = "base"    // the base guide: the product has no valid guide file
)

type PairingView struct {
	Type    domain.RelationType `json:"type"`
	Targets []domain.Category   `json:"targets"`
	Why     string              `json:"why"`
}

type CategoryGuideView struct {
	Category  domain.Category `json:"category"`
	Purpose   string          `json:"purpose"`
	When      string          `json:"when"`
	Questions []string        `json:"questions"`
	Template  string          `json:"template"`
	Facts     []string        `json:"facts"`
	Relations []PairingView   `json:"relations"`
}

// RoleGuideView is the guide for one of the product's roles. Fallback is set
// when the role has no guide of its own and uses the general guide.
type RoleGuideView struct {
	Role       RoleRef           `json:"role"`
	Fallback   bool              `json:"fallback"`
	Categories []domain.Category `json:"categories"`
	Reads      []domain.Category `json:"reads"` // categories of other roles' context this role reads
	Start      []string          `json:"start"`
}

// GuideView is a product's context guide.
type GuideView struct {
	Source     string              `json:"source"`
	Problems   []string            `json:"problems"` // why the product's guide file is not used
	Categories []CategoryGuideView `json:"categories"`
	Roles      []RoleGuideView     `json:"roles"`
}

// RoleGuideDetail is one role's guide with its categories' guides and the
// agent instructions built for it.
type RoleGuideDetail struct {
	RoleGuideView
	Guides       []CategoryGuideView `json:"guides"`
	Instructions string              `json:"instructions"`
	FileName     string              `json:"fileName"`
}

// productGuide resolves a product's guide: its guide.yaml over the base
// guide, or the base guide alone when the product has no valid file.
func (s *Service) productGuide(ctx context.Context, p domain.Product) (domain.Guide, string, []string, error) {
	base, err := guide.Base()
	if err != nil {
		return domain.Guide{}, "", nil, err
	}
	data, err := s.store.ProductGuide(ctx, p.ID)
	if err != nil {
		return domain.Guide{}, "", nil, err
	}
	if data == nil {
		return base, GuideSourceBase, []string{}, nil
	}
	g, err := content.ParseGuide(data)
	if err != nil {
		return base, GuideSourceBase, []string{"guide.yaml could not be read: " + err.Error()}, nil
	}
	if err := g.Validate(guideRoles(p), false); err != nil {
		var verr *domain.ValidationError
		if !errors.As(err, &verr) {
			return domain.Guide{}, "", nil, err
		}
		problems := make([]string, len(verr.Fields))
		for i, f := range verr.Fields {
			problems[i] = f.Field + ": " + f.Message
		}
		return base, GuideSourceBase, problems, nil
	}
	return g.Over(base), GuideSourceProduct, []string{}, nil
}

// guideRoles lists the roles a product's guide may describe: its own roles
// and the standard templates, which every copy of the base guide names.
func guideRoles(p domain.Product) []string {
	ids := guide.TemplateRoles()
	for _, r := range p.Roles {
		if !domain.ContainsString(ids, r.ID) {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// ensureProductGuide writes the base guide into a product that has no guide
// file yet. Existing files are never overwritten. Callers hold s.mu.
func (s *Service) ensureProductGuide(ctx context.Context, productID string) error {
	data, err := s.store.ProductGuide(ctx, productID)
	if err != nil || data != nil {
		return err
	}
	return s.store.SaveProductGuide(ctx, productID, guide.BaseFile)
}

// Guide returns the product's context guide.
func (s *Service) Guide(ctx context.Context, productID string) (GuideView, error) {
	p, err := s.store.Product(ctx, productID)
	if err != nil {
		return GuideView{}, err
	}
	g, source, problems, err := s.productGuide(ctx, p)
	if err != nil {
		return GuideView{}, err
	}
	out := GuideView{Source: source, Problems: problems, Categories: []CategoryGuideView{}, Roles: []RoleGuideView{}}
	for _, cg := range g.Categories {
		out.Categories = append(out.Categories, categoryGuideView(cg))
	}
	for _, r := range p.Roles {
		out.Roles = append(out.Roles, roleGuideView(g, r))
	}
	return out, nil
}

// RoleGuide returns one role's guide and the agent instructions for it. The
// instructions name the acting person when there is one.
func (s *Service) RoleGuide(ctx context.Context, actorID, productID, roleID string) (RoleGuideDetail, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return RoleGuideDetail{}, err
	}
	p := snap.product
	role, ok := p.Role(roleID)
	if !ok {
		return RoleGuideDetail{}, fmt.Errorf("role %q of %s: %w", roleID, p.Name, domain.ErrNotFound)
	}
	g, _, _, err := s.productGuide(ctx, p)
	if err != nil {
		return RoleGuideDetail{}, err
	}
	out := RoleGuideDetail{RoleGuideView: roleGuideView(g, role), Guides: []CategoryGuideView{}}
	var guides []domain.CategoryGuide
	for _, c := range out.Categories {
		if cg, ok := g.Category(c); ok {
			guides = append(guides, cg)
			out.Guides = append(out.Guides, categoryGuideView(cg))
		}
	}
	person := ""
	if pr, ok := snap.people[actorID]; ok && p.IsMember(actorID) {
		person = pr.Name
	}
	sc := domain.ScopeRole(snap.main, s.gen.Generate(snap.main), g, role)
	linked := append([]domain.Item(nil), sc.Context...)
	for _, d := range sc.Reading {
		linked = append(linked, d.Item)
	}
	out.Instructions = guide.Instructions(guide.InstructionsInput{
		Product:    p,
		Role:       role,
		PersonName: person,
		Categories: guides,
		Items:      snap.main.ActiveItems(),
		Linked:     linked,
	})
	out.FileName = fmt.Sprintf("contexta-%s-%s-agent-instructions.md", p.ID, role.ID)
	return out, nil
}

func roleGuideView(g domain.Guide, r domain.RoleDef) RoleGuideView {
	rg, fallback := g.Role(r.ID)
	return RoleGuideView{
		Role:       RoleRef{ID: r.ID, Name: r.Name},
		Fallback:   fallback,
		Categories: orEmpty(rg.Categories),
		Reads:      orEmpty(rg.Reads),
		Start:      orEmpty(rg.Start),
	}
}

func categoryGuideView(cg domain.CategoryGuide) CategoryGuideView {
	v := CategoryGuideView{
		Category:  cg.Category,
		Purpose:   cg.Purpose,
		When:      cg.When,
		Questions: orEmpty(cg.Questions),
		Template:  cg.Template,
		Facts:     orEmpty(cg.Facts),
		Relations: []PairingView{},
	}
	for _, p := range cg.Relations {
		v.Relations = append(v.Relations, PairingView{Type: p.Type, Targets: p.Targets, Why: p.Why})
	}
	return v
}
