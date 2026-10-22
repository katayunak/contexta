package store

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"contexta/internal/domain"
)

// The AI run: ai-run.json in the product's directory holds its running or
// latest run, and the next run replaces it. It never holds a prompt, an
// answer, a reviewer's notes or a provider's message.

type aiRunRecord struct {
	ID        string           `json:"id"`
	Document  string           `json:"document"`
	Action    string           `json:"action"`
	Draft     string           `json:"draft,omitempty"`
	Role      string           `json:"role,omitempty"`
	Revision  int              `json:"revision,omitempty"`
	Provider  string           `json:"provider"`
	Model     string           `json:"model,omitempty"`
	By        string           `json:"by"`
	StartedAt time.Time        `json:"startedAt"`
	State     string           `json:"state"`
	Tries     []runTryRecord   `json:"tries"`
	NextTryAt *time.Time       `json:"nextTryAt,omitempty"`
	EndedAt   *time.Time       `json:"endedAt,omitempty"`
	EndedBy   string           `json:"endedBy,omitempty"`
	Result    *runResultRecord `json:"result,omitempty"`
	Error     *runErrorRecord  `json:"error,omitempty"`
}

type runTryRecord struct {
	At         time.Time `json:"at"`
	Kind       string    `json:"kind"`
	HTTPStatus int       `json:"httpStatus,omitempty"`
}

type runResultRecord struct {
	Draft    string `json:"draft"`
	Revision int    `json:"revision"`
}

type runErrorRecord struct {
	Code              string   `json:"code"`
	Message           string   `json:"message"`
	Checks            []string `json:"checks,omitempty"`
	RetryAfterSeconds int      `json:"retryAfterSeconds,omitempty"`
}

// AIRun returns the product's running or latest run, nil when it never had
// one.
func (s *FS) AIRun(ctx context.Context, productID string) (*domain.AIRun, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "ai-run.json")
	var rec aiRunRecord
	ok, err := readJSON(path, &rec)
	if err != nil || !ok {
		return nil, err
	}
	run := rec.toDomain(productID)
	if err := run.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &run, nil
}

// SaveAIRun replaces the product's run.
func (s *FS) SaveAIRun(ctx context.Context, run domain.AIRun) error {
	if err := run.Validate(); err != nil {
		return err
	}
	dir, err := s.productDir(run.ProductID)
	if err != nil {
		return err
	}
	return writeJSON(filepath.Join(dir, "ai-run.json"), aiRunFromDomain(run))
}

func aiRunFromDomain(r domain.AIRun) aiRunRecord {
	rec := aiRunRecord{
		ID: r.ID, Document: string(r.Document), Action: string(r.Action), Draft: r.Draft, Role: r.Role, Revision: r.Revision,
		Provider: r.Provider, Model: r.Model, By: r.By, StartedAt: r.StartedAt, State: string(r.State), Tries: []runTryRecord{},
		NextTryAt: r.NextTryAt, EndedAt: r.EndedAt, EndedBy: r.EndedBy,
	}
	for _, t := range r.Tries {
		rec.Tries = append(rec.Tries, runTryRecord{At: t.At, Kind: t.Kind, HTTPStatus: t.HTTPStatus})
	}
	if r.Result != nil {
		rec.Result = &runResultRecord{Draft: r.Result.Draft, Revision: r.Result.Revision}
	}
	if r.Error != nil {
		rec.Error = &runErrorRecord{Code: r.Error.Code, Message: r.Error.Message, Checks: r.Error.Checks, RetryAfterSeconds: r.Error.RetryAfterSeconds}
	}
	return rec
}

func (rec aiRunRecord) toDomain(productID string) domain.AIRun {
	r := domain.AIRun{
		ID: rec.ID, ProductID: productID, Document: domain.DraftKind(rec.Document), Action: domain.RunAction(rec.Action), Draft: rec.Draft,
		Role: rec.Role, Revision: rec.Revision, Provider: rec.Provider, Model: rec.Model, By: rec.By, StartedAt: rec.StartedAt,
		State: domain.RunState(rec.State), NextTryAt: rec.NextTryAt, EndedAt: rec.EndedAt, EndedBy: rec.EndedBy,
	}
	for _, t := range rec.Tries {
		r.Tries = append(r.Tries, domain.RunTry{At: t.At, Kind: t.Kind, HTTPStatus: t.HTTPStatus})
	}
	if rec.Result != nil {
		r.Result = &domain.RunResult{Draft: rec.Result.Draft, Revision: rec.Result.Revision}
	}
	if rec.Error != nil {
		r.Error = &domain.RunError{Code: rec.Error.Code, Message: rec.Error.Message, Checks: rec.Error.Checks, RetryAfterSeconds: rec.Error.RetryAfterSeconds}
	}
	return r
}
