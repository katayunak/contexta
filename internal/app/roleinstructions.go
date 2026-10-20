package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"contexta/internal/ai"
	"contexta/internal/domain"
	"contexta/internal/export"
)

// Role instructions are generated automatically, in the background, when a
// main context becomes active: one batch per activation, one role at a time
// in the product's role order. The batch record (role-instructions.json) is
// authoritative for which roles are pending, generated or failed; the RID
// files for content. A result is saved only while the main context it was
// built from is still active. See docs/04-ai-main-context.md, sections 6
// and 11.

const (
	// maxRateLimitWait bounds the wait before retrying a rate-limited role.
	maxRateLimitWait = 120 * time.Second
	// defaultRateLimitWait is the wait when the provider gives no delay.
	defaultRateLimitWait = 30 * time.Second
)

// RoleInstructionsStart answers the approval that made a main context
// active: whether role instructions were started, for which roles, and why
// not.
type RoleInstructionsStart struct {
	Started bool     `json:"started"`
	Roles   []string `json:"roles"`
	Reason  string   `json:"reason,omitempty"`
}

// scope returns the role's scope.
func (dc draftContext) scope(roleID string) (domain.RoleScope, bool) {
	for _, sc := range dc.scopes {
		if sc.Role.ID == roleID {
			return sc, true
		}
	}
	return domain.RoleScope{}, false
}

// rolesWithContext lists the roles whose context (R) is not empty, in the
// product's role order: the roles role instructions are generated for.
func (dc draftContext) rolesWithContext() []string {
	var out []string
	for _, sc := range dc.scopes {
		if len(sc.Context) > 0 {
			out = append(out, sc.Role.ID)
		}
	}
	return out
}

// roleState decides one role's status (section 3 of the proposal).
func (dc draftContext) roleState(sc domain.RoleScope) domain.RoleState {
	in := domain.RoleStateInput{
		Role:       sc.Role.ID,
		HasContext: len(sc.Context) > 0,
		History:    domain.History(dc.drafts, domain.DraftRoleInstructions, sc.Role.ID),
		Batch:      dc.batch,
		AIEnabled:  dc.aiEnabled,
	}
	if a, ok := dc.activeMainContext(); ok {
		in.Active = &a
	}
	return domain.RoleInstructionsState(in)
}

// missingRoles lists the roles with context that have no instructions for
// the active main context: failed, pending, outdated or never generated.
func (dc draftContext) missingRoles() []string {
	var out []string
	for _, sc := range dc.scopes {
		if len(sc.Context) == 0 {
			continue
		}
		if st := dc.roleState(sc); st.Current == nil {
			out = append(out, sc.Role.ID)
		}
	}
	return out
}

// startRoleBatchLocked starts generating role instructions for every role
// with context, after the approval that made active the active main
// context. It writes the batch record with every role pending and wakes the
// product's worker, which cancels a generation still running for an older
// main context. With AI off nothing is generated. Callers hold s.mu.
func (s *Service) startRoleBatchLocked(ctx context.Context, dc draftContext, active domain.GeneratedDraft, actorID string) (*RoleInstructionsStart, error) {
	if s.ai == nil {
		return &RoleInstructionsStart{Roles: []string{}, Reason: "AI generation is off, so no role instructions were generated."}, nil
	}
	if dc.snap.product.LocalOnly {
		return &RoleInstructionsStart{Roles: []string{}, Reason: localOnlyReason + " No role instructions were generated."}, nil
	}
	roles := dc.rolesWithContext()
	if len(roles) == 0 {
		return &RoleInstructionsStart{Roles: []string{}, Reason: "No role has approved context yet, so there is nothing to generate."}, nil
	}
	b := domain.RoleBatch{MainContextDraft: active.ID, StartedAt: s.now(), StartedBy: actorID}
	for _, r := range roles {
		b.Roles = append(b.Roles, domain.RoleBatchEntry{Role: r, Status: domain.RoleBatchPending})
	}
	if err := s.queueRolesLocked(ctx, dc.snap.product.ID, actorID, b,
		fmt.Sprintf("Started generating role instructions for %d %s from %s.", len(roles), pluralRoles(len(roles)), active.ID)); err != nil {
		return nil, err
	}
	return &RoleInstructionsStart{Started: true, Roles: roles}, nil
}

