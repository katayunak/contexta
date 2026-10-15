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
	"time"

	"contexta/internal/content"
	"contexta/internal/domain"
)

type contributionRecord struct {
	ID                  string               `json:"id"`
	ProductID           string               `json:"productId"`
	Kind                string               `json:"kind"`
	ItemID              string               `json:"itemId"`
	BaseVersion         int                  `json:"baseVersion"`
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
		BaseVersion:         c.BaseVersion,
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
	return rec
}

func (rec contributionRecord) toDomain() (domain.Contribution, error) {
	c := domain.Contribution{
		ID:                  rec.ID,
		ProductID:           rec.ProductID,
		Kind:                domain.ContributionKind(rec.Kind),
		ItemID:              rec.ItemID,
		BaseVersion:         rec.BaseVersion,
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
	switch {
	case !domain.ValidItemID(c.ID):
		return c, errors.New("id must look like CTR-001")
	case !c.Kind.Valid():
		return c, fmt.Errorf("kind %q is invalid", c.Kind)
	case !c.Status.Valid():
		return c, fmt.Errorf("status %q is invalid", c.Status)
	case c.Item.ID != c.ItemID:
		return c, fmt.Errorf("item id %q does not match %q", c.Item.ID, c.ItemID)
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
