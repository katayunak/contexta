package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// GeneratorName identifies the generation method recorded with every main
// context. There is no AI summarization; generation is deterministic.
const GeneratorName = "deterministic-v1"

// SourceRef records exactly which item version a main context was built from.
type SourceRef struct {
	ItemID      string
	Version     int
	ContentHash string
}

// ContextEntry is one approved item as it appears in a main-context section.
type ContextEntry struct {
	ItemID     string
	Version    int
	Title      string
	Summary    string
	Category   Category
	Capability string
	Platforms  []Platform
	Epistemic  Epistemic
	Facts      []Fact
	StaleLinks int
}

type ContextSection struct {
	ID      SectionID
	Title   string
	Entries []ContextEntry
	Missing bool // no approved context exists for this section
}

// CapabilityCoverage lists the approved items that describe a capability.
type CapabilityCoverage struct {
	CapabilityID string
	Name         string
	Description  string
	ItemIDs      []string
}

// ContextNote is an assumption or open question attached to an item.
type ContextNote struct {
	ItemID    string
	ItemTitle string
	OwnerID   string
	Text      string
}

type FactClaim struct {
	ItemID  string
	Version int
	Value   string
}

// FactConflict means approved items state different values for the same
// fact. The generator never picks a winner.
type FactConflict struct {
	Key    string
	Claims []FactClaim
}

type GapKind string

const (
	GapEmptySection       GapKind = "empty_section"
	GapCapability         GapKind = "capability_without_context"
	GapMissingValidation  GapKind = "missing_validation"
	GapOutdatedValidation GapKind = "outdated_validation"
)

// Gap is missing information the generator could not fill.
type Gap struct {
	Kind         GapKind
	Section      SectionID
	CapabilityID string
	ItemID       string
	Message      string
}

// MainContext is the generated central context of a product.
type MainContext struct {
	ProductID     string
	Generator     string
	Fingerprint   string
	Sources       []SourceRef
	Sections      []ContextSection
	Capabilities  []CapabilityCoverage
	Assumptions   []ContextNote
	OpenQuestions []ContextNote
	Conflicts     []FactConflict
	Gaps          []Gap
	StaleLinks    []Link

	// Generation metadata, set from the stored generation record.
	Revision    int
	GeneratedAt time.Time
	Trigger     string
}

// GenerationRecord is the persisted record of the latest main-context
// generation: which sources it used and why it was generated.
type GenerationRecord struct {
	Revision    int
	Fingerprint string
	GeneratedAt time.Time
	Trigger     string
	Sources     []SourceRef
}

// MainContextGenerator builds a product's main context from its approved,
// active items only. It is deterministic: the same catalog always yields the
// same result and fingerprint. It reports contradictions and missing
// information instead of resolving or inventing anything.
type MainContextGenerator struct{}

