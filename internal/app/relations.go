package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"contexta/internal/domain"
)

// RelationProposalView is a relationship Contexta found in a contribution,
// or one a product lead added, with its approval state.
type RelationProposalView struct {
	Type       domain.RelationType     `json:"type"`
	Target     string                  `json:"target"`
	TargetItem *LinkedItem             `json:"targetItem,omitempty"`
	Types      []domain.RelationType   `json:"types"` // types allowed for the item's category, the proposed one first
	Sources    []domain.ProposalSource `json:"sources"`
	Reasons    []string                `json:"reasons"`
	Status     domain.ProposalStatus   `json:"status"`
	DecidedBy  *ActorRef               `json:"decidedBy,omitempty"`
	DecidedAt  *time.Time              `json:"decidedAt,omitempty"`
}

// RelationSuggestionView is a weaker hint: a shared fact key or a usual
// pairing. Suggestions are computed on request and never stored.
type RelationSuggestionView struct {
	Target     string                `json:"target"`
	TargetItem *LinkedItem           `json:"targetItem,omitempty"`
	Types      []domain.RelationType `json:"types"`
	Reasons    []string              `json:"reasons"`
}

// RelationSuggestionInput is draft content to find relationships for. With
// a contribution ID, the relations its file declared and earlier decisions
// are included, and its item ID and feature are used.
type RelationSuggestionInput struct {
	Item           ItemFields       `json:"item"`
	ItemID         string           `json:"itemId"`
	Feature        string           `json:"feature"`
	ContributionID string           `json:"contributionId"`
	Declared       []RelationFields `json:"declared"` // relations declared in an imported file that is not saved yet
}

type RelationSuggestions struct {
	Found       []RelationProposalView   `json:"found"`
	Warnings    []string                 `json:"warnings"`
	Suggestions []RelationSuggestionView `json:"suggestions"`
}

// Decisions on found relationships.
const (
	RelationAccept    = "accept"
	RelationReject    = "reject"
	RelationAcceptAll = "accept_all"
)

type RelationDecisionInput struct {
	Decision string              `json:"decision"` // accept, reject or accept_all
	Target   string              `json:"target"`   // for accept and reject
	Type     domain.RelationType `json:"type"`     // for accept; the proposed type when empty
}

type RelationInput struct {
	Type   domain.RelationType `json:"type"`
	Target string              `json:"target"`
}

// SuggestRelations finds the relationships draft content states and the
// weaker suggestions for it, without saving anything. The editor and Add
// context call it as the contributor types.
func (s *Service) SuggestRelations(ctx context.Context, actorID, productID string, in RelationSuggestionInput) (RelationSuggestions, error) {
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return RelationSuggestions{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return RelationSuggestions{}, err
	}
	p := snap.product
	if err := requireMember(p, actorID); err != nil {
		return RelationSuggestions{}, err
	}
	itemID, feature := strings.TrimSpace(in.ItemID), strings.TrimSpace(in.Feature)
	declared := relationsFromFields(in.Declared)
	var existing []domain.RelationProposal
	var base *domain.Item
	if id := strings.TrimSpace(in.ContributionID); id != "" {
		ct, err := s.store.Contribution(ctx, productID, id)
		if err != nil {
			return RelationSuggestions{}, err
		}
		itemID, feature, existing = ct.ItemID, ct.Feature, ct.RelationProposals
		declared = append(domain.DeclaredRelations(existing), declared...)
		base = contributionBase(snap, ct)
	} else if feature != "" {
		if _, ok := snap.findFeature(feature); !ok {
			return RelationSuggestions{}, fmt.Errorf("feature %q: %w", feature, domain.ErrNotFound)
		}
	}
	cat := snap.main
	if feature != "" {
		cat = snap.featureCatalog(feature)
	}
	if it, ok := cat.Item(itemID); ok && base == nil && in.ContributionID == "" {
		base = &it // a revision that is not saved yet builds on the item's current version
	}
	g, _, _, err := s.productGuide(ctx, p)
	if err != nil {
		return RelationSuggestions{}, err
	}

	item := buildItem(in.Item, productID, itemID, actorID, "")
	found, warnings := domain.FindRelations(item, base, declared, cat, g)
	proposals := domain.RefreshProposals(existing, found, item)
	skip := map[string]bool{}
	for _, pr := range proposals {
		skip[pr.Target] = true
	}
	v := views{snap}
	out := RelationSuggestions{
		Found:       v.relationProposals(proposals, item.Category, cat),
		Warnings:    orEmpty(warnings),
		Suggestions: []RelationSuggestionView{},
	}
	for _, sg := range domain.SuggestRelations(item, cat, g, skip) {
		out.Suggestions = append(out.Suggestions, RelationSuggestionView{
			Target: sg.Target, TargetItem: linkedItem(cat, sg.Target), Types: sg.Types, Reasons: sg.Reasons,
		})
	}
	return out, nil
}

