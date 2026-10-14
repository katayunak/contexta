// Package app implements Contexta's use cases on top of the domain model:
// products and teams, the contribution and review lifecycle, the generated
// main context, impact analysis and activity.
package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"contexta/internal/domain"
)

// Store persists people, products, official items, contributions, events
// and main-context generation records.
type Store interface {
	People(ctx context.Context) ([]domain.Person, error)
	SavePeople(ctx context.Context, people []domain.Person) error
	Products(ctx context.Context) ([]domain.Product, error)
	Product(ctx context.Context, id string) (domain.Product, error)
	SaveProduct(ctx context.Context, p domain.Product) error
	Items(ctx context.Context, productID string) ([]domain.Item, error)
	SaveItem(ctx context.Context, it domain.Item) error
	Contributions(ctx context.Context, productID string) ([]domain.Contribution, error)
	Contribution(ctx context.Context, productID, id string) (domain.Contribution, error)
	SaveContribution(ctx context.Context, c domain.Contribution) error
	AppendEvent(ctx context.Context, productID string, e domain.ActivityEvent) error
	Events(ctx context.Context, productID string) ([]domain.ActivityEvent, error)
	GenerationRecord(ctx context.Context, productID string) (*domain.GenerationRecord, error)
	SaveGenerationRecord(ctx context.Context, productID string, rec domain.GenerationRecord) error
}

// Service exposes Contexta's workflows. All writes are serialized through
// one mutex so multi-file updates (item + contribution + event + main
// context record) never interleave.
type Service struct {
	store Store
	gen   domain.MainContextGenerator
	now   func() time.Time
	mu    sync.Mutex
}

type Option func(*Service)

// WithClock replaces the clock, for deterministic tests.
func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

func NewService(store Store, opts ...Option) *Service {
	s := &Service{store: store, now: func() time.Time { return time.Now().UTC() }}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// SystemActor is recorded for events Contexta performs on its own.
const SystemActor = "contexta"

// Check loads every product once so data errors surface at startup, and
// brings each main context up to date with its approved items.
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
		if _, err := s.refreshMainContextLocked(ctx, snap.catalog, SystemActor, ""); err != nil {
			return err
		}
	}
	return nil
}

// snapshot is everything known about one product at a point in time.
type snapshot struct {
	product       domain.Product
	catalog       *domain.Catalog
	contributions []domain.Contribution
	people        map[string]domain.Person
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
	people, err := s.peopleIndex(ctx)
	if err != nil {
		return snapshot{}, err
	}
	return snapshot{
		product:       product,
		catalog:       domain.NewCatalog(product, items),
		contributions: contributions,
		people:        people,
	}, nil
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
	return s.store.AppendEvent(ctx, productID, domain.ActivityEvent{
		ID:             newEventID(),
		ProductID:      productID,
		At:             s.now(),
		ActorID:        actorID,
		Kind:           kind,
		ItemID:         itemID,
		ContributionID: contributionID,
		Summary:        summary,
	})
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