// queueRolesLocked saves a batch with pending roles, records it and makes
// sure the product's worker runs. Callers hold s.mu.
func (s *Service) queueRolesLocked(ctx context.Context, productID, actorID string, b domain.RoleBatch, summary string) error {
	if err := s.store.SaveRoleBatch(ctx, productID, b); err != nil {
		return err
	}
	if err := s.recordEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: actorID, Kind: domain.ActivityRoleInstructionsStarted,
		DraftID: b.MainContextDraft, Summary: summary}); err != nil {
		s.log.Error("append event", "product", productID, "kind", domain.ActivityRoleInstructionsStarted, "error", err)
	}
	if cancel := s.roleCancel[productID]; cancel != nil {
		cancel() // a generation in flight for an older main context can't be saved anymore
	}
	s.kickRoleWorkerLocked(productID)
	return nil
}

func pluralRoles(n int) string {
	if n == 1 {
		return "role"
	}
	return "roles"
}

// kickRoleWorkerLocked starts the product's background worker unless it is
// running, AI is off or the service is closing. Callers hold s.mu.
func (s *Service) kickRoleWorkerLocked(productID string) {
	if s.ai == nil || s.roleWorkers[productID] || s.bgCtx.Err() != nil {
		return
	}
	s.roleWorkers[productID] = true
	s.bg.Add(1)
	go s.roleWorker(productID)
}

// roleJob is one role's generation between its two locked phases.
type roleJob struct {
	productID string
	role      string
	mc        domain.GeneratedDraft // the active main context it is built from
	scope     domain.RoleScope
	task      *ai.RoleTask
	snap      snapshot
	trigger   domain.RoleTrigger
	ctx       context.Context
}

// roleWorker generates the pending roles of the product's latest batch, one
// at a time, until none is pending or the service closes.
func (s *Service) roleWorker(productID string) {
	defer s.bg.Done()
	for {
		job, ok := s.nextRoleJob(productID)
		if !ok {
			return
		}
		res, err := s.generateRole(job)
		if !s.saveRoleResult(job, res, err) {
			return
		}
	}
}

// stopRoleWorkerLocked marks the worker as gone. Callers hold s.mu.
func (s *Service) stopRoleWorkerLocked(productID string) {
	delete(s.roleWorkers, productID)
	delete(s.roleCancel, productID)
	s.idle.Broadcast()
}

// nextRoleJob builds the request for the next pending role, under the lock,
// from the active main context and the role's current scope. It waits while
// a main-context generation runs. It reports false, and retires the worker,
// when nothing is pending, the batch belongs to a main context that is no
// longer active, or the service is closing.
func (s *Service) nextRoleJob(productID string) (*roleJob, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for s.generating[productID] && s.bgCtx.Err() == nil {
		s.idle.Wait()
	}
	ctx := s.bgCtx
	for {
		if ctx.Err() != nil {
			s.stopRoleWorkerLocked(productID)
			return nil, false
		}
		job, retry, err := s.prepareRoleJobLocked(ctx, productID)
		switch {
		case err != nil:
			s.log.Error("role instructions", "product", productID, "error", err)
			s.stopRoleWorkerLocked(productID)
			return nil, false
		case job != nil:
			jobCtx, cancel := context.WithCancel(ctx)
			job.ctx = jobCtx
			s.roleCancel[productID] = cancel
			return job, true
		case !retry:
			s.stopRoleWorkerLocked(productID)
			return nil, false
		}
	}
}

