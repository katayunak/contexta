package app

import (
	"context"
	"fmt"
	"strings"

	"contexta/internal/domain"
)

const impactDepth = 4

// ImpactView is the deterministic impact of changing one item. It is built
// only from explicit relationships; no AI analysis is involved.
type ImpactView struct {
	Origin         ItemSummary          `json:"origin"`
	Contribution   *ContributionSummary `json:"contribution,omitempty"`
	FactChanges    []FactChangeView     `json:"factChanges"`
	Direct         []ImpactEntryView    `json:"direct"`
	Indirect       []ImpactEntryView    `json:"indirect"`
	Owners         []OwnerImpactView    `json:"owners"`
	StaleLinks     []LinkView           `json:"staleLinks"`
	ProjectedStale []LinkView           `json:"projectedStale"`
	QAScenarios    []ItemSummary        `json:"qaScenarios"`
	OpenQuestions  []NoteView           `json:"openQuestions"`
	Method         string               `json:"method"`
}

type ImpactEntryView struct {
	Item      ItemSummary `json:"item"`
	Depth     int         `json:"depth"`
	Path      []string    `json:"path"`
	Via       LinkView    `json:"via"`
	Reason    string      `json:"reason"`
	Certainty string      `json:"certainty"` // "explicit" (direct link) or "needs_review" (reached through other items)
}

type OwnerImpactView struct {
	Person  ActorRef  `json:"person"`
	Roles   []RoleRef `json:"roles"`
	ItemIDs []string  `json:"itemIds"`
}

// Impact analyzes the impact of changing an official item. When a
// contribution is given, its proposed revision is the change being analyzed.
func (s *Service) Impact(ctx context.Context, productID, itemID, contributionID string) (ImpactView, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ImpactView{}, err
	}
	v := views{snap}
	out := ImpactView{
		FactChanges:    []FactChangeView{},
		Direct:         []ImpactEntryView{},
		Indirect:       []ImpactEntryView{},
		Owners:         []OwnerImpactView{},
		StaleLinks:     []LinkView{},
		ProjectedStale: []LinkView{},
		QAScenarios:    []ItemSummary{},
		OpenQuestions:  []NoteView{},
		Method:         "Explicit relationships only: direct dependents declare a link to the changed item; indirect dependents are reached through other items and need human review.",
	}

	var proposal *domain.Contribution
	if contributionID != "" {
		ct, err := s.store.Contribution(ctx, productID, contributionID)
		if err != nil {
			return ImpactView{}, err
		}
		proposal = &ct
		itemID = ct.ItemID
		cs := v.contributionSummary(ct)
		out.Contribution = &cs
	}
	if itemID == "" {
		return ImpactView{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "item", Message: "choose an item or a contribution"}}}
	}

	origin, ok := snap.catalog.Item(itemID)
	if !ok {
		if proposal != nil && proposal.Kind == domain.KindCreate {
			// A proposed new item has no dependents yet.
			out.Origin = v.contributionItemSummary(*proposal)
			for _, fc := range domain.DiffFacts(nil, proposal.Item.Facts) {
				out.FactChanges = append(out.FactChanges, FactChangeView{Key: fc.Key, After: fc.After})
			}
			return out, nil
		}
		return ImpactView{}, fmt.Errorf("item %s: %w", itemID, domain.ErrNotFound)
	}
	out.Origin = v.officialSummary(origin)
	if proposal != nil {
		for _, fc := range domain.DiffFacts(origin.Facts, proposal.Item.Facts) {
			out.FactChanges = append(out.FactChanges, FactChangeView{Key: fc.Key, Before: fc.Before, After: fc.After})
		}
	}

	report, err := domain.AnalyzeImpact(snap.catalog, itemID, impactDepth)
	if err != nil {
		return ImpactView{}, err
	}
	entry := func(h domain.ImpactHop, certainty string) ImpactEntryView {
		it, _ := snap.catalog.Item(h.ItemID)
		reason := fmt.Sprintf("%s %s %s.", h.Via.From, strings.ReplaceAll(string(h.Via.Type), "_", " "), h.Via.To)
		if certainty == "needs_review" {
			reason = fmt.Sprintf("Connected through %s. Check whether the change reaches it.", strings.Join(h.Path, " → "))
		}
		return ImpactEntryView{Item: v.officialSummary(it), Depth: h.Depth, Path: h.Path, Via: v.link(h.Via, nil), Reason: reason, Certainty: certainty}
	}
	for _, h := range report.Direct {
		out.Direct = append(out.Direct, entry(h, "explicit"))
	}
	for _, h := range report.Indirect {
		out.Indirect = append(out.Indirect, entry(h, "needs_review"))
	}
	for _, o := range report.Owners {
		ov := OwnerImpactView{Person: v.person(o.PersonID), Roles: []RoleRef{}, ItemIDs: o.ItemIDs}
		if m, ok := snap.product.Member(o.PersonID); ok {
			for _, rid := range m.Roles {
				if r, ok := snap.product.Role(rid); ok {
					ov.Roles = append(ov.Roles, RoleRef{ID: r.ID, Name: r.Name})
				}
			}
		}
		out.Owners = append(out.Owners, ov)
	}
	for _, l := range report.StaleLinks {
		out.StaleLinks = append(out.StaleLinks, v.link(l, nil))
	}
	for _, l := range report.ProjectedStale {
		lv := v.link(l, nil)
		lv.StaleReason = fmt.Sprintf("Once v%d of %s is approved, %s will need to be re-verified against it.", l.CurrentVersion, l.To, l.From)
		out.ProjectedStale = append(out.ProjectedStale, lv)
	}
	for _, id := range report.QAScenarios {
		it, _ := snap.catalog.Item(id)
		out.QAScenarios = append(out.QAScenarios, v.officialSummary(it))
	}
	for _, n := range report.OpenQuestions {
		out.OpenQuestions = append(out.OpenQuestions, NoteView{ItemID: n.ItemID, ItemTitle: n.ItemTitle, Owner: v.person(n.OwnerID), Text: n.Text})
	}
	return out, nil
}
