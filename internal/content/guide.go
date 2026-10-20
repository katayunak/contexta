package content

import (
	"errors"
	"io"
	"strings"

	"contexta/internal/domain"
)

// guideDoc is the format of a context guide file: the base guide embedded
// in Contexta, and each product's guide.yaml.
type guideDoc struct {
	Categories []categoryGuideDoc `yaml:"categories"`
	Roles      []roleGuideDoc     `yaml:"roles"`
}

type categoryGuideDoc struct {
	Category  string       `yaml:"category"`
	Purpose   string       `yaml:"purpose"`
	When      string       `yaml:"when"`
	Questions []string     `yaml:"questions"`
	Template  string       `yaml:"template"`
	Facts     []string     `yaml:"facts"`
	Relations []pairingDoc `yaml:"relations"`
}

type pairingDoc struct {
	Type    string   `yaml:"type"`
	Targets []string `yaml:"targets"`
	Why     string   `yaml:"why"`
}

type roleGuideDoc struct {
	Role       string    `yaml:"role"`
	Categories []string  `yaml:"categories"`
	Reads      *[]string `yaml:"reads"` // nil when the file leaves it out
	Start      []string  `yaml:"start"`
}

// ParseGuide reads a guide file strictly: unknown keys are errors. The
// caller validates the content against the product's roles.
func ParseGuide(data []byte) (domain.Guide, error) {
	var doc guideDoc
	if err := decodeStrict(data, &doc); err != nil {
		if errors.Is(err, io.EOF) {
			return domain.Guide{}, errors.New("the guide file is empty")
		}
		return domain.Guide{}, err
	}
	var g domain.Guide
	for _, c := range doc.Categories {
		cg := domain.CategoryGuide{
			Category:  domain.Category(strings.TrimSpace(c.Category)),
			Purpose:   oneLine(c.Purpose),
			When:      oneLine(c.When),
			Questions: trimmed(c.Questions),
			Template:  strings.TrimSpace(c.Template),
			Facts:     trimmed(c.Facts),
		}
		for _, p := range c.Relations {
			pairing := domain.GuidePairing{Type: domain.RelationType(strings.TrimSpace(p.Type)), Why: oneLine(p.Why)}
			for _, t := range p.Targets {
				pairing.Targets = append(pairing.Targets, domain.Category(strings.TrimSpace(t)))
			}
			cg.Relations = append(cg.Relations, pairing)
		}
		g.Categories = append(g.Categories, cg)
	}
	for _, r := range doc.Roles {
		rg := domain.RoleGuide{Role: strings.TrimSpace(r.Role), Start: trimmed(r.Start)}
		for _, c := range r.Categories {
			rg.Categories = append(rg.Categories, domain.Category(strings.TrimSpace(c)))
		}
		if r.Reads != nil {
			rg.Reads = []domain.Category{}
			for _, c := range *r.Reads {
				rg.Reads = append(rg.Reads, domain.Category(strings.TrimSpace(c)))
			}
		}
		g.Roles = append(g.Roles, rg)
	}
	return g, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
