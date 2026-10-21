package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"contexta/internal/ai"
	"contexta/internal/domain"
)

// Runs: Generate, Fix with AI and Update are checked and prepared in the
// request, which then ends with the run; the provider is called on the
// service's own context, so closing the page changes nothing. The run is
// stored (ai-run.json) when it starts, before each wait for a retry and
// when it ends. One run per product at a time; a person may cancel it, and
// a run the server stopped during is interrupted, never started again. See
// docs/05-one-draft-teams-role-scope.md, section 13.

// generation is one AI request between its two locked phases: what was
// checked and built under the lock, the request sent without it, and how
// its answer is saved under the lock again.
type generation struct {
	actorID   string
	productID string
	document  domain.DraftKind
	action    domain.RunAction
	what      string // e.g. "Fixing MCD-002", for events
	draftID   string // the draft revised, if any
	revision  int    // its revision
	role      string // the role whose instructions are generated or fixed, if any
	request   ai.Request
	// save checks the answer and saves the draft. Callers hold s.mu.
	save func(ctx context.Context, res ai.Result) (domain.GeneratedDraft, error)
}

// activeRun is a run this process started: the stored run, how to cancel
// it, and its outcome once done is closed.
type activeRun struct {
	run        domain.AIRun
	cancel     context.CancelFunc
	done       chan struct{}
	err        error  // why nothing was saved; nil when the run is done
	canceledBy string // set under s.mu before cancel
}

// startRun prepares a generation under the lock, stores its run and starts
// it on the service's context. Anything prepare refuses answers at once and
// nothing runs.
func (s *Service) startRun(ctx context.Context, prepare func() (*generation, error)) (RunView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := prepare()
	if err != nil {
		return RunView{}, err
	}
	if s.base.Err() != nil {
		return RunView{}, fmt.Errorf("%w: the server is stopping; generate again once it has restarted", domain.ErrConflict)
	}
	info := s.ai.Provider.Info()
	run := domain.AIRun{
		ID: newRunID(), ProductID: g.productID, Document: g.document, Action: g.action, Draft: g.draftID, Role: g.role, Revision: g.revision,
		Provider: info.Provider, Model: info.Model, By: g.actorID, StartedAt: s.now(), State: domain.RunRunning,
	}
	if err := s.store.SaveAIRun(ctx, run); err != nil {
		return RunView{}, err
	}
	runCtx, cancel := context.WithCancel(s.base)
	ar := &activeRun{run: run, cancel: cancel, done: make(chan struct{})}
	s.runs[g.productID] = ar
	s.running.Add(1)
	go s.execute(runCtx, ar, g)
	s.log.Info("ai run started", "product", g.productID, "run", run.ID, "task", g.request.Task, "role", g.role, "draft", g.draftID)
	return s.runViewLocked(ctx, g.actorID, run)
}

// execute sends the request, saves the answer under the lock and records
// how the run ended.
func (s *Service) execute(ctx context.Context, ar *activeRun, g *generation) {
	defer s.running.Done()
	defer ar.cancel()
	res, genErr := s.ai.Generate(ctx, g.request, func(r ai.Retry) { s.recordRetry(ar, g, r) })

	s.mu.Lock()
	defer s.mu.Unlock()
	// Saving finishes even when the server starts stopping meanwhile; an
	// answer that arrived after a cancellation is not saved.
	saveCtx := context.WithoutCancel(ctx)
	if genErr == nil && ctx.Err() != nil {
		genErr = ai.Canceled()
	}
	d, err := s.saveGeneration(saveCtx, g, ar, res, genErr)
	s.endRunLocked(saveCtx, ar, d, err)
}

