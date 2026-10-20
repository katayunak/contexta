package domain

import (
	"fmt"
	"strings"
)

// GeneralRole is the role guide used by roles that have no guide of their
// own, such as custom roles.
const GeneralRole = "general"

// CategoryGuide explains how to write good context of one category: what it
// is for, the questions a good item answers, a body template, suggested fact
// keys and the items it usually relates to.
type CategoryGuide struct {
	Category  Category
	Purpose   string
	When      string
	Questions []string
	Template  string
	Facts     []string
	Relations []GuidePairing
}

// GuidePairing says that items of one category usually relate to items of
// the target categories, in which direction and why.
type GuidePairing struct {
	Type    RelationType
	Targets []Category
	Why     string
}

// RoleGuide lists the categories a role usually owns (writes), in priority
// order, the categories it reads from other roles, and where someone in
// that role should start.
type RoleGuide struct {
	Role       string
	Categories []Category
	// Reads are the categories of other roles' context this role needs. Nil
	// means the guide doesn't say, so the base guide's apply (see Over); an
	// empty list means none.
	Reads []Category
	Start []string
}

// Guide is a product's context guide: one guide per category and one per
// role. Products start with a copy of the base guide.
type Guide struct {
	Categories []CategoryGuide
	Roles      []RoleGuide
}

const (
	minGuideQuestions = 4
	maxGuideQuestions = 8
)

// Category returns the guide for c.
func (g Guide) Category(c Category) (CategoryGuide, bool) {
	for _, cg := range g.Categories {
		if cg.Category == c {
			return cg, true
		}
	}
	return CategoryGuide{}, false
}

// Role returns the guide for a role, falling back to the general guide.
// fallback reports whether the general guide was used.
func (g Guide) Role(roleID string) (rg RoleGuide, fallback bool) {
	for _, r := range g.Roles {
		if r.Role == roleID {
			return r, false
		}
	}
	for _, r := range g.Roles {
		if r.Role == GeneralRole {
			return r, true
		}
	}
	return RoleGuide{Role: GeneralRole}, true
}

// PairingType is the relation type the guide expects from an item of
// category from to an item of category to, if it names one.
func (g Guide) PairingType(from, to Category) (RelationType, bool) {
	cg, ok := g.Category(from)
	if !ok {
		return "", false
	}
	for _, p := range cg.Relations {
		if contains(p.Targets, to) {
			return p.Type, true
		}
	}
	return "", false
}

// Over returns g with every category or role it does not define taken from
// base, so categories added to Contexta later still have a guide, and with
// the base guide's reads for each role whose guide doesn't list its own,
// leaving out the categories the role writes. Categories follow the display
// order; roles keep g's order, then base's.
func (g Guide) Over(base Guide) Guide {
	var out Guide
	for _, c := range Categories {
		if cg, ok := g.Category(c); ok {
			out.Categories = append(out.Categories, cg)
		} else if cg, ok := base.Category(c); ok {
			out.Categories = append(out.Categories, cg)
		}
	}
	seen := map[string]bool{}
	for _, r := range append(append([]RoleGuide(nil), g.Roles...), base.Roles...) {
		if seen[r.Role] {
			continue
		}
		seen[r.Role] = true
		if r.Reads == nil {
			r.Reads = []Category{}
			for _, br := range base.Roles {
				if br.Role != r.Role {
					continue
				}
				for _, c := range br.Reads {
					if !contains(r.Categories, c) {
						r.Reads = append(r.Reads, c)
					}
				}
			}
		}
		out.Roles = append(out.Roles, r)
	}
	return out
}

