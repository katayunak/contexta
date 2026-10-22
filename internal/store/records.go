package store

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"contexta/internal/content"
	"contexta/internal/domain"
)

type contributionRecord struct {
	ID                  string               `json:"id"`
	ProductID           string               `json:"productId"`
	Kind                string               `json:"kind"`
	ItemID              string               `json:"itemId"`
	Feature             string               `json:"feature,omitempty"`
	BaseVersion         int                  `json:"baseVersion"`
	BaseContributionID  string               `json:"baseContributionId,omitempty"`
	BaseCategory        string               `json:"baseCategory,omitempty"`
	Summary             string               `json:"summary"`
	ContributorID       string               `json:"contributorId"`
	ContributorRole     string               `json:"contributorRole"`
	RequestedReviewerID string               `json:"requestedReviewerId,omitempty"`
	ReviewerID          string               `json:"reviewerId,omitempty"`
	ReviewerReason      string               `json:"reviewerReason,omitempty"`
	Status              string               `json:"status"`
	Item                content.ItemDocument `json:"item"`
	Reviews             []reviewRecord       `json:"reviews,omitempty"`
	Revision            int                  `json:"revision"`
	CreatedAt           time.Time            `json:"createdAt"`
	UpdatedAt           time.Time            `json:"updatedAt"`
	SubmittedAt         *time.Time           `json:"submittedAt,omitempty"`
	DecidedAt           *time.Time           `json:"decidedAt,omitempty"`
	DecidedBy           string               `json:"decidedBy,omitempty"`
	MergedAt            *time.Time           `json:"mergedAt,omitempty"`
	MergedBy            string               `json:"mergedBy,omitempty"`
	PullRequest         *pullRequestRecord   `json:"pullRequest,omitempty"`
	RelationProposals   []proposalRecord     `json:"relationProposals,omitempty"`
}

type proposalRecord struct {
	Type      string     `json:"type"`
	Target    string     `json:"target"`
	Sources   []string   `json:"sources"`
	Reasons   []string   `json:"reasons,omitempty"`
	Status    string     `json:"status"`
	DecidedBy string     `json:"decidedBy,omitempty"`
	DecidedAt *time.Time `json:"decidedAt,omitempty"`
}

type reviewRecord struct {
	ReviewerID string    `json:"reviewerId"`
	Decision   string    `json:"decision"`
	Feedback   string    `json:"feedback,omitempty"`
	At         time.Time `json:"at"`
}

type pullRequestRecord struct {
	Provider string `json:"provider"`
	Number   int    `json:"number"`
	URL      string `json:"url"`
	Branch   string `json:"branch"`
}

type eventRecord struct {
	ID             string    `json:"id"`
	At             time.Time `json:"at"`
	ActorID        string    `json:"actorId"`
	Kind           string    `json:"kind"`
	ItemID         string    `json:"itemId,omitempty"`
	ContributionID string    `json:"contributionId,omitempty"`
	FeatureID      string    `json:"featureId,omitempty"`
	DraftID        string    `json:"draftId,omitempty"`
	Role           string    `json:"role,omitempty"`
	Summary        string    `json:"summary"`
}

type generationRecord struct {
	Revision    int         `json:"revision"`
	Fingerprint string      `json:"fingerprint"`
	GeneratedAt time.Time   `json:"generatedAt"`
	Trigger     string      `json:"trigger"`
	Sources     []sourceRef `json:"sources"`
}

type sourceRef struct {
	ItemID      string `json:"itemId"`
	Version     int    `json:"version"`
	ContentHash string `json:"contentHash"`
}

// Contributions