// recordRetry logs a failed try and stores when the run tries again.
func (s *Service) recordRetry(ar *activeRun, g *generation, r ai.Retry) {
	s.log.Warn("ai generation try failed", "product", g.productID, "run", ar.run.ID, "task", g.request.Task,
		"try", r.Try, "tries", r.Tries, "kind", r.Err.Kind, "http_status", r.Err.HTTPStatus, "status", r.Err.Status,
		"detail", r.Err.Detail, "retry_in", r.Delay)
	s.mu.Lock()
	defer s.mu.Unlock()
	run := ar.run
	if !run.Running() {
		return
	}
	now := s.now()
	next := now.Add(r.Delay)
	run.Tries = append(append([]domain.RunTry(nil), run.Tries...), domain.RunTry{At: now, Kind: string(r.Err.Kind), HTTPStatus: r.Err.HTTPStatus})
	run.NextTryAt = &next
	ar.run = run
	if err := s.store.SaveAIRun(context.Background(), run); err != nil {
		s.log.Error("save run", "product", run.ProductID, "run", run.ID, "error", err)
	}
}

// saveGeneration saves the answer, or records why nothing was saved as a
// generation_failed event: a failure of the provider or of the answer's
// checks, a draft that changed meanwhile, a cancellation or the server
// stopping. Callers hold s.mu.
func (s *Service) saveGeneration(ctx context.Context, g *generation, ar *activeRun, res ai.Result, genErr error) (domain.GeneratedDraft, error) {
	err := genErr
	var d domain.GeneratedDraft
	if err == nil {
		d, err = g.save(ctx, res)
	}
	if err == nil {
		s.log.Info("ai generation", "product", g.productID, "run", ar.run.ID, "task", g.request.Task, "role", g.role, "draft", d.ID, "revision", d.Revision,
			"provider", d.Generation.Provider, "model", d.Generation.Model, "model_version", d.Generation.ModelVersion,
			"input_tokens", res.InputTokens, "output_tokens", res.Usage.OutputTokens, "thinking_tokens", res.Usage.ThinkingTokens,
			"warnings", len(d.Warnings), "tries", res.Tries, "duration", res.Duration.Round(time.Millisecond))
		return d, nil
	}
	actor, summary := g.actorID, ""
	switch {
	case genErr == nil && errors.Is(err, domain.ErrConflict):
		s.log.Info("ai generation discarded", "product", g.productID, "run", ar.run.ID, "task", g.request.Task, "draft", g.draftID, "reason", userText(err))
		summary = fmt.Sprintf("%s was discarded: %s", g.what, userText(err))
	case ai.KindOf(err) == ai.KindCanceled && ar.canceledBy != "":
		s.log.Info("ai generation canceled", "product", g.productID, "run", ar.run.ID, "task", g.request.Task, "by", ar.canceledBy)
		actor, summary = ar.canceledBy, fmt.Sprintf("%s was canceled. Nothing was saved.", g.what)
	case ai.KindOf(err) == ai.KindCanceled:
		s.log.Warn("ai generation interrupted", "product", g.productID, "run", ar.run.ID, "task", g.request.Task)
		actor, summary = SystemActor, fmt.Sprintf("%s was interrupted: the server stopped. Nothing was saved.", g.what)
	default:
		s.logFailure(g.productID, g.request.Task, res, err)
		summary = fmt.Sprintf("%s failed (%s). Nothing was saved.", g.what, kindName(err))
	}
	s.recordSupplementaryEvent(ctx, domain.ActivityEvent{ProductID: g.productID, ActorID: actor, Kind: domain.ActivityGenerationFailed,
		DraftID: g.draftID, Role: g.role, Summary: summary})
	return d, err
}

// endRunLocked stores how the run ended and wakes those waiting for it.
// Callers hold s.mu.
func (s *Service) endRunLocked(ctx context.Context, ar *activeRun, d domain.GeneratedDraft, err error) {
	now := s.now()
	run := ar.run
	switch {
	case err == nil:
		run = run.End(domain.RunDone, now)
		run.Result = &domain.RunResult{Draft: d.ID, Revision: d.Revision}
	case ai.KindOf(err) == ai.KindCanceled && ar.canceledBy != "":
		run = run.End(domain.RunCanceled, now)
		run.EndedBy = ar.canceledBy
	case ai.KindOf(err) == ai.KindCanceled:
		run = run.End(domain.RunInterrupted, now)
	default:
		run = run.End(domain.RunFailed, now)
		run.Error = runError(err)
	}
	if e := s.store.SaveAIRun(ctx, run); e != nil {
		s.log.Error("save run", "product", run.ProductID, "run", run.ID, "error", e)
	}
	ar.run, ar.err = run, err
	close(ar.done)
}

