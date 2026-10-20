// Package app implements Contexta's use cases on top of the domain model:
// products and teams, the contribution and review lifecycle, the generated
// main context, impact analysis and activity.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"contexta/internal/ai"
	"contexta/internal/domain"
)

// Store persists people, products, official items, contributions, feature
// branches, events, main-context generation records and AI-written drafts.
type Store interface {
	People(ctx context.Context) ([]domain.Person, error)
	SavePeople(ctx context.Context, people []domain.Person) error
	Products(ctx context.Context) ([]domain.Product, error)
	Product(ctx context.Context, id string) (domain.Product, error)
	SaveProduct(ctx context.Context, p domain.Product) error
	Items(ctx context.Context, productID string) ([]domain.Item, error)
	SaveItem(ctx context.Context, it domain.Item) error
	ItemFile(ctx context.Context, productID, itemID string) ([]byte, error) // the item's file as stored
	Contributions(ctx context.Context, productID string) ([]domain.Contribution, error)
	Contribution(ctx context.Context, productID, id string) (domain.Contribution, error)
	SaveContribution(ctx context.Context, c domain.Contribution) error
	Features(ctx context.Context, productID string) ([]domain.Feature, error)
	Feature(ctx context.Context, productID, id string) (domain.Feature, error)
	SaveFeature(ctx context.Context, f domain.Feature) error
	AppendEvent(ctx context.Context, productID string, e domain.ActivityEvent) error
	Events(ctx context.Context, productID string) ([]domain.ActivityEvent, error)
	GenerationRecord(ctx context.Context, productID string) (*domain.GenerationRecord, error)
	SaveGenerationRecord(ctx context.Context, productID string, rec domain.GenerationRecord) error
	ProductGuide(ctx context.Context, productID string) ([]byte, error) // nil when the product has no guide file
	SaveProductGuide(ctx context.Context, productID string, data []byte) error
	GeneratedDrafts(ctx context.Context, productID string) ([]domain.GeneratedDraft, error)
	GeneratedDraft(ctx context.Context, productID, id string) (domain.GeneratedDraft, error)
	SaveGeneratedDraft(ctx context.Context, d domain.GeneratedDraft) error      // refuses to overwrite approved or generated drafts
	RoleBatch(ctx context.Context, productID string) (*domain.RoleBatch, error) // nil before the first batch
	SaveRoleBatch(ctx context.Context, productID string, b domain.RoleBatch) error
}

// Service exposes Contexta's workflows. All writes are serialized through
// one mutex so multi-file updates (item + contribution + event + main
// context record) never interleave. AI calls happen outside the mutex,
// between a snapshot and a re-check. Per product, one generation runs at a
// time: generating marks a main-context generation in progress, roleWorkers
// a role-instruction batch being worked on in the background.
type Service struct {
	store Store
	gen   domain.MainContextGenerator
	now   func() time.Time
	mu    sync.Mutex
	log   *slog.Logger

	ai            *ai.Runner // nil while AI is off
	aiRetryDelay  *time.Duration
	rateLimitWait time.Duration // the longest wait before retrying a rate-limited role
	generating    map[string]bool
	roleWorkers   map[string]bool
	roleCancel    map[string]context.CancelFunc // cancels the role generation in flight
	idle          *sync.Cond                    // on mu: a generation ended, or shutdown started
	nonLoopback   bool                          // the server listens beyond this machine

	// Background work (role instructions) runs on bgCtx, which outlives
	// requests and ends at Close.
	bgCtx  context.Context
	stopBg context.CancelFunc
	bg     sync.WaitGroup
}

type Option func(*Service)

// WithClock replaces the clock, for deterministic tests.
func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

// WithAI turns on AI generation with the provider. Each generation,
// including the size check, is bounded by timeout.
func WithAI(p ai.Provider, timeout time.Duration) Option {
	return func(s *Service) { s.ai = ai.NewRunner(p, timeout) }
}

// WithAIRetryDelay changes the wait before retrying an unavailable
// provider, for tests.
func WithAIRetryDelay(d time.Duration) Option {
	return func(s *Service) { s.aiRetryDelay = &d }
}

// WithRateLimitWait caps the wait before retrying a role whose generation
// was rate limited (default and maximum: 120 s), for tests.
func WithRateLimitWait(d time.Duration) Option {
	return func(s *Service) { s.rateLimitWait = d }
}