// prepareRoleJobLocked picks the next pending role. retry reports that the
// batch changed (a role was dropped or failed) and the next role should be
// tried. Callers hold s.mu.
func (s *Service) prepareRoleJobLocked(ctx context.Context, productID string) (job *roleJob, retry bool, err error) {
	batch, err := s.store.RoleBatch(ctx, productID)
	if err != nil || batch == nil {
		return nil, false, err
	}
	pending := batch.Pending()
	if len(pending) == 0 {
		return nil, false, nil
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return nil, false, err
	}
	if snap.product.LocalOnly {
		return nil, false, nil // never sent to a provider
	}
	dc, err := s.draftContextLocked(ctx, snap)
	if err != nil {
		return nil, false, err
	}
	active, ok := dc.activeMainContext()
	if !ok || active.ID != batch.MainContextDraft {
		return nil, false, nil // nothing built for this batch could be saved
	}
	role := pending[0]
	var task *ai.RoleTask
	hasContext := false
	sc, known := dc.scope(role)
	if known {
		if st := dc.roleState(sc); st.Current != nil {
			// Already generated for this main context (the batch record
			// missed it): RID files are authoritative for content.
			at := s.now()
			batch.Set(domain.RoleBatchEntry{Role: role, Status: domain.RoleBatchGenerated, Draft: st.Current.ID, At: &at})
			return nil, true, s.store.SaveRoleBatch(ctx, productID, *batch)
		}
		task, hasContext, err = ai.NewRoleTask(snap.main, sc, active)
	}
	switch {
	case err != nil:
		return nil, true, s.failRolesLocked(ctx, productID, *batch, role, ai.Internal("build the request: "+err.Error()), ai.Result{}, "")
	case !hasContext:
		// The role was removed or has no context anymore: there is nothing
		// to generate for it, and its status says so.
		next := *batch
		next.Roles = nil
		for _, e := range batch.Roles {
			if e.Role != role {
				next.Roles = append(next.Roles, e)
			}
		}
		return nil, true, s.store.SaveRoleBatch(ctx, productID, next)
	}
	return &roleJob{
		productID: productID, role: role, mc: active, scope: sc, task: task, snap: snap,
		trigger: domain.RoleTrigger{MainContextDraft: active.ID, ApprovedBy: batch.StartedBy, StartedAt: batch.StartedAt},
	}, false, nil
}

// generateRole runs one role's generation without the lock. A rate-limited
// role waits for the provider's delay (30 s without one, at most 120 s) and
// is tried once more.
func (s *Service) generateRole(job *roleJob) (ai.Result, error) {
	res, err := s.ai.Generate(job.ctx, job.task.Request)
	var e *ai.Error
	if !errors.As(err, &e) || e.Kind != ai.KindRateLimited {
		return res, err
	}
	wait := e.RetryAfter
	if wait <= 0 {
		wait = defaultRateLimitWait
	}
	wait = min(wait, s.rateLimitWait)
	s.log.Info("ai rate limited, retrying once", "product", job.productID, "task", job.task.Request.Task, "role", job.role, "wait", wait)
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-job.ctx.Done():
		return res, err
	case <-t.C:
	}
	return s.ai.Generate(job.ctx, job.task.Request)
}

// batchStoppers are the failures that affect every request: the batch stops
// and every remaining role fails with the same kind.
var batchStoppers = map[ai.Kind]bool{ai.KindDisabled: true, ai.KindMisconfigured: true, ai.KindQuotaExhausted: true}

