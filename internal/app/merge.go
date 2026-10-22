package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"contexta/internal/domain"
)

type SendBackInput struct {
	Feedback string `json:"feedback"`
}

// MergeResult is the outcome of merging every approved contribution the
// acting supervisor may merge at once. LeftAlone lists the contributions
// awaiting merge that belong to the other supervisor's group.
type MergeResult struct {
	Merged              []ContributionSummary `json:"merged"`
	LeftAlone           []ContributionSummary `json:"leftAlone"`
	MainContextRevision int                   `json:"mainContextRevision"`
}

// mergeMainContextList is how many contribution IDs a merge-all trigger
// names before it only gives the count.
const mergeMainContextList = 5

// MergeContribution writes an approved contribution to main as the item's
// next version and regenerates the main context. Only the group's
// supervisor merges: the Product Manager product-group context, the
// Engineering Manager every other group.
func (s *Service) MergeContribution(ctx context.Context, actorID, productID, id string) (ContributionDetail, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return ContributionDetail{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return ContributionDetail{}, err
	}
	ct, err := s.store.Contribution(ctx, productID, id)
	if err != nil {
		return ContributionDetail{}, err
	}
	ct = snap.withBaseCategory(ct)
	merged, item, err := prepareMerge(snap, ct, actorID, s.now())
	if err != nil {
		return ContributionDetail{}, err
	}
	if err := s.writeMerge(ctx, actorID, merged, item); err != nil {
		return ContributionDetail{}, err
	}
	snap, err = s.load(ctx, productID)
	if err != nil {
		return ContributionDetail{}, err
	}
	if _, err := s.refreshMainContextLocked(ctx, snap.catalog, actorID, ct.ID+" merged"); err != nil {
		return ContributionDetail{}, err
	}
	return contributionDetail(snap, merged, actorID), nil
}

// MergeAll merges every approved contribution on main that is waiting for
// merge and that the acting supervisor may merge, as one batch with one
// main-context regeneration. The other supervisor's contributions are left
// alone and listed. If any of the batch conflicts with main, nothing is
// merged and the conflicts are reported.
func (s *Service) MergeAll(ctx context.Context, actorID, productID string) (MergeResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return MergeResult{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return MergeResult{}, err
	}
	p := snap.product
	if !p.IsLead(actorID) {
		return MergeResult{}, fmt.Errorf("%w: only the Product Manager or the %s can merge contributions into main", domain.ErrForbidden, p.SupervisorTitle)
	}

	type ready struct {
		ct   domain.Contribution
		item domain.Item
	}
	var batch []ready
	var conflicts, undecided []string
	v := views{snap}
	leftAlone := []ContributionSummary{}
	now := s.now()
	for _, ct := range snap.contributions {
		if ct.Status != domain.StatusAwaitingMerge || ct.Feature != "" {
			continue // feature contributions reach main with their feature
		}
		if !p.SupervisesGroup(actorID, ct.RoutingCategory()) {
			leftAlone = append(leftAlone, v.contributionSummary(ct))
			continue
		}
		if msg := mergeConflict(snap, ct); msg != "" {
			conflicts = append(conflicts, ct.ID+": "+msg)
			continue
		}
		if msg := undecidedMessage(p, ct); msg != "" {
			undecided = append(undecided, ct.ID+": "+msg)
			continue
		}
		merged, item, err := prepareMerge(snap, ct, actorID, now)
		if err != nil {
			return MergeResult{}, err
		}
		batch = append(batch, ready{merged, item})
	}
	switch {
	case len(conflicts) > 0 || len(undecided) > 0:
		var reasons []string
		if len(conflicts) > 0 {
			reasons = append(reasons, fmt.Sprintf("%s with main. %s",
				plural(len(conflicts), "contribution conflicts", "contributions conflict"), strings.Join(conflicts, ". ")))
		}
		if len(undecided) > 0 {
			reasons = append(reasons, fmt.Sprintf("%s relationships waiting for a decision. %s",
				plural(len(undecided), "contribution has", "contributions have"), strings.Join(undecided, ". ")))
		}
		return MergeResult{}, fmt.Errorf("%w: nothing was merged because %s", domain.ErrConflict, strings.Join(reasons, ". Also, "))
	case len(batch) == 0 && len(leftAlone) > 0:
		other := "the Product Manager"
		if p.IsProductManager(actorID) {
			other = "the " + p.SupervisorTitle
		}
		return MergeResult{}, fmt.Errorf("%w: no approved contributions are waiting for you to merge; %s for %s",
			domain.ErrConflict, plural(len(leftAlone), "contribution waits", "contributions wait"), other)
	case len(batch) == 0:
		return MergeResult{}, fmt.Errorf("%w: no approved contributions are waiting to be merged", domain.ErrConflict)
	}

	ids := make([]string, len(batch))
	for i, r := range batch {
		if err := s.writeMerge(ctx, actorID, r.ct, r.item); err != nil {
			return MergeResult{}, err
		}
		ids[i] = r.ct.ID
	}
	trigger := "Merged " + strings.Join(ids, ", ")
	if len(ids) > mergeMainContextList {
		trigger = fmt.Sprintf("Merged %d contributions", len(ids))
	}
	snap, err = s.load(ctx, productID)
	if err != nil {
		return MergeResult{}, err
	}
	mc, err := s.refreshMainContextLocked(ctx, snap.catalog, actorID, trigger)
	if err != nil {
		return MergeResult{}, err
	}
	v = views{snap}
	out := MergeResult{Merged: make([]ContributionSummary, len(batch)), LeftAlone: leftAlone, MainContextRevision: mc.Revision}
	for i, r := range batch {
		out.Merged[i] = v.contributionSummary(r.ct)
	}
	return out, nil
}

