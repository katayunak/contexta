package app

import (
	"context"
	"fmt"
	"time"

	"contexta/internal/domain"
)

// MainContextView is the generated main context. Every entry links back to
// the approved item (and version) it came from.
type MainContextView struct {
	ProductID     string                   `json:"productId"`
	Revision      int                      `json:"revision"`
	GeneratedAt   time.Time                `json:"generatedAt"`
	Trigger       string                   `json:"trigger"`
	Generator     string                   `json:"generator"`
	Fingerprint   string                   `json:"fingerprint"`
	Sources       []SourceView             `json:"sources"`
	Sections      []SectionView            `json:"sections"`
	Capabilities  []CapabilityCoverageView `json:"capabilities"`
	Assumptions   []NoteView               `json:"assumptions"`
	OpenQuestions []NoteView               `json:"openQuestions"`
	Conflicts     []ConflictView           `json:"conflicts"`
	Gaps          []GapView                `json:"gaps"`
	StaleLinks    []LinkView               `json:"staleLinks"`
}

type SourceView struct {
	ItemID      string `json:"itemId"`
	Title       string `json:"title"`
	Version     int    `json:"version"`
	ContentHash string `json:"contentHash"`
}

type SectionView struct {
	ID      domain.SectionID `json:"id"`
	Title   string           `json:"title"`
	Missing bool             `json:"missing"`
	Entries []EntryView      `json:"entries"`
}

type EntryView struct {
	ItemID     string            `json:"itemId"`
	Version    int               `json:"version"`
	Title      string            `json:"title"`
	Summary    string            `json:"summary"`
	Category   domain.Category   `json:"category"`
	Capability string            `json:"capability"`
	Platforms  []domain.Platform `json:"platforms"`
	Epistemic  domain.Epistemic  `json:"epistemic"`
	Facts      []FactView        `json:"facts"`
	StaleLinks int               `json:"staleLinks"`
}

type CapabilityCoverageView struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	ItemIDs     []string `json:"itemIds"`
	Missing     bool     `json:"missing"`
}

type NoteView struct {
	ItemID    string   `json:"itemId"`
	ItemTitle string   `json:"itemTitle"`
	Owner     ActorRef `json:"owner"`
	Text      string   `json:"text"`
}

type ConflictView struct {
	Key    string      `json:"key"`
	Claims []ClaimView `json:"claims"`
}

type ClaimView struct {
	ItemID    string `json:"itemId"`
	ItemTitle string `json:"itemTitle"`
	Version   int    `json:"version"`
	Value     string `json:"value"`
}

type GapView struct {
	Kind         domain.GapKind   `json:"kind"`
	Section      domain.SectionID `json:"section,omitempty"`
	CapabilityID string           `json:"capabilityId,omitempty"`
	ItemID       string           `json:"itemId,omitempty"`
	Message      string           `json:"message"`
}

type RegenerateResult struct {
	MainContext MainContextView `json:"mainContext"`
	Changed     bool            `json:"changed"`
}

// MainContext returns the current main context, regenerating it first if
// approved content changed since the last generation.
func (s *Service) MainContext(ctx context.Context, productID string) (MainContextView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.load(ctx, productID)
	if err != nil {
		return MainContextView{}, err
	}
	mc, err := s.refreshMainContextLocked(ctx, snap.catalog, SystemActor, "")
	if err != nil {
		return MainContextView{}, err
	}
	return views{snap}.mainContext(mc), nil
}