// saveRoleResult checks and saves one role's result under the lock. It is
// saved only while the main context it was built from is still active and
// the batch still waits for the role; otherwise it is discarded. It reports
// false when the worker must stop because the service is closing.
func (s *Service) saveRoleResult(job *roleJob, res ai.Result, genErr error) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel := s.roleCancel[job.productID]; cancel != nil {
		cancel()
		delete(s.roleCancel, job.productID)
	}
	ctx := s.bgCtx
	if ctx.Err() != nil {
		// Shutdown: nothing partial is saved. The role stays pending and is
		// generated again after the restart.
		s.stopRoleWorkerLocked(job.productID)
		return false
	}
	productID := job.productID
	discard := func(why string) bool {
		s.log.Info("role instructions discarded", "product", productID, "role", job.role, "main_context", job.mc.ID, "reason", why)
		return true
	}
	batch, err := s.store.RoleBatch(ctx, productID)
	if err != nil {
		s.log.Error("role instructions", "product", productID, "error", err)
		return true
	}
	if batch == nil || batch.MainContextDraft != job.mc.ID {
		return discard("a newer main context became active")
	}
	if e, ok := batch.Entry(job.role); !ok || e.Status != domain.RoleBatchPending {
		return discard("the role is no longer pending")
	}
	drafts, err := s.store.GeneratedDrafts(ctx, productID)
	if err != nil {
		s.log.Error("role instructions", "product", productID, "error", err)
		return true
	}
	if active, ok := domain.History(drafts, domain.DraftMainContext, "").Active(); !ok || active.ID != job.mc.ID {
		return discard("the main context is no longer active")
	}

	var answer domain.DraftAnswer
	var warnings []domain.DraftWarning
	err = genErr
	if err == nil {
		answer, warnings, err = job.task.Check(res.JSON)
	}
	if ai.KindOf(err) == ai.KindCanceled {
		// Canceled by a newer activation, which wrote its own batch.
		return discard("canceled")
	}
	if err != nil {
		if err := s.failRolesLocked(ctx, productID, *batch, job.role, err, res, job.task.Request.Task); err != nil {
			s.log.Error("save role batch", "product", productID, "role", job.role, "error", err)
			s.stopRoleWorkerLocked(productID)
			return false
		}
		return true
	}

	ids := make([]string, len(drafts))
	for i, d := range drafts {
		ids[i] = d.ID
	}
	gen := domain.GenerationInfo{
		Provider: res.Info.Provider, Model: res.Info.Model, ModelVersion: res.ModelVersion, PromptVersion: ai.RoleInstructionsPrompt,
		Usage:      domain.Usage{Input: res.Usage.InputTokens, Output: res.Usage.OutputTokens, Thinking: res.Usage.ThinkingTokens},
		DurationMs: res.Duration.Milliseconds(),
	}
	sc := job.scope
	markdown := export.RoleInstructionsDraft(export.RoleInstructionsDraftInput{
		Catalog: job.snap.main, Scope: sc, MainContext: job.mc, Sections: job.task.Hashes, Sources: job.task.Sources,
		Answer: answer, Generation: gen, People: job.snap.people,
	})
	trigger := job.trigger
	d := domain.GeneratedDraft{
		ID:        domain.NextID(domain.DraftRoleInstructions.Prefix(), ids),
		ProductID: productID,
		Kind:      domain.DraftRoleInstructions,
		Role:      job.role,
		Status:    domain.DraftGenerated,
		CreatedAt: s.now(),
		CreatedBy: SystemActor,
		Inputs: domain.DraftInputs{
			MainContext: &domain.MainContextRef{
				Draft: job.mc.ID, ContentHash: job.mc.ContentHash,
				SourceFingerprint: job.mc.Inputs.SourceFingerprint, PromptVersion: job.mc.Generation.PromptVersion,
			},
			MainContextSections:   job.task.Hashes,
			RoleFingerprint:       sc.RoleFingerprint,
			ReadingFingerprint:    sc.ReadingFingerprint,
			DependencyFingerprint: sc.DependencyFingerprint,
		},
		Sources:     job.task.Sources,
		ContentHash: domain.MarkdownHash(markdown),
		Findings: domain.DraftFindings{
			Conflicts: sc.Findings.Conflicts, Gaps: sc.Findings.Gaps, Assumptions: sc.Findings.Assumptions,
			OpenQuestions: sc.Findings.OpenQuestions, StaleLinks: sc.Findings.StaleLinks,
		},
		Generation: gen,
		Answer:     answer,
		Warnings:   warnings,
		Markdown:   markdown,
		Trigger:    &trigger,
	}
	if err := s.store.SaveGeneratedDraft(ctx, d); err != nil {
		if err := s.failRolesLocked(ctx, productID, *batch, job.role, ai.Internal("save the role instructions: "+err.Error()), res, job.task.Request.Task); err != nil {
			s.log.Error("save role batch", "product", productID, "role", job.role, "error", err)
			s.stopRoleWorkerLocked(productID)
			return false
		}
		return true
	}
	at := s.now()
	batch.Set(domain.RoleBatchEntry{Role: job.role, Status: domain.RoleBatchGenerated, Draft: d.ID, At: &at})
	if err := s.store.SaveRoleBatch(ctx, productID, *batch); err != nil {
		// The RID is saved and authoritative, so the role shows as current
		// and is never generated twice; the worker stops rather than retry
		// writes that fail.
		s.log.Error("save role batch", "product", productID, "role", job.role, "error", err)
		s.stopRoleWorkerLocked(productID)
		return false
	}
	if err := s.recordEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: SystemActor, Kind: domain.ActivityRoleInstructionsGenerated,
		DraftID: d.ID, Role: job.role, Summary: fmt.Sprintf("Generated %s instructions %s from %s with %s.", sc.Role.Name, d.ID, job.mc.ID, export.WrittenBy(gen))}); err != nil {
		s.log.Error("append event", "product", productID, "kind", domain.ActivityRoleInstructionsGenerated, "error", err)
	}
	s.log.Info("ai generation", "product", productID, "task", job.task.Request.Task, "role", job.role, "draft", d.ID,
		"provider", gen.Provider, "model", gen.Model, "model_version", gen.ModelVersion,
		"input_tokens", res.InputTokens, "output_tokens", res.Usage.OutputTokens, "thinking_tokens", res.Usage.ThinkingTokens,
		"warnings", len(warnings), "duration", res.Duration.Round(time.Millisecond))
	return true
}

