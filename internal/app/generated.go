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

// AIStatus says whether AI generation is on and which provider and model
// it uses. It never contains keys or URLs.
type AIStatus struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"` // off, gemini or fake
	Model    string `json:"model,omitempty"`
}

func (s *Service) AI() AIStatus {
	if s.ai == nil {
		return AIStatus{Provider: "off"}
	}
	info := s.ai.Provider.Info()
	return AIStatus{Enabled: true, Provider: info.Provider, Model: info.Model}
}

// GenerationTimeout bounds one generation; zero while AI is off.
func (s *Service) GenerationTimeout() time.Duration {
	if s.ai == nil {
		return 0
	}
	return s.ai.Timeout
}

// mainContextJob is a main-context generation between its two locked
// phases: the snapshot it was built from and the request.
type mainContextJob struct {
	actorID string
	snap    snapshot
	mc      domain.MainContext
	task    *ai.MainContextTask
}

// GenerateMainContext asks the AI provider for a new main-context draft.
// Under the lock, the rules engine runs on the merged items and the request
// is built; the size check and generation run without the lock; under the
// lock again the answer is checked and the draft saved as ready. A draft
// whose sources changed during generation is saved but outdated. Any
// failure saves nothing and leaves the active version untouched.
func (s *Service) GenerateMainContext(ctx context.Context, actorID, productID string) (DraftView, error) {
	job, err := s.startMainContext(ctx, actorID, productID)
	if err != nil {
		return DraftView{}, err
	}
	defer s.finishGeneration(productID)
	res, genErr := s.ai.Generate(ctx, job.task.Request)
	return s.saveMainContextDraft(ctx, job, res, genErr)
}

func (s *Service) startMainContext(ctx context.Context, actorID, productID string) (*mainContextJob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return nil, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return nil, err
	}
	if err := requireLead(snap.product, actorID, "generate the main context"); err != nil {
		return nil, err
	}
	if s.ai == nil {
		return nil, ai.Disabled()
	}
	if snap.product.LocalOnly {
		return nil, localOnlyError(snap.product)
	}
	if s.generating[productID] {
		return nil, fmt.Errorf("%w: a generation is already running for %s; wait for it to finish", domain.ErrConflict, snap.product.Name)
	}
	if s.roleWorkers[productID] {
		return nil, fmt.Errorf("%w: role instructions are being generated for %s; wait for them to finish", domain.ErrConflict, snap.product.Name)
	}
	mc, err := s.refreshMainContextLocked(ctx, snap.main, SystemActor, "")
	if err != nil {
		return nil, err
	}
	task, ok, err := ai.NewMainContextTask(snap.main, mc)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %s has no approved context to write about yet", domain.ErrConflict, snap.product.Name)
	}
	s.generating[productID] = true
	return &mainContextJob{actorID: actorID, snap: snap, mc: mc, task: task}, nil
}

func (s *Service) finishGeneration(productID string) {
	s.mu.Lock()
	delete(s.generating, productID)
	s.idle.Broadcast() // a role-instruction batch may be waiting for it
	s.mu.Unlock()
}