// runError is what clients are told about a failed run: the error code and
// message the HTTP error would have carried.
func runError(err error) *domain.RunError {
	var e *ai.Error
	switch {
	case errors.As(err, &e):
		re := &domain.RunError{Code: e.Kind.Code(), Message: e.Message, Checks: e.Checks}
		if e.Kind == ai.KindRateLimited && e.RetryAfter > 0 {
			re.RetryAfterSeconds = int((e.RetryAfter + time.Second - 1) / time.Second)
		}
		return re
	case errors.Is(err, domain.ErrConflict):
		return &domain.RunError{Code: "conflict", Message: userText(err)}
	}
	return &domain.RunError{Code: "internal", Message: ai.Internal("").Message}
}

// runningLocked returns the product's running run, also while it is being
// canceled: until it has ended, no other run may start. Callers hold s.mu.
func (s *Service) runningLocked(productID string) (domain.AIRun, bool) {
	if ar := s.runs[productID]; ar != nil && ar.run.Running() {
		return ar.run, true
	}
	return domain.AIRun{}, false
}

// latestRunLocked returns the product's running or latest run, nil when it
// never had one. Callers hold s.mu.
func (s *Service) latestRunLocked(ctx context.Context, productID string) (*domain.AIRun, error) {
	if ar := s.runs[productID]; ar != nil {
		run := ar.run
		return &run, nil
	}
	return s.store.AIRun(ctx, productID)
}

// checkCanGenerateLocked refuses a generation while AI is off, for a
// local-only product, or while a run is running for the product. Callers
// hold s.mu.
func (s *Service) checkCanGenerateLocked(snap snapshot) error {
	p := snap.product
	switch {
	case s.ai == nil:
		return ai.Disabled()
	case p.LocalOnly:
		return localOnlyError(p)
	}
	if run, ok := s.runningLocked(p.ID); ok {
		return fmt.Errorf("%w: %s; wait for it to finish or cancel it", domain.ErrConflict, runningText(snap, run))
	}
	return nil
}

// runningText says what is running for the product, e.g. "Updating
// MCD-002 is running for Bill, started by Maya Chen".
func runningText(snap snapshot, run domain.AIRun) string {
	return fmt.Sprintf("%s is running for %s, started by %s", runWhat(snap.product, run), snap.product.Name, views{snap}.person(run.By).Name)
}

// runWhat names what a run does.
func runWhat(p domain.Product, run domain.AIRun) string {
	switch {
	case run.Action == domain.RunUpdate:
		return "Updating " + run.Draft
	case run.Action == domain.RunFix:
		return "Fixing " + run.Draft
	case run.Document == domain.DraftRoleInstructions:
		return fmt.Sprintf("Generating the %s instructions", roleName(p, run.Role))
	}
	return "Generating the main context"
}

// CancelRunInput names the run to cancel.
type CancelRunInput struct {
	ID string `json:"id"`
}

// CancelRun cancels the product's running run and waits until it has
// stopped. The person who started it, the Product Manager and the
// supervisor may cancel it. Nothing is saved.
func (s *Service) CancelRun(ctx context.Context, actorID, productID string, in CancelRunInput) (RunView, error) {
	if in.ID == "" {
		return RunView{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "id", Message: "is required: the run to cancel"}}}
	}
	s.mu.Lock()
	snap, err := s.loadMember(ctx, actorID, productID)
	if err != nil {
		s.mu.Unlock()
		return RunView{}, err
	}
	run, ok := s.runningLocked(productID)
	if !ok || run.ID != in.ID {
		s.mu.Unlock()
		return RunView{}, fmt.Errorf("%w: %s isn't running", domain.ErrConflict, in.ID)
	}
	if !canCancel(snap.product, run, actorID) {
		s.mu.Unlock()
		return RunView{}, fmt.Errorf("%w: only the person who started it, the Product Manager and the %s can cancel it", domain.ErrForbidden, snap.product.SupervisorTitle)
	}
	ar := s.runs[productID]
	if ar.canceledBy == "" {
		ar.canceledBy = actorID
		ar.cancel()
	}
	s.mu.Unlock()

	select {
	case <-ar.done:
	case <-ctx.Done():
		return RunView{}, ctx.Err()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runViewLocked(ctx, actorID, ar.run)
}