// failRolesLocked records a role's failure: the server log, a
// generation_failed event with the role, and the role marked failed in the
// batch. A failure that affects every request also fails every remaining
// pending role with the same kind, which ends the batch. It returns the
// error of saving the batch. Callers hold s.mu.
func (s *Service) failRolesLocked(ctx context.Context, productID string, batch domain.RoleBatch, role string, err error, res ai.Result, task string) error {
	if task == "" {
		task = ai.RoleInstructionsPrompt
	}
	s.logFailure(productID, task, res, err)
	kind := kindName(err)
	at := s.now()
	failed := []string{role}
	if batchStoppers[ai.Kind(kind)] {
		failed = batch.Pending()
	}
	for _, r := range failed {
		batch.Set(domain.RoleBatchEntry{Role: r, Status: domain.RoleBatchFailed, Kind: kind, At: &at})
		if e := s.recordEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: SystemActor, Kind: domain.ActivityGenerationFailed,
			DraftID: batch.MainContextDraft, Role: r,
			Summary: fmt.Sprintf("Generating %s role instructions from %s failed (%s). Nothing was saved.", r, batch.MainContextDraft, kind)}); e != nil {
			s.log.Error("append event", "product", productID, "kind", domain.ActivityGenerationFailed, "error", e)
		}
	}
	return s.store.SaveRoleBatch(ctx, productID, batch)
}

// RetryResult answers Retry failed roles: the main context the roles are
// generated from and the roles queued.
type RetryResult struct {
	MainContextDraft string   `json:"mainContextDraft"`
	Roles            []string `json:"roles"`
}