func (s *Service) saveMainContextDraft(ctx context.Context, job *mainContextJob, res ai.Result, genErr error) (DraftView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	productID := job.snap.product.ID

	var answer domain.DraftAnswer
	var warnings []domain.DraftWarning
	err := genErr
	if err == nil {
		answer, warnings, err = job.task.Check(res.JSON)
	}
	if err != nil {
		s.logFailure(productID, job.task.Request.Task, res, err)
		s.recordSupplementary(ctx, productID, job.actorID, domain.ActivityGenerationFailed, "",
			fmt.Sprintf("Main-context generation failed (%s). Nothing was saved.", kindName(err)))
		return DraftView{}, err
	}

	drafts, err := s.store.GeneratedDrafts(ctx, productID)
	if err != nil {
		return DraftView{}, err
	}
	ids := make([]string, len(drafts))
	for i, d := range drafts {
		ids[i] = d.ID
	}
	gen := domain.GenerationInfo{
		Provider: res.Info.Provider, Model: res.Info.Model, ModelVersion: res.ModelVersion, PromptVersion: ai.MainContextPrompt,
		Usage:      domain.Usage{Input: res.Usage.InputTokens, Output: res.Usage.OutputTokens, Thinking: res.Usage.ThinkingTokens},
		DurationMs: res.Duration.Milliseconds(),
	}
	sources := make([]domain.DraftSource, len(job.mc.Sources))
	for i, src := range job.mc.Sources {
		sources[i] = domain.DraftSource{ItemID: src.ItemID, Version: src.Version, ContentHash: src.ContentHash}
	}
	markdown := export.MainContextDraft(export.MainContextDraftInput{
		Catalog: job.snap.main, MainContext: job.mc, Answer: answer, Generation: gen, People: job.snap.people,
	})
	d := domain.GeneratedDraft{
		ID:          domain.NextID(domain.DraftMainContext.Prefix(), ids),
		ProductID:   productID,
		Kind:        domain.DraftMainContext,
		Status:      domain.DraftReady,
		CreatedAt:   s.now(),
		CreatedBy:   job.actorID,
		Inputs:      domain.DraftInputs{SourceFingerprint: job.mc.Fingerprint, SourceRevision: job.mc.Revision},
		Sources:     sources,
		Sections:    answer.SectionHashes(sources),
		ContentHash: domain.MarkdownHash(markdown),
		Findings:    findingsOf(job.mc),
		Generation:  gen,
		Answer:      answer,
		Warnings:    warnings,
		Markdown:    markdown,
	}
	if err := s.store.SaveGeneratedDraft(ctx, d); err != nil {
		s.logFailure(productID, job.task.Request.Task, res, ai.Internal("save the draft: "+err.Error()))
		return DraftView{}, err
	}
	s.recordSupplementary(ctx, productID, job.actorID, domain.ActivityDraftCreated, d.ID,
		fmt.Sprintf("Generated main-context draft %s with %s from %d approved items.", d.ID, export.WrittenBy(gen), len(sources)))
	s.log.Info("ai generation", "product", productID, "task", job.task.Request.Task, "draft", d.ID,
		"provider", gen.Provider, "model", gen.Model, "model_version", gen.ModelVersion,
		"input_tokens", res.InputTokens, "output_tokens", res.Usage.OutputTokens, "thinking_tokens", res.Usage.ThinkingTokens,
		"warnings", len(warnings), "duration", res.Duration.Round(time.Millisecond))

	// Freshness is computed against the state now: a merge during
	// generation shows the new draft as outdated at once.
	return s.draftViewLocked(ctx, job.actorID, productID, d.ID)
}

func findingsOf(mc domain.MainContext) domain.DraftFindings {
	f := domain.DraftFindings{
		Conflicts: mc.Conflicts, Assumptions: mc.Assumptions, OpenQuestions: mc.OpenQuestions, StaleLinks: mc.StaleLinks,
	}
	for _, g := range mc.Gaps {
		if g.Kind != domain.GapEmptySection {
			f.Gaps = append(f.Gaps, g)
		}
	}
	return f
}

func kindName(err error) string {
	if k := ai.KindOf(err); k != "" {
		return string(k)
	}
	return string(ai.KindInternal)
}

// logFailure records a failed generation: the kind, the provider's HTTP
// status and status text, the token count and the duration. Never the key,
// headers, prompt or model output.
func (s *Service) logFailure(productID, task string, res ai.Result, err error) {
	var e *ai.Error
	if !errors.As(err, &e) {
		s.log.Error("ai generation failed", "product", productID, "task", task, "kind", ai.KindInternal, "error", err)
		return
	}
	tokens := e.Tokens
	if tokens == 0 {
		tokens = res.InputTokens
	}
	s.log.Warn("ai generation failed", "product", productID, "task", task, "kind", e.Kind,
		"http_status", e.HTTPStatus, "status", e.Status, "detail", e.Detail, "tokens", tokens, "input_limit", res.InputLimit,
		"failed_checks", len(e.Checks), "duration", res.Duration.Round(time.Millisecond))
}

