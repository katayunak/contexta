// Package guide holds Contexta's base context guide and builds the agent
// instructions a contributor copies into their own coding agent. Everything
// here is built from data: Contexta makes no AI call.
package guide

import (
	_ "embed"
	"fmt"
	"sync"

	"contexta/internal/content"
	"contexta/internal/domain"
)

// BaseFile is the base guide as written: every new product starts with a
// copy of it as its guide.yaml.
//
//go:embed base.yaml
var BaseFile []byte

var (
	baseOnce  sync.Once
	baseGuide domain.Guide
	baseErr   error
)

// Base returns the parsed base guide. It is validated against the standard
// role templates; Go tests keep it valid.
func Base() (domain.Guide, error) {
	baseOnce.Do(func() {
		g, err := content.ParseGuide(BaseFile)
		if err != nil {
			baseErr = fmt.Errorf("base guide: %w", err)
			return
		}
		if err := g.Validate(TemplateRoles(), true); err != nil {
			baseErr = fmt.Errorf("base guide: %w", err)
			return
		}
		baseGuide = g
	})
	return baseGuide, baseErr
}

// TemplateRoles lists the role IDs every new product starts with.
func TemplateRoles() []string {
	var ids []string
	for _, r := range domain.RoleTemplates() {
		ids = append(ids, r.ID)
	}
	return ids
}