func (MainContextGenerator) Generate(c *Catalog) MainContext {
	p := c.Product()
	capOrder := map[string]int{}
	for i, cp := range p.Capabilities {
		capOrder[cp.ID] = i
	}
	items := c.ActiveItems()
	sort.SliceStable(items, func(i, j int) bool {
		ci, cj := capRank(capOrder, items[i].Capability), capRank(capOrder, items[j].Capability)
		if ci != cj {
			return ci < cj
		}
		return items[i].ID < items[j].ID
	})

	mc := MainContext{ProductID: p.ID, Generator: GeneratorName}
	bySection := map[SectionID][]ContextEntry{}
	claims := map[string][]FactClaim{}
	for _, it := range items {
		mc.Sources = append(mc.Sources, SourceRef{ItemID: it.ID, Version: it.Version, ContentHash: it.ContentHash()})
		section := it.Category.Info().Section
		bySection[section] = append(bySection[section], ContextEntry{
			ItemID:     it.ID,
			Version:    it.Version,
			Title:      it.Title,
			Summary:    it.Summary,
			Category:   it.Category,
			Capability: it.Capability,
			Platforms:  it.Platforms,
			Epistemic:  it.Epistemic,
			Facts:      it.Facts,
			StaleLinks: c.StaleCount(it.ID),
		})
		for _, a := range nonBlank(it.Assumptions) {
			mc.Assumptions = append(mc.Assumptions, ContextNote{ItemID: it.ID, ItemTitle: it.Title, OwnerID: it.Owner.PersonID, Text: a})
		}
		for _, q := range nonBlank(it.OpenQuestions) {
			mc.OpenQuestions = append(mc.OpenQuestions, ContextNote{ItemID: it.ID, ItemTitle: it.Title, OwnerID: it.Owner.PersonID, Text: q})
		}
		for _, f := range it.Facts {
			claims[f.Key] = append(claims[f.Key], FactClaim{ItemID: it.ID, Version: it.Version, Value: f.Value})
		}
		if it.Category.Info().RequiresValidation {
			switch v := c.Validation(it.ID); v.State {
			case ValidationUnvalidated:
				mc.Gaps = append(mc.Gaps, Gap{Kind: GapMissingValidation, ItemID: it.ID,
					Message: fmt.Sprintf("%s (%s) has no QA scenario validating it.", it.ID, it.Title)})
			case ValidationOutdated:
				mc.Gaps = append(mc.Gaps, Gap{Kind: GapOutdatedValidation, ItemID: it.ID,
					Message: fmt.Sprintf("%s was validated by %s against an older version.", it.ID, strings.Join(v.OutdatedBy, ", "))})
			}
		}
	}

	for _, cp := range p.Capabilities {
		cov := CapabilityCoverage{CapabilityID: cp.ID, Name: cp.Name, Description: cp.Description}
		for _, it := range items {
			if it.Capability == cp.ID {
				cov.ItemIDs = append(cov.ItemIDs, it.ID)
			}
		}
		if len(cov.ItemIDs) == 0 {
			mc.Gaps = append(mc.Gaps, Gap{Kind: GapCapability, Section: SectionCapabilities, CapabilityID: cp.ID,
				Message: fmt.Sprintf("Capability %q has no approved context.", cp.Name)})
		}
		mc.Capabilities = append(mc.Capabilities, cov)
	}

	for _, s := range Sections {
		sec := ContextSection{ID: s.ID, Title: s.Title}
		if s.ID == SectionCapabilities {
			sec.Missing = len(p.Capabilities) == 0
		} else {
			sec.Entries = bySection[s.ID]
			sec.Missing = len(sec.Entries) == 0
		}
		if sec.Missing {
			mc.Gaps = append(mc.Gaps, Gap{Kind: GapEmptySection, Section: s.ID,
				Message: fmt.Sprintf("No approved context for %s.", strings.ToLower(s.Title))})
		}
		mc.Sections = append(mc.Sections, sec)
	}

	keys := make([]string, 0, len(claims))
	for k := range claims {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		distinct := map[string]bool{}
		for _, cl := range claims[k] {
			distinct[normalizeFactValue(cl.Value)] = true
		}
		if len(distinct) > 1 {
			mc.Conflicts = append(mc.Conflicts, FactConflict{Key: k, Claims: claims[k]})
		}
	}

	mc.StaleLinks = c.StaleLinks()
	mc.Fingerprint = fingerprint(mc, c)
	return mc
}

// Coverage counts the main-context sections that have approved context. An
// uncovered section is not a problem to fix: a backend-only product simply
// has no client or UX context.
type Coverage struct {
	Covered int
	Total   int
	Missing []SectionID // in display order
}

func (mc MainContext) Coverage() Coverage {
	cov := Coverage{Total: len(mc.Sections)}
	for _, s := range mc.Sections {
		if s.Missing {
			cov.Missing = append(cov.Missing, s.ID)
		} else {
			cov.Covered++
		}
	}
	return cov
}

// capRank orders whole-product items first, then items by capability.
func capRank(order map[string]int, id string) int {
	if id == "" {
		return -1
	}
	if r, ok := order[id]; ok {
		return r
	}
	return len(order)
}

func normalizeFactValue(v string) string {
	return strings.ToLower(strings.Join(strings.Fields(v), " "))
}

// fingerprint changes whenever anything that shapes the main context
// changes: item versions or content, capabilities, or relationships.
func fingerprint(mc MainContext, c *Catalog) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\n", mc.Generator)
	for _, s := range mc.Sources {
		fmt.Fprintf(h, "item %s %d %s\n", s.ItemID, s.Version, s.ContentHash)
	}
	for _, cp := range c.Product().Capabilities {
		fmt.Fprintf(h, "cap %s %s\n", cp.ID, cp.Name)
	}
	for _, l := range c.Links() {
		fmt.Fprintf(h, "link %s %s %s %d %t\n", l.From, l.Type, l.To, l.PinnedVersion, l.Stale)
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}