// recordSupplementary appends an event after the draft write it describes.
// Draft files are authoritative, so a failed append is logged, not
// reported: it never undoes or invalidates the change. Callers hold s.mu.
func (s *Service) recordSupplementary(ctx context.Context, productID, actorID string, kind domain.ActivityKind, draftID, summary string) {
	if err := s.recordDraft(ctx, productID, actorID, kind, draftID, summary); err != nil {
		s.log.Error("append event", "product", productID, "kind", kind, "draft", draftID, "error", err)
	}
}

// draftContext is what deciding about drafts needs: the product's state now,
// every draft of the product, each role's scope and the latest
// role-instruction batch.
type draftContext struct {
	snap      snapshot
	mc        domain.MainContext
	drafts    []domain.GeneratedDraft
	scopes    []domain.RoleScope // one per product role, in the product's order
	batch     *domain.RoleBatch
	aiEnabled bool
	ai        AIStatus
	running   bool // a role-instruction batch is being worked on
}

// loadDrafts loads the product, refreshes the main context and reads every
// draft. The acting person must be a member. Callers hold s.mu.
func (s *Service) loadDrafts(ctx context.Context, actorID, productID string) (draftContext, error) {
	if _, err := s.requirePerson(ctx, actorID); err != nil {
		return draftContext{}, err
	}
	snap, err := s.load(ctx, productID)
	if err != nil {
		return draftContext{}, err
	}
	if err := requireMember(snap.product, actorID); err != nil {
		return draftContext{}, err
	}
	return s.draftContextLocked(ctx, snap)
}

func (s *Service) draftContextLocked(ctx context.Context, snap snapshot) (draftContext, error) {
	mc, err := s.refreshMainContextLocked(ctx, snap.main, SystemActor, "")
	if err != nil {
		return draftContext{}, err
	}
	return s.draftContextWith(ctx, snap, mc)
}

// draftContextWith is draftContextLocked for a main context that is already
// up to date. Callers hold s.mu.
func (s *Service) draftContextWith(ctx context.Context, snap snapshot, mc domain.MainContext) (draftContext, error) {
	drafts, err := s.store.GeneratedDrafts(ctx, snap.product.ID)
	if err != nil {
		return draftContext{}, err
	}
	g, _, _, err := s.productGuide(ctx, snap.product)
	if err != nil {
		return draftContext{}, err
	}
	batch, err := s.store.RoleBatch(ctx, snap.product.ID)
	if err != nil {
		return draftContext{}, err
	}
	dc := draftContext{snap: snap, mc: mc, drafts: drafts, batch: batch, aiEnabled: s.ai != nil && !snap.product.LocalOnly, ai: s.AI(), running: s.roleWorkers[snap.product.ID]}
	for _, r := range snap.product.Roles {
		dc.scopes = append(dc.scopes, domain.ScopeRole(snap.main, mc, g, r))
	}
	return dc, nil
}

func (dc draftContext) find(id string) (domain.GeneratedDraft, error) {
	for _, d := range dc.drafts {
		if d.ID == id {
			return d, nil
		}
	}
	return domain.GeneratedDraft{}, fmt.Errorf("draft %q of %s: %w", id, dc.snap.product.Name, domain.ErrNotFound)
}

// findFor finds a draft the acting person may see: any main-context draft,
// and role instructions only of the roles CanSeeRoleInstructions allows.
func (dc draftContext) findFor(id, actorID string) (domain.GeneratedDraft, error) {
	d, err := dc.find(id)
	if err != nil {
		return domain.GeneratedDraft{}, err
	}
	if d.Kind == domain.DraftRoleInstructions {
		if err := dc.checkRoleVisible(d.Role, actorID); err != nil {
			return domain.GeneratedDraft{}, err
		}
	}
	return d, nil
}