// WithNonLoopbackListener tells the service that the server listens beyond
// this machine, so no product may be made local-only.
func WithNonLoopbackListener() Option {
	return func(s *Service) { s.nonLoopback = true }
}

// WithLogger sets the logger for generation outcomes. It never receives
// keys, prompts or model output.
func WithLogger(l *slog.Logger) Option {
	return func(s *Service) { s.log = l }
}

func NewService(store Store, opts ...Option) *Service {
	s := &Service{
		store:         store,
		now:           func() time.Time { return time.Now().UTC() },
		log:           slog.New(slog.NewTextHandler(io.Discard, nil)),
		rateLimitWait: maxRateLimitWait,
		generating:    map[string]bool{},
		roleWorkers:   map[string]bool{},
		roleCancel:    map[string]context.CancelFunc{},
	}
	s.idle = sync.NewCond(&s.mu)
	s.bgCtx, s.stopBg = context.WithCancel(context.Background())
	for _, opt := range opts {
		opt(s)
	}
	if s.ai != nil && s.aiRetryDelay != nil {
		s.ai.RetryDelay = *s.aiRetryDelay
	}
	if s.rateLimitWait > maxRateLimitWait {
		s.rateLimitWait = maxRateLimitWait
	}
	return s
}

// Close stops background work: running role-instruction generations are
// canceled, nothing partial is saved, and the roles they were working on
// are generated again after a restart (see ResumeRoleInstructions). It
// waits for the background goroutines to return.
func (s *Service) Close() {
	s.mu.Lock()
	s.stopBg()
	s.idle.Broadcast()
	s.mu.Unlock()
	s.bg.Wait()
}

// WaitForBackground waits until no role-instruction batch is being worked
// on, for tests.
func (s *Service) WaitForBackground() { s.bg.Wait() }

// SystemActor is recorded for events Contexta performs on its own.
const SystemActor = "contexta"

// Check loads every product, its drafts and its role-instruction batch once
// so data errors surface at startup, gives products without a guide file a
// copy of the base guide, and brings each main context up to date with its
// approved items.
func (s *Service) Check(ctx context.Context) error {
	if _, err := s.store.People(ctx); err != nil {
		return err
	}
	products, err := s.store.Products(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range products {
		snap, err := s.load(ctx, p.ID)
		if err != nil {
			return err
		}
		if err := s.ensureProductGuide(ctx, p.ID); err != nil {
			return err
		}
		if _, err := s.store.GeneratedDrafts(ctx, p.ID); err != nil {
			return err
		}
		if _, err := s.store.RoleBatch(ctx, p.ID); err != nil {
			return err
		}
		if _, err := s.refreshMainContextLocked(ctx, snap.catalog, SystemActor, ""); err != nil {
			return err
		}
	}
	return nil
}

// snapshot is everything known about one product at a point in time.
type snapshot struct {
	product       domain.Product
	catalog       *domain.Catalog // what the snapshot shows: main, or main plus a feature (see forFeature)
	main          *domain.Catalog // main only: official items
	feature       string          // the feature catalog includes, if any
	contributions []domain.Contribution
	features      []domain.Feature
	people        map[string]domain.Person
	featureCats   map[string]*domain.Catalog // built on demand; shared by copies of the snapshot
}

func (s *Service) load(ctx context.Context, productID string) (snapshot, error) {
	product, err := s.store.Product(ctx, productID)
	if err != nil {
		return snapshot{}, err
	}
	items, err := s.store.Items(ctx, productID)
	if err != nil {
		return snapshot{}, err
	}
	contributions, err := s.store.Contributions(ctx, productID)
	if err != nil {
		return snapshot{}, err
	}
	features, err := s.store.Features(ctx, productID)
	if err != nil {
		return snapshot{}, err
	}
	people, err := s.peopleIndex(ctx)
	if err != nil {
		return snapshot{}, err
	}
	main := domain.NewCatalog(product, items)
	snap := snapshot{
		product:       product,
		catalog:       main,
		main:          main,
		contributions: contributions,
		features:      features,
		people:        people,
		featureCats:   map[string]*domain.Catalog{},
	}
	for i := range snap.contributions {
		snap.contributions[i] = snap.withBaseCategory(snap.contributions[i])
	}
	return snap, nil
}

func (s *Service) peopleIndex(ctx context.Context) (map[string]domain.Person, error) {
	people, err := s.store.People(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]domain.Person, len(people))
	for _, p := range people {
		out[p.ID] = p
	}
	return out, nil
}