// DecideRelations lets the Product Manager or the supervisor accept or
// reject the relationships found in a submitted contribution. Accepted ones
// join the contribution's item, pinned to the target's current version.
func (s *Service) DecideRelations(ctx context.Context, actorID, productID, id string, in RelationDecisionInput) (ContributionDetail, error) {
	return s.mutateRelations(ctx, actorID, productID, id, func(snap snapshot, ct *domain.Contribution, cat *domain.Catalog) (domain.ActivityKind, string, error) {
		now := s.now()
		p := snap.product
		target := strings.ToUpper(strings.TrimSpace(in.Target))
		switch in.Decision {
		case RelationAccept:
			pinned, err := relationTarget(cat, target)
			if err != nil {
				return "", "", err
			}
			if err := ct.DecideRelation(p, actorID, target, true, in.Type, pinned, now); err != nil {
				return "", "", err
			}
			r := ct.RelationProposals[proposalAt(ct, target)]
			return domain.ActivityRelationshipAccepted, fmt.Sprintf("Accepted %s %s %s, found in %s.", ct.ItemID, verb(r.Type), target, ct.ID), nil
		case RelationReject:
			if err := ct.DecideRelation(p, actorID, target, false, "", 0, now); err != nil {
				return "", "", err
			}
			r := ct.RelationProposals[proposalAt(ct, target)]
			return domain.ActivityRelationshipRejected, fmt.Sprintf("Rejected %s %s %s, found in %s.", ct.ItemID, verb(r.Type), target, ct.ID), nil
		case RelationAcceptAll:
			var accepted []string
			for _, pr := range ct.RelationProposals {
				if pr.Status != domain.ProposalProposed {
					continue
				}
				pinned, err := relationTarget(cat, pr.Target)
				if err != nil {
					return "", "", fmt.Errorf("%w; reject that relationship instead", err)
				}
				if err := ct.DecideRelation(p, actorID, pr.Target, true, "", pinned, now); err != nil {
					return "", "", err
				}
				accepted = append(accepted, verb(pr.Type)+" "+pr.Target)
			}
			if len(accepted) == 0 {
				return "", "", fmt.Errorf("%w: %s has no relationships waiting for a decision", domain.ErrConflict, ct.ID)
			}
			return domain.ActivityRelationshipAccepted,
				fmt.Sprintf("Accepted %s of %s, found in %s: %s.", plural(len(accepted), "relationship", "relationships"), ct.ItemID, ct.ID, strings.Join(accepted, ", ")), nil
		default:
			return "", "", &domain.ValidationError{Fields: []domain.FieldError{{Field: "decision", Message: "must be accept, reject or accept_all"}}}
		}
	})
}

// AddRelation lets the Product Manager or the supervisor add a relationship
// of their own to a submitted contribution.
func (s *Service) AddRelation(ctx context.Context, actorID, productID, id string, in RelationInput) (ContributionDetail, error) {
	return s.mutateRelations(ctx, actorID, productID, id, func(snap snapshot, ct *domain.Contribution, cat *domain.Catalog) (domain.ActivityKind, string, error) {
		target := strings.ToUpper(strings.TrimSpace(in.Target))
		pinned, err := relationTarget(cat, target)
		if err != nil {
			return "", "", err
		}
		if err := ct.AddLeadRelation(snap.product, actorID, domain.Relation{Type: in.Type, Target: target, PinnedVersion: pinned}, s.now()); err != nil {
			return "", "", err
		}
		return domain.ActivityRelationshipAdded, fmt.Sprintf("Added %s %s %s to %s.", ct.ItemID, verb(in.Type), target, ct.ID), nil
	})
}

func (s *Service) mutateRelations(ctx context.Context, actorID, productID, id string,
	change func(snap snapshot, ct *domain.Contribution, cat *domain.Catalog) (domain.ActivityKind, string, error)) (ContributionDetail, error) {
	return s.mutateContribution(ctx, actorID, productID, id, func(snap snapshot, ct *domain.Contribution) (domain.ActivityKind, string, error) {
		if err := ct.CheckDecideRelations(snap.product, actorID); err != nil {
			return "", "", err
		}
		if superseded(snap, *ct) {
			return "", "", fmt.Errorf("%w: %s was superseded by a later approved change to %s in the feature; decide relationships there",
				domain.ErrConflict, ct.ID, ct.ItemID)
		}
		return change(snap, ct, snap.targetCatalog(*ct))
	})
}

