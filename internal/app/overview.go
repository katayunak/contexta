package app

import (
	"context"
	"fmt"
	"sort"

	"contexta/internal/domain"
)

// OverviewCounts are item- and contribution-level counts. Categories
// overlap on purpose: an approved item can also have a stale link.
type OverviewCounts struct {
	Approved         int `json:"approved"` // active official items
	Deprecated       int `json:"deprecated"`
	Archived         int `json:"archived"`
	Drafts           int `json:"drafts"`
	PendingReview    int `json:"pendingReview"`
	ChangesRequested int `json:"changesRequested"`
	AwaitingMerge    int `json:"awaitingMerge"` // approved on main, not merged yet
	// AwaitingMergeProduct counts those that are product-group context, which
	// the Product Manager merges; the Engineering Manager merges the rest.
	AwaitingMergeProduct int `json:"awaitingMergeProduct"`
	OpenFeatures         int `json:"openFeatures"`
	Rejected             int `json:"rejected"`
	StaleLinks           int `json:"staleLinks"`
	OpenQuestions        int `json:"openQuestions"`
	Assumptions          int `json:"assumptions"`
	Conflicts            int `json:"conflicts"`
	MissingSections      int `json:"missingSections"`
	Gaps                 int `json:"gaps"`
	Issues               int `json:"issues"`
}

// Overview is the product's home: brief, team, status and main context.
type Overview struct {
	Product        ProductDetail         `json:"product"`
	Health         Health                `json:"health"`
	Counts         OverviewCounts        `json:"counts"`
	MainContext    MainContextView       `json:"mainContext"`
	PendingReviews []ContributionSummary `json:"pendingReviews"`
	Issues         []IssueView           `json:"issues"`
	RecentActivity []ActivityView        `json:"recentActivity"`
}

const overviewActivityLimit = 8

// Overview returns the product's home without anyone's permissions. See
// OverviewFor.
func (s *Service) Overview(ctx context.Context, productID string) (Overview, error) {
	return s.OverviewFor(ctx, "", productID)
}

// OverviewFor returns the product's home, with what the acting person may
// do with the AI-written main context: generate it, or approve, fix or
// update its open draft.
func (s *Service) OverviewFor(ctx context.Context, actorID, productID string) (Overview, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.load(ctx, productID)
	if err != nil {
		return Overview{}, err
	}
	mc, err := s.refreshMainContextLocked(ctx, snap.catalog, SystemActor, "")
	if err != nil {
		return Overview{}, err
	}
	dc, err := s.draftContextWith(ctx, snap, mc)
	if err != nil {
		return Overview{}, err
	}
	v := views{snap}
	counts := countItems(snap, mc)
	ov := Overview{
		Product:        v.productDetail(),
		Health:         assessHealth(counts),
		Counts:         counts,
		MainContext:    v.mainContext(mc),
		PendingReviews: []ContributionSummary{},
		Issues:         []IssueView{},
		RecentActivity: []ActivityView{},
	}
	attachDocument(&ov.MainContext, dc, actorID)
	for _, ct := range snap.contributions {
		if ct.Status == domain.StatusPendingReview {
			ov.PendingReviews = append(ov.PendingReviews, v.contributionSummary(ct))
		}
	}
	sort.SliceStable(ov.PendingReviews, func(i, j int) bool {
		return ov.PendingReviews[i].UpdatedAt.Before(ov.PendingReviews[j].UpdatedAt)
	})
	for _, is := range snap.catalog.Issues() {
		ov.Issues = append(ov.Issues, IssueView{Kind: is.Kind, ItemID: is.ItemID, Message: is.Message})
	}
	events, err := s.store.Events(ctx, productID)
	if err != nil {
		return Overview{}, err
	}
	for i := len(events) - 1; i >= 0 && len(ov.RecentActivity) < overviewActivityLimit; i-- {
		ov.RecentActivity = append(ov.RecentActivity, v.activity(events[i]))
	}
	return ov, nil
}

func countItems(snap snapshot, mc domain.MainContext) OverviewCounts {
	var c OverviewCounts
	for _, it := range snap.catalog.Items() {
		switch it.Lifecycle {
		case domain.LifecycleActive:
			c.Approved++
		case domain.LifecycleDeprecated:
			c.Deprecated++
		case domain.LifecycleArchived:
			c.Archived++
		}
	}
	for _, ct := range snap.contributions {
		switch ct.Status {
		case domain.StatusDraft:
			c.Drafts++
		case domain.StatusPendingReview:
			c.PendingReview++
		case domain.StatusChangesRequested:
			c.ChangesRequested++
		case domain.StatusAwaitingMerge:
			if ct.Feature == "" { // feature changes wait for their feature's merge
				c.AwaitingMerge++
				if ct.RoutingCategory().IsProductGroup() {
					c.AwaitingMergeProduct++
				}
			}
		case domain.StatusRejected:
			c.Rejected++
		}
	}
	for _, sec := range mc.Sections {
		if sec.Missing {
			c.MissingSections++
		}
	}
	c.StaleLinks = len(mc.StaleLinks)
	c.OpenQuestions = len(mc.OpenQuestions)
	c.Assumptions = len(mc.Assumptions)
	c.Conflicts = len(mc.Conflicts)
	c.Gaps = len(mc.Gaps)
	c.Issues = len(snap.catalog.Issues())
	for _, f := range snap.features {
		if f.Status == domain.FeatureOpen {
			c.OpenFeatures++
		}
	}
	return c
}

// assessHealth summarizes the product's context status. Contradictions,
// stale links, open questions and content issues need attention; pending
// reviews and merges only need review. Sections without approved context are
// not a problem: they are reported as coverage instead.
func assessHealth(c OverviewCounts) Health {
	var reasons []string
	add := func(n int, one, many string) {
		if n > 0 {
			reasons = append(reasons, plural(n, one, many))
		}
	}
	add(c.Conflicts, "conflicting decision", "conflicting decisions")
	add(c.StaleLinks, "stale relationship", "stale relationships")
	add(c.OpenQuestions, "unresolved question", "unresolved questions")
	add(c.Issues, "content issue", "content issues")
	needsAttention := len(reasons) > 0
	add(c.PendingReview, "contribution awaiting review", "contributions awaiting review")
	add(c.AwaitingMerge, "approved contribution awaiting merge", "approved contributions awaiting merge")
	switch {
	case needsAttention:
		return Health{Level: HealthAttention, Headline: "Needs attention", Reasons: reasons}
	case c.PendingReview > 0 || c.AwaitingMerge > 0:
		return Health{Level: HealthReview, Headline: "Changes in review", Reasons: reasons}
	default:
		return Health{Level: HealthOK, Headline: "Consistent", Reasons: []string{"Approved context has no conflicts, stale links or open questions"}}
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}