// requirePerson resolves the acting person. Contexta has no authentication
// yet: the acting person is chosen in the UI and sent with each request.
func (s *Service) requirePerson(ctx context.Context, actorID string) (domain.Person, error) {
	if actorID == "" {
		return domain.Person{}, fmt.Errorf("%w: choose who you are acting as", domain.ErrUnauthenticated)
	}
	people, err := s.peopleIndex(ctx)
	if err != nil {
		return domain.Person{}, err
	}
	p, ok := people[actorID]
	if !ok {
		return domain.Person{}, fmt.Errorf("%w: unknown person %q", domain.ErrUnauthenticated, actorID)
	}
	return p, nil
}

func requireMember(p domain.Product, actorID string) error {
	if !p.IsMember(actorID) {
		return fmt.Errorf("%w: %s is not a member of %s", domain.ErrForbidden, actorID, p.Name)
	}
	return nil
}

func requireLead(p domain.Product, actorID, action string) error {
	if !p.IsLead(actorID) {
		return fmt.Errorf("%w: only the Product Manager or the %s can %s", domain.ErrForbidden, p.SupervisorTitle, action)
	}
	return nil
}

// record appends an activity event. Callers hold s.mu.
func (s *Service) record(ctx context.Context, productID, actorID string, kind domain.ActivityKind, itemID, contributionID, summary string) error {
	return s.recordEvent(ctx, domain.ActivityEvent{
		ProductID: productID, ActorID: actorID, Kind: kind, ItemID: itemID, ContributionID: contributionID, Summary: summary,
	})
}

// recordContribution appends an event about a contribution, in its feature
// branch if it targets one. Callers hold s.mu.
func (s *Service) recordContribution(ctx context.Context, actorID string, kind domain.ActivityKind, ct domain.Contribution, summary string) error {
	return s.recordEvent(ctx, domain.ActivityEvent{
		ProductID: ct.ProductID, ActorID: actorID, Kind: kind, ItemID: ct.ItemID, ContributionID: ct.ID, FeatureID: ct.Feature, Summary: summary,
	})
}

// recordDraft appends an event about a generated draft. Callers hold s.mu.
func (s *Service) recordDraft(ctx context.Context, productID, actorID string, kind domain.ActivityKind, draftID, summary string) error {
	return s.recordEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: actorID, Kind: kind, DraftID: draftID, Summary: summary})
}

// recordEvent stamps and appends an event. Callers hold s.mu.
func (s *Service) recordEvent(ctx context.Context, e domain.ActivityEvent) error {
	e.ID, e.At = newEventID(), s.now()
	return s.store.AppendEvent(ctx, e.ProductID, e)
}

func newEventID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return "EV-" + hex.EncodeToString(b)
}

// refreshMainContextLocked regenerates the main context and stores a new
// revision when anything it depends on changed. trigger explains why;
// an empty trigger means the change was detected rather than caused by an
// action in Contexta. Callers hold s.mu.
func (s *Service) refreshMainContextLocked(ctx context.Context, cat *domain.Catalog, actorID, trigger string) (domain.MainContext, error) {
	mc := s.gen.Generate(cat)
	productID := cat.Product().ID
	rec, err := s.store.GenerationRecord(ctx, productID)
	if err != nil {
		return domain.MainContext{}, err
	}
	if rec != nil && rec.Fingerprint == mc.Fingerprint {
		mc.Revision, mc.GeneratedAt, mc.Trigger = rec.Revision, rec.GeneratedAt, rec.Trigger
		return mc, nil
	}

	next := domain.GenerationRecord{Revision: 1, Fingerprint: mc.Fingerprint, GeneratedAt: s.now(), Trigger: trigger, Sources: mc.Sources}
	switch {
	case rec != nil:
		next.Revision = rec.Revision + 1
		if trigger == "" {
			next.Trigger = "Approved content changed outside Contexta"
		}
	case trigger == "":
		next.Trigger = "Initial generation"
	}
	if err := s.store.SaveGenerationRecord(ctx, productID, next); err != nil {
		return domain.MainContext{}, err
	}
	summary := fmt.Sprintf("Generated revision %d from %d approved items. Trigger: %s.", next.Revision, len(mc.Sources), next.Trigger)
	if err := s.record(ctx, productID, actorID, domain.ActivityMainContextGenerated, "", "", summary); err != nil {
		return domain.MainContext{}, err
	}
	mc.Revision, mc.GeneratedAt, mc.Trigger = next.Revision, next.GeneratedAt, next.Trigger
	return mc, nil
}