// RegenerateMainContext lets a member request regeneration explicitly. A new
// revision is only created when approved context actually changed.
func (s *Service) RegenerateMainContext(ctx context.Context, actorID, productID string) (RegenerateResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return RegenerateResult{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return RegenerateResult{}, err
	}
	if err := requireMember(snap.product, actorID); err != nil {
		return RegenerateResult{}, err
	}
	before, err := s.store.GenerationRecord(ctx, productID)
	if err != nil {
		return RegenerateResult{}, err
	}
	mc, err := s.refreshMainContextLocked(ctx, snap.catalog, actorID, "Regeneration requested")
	if err != nil {
		return RegenerateResult{}, err
	}
	changed := before == nil || before.Revision != mc.Revision
	if !changed {
		if err := s.record(ctx, productID, actorID, domain.ActivityMainContextGenerated, "", "",
			fmt.Sprintf("Regeneration requested; approved context is unchanged since revision %d.", mc.Revision)); err != nil {
			return RegenerateResult{}, err
		}
	}
	return RegenerateResult{MainContext: views{snap}.mainContext(mc), Changed: changed}, nil
}

func (v views) mainContext(mc domain.MainContext) MainContextView {
	c := v.snap.catalog
	title := func(id string) string {
		if it, ok := c.Item(id); ok {
			return it.Title
		}
		return id
	}
	out := MainContextView{
		ProductID:     mc.ProductID,
		Revision:      mc.Revision,
		GeneratedAt:   mc.GeneratedAt,
		Trigger:       mc.Trigger,
		Generator:     mc.Generator,
		Fingerprint:   mc.Fingerprint,
		Sources:       []SourceView{},
		Sections:      []SectionView{},
		Assumptions:   []NoteView{},
		OpenQuestions: []NoteView{},
		Conflicts:     []ConflictView{},
		Gaps:          []GapView{},
		StaleLinks:    []LinkView{},
	}
	for _, src := range mc.Sources {
		out.Sources = append(out.Sources, SourceView{ItemID: src.ItemID, Title: title(src.ItemID), Version: src.Version, ContentHash: src.ContentHash})
	}
	for _, sec := range mc.Sections {
		sv := SectionView{ID: sec.ID, Title: sec.Title, Missing: sec.Missing, Entries: []EntryView{}}
		for _, e := range sec.Entries {
			sv.Entries = append(sv.Entries, EntryView{
				ItemID: e.ItemID, Version: e.Version, Title: e.Title, Summary: e.Summary, Category: e.Category,
				Capability: e.Capability, Platforms: orEmpty(e.Platforms), Epistemic: e.Epistemic, Facts: v.facts(e.Facts), StaleLinks: e.StaleLinks,
			})
		}
		out.Sections = append(out.Sections, sv)
	}
	out.Capabilities = coverageViews(mc.Capabilities)
	note := func(n domain.ContextNote) NoteView {
		return NoteView{ItemID: n.ItemID, ItemTitle: n.ItemTitle, Owner: v.person(n.OwnerID), Text: n.Text}
	}
	for _, n := range mc.Assumptions {
		out.Assumptions = append(out.Assumptions, note(n))
	}
	for _, n := range mc.OpenQuestions {
		out.OpenQuestions = append(out.OpenQuestions, note(n))
	}
	for _, cf := range mc.Conflicts {
		cv := ConflictView{Key: cf.Key, Claims: []ClaimView{}}
		for _, cl := range cf.Claims {
			cv.Claims = append(cv.Claims, ClaimView{ItemID: cl.ItemID, ItemTitle: title(cl.ItemID), Version: cl.Version, Value: cl.Value})
		}
		out.Conflicts = append(out.Conflicts, cv)
	}
	for _, g := range mc.Gaps {
		out.Gaps = append(out.Gaps, GapView{Kind: g.Kind, Section: g.Section, CapabilityID: g.CapabilityID, ItemID: g.ItemID, Message: g.Message})
	}
	for _, l := range mc.StaleLinks {
		out.StaleLinks = append(out.StaleLinks, v.link(l, nil))
	}
	return out
}

func coverageViews(covs []domain.CapabilityCoverage) []CapabilityCoverageView {
	out := []CapabilityCoverageView{}
	for _, cov := range covs {
		out = append(out, CapabilityCoverageView{
			ID: cov.CapabilityID, Name: cov.Name, Description: cov.Description, ItemIDs: orEmpty(cov.ItemIDs), Missing: len(cov.ItemIDs) == 0,
		})
	}
	return out
}