// checkRoleVisible refuses (403) a role whose instructions the person isn't
// shown: they are shown to the role's members and its team's supervisor.
func (dc draftContext) checkRoleVisible(roleID, actorID string) error {
	p := dc.snap.product
	if p.CanSeeRoleInstructions(actorID, roleID) {
		return nil
	}
	name := roleID
	if r, ok := p.Role(roleID); ok {
		name = r.Name
	}
	who := "its members"
	switch p.RoleTeam(roleID) {
	case domain.TeamProduct:
		who += " and the Product Manager"
	case domain.TeamTech:
		who += " and the " + p.SupervisorTitle
	}
	return fmt.Errorf("%w: the %s role's instructions are shown only to %s", domain.ErrForbidden, name, who)
}

func (dc draftContext) history(d domain.GeneratedDraft) domain.DocumentHistory {
	return domain.History(dc.drafts, d.Kind, d.Role)
}

// freshness computes whether a draft still matches the approved context: a
// main-context draft by its source fingerprint, role instructions by
// whether the main context they were built from is the active one.
func (dc draftContext) freshness(d domain.GeneratedDraft) domain.Freshness {
	if d.Kind == domain.DraftRoleInstructions {
		var active *domain.GeneratedDraft
		if a, ok := dc.activeMainContext(); ok {
			active = &a
		}
		return domain.RoleInstructionsFreshness(d, active)
	}
	return domain.MainContextFreshness(d, dc.snap.main, dc.mc)
}

func (dc draftContext) label(d domain.GeneratedDraft) domain.DraftLabel {
	if d.Kind == domain.DraftRoleInstructions {
		return domain.RoleInstructionsLabel(dc.freshness(d))
	}
	return domain.MainContextLabel(dc.history(d), d, dc.freshness(d))
}

// errNoRoleApproval is why role instructions can't be approved or rejected.
func errNoRoleApproval(action string) error {
	return fmt.Errorf("%w: role instructions can't be %s: they are derived from the approved main context and published without approval", domain.ErrConflict, action)
}

// approveCheck says how the person would approve the draft, or why they
// can't: a 403 when they may not approve it, a 409 when it isn't approvable
// or they already approved it.
func (dc draftContext) approveCheck(d domain.GeneratedDraft, actorID string) (domain.ApproverRole, error) {
	p := dc.snap.product
	if d.Kind != domain.DraftMainContext {
		return "", errNoRoleApproval("approved")
	}
	as, ok := domain.MainContextApprover(p, actorID)
	if !ok {
		return "", fmt.Errorf("%w: only the Product Manager and the %s approve the main context", domain.ErrForbidden, p.SupervisorTitle)
	}
	if err := domain.CheckMainContextApprovable(dc.history(d), d, dc.freshness(d)); err != nil {
		return "", err
	}
	if d.ApprovedBy(actorID) {
		return "", fmt.Errorf("%w: you already approved %s; it needs another person's approval", domain.ErrConflict, d.ID)
	}
	return as, nil
}

// rejectCheck says why the person can't reject the draft, or nil.
func (dc draftContext) rejectCheck(d domain.GeneratedDraft, actorID string) error {
	p := dc.snap.product
	if d.Kind != domain.DraftMainContext {
		return errNoRoleApproval("rejected")
	}
	if _, ok := domain.MainContextApprover(p, actorID); !ok {
		return fmt.Errorf("%w: only the Product Manager and the %s can reject a main-context draft", domain.ErrForbidden, p.SupervisorTitle)
	}
	switch h := dc.history(d); {
	case d.Status != domain.DraftReady:
		return fmt.Errorf("%w: %s is %s and can't be rejected", domain.ErrConflict, d.ID, d.Status)
	case h.Superseded(d):
		newest, _ := h.Newest()
		return fmt.Errorf("%w: %s is superseded by %s", domain.ErrConflict, d.ID, newest.ID)
	}
	return nil
}