// Validate checks a guide. roles are the role IDs entries may name besides
// "general". When complete is set, every category and every listed role must
// have a guide, as the base guide must.
func (g Guide) Validate(roles []string, complete bool) error {
	var errs ValidationError
	seen := map[Category]bool{}
	for i, cg := range g.Categories {
		field := fmt.Sprintf("categories[%d]", i)
		if !cg.Category.Valid() {
			errs.Addf(field+".category", "%q is not a category", cg.Category)
		} else if seen[cg.Category] {
			errs.Addf(field+".category", "%s has more than one guide", cg.Category)
		}
		seen[cg.Category] = true
		validateCategoryGuide(cg, field, &errs)
	}
	seenRoles := map[string]bool{}
	for i, rg := range g.Roles {
		field := fmt.Sprintf("roles[%d]", i)
		switch {
		case rg.Role != GeneralRole && !ContainsString(roles, rg.Role):
			errs.Addf(field+".role", "%q is not a role of this product", rg.Role)
		case seenRoles[rg.Role]:
			errs.Addf(field+".role", "%s has more than one guide", rg.Role)
		}
		seenRoles[rg.Role] = true
		if len(rg.Categories) == 0 {
			errs.Add(field+".categories", "list at least one category")
		}
		seenCats := map[Category]bool{}
		for j, c := range rg.Categories {
			if !c.Valid() {
				errs.Addf(fmt.Sprintf("%s.categories[%d]", field, j), "%q is not a category", c)
			} else if seenCats[c] {
				errs.Addf(fmt.Sprintf("%s.categories[%d]", field, j), "%s is listed twice", c)
			}
			seenCats[c] = true
		}
		seenReads := map[Category]bool{}
		for j, c := range rg.Reads {
			f := fmt.Sprintf("%s.reads[%d]", field, j)
			switch {
			case !c.Valid():
				errs.Addf(f, "%q is not a category", c)
			case seenReads[c]:
				errs.Addf(f, "%s is listed twice", c)
			case seenCats[c]:
				errs.Addf(f, "%s is already one of the role's categories", c)
			}
			seenReads[c] = true
		}
		if len(nonBlank(rg.Start)) == 0 {
			errs.Add(field+".start", "list at least one place to start")
		}
	}
	if complete {
		for _, c := range Categories {
			if !seen[c] {
				errs.Addf("categories", "%s has no guide", c)
			}
		}
		for _, r := range append([]string{GeneralRole}, roles...) {
			if !seenRoles[r] {
				errs.Addf("roles", "%s has no guide", r)
			}
		}
	}
	return errs.OrNil()
}

func validateCategoryGuide(cg CategoryGuide, field string, errs *ValidationError) {
	if strings.TrimSpace(cg.Purpose) == "" {
		errs.Add(field+".purpose", "is required")
	}
	if strings.TrimSpace(cg.When) == "" {
		errs.Add(field+".when", "is required")
	}
	if n := len(nonBlank(cg.Questions)); n < minGuideQuestions || n > maxGuideQuestions {
		errs.Addf(field+".questions", "list %d to %d questions; there are %d", minGuideQuestions, maxGuideQuestions, n)
	}
	if !hasHeading(cg.Template) {
		errs.Add(field+".template", "must contain at least one Markdown heading, such as ## Rules")
	}
	for j, key := range cg.Facts {
		if !factKeyPattern.MatchString(key) || len(key) > 80 {
			errs.Addf(fmt.Sprintf("%s.facts[%d]", field, j), "%q must be lowercase words separated by dots, dashes or underscores", key)
		}
	}
	for j, p := range cg.Relations {
		pf := fmt.Sprintf("%s.relations[%d]", field, j)
		if !p.Type.Valid() {
			errs.Addf(pf+".type", "%q must be depends_on, implements or validates", p.Type)
		} else if p.Type == RelationValidates && cg.Category != CategoryQAScenario {
			errs.Add(pf+".type", "only QA scenarios can validate other items")
		}
		if len(p.Targets) == 0 {
			errs.Add(pf+".targets", "list at least one category")
		}
		for k, t := range p.Targets {
			if !t.Valid() {
				errs.Addf(fmt.Sprintf("%s.targets[%d]", pf, k), "%q is not a category", t)
			}
		}
		if strings.TrimSpace(p.Why) == "" {
			errs.Add(pf+".why", "explain why items usually relate this way")
		}
	}
}

func hasHeading(markdown string) bool {
	for _, line := range strings.Split(markdown, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "#") && strings.TrimSpace(strings.TrimLeft(t, "#")) != "" {
			return true
		}
	}
	return false
}