func (s *FS) Contributions(ctx context.Context, productID string) ([]domain.Contribution, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return nil, err
	}
	cdir := filepath.Join(dir, "contributions")
	entries, err := os.ReadDir(cdir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []domain.Contribution
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		var rec contributionRecord
		path := filepath.Join(cdir, e.Name())
		if _, err := readJSON(path, &rec); err != nil {
			return nil, err
		}
		c, err := rec.toDomain()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *FS) Contribution(ctx context.Context, productID, id string) (domain.Contribution, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return domain.Contribution{}, err
	}
	if !domain.ValidItemID(id) {
		return domain.Contribution{}, fmt.Errorf("contribution %q: %w", id, domain.ErrNotFound)
	}
	path := filepath.Join(dir, "contributions", id+".json")
	var rec contributionRecord
	ok, err := readJSON(path, &rec)
	if err != nil {
		return domain.Contribution{}, err
	}
	if !ok || rec.ProductID != productID {
		return domain.Contribution{}, fmt.Errorf("contribution %q: %w", id, domain.ErrNotFound)
	}
	c, err := rec.toDomain()
	if err != nil {
		return domain.Contribution{}, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func (s *FS) SaveContribution(ctx context.Context, c domain.Contribution) error {
	dir, err := s.productDir(c.ProductID)
	if err != nil {
		return err
	}
	if !domain.ValidItemID(c.ID) {
		return fmt.Errorf("contribution id %q is invalid", c.ID)
	}
	return writeJSON(filepath.Join(dir, "contributions", c.ID+".json"), contributionFromDomain(c))
}

func contributionFromDomain(c domain.Contribution) contributionRecord {
	rec := contributionRecord{
		ID:                  c.ID,
		ProductID:           c.ProductID,
		Kind:                string(c.Kind),
		ItemID:              c.ItemID,
		Feature:             c.Feature,
		BaseVersion:         c.BaseVersion,
		BaseContributionID:  c.BaseContributionID,
		BaseCategory:        string(c.BaseCategory),
		Summary:             c.Summary,
		ContributorID:       c.ContributorID,
		ContributorRole:     c.ContributorRole,
		RequestedReviewerID: c.RequestedReviewerID,
		ReviewerID:          c.ReviewerID,
		ReviewerReason:      c.ReviewerReason,
		Status:              string(c.Status),
		Item:                content.ItemToDocument(c.Item),
		Revision:            c.Revision,
		CreatedAt:           c.CreatedAt.UTC(),
		UpdatedAt:           c.UpdatedAt.UTC(),
		SubmittedAt:         c.SubmittedAt,
		DecidedAt:           c.DecidedAt,
		DecidedBy:           c.DecidedBy,
		MergedAt:            c.MergedAt,
		MergedBy:            c.MergedBy,
	}
	for _, r := range c.Reviews {
		rec.Reviews = append(rec.Reviews, reviewRecord{ReviewerID: r.ReviewerID, Decision: string(r.Decision), Feedback: r.Feedback, At: r.At.UTC()})
	}
	if c.PullRequest != nil {
		rec.PullRequest = &pullRequestRecord{Provider: c.PullRequest.Provider, Number: c.PullRequest.Number, URL: c.PullRequest.URL, Branch: c.PullRequest.Branch}
	}
	for _, p := range c.RelationProposals {
		pr := proposalRecord{Type: string(p.Type), Target: p.Target, Reasons: p.Reasons, Status: string(p.Status), DecidedBy: p.DecidedBy}
		for _, src := range p.Sources {
			pr.Sources = append(pr.Sources, string(src))
		}
		if p.DecidedAt != nil {
			at := p.DecidedAt.UTC()
			pr.DecidedAt = &at
		}
		rec.RelationProposals = append(rec.RelationProposals, pr)
	}
	return rec
}

func (rec contributionRecord) toDomain() (domain.Contribution, error) {
	c := domain.Contribution{
		ID:                  rec.ID,
		ProductID:           rec.ProductID,
		Kind:                domain.ContributionKind(rec.Kind),
		ItemID:              rec.ItemID,
		Feature:             rec.Feature,
		BaseVersion:         rec.BaseVersion,
		BaseContributionID:  rec.BaseContributionID,
		BaseCategory:        domain.Category(rec.BaseCategory),
		Summary:             rec.Summary,
		ContributorID:       rec.ContributorID,
		ContributorRole:     rec.ContributorRole,
		RequestedReviewerID: rec.RequestedReviewerID,
		ReviewerID:          rec.ReviewerID,
		ReviewerReason:      rec.ReviewerReason,
		Status:              domain.ContributionStatus(rec.Status),
		Item:                rec.Item.ToDomain(),
		Revision:            rec.Revision,
		CreatedAt:           rec.CreatedAt,
		UpdatedAt:           rec.UpdatedAt,
		SubmittedAt:         rec.SubmittedAt,
		DecidedAt:           rec.DecidedAt,
		DecidedBy:           rec.DecidedBy,
		MergedAt:            rec.MergedAt,
		MergedBy:            rec.MergedBy,
	}
	for _, r := range rec.Reviews {
		c.Reviews = append(c.Reviews, domain.Review{ReviewerID: r.ReviewerID, Decision: domain.ReviewDecision(r.Decision), Feedback: r.Feedback, At: r.At})
	}
	if rec.PullRequest != nil {
		c.PullRequest = &domain.PullRequestRef{Provider: rec.PullRequest.Provider, Number: rec.PullRequest.Number, URL: rec.PullRequest.URL, Branch: rec.PullRequest.Branch}
	}
	for i, pr := range rec.RelationProposals {
		p := domain.RelationProposal{
			Type:      domain.RelationType(pr.Type),
			Target:    pr.Target,
			Reasons:   pr.Reasons,
			Status:    domain.ProposalStatus(pr.Status),
			DecidedBy: pr.DecidedBy,
			DecidedAt: pr.DecidedAt,
		}
		for _, src := range pr.Sources {
			p.Sources = append(p.Sources, domain.ProposalSource(src))
		}
		if !p.Type.Valid() || !domain.ValidItemID(p.Target) || !p.Status.Valid() {
			return c, fmt.Errorf("relationProposals[%d] is invalid", i)
		}
		c.RelationProposals = append(c.RelationProposals, p)
	}
	switch {
	case !domain.ValidItemID(c.ID):
		return c, errors.New("id must look like CTR-001")
	case !c.Kind.Valid():
		return c, fmt.Errorf("kind %q is invalid", c.Kind)
	case !c.Status.Valid():
		return c, fmt.Errorf("status %q is invalid", c.Status)
	case c.Item.ID != c.ItemID:
		return c, fmt.Errorf("item id %q does not match %q", c.Item.ID, c.ItemID)
	case c.Feature != "" && !domain.ValidSlug(c.Feature):
		return c, fmt.Errorf("feature %q is invalid", c.Feature)
	}
	return c, nil
}

// Events

func (s *FS) AppendEvent(ctx context.Context, productID string, e domain.ActivityEvent) error {
	dir, err := s.productDir(productID)
	if err != nil {
		return err
	}
	line, err := json.Marshal(eventRecord{
		ID:             e.ID,
		At:             e.At.UTC(),
		ActorID:        e.ActorID,
		Kind:           string(e.Kind),
		ItemID:         e.ItemID,
		ContributionID: e.ContributionID,
		FeatureID:      e.FeatureID,
		DraftID:        e.DraftID,
		Role:           e.Role,
		Summary:        e.Summary,
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "events.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Events returns the product's events, oldest first.
func (s *FS) Events(ctx context.Context, productID string) ([]domain.ActivityEvent, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(dir, "events.jsonl"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var events []domain.ActivityEvent
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for line := 1; scanner.Scan(); line++ {
		if len(scanner.Bytes()) == 0 {
			continue
		}
		var rec eventRecord
		if err := json.Unmarshal(scanner.Bytes(), &rec); err != nil {
			return nil, fmt.Errorf("events.jsonl line %d: %w", line, err)
		}
		events = append(events, domain.ActivityEvent{
			ID:             rec.ID,
			ProductID:      productID,
			At:             rec.At,
			ActorID:        rec.ActorID,
			Kind:           domain.ActivityKind(rec.Kind),
			ItemID:         rec.ItemID,
			ContributionID: rec.ContributionID,
			FeatureID:      rec.FeatureID,
			DraftID:        rec.DraftID,
			Role:           rec.Role,
			Summary:        rec.Summary,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].At.Before(events[j].At) })
	return events, nil
}

// Generation records

func generationFromDomain(r domain.GenerationRecord) generationRecord {
	rec := generationRecord{Revision: r.Revision, Fingerprint: r.Fingerprint, GeneratedAt: r.GeneratedAt.UTC(), Trigger: r.Trigger, Sources: []sourceRef{}}
	for _, s := range r.Sources {
		rec.Sources = append(rec.Sources, sourceRef{ItemID: s.ItemID, Version: s.Version, ContentHash: s.ContentHash})
	}
	return rec
}

func (r generationRecord) toDomain() domain.GenerationRecord {
	out := domain.GenerationRecord{Revision: r.Revision, Fingerprint: r.Fingerprint, GeneratedAt: r.GeneratedAt, Trigger: r.Trigger}
	for _, s := range r.Sources {
		out.Sources = append(out.Sources, domain.SourceRef{ItemID: s.ItemID, Version: s.Version, ContentHash: s.ContentHash})
	}
	return out
}

// JSON helpers

// readJSON decodes a file. It reports false when the file does not exist.
func readJSON(path string, out any) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(data, '\n'))
}

// Features

func (s *FS) Features(ctx context.Context, productID string) ([]domain.Feature, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return nil, err
	}
	fdir := filepath.Join(dir, "features")
	entries, err := os.ReadDir(fdir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []domain.Feature
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".yaml")
		if e.IsDir() || !ok || !domain.ValidSlug(id) {
			continue
		}
		f, err := s.readFeature(productID, filepath.Join(fdir, e.Name()), id)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *FS) Feature(ctx context.Context, productID, id string) (domain.Feature, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return domain.Feature{}, err
	}
	if !domain.ValidSlug(id) {
		return domain.Feature{}, fmt.Errorf("feature %q: %w", id, domain.ErrNotFound)
	}
	return s.readFeature(productID, filepath.Join(dir, "features", id+".yaml"), id)
}

func (s *FS) readFeature(productID, path, id string) (domain.Feature, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return domain.Feature{}, fmt.Errorf("feature %q: %w", id, domain.ErrNotFound)
	}
	if err != nil {
		return domain.Feature{}, err
	}
	f, err := content.ParseFeature(data)
	if err != nil {
		return domain.Feature{}, fmt.Errorf("%s: %w", path, err)
	}
	if f.ID != id || f.ProductID != productID {
		return domain.Feature{}, fmt.Errorf("%s: id %q and product %q must match the file's location", path, f.ID, f.ProductID)
	}
	return f, nil
}

func (s *FS) SaveFeature(ctx context.Context, f domain.Feature) error {
	dir, err := s.productDir(f.ProductID)
	if err != nil {
		return err
	}
	if err := f.Validate(); err != nil {
		return err
	}
	data, err := content.RenderFeature(f)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, "features", f.ID+".yaml"), data)
}