func canCancel(p domain.Product, run domain.AIRun, actorID string) bool {
	return run.Running() && (run.By == actorID || p.IsLead(actorID))
}

// Run returns the product's running or latest run, nil when it never had
// one, for a member.
func (s *Service) Run(ctx context.Context, actorID, productID string) (*RunView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.loadMember(ctx, actorID, productID)
	if err != nil {
		return nil, err
	}
	run, err := s.latestRunLocked(ctx, productID)
	if err != nil || run == nil {
		return nil, err
	}
	v := s.runView(snap, *run, actorID)
	return &v, nil
}

// Await waits until the run ends, then returns the draft it saved, or the
// error that ended it (a cancellation or the server stopping is
// ai.KindCanceled). People follow a run with Run; Await is for tests and
// scripts in this process.
func (s *Service) Await(ctx context.Context, actorID, productID, runID string) (DraftView, error) {
	s.mu.Lock()
	ar := s.runs[productID]
	known := ar != nil && ar.run.ID == runID
	s.mu.Unlock()
	if !known {
		return DraftView{}, fmt.Errorf("run %q of %s: %w", runID, productID, domain.ErrNotFound)
	}
	select {
	case <-ar.done:
	case <-ctx.Done():
		return DraftView{}, ctx.Err()
	}
	if ar.err != nil {
		return DraftView{}, ar.err
	}
	return s.Draft(ctx, actorID, productID, ar.run.Result.Draft)
}