// ApproveDraft records the acting person's approval. The draft becomes the
// active version with its second valid approval: the Product Manager's and
// the supervisor's for the main context. Everything is checked under the
// lock and written as one file; nothing is approved automatically. The
// approval that makes a main context active starts generating role
// instructions in the background (with AI on) and answers at once with the
// roles queued.
func (s *Service) ApproveDraft(ctx context.Context, actorID, productID, draftID string) (DraftView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dc, err := s.loadDrafts(ctx, actorID, productID)
	if err != nil {
		return DraftView{}, err
	}
	d, err := dc.findFor(draftID, actorID)
	if err != nil {
		return DraftView{}, err
	}
	as, err := dc.approveCheck(d, actorID)
	if err != nil {
		return DraftView{}, err
	}
	next, completed, err := d.Approve(actorID, as, s.now())
	if err != nil {
		return DraftView{}, err
	}
	if err := s.store.SaveGeneratedDraft(ctx, next); err != nil {
		return DraftView{}, err
	}
	s.recordSupplementary(ctx, productID, actorID, domain.ActivityDraftApproved, d.ID,
		fmt.Sprintf("Approved %s as %s (%d of 2).", d.ID, approverTitle(dc.snap.product, as), len(next.Approvals)))
	var start *RoleInstructionsStart
	if completed {
		s.recordSupplementary(ctx, productID, actorID, domain.ActivityDocumentApproved, d.ID,
			fmt.Sprintf("%s is now the active main context.", d.ID))
		st, err := s.startRoleBatchLocked(ctx, dc, next, actorID)
		if err != nil {
			// The approval is saved and stays; the roles can be retried.
			s.log.Error("start role instructions", "product", productID, "draft", d.ID, "error", err)
			st = &RoleInstructionsStart{Roles: []string{}, Reason: "Role instructions could not be started. Check the server log, then retry them."}
		}
		start = st
	}
	view, err := s.draftViewLocked(ctx, actorID, productID, d.ID)
	view.RoleInstructions = start
	return view, err
}

// RejectInput is the feedback for a rejected draft. It is shown to people
// only; it is never sent to the model.
type RejectInput struct {
	Feedback string `json:"feedback"`
}

// RejectDraft rejects a ready draft with feedback. A rejected draft keeps
// the approvals recorded before, as history, and can never be approved.
func (s *Service) RejectDraft(ctx context.Context, actorID, productID, draftID string, in RejectInput) (DraftView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dc, err := s.loadDrafts(ctx, actorID, productID)
	if err != nil {
		return DraftView{}, err
	}
	d, err := dc.findFor(draftID, actorID)
	if err != nil {
		return DraftView{}, err
	}
	if err := dc.rejectCheck(d, actorID); err != nil {
		return DraftView{}, err
	}
	next, err := d.Reject(actorID, in.Feedback, s.now())
	if err != nil {
		return DraftView{}, err
	}
	if err := s.store.SaveGeneratedDraft(ctx, next); err != nil {
		return DraftView{}, err
	}
	s.recordSupplementary(ctx, productID, actorID, domain.ActivityDraftRejected, d.ID, fmt.Sprintf("Rejected %s.", d.ID))
	return s.draftViewLocked(ctx, actorID, productID, d.ID)
}

// Draft returns one draft in full, for a product member. Role instructions
// are returned only to the people shown that role's instructions.
func (s *Service) Draft(ctx context.Context, actorID, productID, draftID string) (DraftView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dc, err := s.loadDrafts(ctx, actorID, productID)
	if err != nil {
		return DraftView{}, err
	}
	d, err := dc.findFor(draftID, actorID)
	if err != nil {
		return DraftView{}, err
	}
	return dc.draftView(d, actorID), nil
}

func (s *Service) draftViewLocked(ctx context.Context, actorID, productID, draftID string) (DraftView, error) {
	snap, err := s.load(ctx, productID)
	if err != nil {
		return DraftView{}, err
	}
	dc, err := s.draftContextLocked(ctx, snap)
	if err != nil {
		return DraftView{}, err
	}
	d, err := dc.find(draftID)
	if err != nil {
		return DraftView{}, err
	}
	return dc.draftView(d, actorID), nil
}

// DraftFilter selects drafts for the history.
type DraftFilter struct {
	Kind domain.DraftKind // empty: every kind
	Role string
}