// findRelations refreshes the relationships a contribution's content
// states, keeping earlier decisions. It runs when a contribution is
// imported and each time it is submitted.
func (s *Service) findRelations(ctx context.Context, snap snapshot, ct *domain.Contribution) error {
	g, _, _, err := s.productGuide(ctx, snap.product)
	if err != nil {
		return err
	}
	found, _ := domain.FindRelations(ct.Item, contributionBase(snap, *ct), domain.DeclaredRelations(ct.RelationProposals), snap.targetCatalog(*ct), g)
	ct.RelationProposals = domain.RefreshProposals(ct.RelationProposals, found, ct.Item)
	return nil
}

// contributionBase is the approved content a revision builds on, or nil for
// a new item.
func contributionBase(snap snapshot, ct domain.Contribution) *domain.Item {
	if ct.Kind != domain.KindUpdate {
		return nil
	}
	if base, ok := revisionBase(snap, ct); ok {
		return &base
	}
	return nil
}

// relationTarget checks that target can be linked in cat and returns the
// version to pin.
func relationTarget(cat *domain.Catalog, target string) (int, error) {
	it, ok := cat.Item(target)
	switch {
	case !ok:
		return 0, &domain.ValidationError{Fields: []domain.FieldError{{Field: "target", Message: fmt.Sprintf("%s is not an approved item in %s", target, cat.Product().Name)}}}
	case it.Lifecycle == domain.LifecycleArchived:
		return 0, fmt.Errorf("%w: %s is archived and cannot be linked", domain.ErrConflict, target)
	}
	return it.Version, nil
}

// superseded reports whether a feature's approved change was replaced by a
// later approved change to the same item: only the latest reaches main.
func superseded(snap snapshot, ct domain.Contribution) bool {
	if ct.Feature == "" || ct.Status != domain.StatusAwaitingMerge {
		return false
	}
	head, ok := featureHeads(snap.contributions, ct.Feature, domain.StatusAwaitingMerge)[ct.ItemID]
	return ok && head.ID != ct.ID
}

// undecidedRelations counts the relationships of an open contribution that
// still wait for a product lead. Superseded and closed contributions have none.
func undecidedRelations(snap snapshot, ct domain.Contribution) int {
	if !ct.Status.Open() || superseded(snap, ct) {
		return 0
	}
	return ct.UndecidedRelations()
}

// undecidedMessage explains a merge blocked by undecided relationships, or "".
func undecidedMessage(p domain.Product, ct domain.Contribution) string {
	n := ct.UndecidedRelations()
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%s for the Product Manager or the %s to accept or reject",
		plural(n, "relationship waits", "relationships wait"), p.SupervisorTitle)
}

func proposalAt(ct *domain.Contribution, target string) int {
	for i, p := range ct.RelationProposals {
		if p.Target == target {
			return i
		}
	}
	return 0
}

func verb(t domain.RelationType) string { return strings.ReplaceAll(string(t), "_", " ") }

func relationsFromFields(fields []RelationFields) []domain.Relation {
	var out []domain.Relation
	for _, r := range fields {
		out = append(out, domain.Relation{Type: r.Type, Target: r.Target})
	}
	return out
}

func linkedItem(cat *domain.Catalog, id string) *LinkedItem {
	it, ok := cat.Item(id)
	if !ok {
		return nil
	}
	return &LinkedItem{ID: it.ID, Title: it.Title, Category: it.Category, Lifecycle: it.Lifecycle}
}

func (v views) relationProposals(proposals []domain.RelationProposal, category domain.Category, cat *domain.Catalog) []RelationProposalView {
	out := []RelationProposalView{}
	for _, p := range proposals {
		types := domain.AllowedRelationTypes(category)
		if domain.ContainsRelationType(types, p.Type) {
			types = append([]domain.RelationType{p.Type}, withoutType(types, p.Type)...)
		}
		pv := RelationProposalView{
			Type:       p.Type,
			Target:     p.Target,
			TargetItem: linkedItem(cat, p.Target),
			Types:      types,
			Sources:    orEmpty(p.Sources),
			Reasons:    orEmpty(p.Reasons),
			Status:     p.Status,
			DecidedAt:  p.DecidedAt,
		}
		if p.DecidedBy != "" {
			d := v.person(p.DecidedBy)
			pv.DecidedBy = &d
			if domain.ContainsSource(p.Sources, domain.SourceLead) && len(p.Reasons) == 0 {
				pv.Reasons = []string{"Added by " + d.Name}
			}
		}
		out = append(out, pv)
	}
	return out
}

func withoutType(types []domain.RelationType, t domain.RelationType) []domain.RelationType {
	var out []domain.RelationType
	for _, x := range types {
		if x != t {
			out = append(out, x)
		}
	}
	return out
}