// Close cancels the running runs, which record that the server stopped
// them, and waits for them until ctx ends. A run still stored as running
// is marked interrupted at the next start.
func (s *Service) Close(ctx context.Context) error {
	s.stop()
	done := make(chan struct{})
	go func() {
		s.running.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// interruptStoredRunLocked marks a run stored as running, which no run of
// this process is, as interrupted: the server stopped while it ran.
// Nothing starts again. Callers hold s.mu.
func (s *Service) interruptStoredRunLocked(ctx context.Context, snap snapshot) error {
	if _, ok := s.runningLocked(snap.product.ID); ok {
		return nil
	}
	run, err := s.store.AIRun(ctx, snap.product.ID)
	if err != nil || run == nil || !run.Running() {
		return err
	}
	ended := run.End(domain.RunInterrupted, s.now())
	if err := s.store.SaveAIRun(ctx, ended); err != nil {
		return err
	}
	s.log.Warn("ai generation interrupted", "product", snap.product.ID, "run", run.ID)
	s.recordSupplementaryEvent(ctx, domain.ActivityEvent{ProductID: snap.product.ID, ActorID: SystemActor, Kind: domain.ActivityGenerationFailed,
		DraftID: run.Draft, Role: run.Role, Summary: fmt.Sprintf("%s was interrupted: the server stopped. Nothing was saved.", runWhat(snap.product, *run))})
	return nil
}

// loadMember loads the product for one of its members. Callers hold s.mu.
func (s *Service) loadMember(ctx context.Context, actorID, productID string) (snapshot, error) {
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return snapshot{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return snapshot{}, err
	}
	return snap, requireMember(snap.product, actorID)
}

func newRunID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	return domain.RunIDPrefix + hex.EncodeToString(b)
}

// RunView is a run as people see it: what it does, where it is, and how it
// ended. A role's run names its role and draft only to the people shown
// that role's instructions.
type RunView struct {
	ID        string           `json:"id"`
	Document  domain.DraftKind `json:"document"`
	Action    domain.RunAction `json:"action"`
	What      string           `json:"what"` // e.g. "Updating MCD-002"
	Draft     string           `json:"draft,omitempty"`
	Role      string           `json:"role,omitempty"`
	Revision  int              `json:"revision,omitempty"`
	Provider  string           `json:"provider"`
	Model     string           `json:"model,omitempty"`
	By        ActorRef         `json:"by"`
	StartedAt time.Time        `json:"startedAt"`
	State     domain.RunState  `json:"state"`
	// Try is the current try, or the last one; MaxTries is the most a run
	// makes. Retries are the failed tries that were tried again.
	Try       int            `json:"try"`
	MaxTries  int            `json:"maxTries"`
	Retries   []RunTryView   `json:"retries"`
	NextTryAt *time.Time     `json:"nextTryAt,omitempty"`
	EndedAt   *time.Time     `json:"endedAt,omitempty"`
	EndedBy   *ActorRef      `json:"endedBy,omitempty"`
	Result    *RunResultView `json:"result,omitempty"`
	Error     *RunErrorView  `json:"error,omitempty"`
	CanCancel bool           `json:"canCancel"`
}

type RunTryView struct {
	At         time.Time `json:"at"`
	Kind       ai.Kind   `json:"kind"`
	HTTPStatus int       `json:"httpStatus,omitempty"`
}

type RunResultView struct {
	Draft    string `json:"draft"`
	Revision int    `json:"revision"`
}

// RunErrorView is a failed run's error, shaped like the API's error body.
type RunErrorView struct {
	Code              string   `json:"code"`
	Message           string   `json:"message"`
	Checks            []string `json:"checks,omitempty"`
	RetryAfterSeconds int      `json:"retryAfterSeconds,omitempty"`
}

func (s *Service) runViewLocked(ctx context.Context, actorID string, run domain.AIRun) (RunView, error) {
	snap, err := s.load(ctx, run.ProductID)
	if err != nil {
		return RunView{}, err
	}
	return s.runView(snap, run, actorID), nil
}

func (s *Service) runView(snap snapshot, run domain.AIRun, actorID string) RunView {
	return runViewFor(snap, run, actorID, s.maxTries())
}

// maxTries is the most tries a run makes.
func (s *Service) maxTries() int {
	if s.ai != nil {
		return s.ai.Tries()
	}
	return len(ai.DefaultRetryDelays) + 1
}

func runViewFor(snap snapshot, run domain.AIRun, actorID string, maxTries int) RunView {
	p, v := snap.product, views{snap}
	out := RunView{
		ID: run.ID, Document: run.Document, Action: run.Action, What: runWhat(p, run), Draft: run.Draft, Role: run.Role, Revision: run.Revision,
		Provider: run.Provider, Model: run.Model, By: v.person(run.By), StartedAt: run.StartedAt, State: run.State,
		Try: len(run.Tries) + 1, MaxTries: maxTries, Retries: []RunTryView{}, NextTryAt: run.NextTryAt, EndedAt: run.EndedAt,
		CanCancel: canCancel(p, run, actorID),
	}
	for _, t := range run.Tries {
		out.Retries = append(out.Retries, RunTryView{At: t.At, Kind: ai.Kind(t.Kind), HTTPStatus: t.HTTPStatus})
	}
	if run.EndedBy != "" {
		by := v.person(run.EndedBy)
		out.EndedBy = &by
	}
	if run.Result != nil {
		out.Result = &RunResultView{Draft: run.Result.Draft, Revision: run.Result.Revision}
	}
	if run.Error != nil {
		out.Error = &RunErrorView{Code: run.Error.Code, Message: run.Error.Message, Checks: run.Error.Checks, RetryAfterSeconds: run.Error.RetryAfterSeconds}
	}
	if run.Role != "" && !p.CanSeeRoleInstructions(actorID, run.Role) {
		out.Role, out.Draft, out.Result = "", "", nil
		out.What = "Generating role instructions"
		if run.Action == domain.RunFix {
			out.What = "Fixing role instructions"
		}
	}
	return out
}