// Drafts lists a product's drafts, newest first, with their stored status,
// label and freshness. Role instructions are listed only for the roles the
// acting person is shown; asking for another role's is refused.
func (s *Service) Drafts(ctx context.Context, actorID, productID string, f DraftFilter) ([]DraftSummary, error) {
	if f.Kind != "" && !f.Kind.Valid() {
		return nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "kind", Message: "must be main_context or role_instructions"}}}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	dc, err := s.loadDrafts(ctx, actorID, productID)
	if err != nil {
		return nil, err
	}
	if f.Role != "" {
		if _, ok := dc.snap.product.Role(f.Role); ok {
			if err := dc.checkRoleVisible(f.Role, actorID); err != nil {
				return nil, err
			}
		}
	}
	out := []DraftSummary{}
	for i := len(dc.drafts) - 1; i >= 0; i-- {
		d := dc.drafts[i]
		if (f.Kind != "" && d.Kind != f.Kind) || (f.Role != "" && d.Role != f.Role) {
			continue
		}
		if d.Kind == domain.DraftRoleInstructions && !dc.snap.product.CanSeeRoleInstructions(actorID, d.Role) {
			continue
		}
		out = append(out, dc.draftSummary(d, actorID))
	}
	return out, nil
}

// MainContextFor returns the main context with the status of its
// AI-written document and what the acting person may do with it.
func (s *Service) MainContextFor(ctx context.Context, actorID, productID string) (MainContextView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap, err := s.load(ctx, productID)
	if err != nil {
		return MainContextView{}, err
	}
	dc, err := s.draftContextLocked(ctx, snap)
	if err != nil {
		return MainContextView{}, err
	}
	view := views{snap}.mainContext(dc.mc)
	s.attachDocument(&view, dc, actorID)
	return view, nil
}

// attachDocument adds the AI-written main context's active version, its
// open draft and whether the acting person can generate a new one.
func (s *Service) attachDocument(view *MainContextView, dc draftContext, actorID string) {
	h := domain.History(dc.drafts, domain.DraftMainContext, "")
	if a, ok := h.Active(); ok {
		view.Active = dc.activeView(a)
	}
	if d, ok := h.OpenDraft(); ok {
		view.OpenDraft = dc.openDraftView(d, actorID)
	}
	view.Generate = s.generateStatus(dc, actorID)
}

func (s *Service) generateStatus(dc draftContext, actorID string) *GenerateStatusView {
	st := s.AI()
	g := &GenerateStatusView{Enabled: st.Enabled, Provider: st.Provider, Model: st.Model, Running: s.generating[dc.snap.product.ID] || dc.running}
	p := dc.snap.product
	switch {
	case !st.Enabled:
		g.Reason = "AI generation is off (see the README)."
	case p.LocalOnly:
		g.Reason = localOnlyReason
	case !p.IsLead(actorID):
		g.Reason = fmt.Sprintf("Only the Product Manager or the %s can generate the main context.", p.SupervisorTitle)
	case dc.running:
		g.Reason = "Role instructions are being generated; wait for them to finish."
	case g.Running:
		g.Reason = "A generation is already running."
	case len(ai.WrittenSections(dc.mc)) == 0:
		g.Reason = "No approved context yet."
	default:
		g.Allowed = true
		g.Items = len(dc.mc.Sources)
		if t, ok, err := ai.NewMainContextTask(dc.snap.main, dc.mc); err == nil && ok {
			g.Request = requestSizeView(dc.snap.main, t.Size())
		}
	}
	return g
}

// localOnlyReason says why a local-only product can't be generated.
const localOnlyReason = "This product is local-only: it is never sent to an AI provider."

func localOnlyError(p domain.Product) error {
	return fmt.Errorf("%w: %s is local-only: it is never sent to an AI provider", domain.ErrConflict, p.Name)
}

func approverTitle(p domain.Product, as domain.ApproverRole) string {
	switch as {
	case domain.ApproverProductManager:
		return "Product Manager"
	case domain.ApproverSupervisor:
		return p.SupervisorTitle
	}
	return "role member"
}

// activeMainContext returns the active main-context version, if any.
func (dc draftContext) activeMainContext() (domain.GeneratedDraft, bool) {
	return domain.History(dc.drafts, domain.DraftMainContext, "").Active()
}
