package export

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"contexta/internal/domain"
)

// RoleInput is everything the rules-engine role view is built from.
type RoleInput struct {
	Catalog     *domain.Catalog // main: approved items only
	MainContext domain.MainContext
	Scope       domain.RoleScope
	People      map[string]domain.Person
	// Reason says why the role gets the rules-engine view instead of
	// AI-written role instructions, e.g. that none is approved yet.
	Reason     string
	ExportedAt time.Time
}

// Role renders the rules engine's view for one role: its context (R), what
// it reads from other roles (N), its dependencies (D) and the findings about
// them (F), the fixed rule for missing or contradictory information, and
// the sources. Every entry is a summary with its facts, without the body. It
// lists approved context; it is not a set of instructions written for the
// role.
func Role(in RoleInput) ([]byte, error) {
	sc := in.Scope
	p := in.Catalog.Product()
	n := names{catalog: in.Catalog, people: in.People}

	var b bytes.Buffer
	if err := writeFrontmatter(&b, frontmatter{
		Contexta:     "role-instructions",
		Format:       Format,
		Product:      p.ID,
		Role:         sc.Role.ID,
		Source:       SourceRulesEngine,
		Freshness:    FreshnessCurrent,
		Identity:     IdentitySimulated,
		RoleContext:  &itemGroup{Fingerprint: sc.RoleFingerprint, Items: contextRefs(sc)},
		Reads:        &itemGroup{Fingerprint: sc.ReadingFingerprint, Items: dependencyRefs(sc.Reading)},
		Dependencies: &itemGroup{Fingerprint: sc.DependencyFingerprint, Items: dependencyRefs(sc.Dependencies)},
		WrittenBy:    writtenBy(in.MainContext.Generator),
		ExportedAt:   in.ExportedAt.UTC(),
	}); err != nil {
		return nil, err
	}

	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	w("# %s: %s context\n\n", inline(p.Name), inline(sc.Role.Name))
	w("> **%s.** Contexta's rules engine selected this approved, merged context for the %s role. No AI wrote it. ", RulesEngineTitle, inline(sc.Role.Name))
	w("It lists what the role builds on; it is not a set of instructions written for the role.\n\n")
	if in.Reason != "" {
		w("Why you get this view: %s\n\n", inline(in.Reason))
	}

	labels := categoryLabels(sc.Categories)
	guide := "The " + inline(sc.Role.Name) + " guide"
	if sc.Fallback {
		guide = "This role has no guide of its own, so the general guide"
	}
	w("%s selects: %s.", guide, strings.Join(labels, ", "))
	if sc.Platform != "" {
		w(" Only items shared by every platform or specific to %s are included.", platformsText([]domain.Platform{sc.Platform}))
	}
	w(" Items the role owns are always included.")
	if len(sc.Reads) > 0 {
		w(" It also reads, for every platform: %s.", strings.Join(categoryLabels(sc.Reads), ", "))
	}
	w("\n\n")

	w("## Role context\n\n")
	if len(sc.Context) == 0 {
		w("No approved context for %s yet.\n\n", inline(sc.Role.Name))
	}
	for _, it := range sc.Context {
		writeEntry(&b, n, it, "Owner: "+n.owner(it.Owner))
	}

	w("## What the role reads\n\n")
	if len(sc.Reading) == 0 {
		w("None: the role reads no other categories, or they have no approved items.\n\n")
	}
	for _, d := range sc.Reading {
		why := append([]string{"the role reads " + d.Item.Category.Info().Label}, relatedBecause(d)...)
		writeEntry(&b, n, d.Item, "Why it is here: "+strings.Join(why, "; "), "Owner: "+n.owner(d.Item.Owner))
	}

	w("## Dependencies\n\n")
	if len(sc.Dependencies) == 0 {
		w("None: no other approved item outside the role's context relates to it.\n\n")
	}
	for _, d := range sc.Dependencies {
		writeEntry(&b, n, d.Item, "Why it is here: "+strings.Join(relatedBecause(d), "; "), "Owner: "+n.owner(d.Item.Owner))
	}

	f := sc.Findings
	w("## Conflicts, assumptions and open questions\n\n")
	writeFindings(&b, n, "###", f.Conflicts, f.Assumptions, f.OpenQuestions, f.Gaps, f.StaleLinks)

	w("## When information is missing, ambiguous or contradictory\n\n%s\n\n", MissingInformationRule)

	w("## Sources\n\n")
	if len(sc.Context)+len(sc.Reading)+len(sc.Dependencies) == 0 {
		w("None: no approved context for this role yet.\n")
		return b.Bytes(), nil
	}
	w("| Item | Title | Version | Content hash | Owner | Scope |\n|---|---|---|---|---|---|\n")
	row := func(it domain.Item, scope string) {
		w("| %s | %s | %d | `%s` | %s | %s |\n", it.ID, cell(it.Title), it.Version, it.ContentHash(), cell(n.owner(it.Owner)), scope)
	}
	for _, it := range sc.Context {
		row(it, "role")
	}
	for _, d := range sc.Reading {
		row(d.Item, "reads")
	}
	for _, d := range sc.Dependencies {
		row(d.Item, "dependency")
	}
	return b.Bytes(), nil
}

// relatedBecause says how an item relates to the role's context.
func relatedBecause(d domain.Dependency) []string {
	var why []string
	for _, l := range d.Links {
		why = append(why, fmt.Sprintf("%s %s %s (checked against v%d)", l.From, relationText(l.Type), l.To, l.PinnedVersion))
	}
	for _, k := range d.Conflicts {
		why = append(why, fmt.Sprintf("states a different value for `%s`", k))
	}
	return why
}

func categoryLabels(cats []domain.Category) []string {
	labels := make([]string, len(cats))
	for i, c := range cats {
		labels[i] = c.Info().Label
	}
	return labels
}

func contextRefs(sc domain.RoleScope) []string {
	refs := make([]string, len(sc.Context))
	for i, it := range sc.Context {
		refs[i] = itemRef(it.ID, it.Version)
	}
	return refs
}

func dependencyRefs(deps []domain.Dependency) []string {
	refs := make([]string, len(deps))
	for i, d := range deps {
		refs[i] = itemRef(d.Item.ID, d.Item.Version)
	}
	return refs
}

func relationText(t domain.RelationType) string {
	switch t {
	case domain.RelationDependsOn:
		return "depends on"
	case domain.RelationImplements:
		return "implements"
	case domain.RelationValidates:
		return "validates"
	}
	return string(t)
}
