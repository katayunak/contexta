package export

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"contexta/internal/domain"
)

// MainContextInput is everything the rules-engine main-context export is
// built from.
type MainContextInput struct {
	Catalog     *domain.Catalog // main: approved items only
	MainContext domain.MainContext
	People      map[string]domain.Person
	ExportedAt  time.Time
}

// MainContext renders the rules engine's main context: covered sections with
// their items, capabilities, findings, uncovered sections and sources.
func MainContext(in MainContextInput) ([]byte, error) {
	mc := in.MainContext
	p := in.Catalog.Product()
	n := names{catalog: in.Catalog, people: in.People}
	cov := mc.Coverage()

	var b bytes.Buffer
	sources := make([]string, len(mc.Sources))
	for i, s := range mc.Sources {
		sources[i] = itemRef(s.ItemID, s.Version)
	}
	if err := writeFrontmatter(&b, frontmatter{
		Contexta:          "main-context",
		Format:            Format,
		Product:           p.ID,
		Source:            SourceRulesEngine,
		Freshness:         FreshnessCurrent,
		Identity:          IdentitySimulated,
		Revision:          mc.Revision,
		SourceFingerprint: mc.Fingerprint,
		Coverage:          &coverage{Covered: cov.Covered, Total: cov.Total},
		Sources:           sources,
		WrittenBy:         writtenBy(mc.Generator),
		ExportedAt:        in.ExportedAt.UTC(),
	}); err != nil {
		return nil, err
	}

	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	w("# %s: main context\n\n", inline(p.Name))
	w("> **%s.** Contexta's rules engine built this view from approved, merged context only. No AI wrote it. ", RulesEngineTitle)
	w("Values that disagree are listed as conflicts, never resolved, and nothing missing is filled in.\n\n")
	w("Revision %d · %d approved %s · %d of %d sections covered.\n\n", mc.Revision, len(mc.Sources), pluralWord(len(mc.Sources), "item", "items"), cov.Covered, cov.Total)

	if p.Description != "" {
		w("%s\n\n", inline(p.Description))
	}

	for _, sec := range mc.Sections {
		if sec.Missing {
			continue
		}
		w("## %s\n\n", sec.Title)
		if sec.ID == domain.SectionCapabilities {
			for _, cp := range mc.Capabilities {
				if len(cp.ItemIDs) == 0 {
					w("- **%s**: no approved context\n", inline(cp.Name))
				} else {
					w("- **%s**: %s\n", inline(cp.Name), strings.Join(cp.ItemIDs, ", "))
				}
			}
			w("\n")
			continue
		}
		for _, e := range sec.Entries {
			it, ok := in.Catalog.Item(e.ItemID)
			if !ok {
				continue
			}
			var extra []string
			if e.StaleLinks > 0 {
				extra = append(extra, fmt.Sprintf("Stale relationships: %d (see below)", e.StaleLinks))
			}
			writeEntry(&b, n, it, extra...)
		}
	}

	var gaps []domain.Gap
	for _, g := range mc.Gaps {
		if g.Kind != domain.GapEmptySection {
			gaps = append(gaps, g)
		}
	}
	writeFindings(&b, n, "##", mc.Conflicts, mc.Assumptions, mc.OpenQuestions, gaps, mc.StaleLinks)

	if len(cov.Missing) > 0 {
		w("## Not covered yet\n\n")
		w("No approved context exists for these sections. Nothing about them is inferred.\n\n")
		for _, id := range cov.Missing {
			w("- %s\n", sectionTitle(id))
		}
		w("\n")
	}

	w("## Sources\n\n")
	if len(mc.Sources) == 0 {
		w("None: no approved context yet.\n")
	} else {
		w("| Item | Title | Version | Content hash |\n|---|---|---|---|\n")
		for _, s := range mc.Sources {
			w("| %s | %s | %d | `%s` |\n", s.ItemID, cell(n.title(s.ItemID)), s.Version, s.ContentHash)
		}
	}
	return b.Bytes(), nil
}

func pluralWord(count int, one, many string) string {
	if count == 1 {
		return one
	}
	return many
}