// SendBackContribution returns an approved contribution to its contributor
// instead of merging it. The group's supervisor explains why.
func (s *Service) SendBackContribution(ctx context.Context, actorID, productID, id string, in SendBackInput) (ContributionDetail, error) {
	return s.mutateContribution(ctx, actorID, productID, id, func(snap snapshot, ct *domain.Contribution) (domain.ActivityKind, string, error) {
		if ct.Feature != "" {
			return "", "", fmt.Errorf("%w: %s belongs to feature branch %s; request a revision in the feature instead", domain.ErrConflict, ct.ID, ct.Feature)
		}
		if err := ct.SendBack(snap.product, actorID, in.Feedback, s.now()); err != nil {
			return "", "", err
		}
		return domain.ActivityContributionSentBack,
			fmt.Sprintf("Sent %s back to %s instead of merging it: %s", ct.ID, snap.people[ct.ContributorID].Name, strings.TrimSpace(in.Feedback)), nil
	})
}

// prepareMerge checks that actorID may merge ct into main now. It returns
// the merged contribution and the official item to write, without saving.
func prepareMerge(snap snapshot, ct domain.Contribution, actorID string, now time.Time) (domain.Contribution, domain.Item, error) {
	merged := ct
	if err := merged.Merge(snap.product, actorID, now); err != nil {
		return domain.Contribution{}, domain.Item{}, err
	}
	if ct.Feature != "" {
		return domain.Contribution{}, domain.Item{}, fmt.Errorf("%w: %s belongs to feature branch %s; it reaches main when the feature is merged",
			domain.ErrConflict, ct.ID, ct.Feature)
	}
	if msg := mergeConflict(snap, ct); msg != "" {
		return domain.Contribution{}, domain.Item{}, fmt.Errorf("%w: %s cannot be merged: %s; send it back so the contributor can update it",
			domain.ErrConflict, ct.ID, msg)
	}
	if msg := undecidedMessage(snap.product, ct); msg != "" {
		return domain.Contribution{}, domain.Item{}, fmt.Errorf("%w: %s cannot be merged yet: %s first", domain.ErrConflict, ct.ID, msg)
	}
	var current *domain.Item
	if it, ok := snap.main.Item(ct.ItemID); ok {
		current = &it
	}
	item, err := merged.MergedItem(current, now)
	if err != nil {
		return domain.Contribution{}, domain.Item{}, err
	}
	merged.Revision++
	return merged, item, nil
}

// writeMerge stores a merged item and its contribution and records the
// merge. Callers hold s.mu and regenerate the main context afterwards.
func (s *Service) writeMerge(ctx context.Context, actorID string, ct domain.Contribution, it domain.Item) error {
	if err := s.store.SaveItem(ctx, it); err != nil {
		return err
	}
	if err := s.store.SaveContribution(ctx, ct); err != nil {
		return err
	}
	return s.recordContribution(ctx, actorID, domain.ActivityContributionMerged, ct,
		fmt.Sprintf("Merged %s into main: %s v%d, %s.", ct.ID, it.ID, it.Version, it.Title))
}

// mergeConflict explains why an approved contribution cannot be merged into
// main as it is, or returns "". Main may have changed since the approval:
// another version of the item, or an archived relationship target. Links of
// feature contributions may also target items the feature added.
func mergeConflict(snap snapshot, ct domain.Contribution) string {
	var current *domain.Item
	if it, ok := snap.main.Item(ct.ItemID); ok {
		current = &it
	}
	if err := ct.MergeConflict(current); err != nil {
		return strings.TrimPrefix(err.Error(), domain.ErrConflict.Error()+": ")
	}
	var verr *domain.ValidationError
	if errors.As(snap.targetCatalog(ct).CheckRelationTargets(ct.Item), &verr) {
		msgs := make([]string, len(verr.Fields))
		for i, f := range verr.Fields {
			msgs[i] = f.Message
		}
		return "its relationships need updating (" + strings.Join(msgs, "; ") + ")"
	}
	return ""
}