// RetryRoleInstructions generates, in the background, every role with
// context that failed or has no instructions for the active main context.
// Only the Product Manager and the supervisor may retry.
func (s *Service) RetryRoleInstructions(ctx context.Context, actorID, productID string) (RetryResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return RetryResult{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return RetryResult{}, err
	}
	if err := requireLead(snap.product, actorID, "retry role instructions"); err != nil {
		return RetryResult{}, err
	}
	if s.ai == nil {
		return RetryResult{}, ai.Disabled()
	}
	if snap.product.LocalOnly {
		return RetryResult{}, localOnlyError(snap.product)
	}
	dc, err := s.draftContextLocked(ctx, snap)
	if err != nil {
		return RetryResult{}, err
	}
	active, roles, err := dc.retryable()
	if err != nil {
		return RetryResult{}, err
	}
	b := s.batchFor(dc, active.ID, actorID, roles)
	if err := s.queueRolesLocked(ctx, productID, actorID, b,
		fmt.Sprintf("Retrying role instructions for %d %s from %s.", len(roles), pluralRoles(len(roles)), active.ID)); err != nil {
		return RetryResult{}, err
	}
	return RetryResult{MainContextDraft: active.ID, Roles: roles}, nil
}

// retryable returns the active main context and the roles a retry would
// generate, or why there is nothing to retry (a 409).
func (dc draftContext) retryable() (domain.GeneratedDraft, []string, error) {
	active, ok := dc.activeMainContext()
	switch {
	case !ok:
		return active, nil, fmt.Errorf("%w: no main context is active yet; role instructions are generated when the Product Manager and the %s approve one",
			domain.ErrConflict, dc.snap.product.SupervisorTitle)
	case dc.running:
		return active, nil, fmt.Errorf("%w: role instructions are being generated; wait for them to finish", domain.ErrConflict)
	}
	roles := dc.missingRoles()
	if len(roles) == 0 {
		return active, nil, fmt.Errorf("%w: every role with approved context already has instructions for %s", domain.ErrConflict, active.ID)
	}
	return active, roles, nil
}

// batchFor returns the batch that generates roles for the main context:
// the latest batch with those roles pending again when it belongs to the
// same main context, otherwise a new one.
func (s *Service) batchFor(dc draftContext, mainContextID, actorID string, roles []string) domain.RoleBatch {
	b := domain.RoleBatch{MainContextDraft: mainContextID}
	if dc.batch != nil && dc.batch.MainContextDraft == mainContextID {
		b.Roles = append(b.Roles, dc.batch.Roles...)
	}
	b.StartedAt, b.StartedBy = s.now(), actorID
	for _, r := range roles {
		b.Set(domain.RoleBatchEntry{Role: r, Status: domain.RoleBatchPending})
	}
	return b
}

// ResumeRoleInstructions generates again, in the background, the roles
// with context that have no instructions for their product's active main
// context: roles a shutdown interrupted, roles that failed, and roles that
// gained context. It is called once the server has started; it never waits
// for the provider.
func (s *Service) ResumeRoleInstructions(ctx context.Context) error {
	if s.ai == nil {
		return nil
	}
	products, err := s.store.Products(ctx)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range products {
		if p.LocalOnly {
			continue // never sent to a provider
		}
		snap, err := s.load(ctx, p.ID)
		if err != nil {
			return err
		}
		dc, err := s.draftContextLocked(ctx, snap)
		if err != nil {
			return err
		}
		active, roles, err := dc.retryable()
		if err != nil {
			continue // nothing active, nothing missing, or already running
		}
		b := s.batchFor(dc, active.ID, SystemActor, roles)
		if dc.batch != nil && dc.batch.MainContextDraft == active.ID {
			b.StartedAt, b.StartedBy = dc.batch.StartedAt, dc.batch.StartedBy // the activation that started them
		}
		if err := s.queueRolesLocked(ctx, p.ID, SystemActor, b,
			fmt.Sprintf("After a restart, generating role instructions for %d %s from %s.", len(roles), pluralRoles(len(roles)), active.ID)); err != nil {
			return err
		}
		s.log.Info("role instructions resumed", "product", p.ID, "main_context", active.ID, "roles", len(roles))
	}
	return nil
}
