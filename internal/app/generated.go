package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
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

// RevisionInput names the revision of a draft the person saw. Zero skips
// the check.
type RevisionInput struct {
	Revision int `json:"revision"`
}

// FixInput is a reviewer's selection on the revision they saw: per entry,
// fix with a note saying what is wrong, or remove.
type FixInput struct {
	Revision int             `json:"revision"`
	Entries  []FixEntryInput `json:"entries"`
}

type FixEntryInput struct {
	Ref    string             `json:"ref"`
	Action domain.EntryAction `json:"action"`
	Note   string             `json:"note"`
}

// generation is one AI request between its two locked phases: what was
// checked and built under the lock, the request sent without it, and how
// its answer is saved under the lock again.
type generation struct {
	actorID   string
	productID string
	what      string // e.g. "Fixing MCD-002", for the failure event
	draftID   string // the draft revised, if any
	role      string // the role whose instructions are generated or fixed, if any
	request   ai.Request
	// save checks the answer and saves the draft. Callers hold s.mu.
	save func(ctx context.Context, res ai.Result) (domain.GeneratedDraft, error)
}

// runGeneration prepares a generation under the lock, sends its request
// without the lock and saves the answer under the lock again. One
// generation runs per product at a time. Any failure saves nothing.
func (s *Service) runGeneration(ctx context.Context, prepare func() (*generation, error)) (DraftView, error) {
	g, err := s.startGeneration(prepare)
	if err != nil {
		return DraftView{}, err
	}
	defer s.finishGeneration(g.productID)
	res, genErr := s.ai.Generate(ctx, g.request)

	s.mu.Lock()
	defer s.mu.Unlock()
	d, err := s.saveGeneration(ctx, g, res, genErr)
	if err != nil {
		return DraftView{}, err
	}
	// Freshness is computed against the state now: a merge during
	// generation shows the new revision as outdated at once.
	return s.draftViewLocked(ctx, g.actorID, g.productID, d.ID)
}

func (s *Service) startGeneration(prepare func() (*generation, error)) (*generation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, err := prepare()
	if err != nil {
		return nil, err
	}
	s.generating[g.productID] = true
	return g, nil
}

func (s *Service) finishGeneration(productID string) {
	s.mu.Lock()
	delete(s.generating, productID)
	s.mu.Unlock()
}

// saveGeneration saves the answer, or records why nothing was saved: a
// failed generation or answer is logged and recorded as a
// generation_failed event; a draft that changed meanwhile is only logged.
// Callers hold s.mu.
func (s *Service) saveGeneration(ctx context.Context, g *generation, res ai.Result, genErr error) (domain.GeneratedDraft, error) {
	err := genErr
	var d domain.GeneratedDraft
	if err == nil {
		d, err = g.save(ctx, res)
	}
	switch {
	case err == nil:
	case genErr == nil && errors.Is(err, domain.ErrConflict):
		s.log.Info("ai generation discarded", "product", g.productID, "task", g.request.Task, "draft", g.draftID, "reason", userText(err))
		return d, err
	default:
		s.logFailure(g.productID, g.request.Task, res, err)
		if e := s.recordEvent(ctx, domain.ActivityEvent{ProductID: g.productID, ActorID: g.actorID, Kind: domain.ActivityGenerationFailed,
			DraftID: g.draftID, Role: g.role, Summary: fmt.Sprintf("%s failed (%s). Nothing was saved.", g.what, kindName(err))}); e != nil {
			s.log.Error("append event", "product", g.productID, "kind", domain.ActivityGenerationFailed, "error", e)
		}
		return d, err
	}
	s.log.Info("ai generation", "product", g.productID, "task", g.request.Task, "role", g.role, "draft", d.ID, "revision", d.Revision,
		"provider", d.Generation.Provider, "model", d.Generation.Model, "model_version", d.Generation.ModelVersion,
		"input_tokens", res.InputTokens, "output_tokens", res.Usage.OutputTokens, "thinking_tokens", res.Usage.ThinkingTokens,
		"warnings", len(d.Warnings), "duration", res.Duration.Round(time.Millisecond))
	return d, nil
}

// checkCanGenerateLocked refuses a generation while AI is off, for a
// local-only product, or while another generation runs for the product.
// Callers hold s.mu.
func (s *Service) checkCanGenerateLocked(p domain.Product) error {
	switch {
	case s.ai == nil:
		return ai.Disabled()
	case p.LocalOnly:
		return localOnlyError(p)
	case s.generating[p.ID]:
		return fmt.Errorf("%w: a generation is already running for %s; wait for it to finish", domain.ErrConflict, p.Name)
	}
	return nil
}

func generationInfo(res ai.Result, prompt string) domain.GenerationInfo {
	return domain.GenerationInfo{
		Provider: res.Info.Provider, Model: res.Info.Model, ModelVersion: res.ModelVersion, PromptVersion: prompt,
		Usage:      domain.Usage{Input: res.Usage.InputTokens, Output: res.Usage.OutputTokens, Thinking: res.Usage.ThinkingTokens},
		DurationMs: res.Duration.Milliseconds(),
	}
}

// GenerateMainContext asks the AI provider for a new main-context draft.
// There is at most one open draft: Generate is refused while one waits for
// approval (fix or update it instead) and while the active version is
// current. Without an active version the whole main context is written;
// otherwise the new draft starts from the active version, whose sections
// with unchanged inputs are copied exactly, and the AI writes "In short"
// and the changed sections. Any failure saves nothing and leaves the
// active version untouched.
func (s *Service) GenerateMainContext(ctx context.Context, actorID, productID string) (DraftView, error) {
	return s.runGeneration(ctx, func() (*generation, error) {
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
		if err := s.checkCanGenerateLocked(snap.product); err != nil {
			return nil, err
		}
		dc, err := s.draftContextLocked(ctx, snap)
		if err != nil {
			return nil, err
		}
		if err := dc.checkCanGenerateMainContext(); err != nil {
			return nil, err
		}
		task, plan, err := dc.mainContextTask(nil)
		if err != nil {
			return nil, err
		}
		active, hasActive := dc.activeMainContext()
		newest, _ := dc.mainHistory().Newest()
		g := &generation{actorID: actorID, productID: productID, what: "Generating the main context", request: task.Request}
		g.save = func(ctx context.Context, res ai.Result) (domain.GeneratedDraft, error) {
			answer, warnings, err := task.Check(res.JSON)
			if err != nil {
				return domain.GeneratedDraft{}, err
			}
			drafts, err := s.store.GeneratedDrafts(ctx, productID)
			if err != nil {
				return domain.GeneratedDraft{}, err
			}
			if now, _ := domain.History(drafts, domain.DraftMainContext, "").Newest(); now.ID != newest.ID {
				return domain.GeneratedDraft{}, fmt.Errorf("%w: %s was created while generating; nothing was saved", domain.ErrConflict, now.ID)
			}
			gen := generationInfo(res, task.Request.Task)
			rev := domain.Revision{Revision: 1, Kind: domain.RevisionGenerated, At: s.now(), By: actorID, Generation: &gen}
			if hasActive {
				rev.BasedOn, rev.Sections, rev.Dropped = active.ID, plan.rewritten(), plan.Dropped
			}
			d := domain.GeneratedDraft{
				ID:        domain.NextID(domain.DraftMainContext.Prefix(), draftIDsOf(drafts)),
				ProductID: productID,
				Kind:      domain.DraftMainContext,
				Status:    domain.DraftReady,
				CreatedAt: rev.At,
				CreatedBy: actorID,
				Revision:  1,
				Revisions: []domain.Revision{rev},
			}
			dc.setMainContextContent(&d, task, answer, warnings, &gen)
			if err := s.store.SaveGeneratedDraft(ctx, d); err != nil {
				return domain.GeneratedDraft{}, ai.Internal("save the draft: " + err.Error())
			}
			summary := fmt.Sprintf("Generated main-context draft %s with %s from %d approved items.", d.ID, export.WrittenBy(gen), len(d.Sources))
			if hasActive {
				summary = fmt.Sprintf("Generated main-context draft %s from %s with %s: kept %s, rewrote %s.", d.ID, active.ID, export.WrittenBy(gen),
					countText(len(plan.Keep), "section", "sections"), sectionNames(rev.Sections))
			}
			s.recordSupplementary(ctx, productID, actorID, domain.ActivityDraftCreated, d.ID, summary)
			return d, nil
		}
		return g, nil
	})
}

// checkCanGenerateMainContext says why a new main-context draft can't be
// generated now: one is open, or the active version is current.
func (dc draftContext) checkCanGenerateMainContext() error {
	h := dc.mainHistory()
	if open, ok := h.OpenDraft(); ok {
		verb := "fix"
		if !dc.freshness(open).Current {
			verb = "update"
		}
		return fmt.Errorf("%w: %s waits for approval; %s it instead of generating a new draft", domain.ErrConflict, open.ID, verb)
	}
	if active, ok := h.Active(); ok && dc.freshness(active).Current {
		return fmt.Errorf("%w: %s is the active main context and is current; there is nothing new to write", domain.ErrConflict, active.ID)
	}
	return nil
}

// sectionPlan is a domain.SectionPlan with what it rewrites.
type sectionPlan struct{ domain.SectionPlan }

// rewritten lists "In short" and the sections the AI rewrites.
func (p sectionPlan) rewritten() []domain.SectionID {
	return append([]domain.SectionID{domain.SummarySection}, p.Rewrite...)
}

// mainContextTask builds the request for the main context now. Starting
// from base (the open draft for Update; nil for Generate, which starts
// from the active version when there is one), it keeps the sections whose
// inputs are unchanged.
func (dc draftContext) mainContextTask(base *domain.GeneratedDraft) (*ai.MainContextTask, sectionPlan, error) {
	task, ok, err := ai.NewMainContextTask(dc.snap.main, dc.mc)
	if err != nil {
		return nil, sectionPlan{}, err
	}
	if !ok {
		return nil, sectionPlan{}, fmt.Errorf("%w: %s has no approved context to write about yet", domain.ErrConflict, dc.snap.product.Name)
	}
	if base == nil {
		active, ok := dc.activeMainContext()
		if !ok {
			return task, sectionPlan{}, nil
		}
		base = &active
	}
	plan := sectionPlan{domain.PlanSections(*base, task.SectionInputs, task.Sources)}
	if len(plan.Keep) == 0 {
		return task, plan, nil
	}
	task, _, err = ai.NewMainContextRevision(dc.snap.main, dc.mc, plan.Kept(base.Answer))
	return task, plan, err
}

// setMainContextContent fills a main-context draft's content from the
// task it was written for and its checked answer: inputs, sources with the
// section each was sent for, section hashes, findings and the Markdown,
// whose rules-engine part is recomputed. gen is nil when no AI ran.
func (dc draftContext) setMainContextContent(d *domain.GeneratedDraft, task *ai.MainContextTask, answer domain.DraftAnswer, warnings []domain.DraftWarning, gen *domain.GenerationInfo) {
	section := map[string]domain.SectionID{}
	for _, src := range task.Sources {
		section[src.ItemID] = src.Section
	}
	sources := make([]domain.DraftSource, len(dc.mc.Sources))
	for i, src := range dc.mc.Sources {
		sources[i] = domain.DraftSource{ItemID: src.ItemID, Version: src.Version, ContentHash: src.ContentHash, Section: section[src.ItemID]}
	}
	if gen != nil {
		d.Generation = *gen
	}
	d.Inputs = domain.DraftInputs{SourceFingerprint: dc.mc.Fingerprint, SourceRevision: dc.mc.Revision, SectionInputs: task.SectionInputs}
	d.Sources = sources
	d.Sections = answer.SectionHashes(sources)
	d.Findings = findingsOf(dc.mc)
	d.Answer = answer
	d.Warnings = warnings
	d.Markdown = export.MainContextDraft(export.MainContextDraftInput{
		Catalog: dc.snap.main, MainContext: dc.mc, Answer: answer, Generation: d.Generation, People: dc.snap.people,
		Revision: d.Revision, BasedOn: d.Revisions[0].BasedOn,
	})
	d.ContentHash = domain.MarkdownHash(d.Markdown)
}

// UpdateDraft rewrites an outdated open main-context draft: the sections
// whose inputs changed, those that became covered, and "In short". Other
// sections are copied exactly and sections no longer covered are dropped.
// The result is the draft's next revision; the approvals of earlier
// revisions no longer count.
func (s *Service) UpdateDraft(ctx context.Context, actorID, productID, draftID string, in RevisionInput) (DraftView, error) {
	return s.runGeneration(ctx, func() (*generation, error) {
		dc, d, err := s.openDraftLocked(ctx, actorID, productID, draftID, in.Revision)
		if err != nil {
			return nil, err
		}
		if d.Kind != domain.DraftMainContext {
			return nil, fmt.Errorf("%w: role instructions are not updated; generate instructions for the active main context instead", domain.ErrConflict)
		}
		if err := requireLead(dc.snap.product, actorID, "update the main context"); err != nil {
			return nil, err
		}
		if dc.freshness(d).Current {
			return nil, fmt.Errorf("%w: %s is current; there is nothing to update", domain.ErrConflict, d.ID)
		}
		if err := s.checkCanGenerateLocked(dc.snap.product); err != nil {
			return nil, err
		}
		task, plan, err := dc.mainContextTask(&d)
		if err != nil {
			return nil, err
		}
		g := &generation{actorID: actorID, productID: productID, what: "Updating " + d.ID, draftID: d.ID, request: task.Request}
		g.save = func(ctx context.Context, res ai.Result) (domain.GeneratedDraft, error) {
			answer, warnings, err := task.Check(res.JSON)
			if err != nil {
				return domain.GeneratedDraft{}, err
			}
			cur, err := s.unchangedDraftLocked(ctx, d, "updated")
			if err != nil {
				return domain.GeneratedDraft{}, err
			}
			gen := generationInfo(res, task.Request.Task)
			next := cur.NextRevision(domain.Revision{Kind: domain.RevisionUpdate, At: s.now(), By: actorID,
				Sections: plan.rewritten(), Dropped: plan.Dropped, Entries: plan.RewrittenEntries(cur.Answer), Generation: &gen})
			dc.setMainContextContent(&next, task, answer, warnings, &gen)
			if err := s.store.SaveGeneratedDraft(ctx, next); err != nil {
				return domain.GeneratedDraft{}, ai.Internal("save the draft: " + err.Error())
			}
			s.recordSupplementary(ctx, productID, actorID, domain.ActivityDraftUpdated, d.ID,
				fmt.Sprintf("Updated %s to revision %d with %s: kept %s, rewrote %s.", d.ID, next.Revision, export.WrittenBy(gen),
					countText(len(plan.Keep), "section", "sections"), sectionNames(plan.rewritten())))
			return next, nil
		}
		return g, nil
	})
}

// openDraftLocked loads a draft the acting member may see and checks that
// it is open: ready, not superseded (main context only), at the revision
// the person saw (when they named one). Callers hold s.mu.
func (s *Service) openDraftLocked(ctx context.Context, actorID, productID, draftID string, revision int) (draftContext, domain.GeneratedDraft, error) {
	dc, err := s.loadDrafts(ctx, actorID, productID)
	if err != nil {
		return draftContext{}, domain.GeneratedDraft{}, err
	}
	d, err := dc.findFor(draftID, actorID)
	if err != nil {
		return draftContext{}, domain.GeneratedDraft{}, err
	}
	if err := checkOpen(dc, d); err != nil {
		return draftContext{}, domain.GeneratedDraft{}, err
	}
	if revision > 0 {
		if err := d.CheckRevision(revision); err != nil {
			return draftContext{}, domain.GeneratedDraft{}, err
		}
	}
	return dc, d, nil
}

// checkOpen says why a draft can't be changed: approved and rejected
// drafts never change, and a superseded main-context draft is closed.
func checkOpen(dc draftContext, d domain.GeneratedDraft) error {
	switch {
	case d.Status == domain.DraftApproved:
		return fmt.Errorf("%w: %s is approved and never changes", domain.ErrConflict, d.ID)
	case d.Status == domain.DraftRejected:
		return fmt.Errorf("%w: %s was rejected and never changes", domain.ErrConflict, d.ID)
	case d.Kind == domain.DraftMainContext && dc.history(d).Superseded(d):
		newest, _ := dc.history(d).Newest()
		return fmt.Errorf("%w: %s is superseded by %s", domain.ErrConflict, d.ID, newest.ID)
	}
	return nil
}

// unchangedDraftLocked rereads a draft before its next revision is saved:
// it must still be ready and at the revision the request was built from.
// Callers hold s.mu.
func (s *Service) unchangedDraftLocked(ctx context.Context, d domain.GeneratedDraft, verb string) (domain.GeneratedDraft, error) {
	cur, err := s.store.GeneratedDraft(ctx, d.ProductID, d.ID)
	if err != nil {
		return domain.GeneratedDraft{}, err
	}
	switch {
	case cur.Status == domain.DraftApproved:
		return domain.GeneratedDraft{}, fmt.Errorf("%w: %s was approved while it was being %s; nothing was saved", domain.ErrConflict, d.ID, verb)
	case cur.Status != domain.DraftReady || cur.Revision != d.Revision:
		return domain.GeneratedDraft{}, fmt.Errorf("%w: %s changed while it was being %s; nothing was saved", domain.ErrConflict, d.ID, verb)
	}
	return cur, nil
}

// FixDraft builds the next revision of a draft from a reviewer's
// selection: the AI rewrites the entries to fix, each after its note, and
// Contexta drops the entries to remove and copies every other entry
// exactly. Removals alone need no AI. The draft must be open, current and
// at the revision the reviewer saw; for role instructions, the role's
// approved context must also be unchanged, since the entries kept were
// written from it. The main context is fixed by the Product Manager or the
// Engineering Manager, role instructions by the role's team supervisor. A
// note that names a member of the product is refused: notes are sent to
// the AI provider. The approvals of earlier revisions no longer count.
func (s *Service) FixDraft(ctx context.Context, actorID, productID, draftID string, in FixInput) (DraftView, error) {
	var view *DraftView
	v, err := s.runGeneration(ctx, func() (*generation, error) {
		if in.Revision <= 0 {
			return nil, &domain.ValidationError{Fields: []domain.FieldError{{Field: "revision", Message: "is required: the revision you reviewed"}}}
		}
		dc, d, err := s.openDraftLocked(ctx, actorID, productID, draftID, in.Revision)
		if err != nil {
			return nil, err
		}
		if err := dc.checkCanFix(d, actorID); err != nil {
			return nil, err
		}
		changes := make([]domain.EntryChange, len(in.Entries))
		for i, e := range in.Entries {
			changes[i] = domain.EntryChange{Ref: e.Ref, Action: e.Action, Note: e.Note}
		}
		changes, err = d.Answer.CheckEntryChanges(changes)
		if err != nil {
			return nil, err
		}
		if err := dc.checkNotes(changes, s.AI()); err != nil {
			return nil, err
		}
		doc, err := dc.documentFor(d)
		if err != nil {
			return nil, err
		}
		if len(domain.Fixes(changes)) == 0 {
			// Removals only: no AI. The revision is built and saved now,
			// unless a generation that could revise the draft is running.
			if s.generating[productID] {
				return nil, fmt.Errorf("%w: a generation is running for %s; wait for it to finish", domain.ErrConflict, dc.snap.product.Name)
			}
			next, err := s.saveRemovalsLocked(ctx, dc, d, doc, changes, actorID)
			if err != nil {
				return nil, err
			}
			out, err := s.draftViewLocked(ctx, actorID, productID, next.ID)
			if err != nil {
				return nil, err
			}
			view = &out
			return nil, errNoGeneration
		}
		if err := s.checkCanGenerateLocked(dc.snap.product); err != nil {
			return nil, err
		}
		task, err := doc.fixTask(d, changes)
		if err != nil {
			return nil, err
		}
		g := &generation{actorID: actorID, productID: productID, what: "Fixing " + d.ID, draftID: d.ID, role: d.Role, request: task.Request}
		g.save = func(ctx context.Context, res ai.Result) (domain.GeneratedDraft, error) {
			answer, warnings, err := task.Check(res.JSON)
			if err != nil {
				return domain.GeneratedDraft{}, err
			}
			cur, err := s.unchangedDraftLocked(ctx, d, "fixed")
			if err != nil {
				return domain.GeneratedDraft{}, err
			}
			gen := generationInfo(res, task.Request.Task)
			next := cur.NextRevision(domain.Revision{Kind: domain.RevisionFix, At: s.now(), By: actorID, Entries: cur.Answer.ChangedEntries(changes), Generation: &gen})
			doc.setContent(&next, answer, warnings, &gen)
			if err := s.store.SaveGeneratedDraft(ctx, next); err != nil {
				return domain.GeneratedDraft{}, ai.Internal("save the draft: " + err.Error())
			}
			s.recordFixed(ctx, next, changes, actorID)
			return next, nil
		}
		return g, nil
	})
	if errors.Is(err, errNoGeneration) {
		return *view, nil
	}
	return v, err
}

// errNoGeneration ends a request that was completed without AI while the
// lock was held, such as a fix that only removes entries.
var errNoGeneration = errors.New("completed without a generation")

// checkCanFix says why the person can't fix the draft: who may (403), and
// whether it is current (409).
func (dc draftContext) checkCanFix(d domain.GeneratedDraft, actorID string) error {
	p := dc.snap.product
	if d.Kind == domain.DraftMainContext {
		if _, ok := domain.MainContextApprover(p, actorID); !ok {
			return fmt.Errorf("%w: only the Product Manager and the %s fix the main context", domain.ErrForbidden, p.SupervisorTitle)
		}
		if f := dc.freshness(d); !f.Current {
			return fmt.Errorf("%w: %s is outdated (%s); update it first", domain.ErrConflict, d.ID, strings.Join(f.Reasons, "; "))
		}
		return nil
	}
	if err := dc.checkRoleSupervisor(d.Role, actorID, "fixes"); err != nil {
		return err
	}
	if f := dc.freshness(d); !f.Current {
		return fmt.Errorf("%w: %s is outdated (%s); generate instructions for the active main context instead", domain.ErrConflict, d.ID, strings.Join(f.Reasons, "; "))
	}
	return nil
}

// checkRoleSupervisor refuses (403) anyone but the role's team supervisor,
// who fixes and approves the role's instructions.
func (dc draftContext) checkRoleSupervisor(roleID, actorID, verb string) error {
	p := dc.snap.product
	as, ok := domain.RoleApprover(p, roleID)
	if ok && domain.ApproverPerson(p, as) == actorID {
		return nil
	}
	name := roleName(p, roleID)
	if !ok {
		return fmt.Errorf("%w: the %s role has no team, so nobody %s its instructions; a lead picks its team on Team & Roles", domain.ErrForbidden, name, verb)
	}
	return fmt.Errorf("%w: only the %s %s the %s role's instructions", domain.ErrForbidden, approverTitle(p, as), verb, name)
}

func roleName(p domain.Product, roleID string) string {
	if r, ok := p.Role(roleID); ok {
		return r.Name
	}
	return roleID
}

// checkNotes refuses a note on an entry to fix that names a member of the
// product: notes are sent to the AI provider. Notes on removals are never
// sent.
func (dc draftContext) checkNotes(changes []domain.EntryChange, st AIStatus) error {
	var members []domain.Person
	for _, m := range dc.snap.product.Team {
		if p, ok := dc.snap.people[m.PersonID]; ok {
			members = append(members, p)
		}
	}
	var errs domain.ValidationError
	for i, c := range changes {
		if c.Action != domain.EntryFix {
			continue
		}
		if p, ok := domain.MentionedPerson(c.Note, members); ok {
			errs.Addf(fmt.Sprintf("entries[%d].note", i), "names %s, a member of %s; notes are sent to %s, so leave names and emails out",
				p.Name, dc.snap.product.Name, providerName(st))
		}
	}
	return errs.OrNil()
}

func providerName(st AIStatus) string {
	if !st.Enabled {
		return "the AI provider"
	}
	if st.Model != "" {
		return st.Provider + " " + st.Model
	}
	return st.Provider
}

// documentInputs is a draft's document kind with its inputs now: what
// checks a revision built without AI, builds a fix request and renders a
// revision.
type documentInputs struct {
	dc    draftContext
	draft domain.GeneratedDraft
	main  *ai.MainContextTask // the main context
	role  *ai.RoleTask        // role instructions
	scope domain.RoleScope
	built domain.GeneratedDraft // the main context role instructions are built from
}

// documentFor returns the draft's inputs now. Role instructions must have
// the inputs they were written from: fixing keeps their other entries as
// they are, so a role whose approved context changed since can't be fixed.
func (dc draftContext) documentFor(d domain.GeneratedDraft) (documentInputs, error) {
	doc := documentInputs{dc: dc, draft: d}
	if d.Kind == domain.DraftMainContext {
		task, ok, err := ai.NewMainContextTask(dc.snap.main, dc.mc)
		if err != nil {
			return doc, err
		}
		if !ok {
			return doc, fmt.Errorf("%w: %s has no approved context to write about", domain.ErrConflict, dc.snap.product.Name)
		}
		doc.main = task
		return doc, nil
	}
	active, ok := dc.activeMainContext()
	sc, known := dc.scope(d.Role)
	if !ok || !known {
		return doc, fmt.Errorf("%w: %s can't be fixed: its role or main context is gone", domain.ErrConflict, d.ID)
	}
	task, ok, err := ai.NewRoleTask(dc.snap.main, sc, active)
	if err != nil {
		return doc, err
	}
	if !ok {
		return doc, fmt.Errorf("%w: the %s role has no approved context anymore", domain.ErrConflict, sc.Role.Name)
	}
	if changes := roleInputChanges(d, task); len(changes) > 0 {
		return doc, fmt.Errorf("%w: the approved context %s was written from changed since (%s); fixing keeps the other entries as they are, so it needs the same context. "+
			"Approve a new main context, then generate the %s role's instructions again", domain.ErrConflict, d.ID, strings.Join(changes, "; "), sc.Role.Name)
	}
	doc.role, doc.scope, doc.built = task, sc, active
	return doc, nil
}

// roleInputChanges lists how a role's inputs now differ from those role
// instructions were written from: their items and the main-context
// sections used.
func roleInputChanges(d domain.GeneratedDraft, task *ai.RoleTask) []string {
	out := domain.SourceChanges(d.Sources, task.Sources, func(string) string { return "removed" })
	was := map[domain.SectionID]string{}
	for _, h := range d.Inputs.MainContextSections {
		was[h.ID] = h.Hash
	}
	same := len(d.Inputs.MainContextSections) == len(task.Hashes)
	for _, h := range task.Hashes {
		same = same && was[h.ID] == h.Hash
	}
	if !same {
		out = append(out, "the main-context sections used changed")
	}
	return out
}

// checkDocument checks a revision Contexta built without AI.
func (doc documentInputs) checkDocument(a domain.DraftAnswer) ([]domain.DraftWarning, []string) {
	if doc.main != nil {
		return doc.main.CheckDocument(a)
	}
	return doc.role.CheckDocument(a)
}

// fixTask builds the request that fixes the selected entries.
func (doc documentInputs) fixTask(d domain.GeneratedDraft, changes []domain.EntryChange) (*ai.FixTask, error) {
	var task *ai.FixTask
	var ok bool
	var err error
	if doc.main != nil {
		task, ok, err = ai.NewMainContextFixTask(doc.dc.snap.main, doc.dc.mc, d.Answer, changes)
	} else {
		task, ok, err = ai.NewRoleFixTask(doc.dc.snap.main, doc.scope, doc.built, d.Answer, changes)
	}
	if err == nil && !ok {
		err = fmt.Errorf("%w: there is no approved context to write about", domain.ErrConflict)
	}
	return task, err
}

// setContent fills a revision's content from its answer; gen is nil when
// no AI ran.
func (doc documentInputs) setContent(d *domain.GeneratedDraft, answer domain.DraftAnswer, warnings []domain.DraftWarning, gen *domain.GenerationInfo) {
	if doc.main != nil {
		doc.dc.setMainContextContent(d, doc.main, answer, warnings, gen)
		return
	}
	doc.dc.setRoleContent(d, doc.scope, doc.built, doc.role, answer, warnings, gen)
}

// saveRemovalsLocked saves the revision that removes the selected entries,
// without AI, once the document without them passes the checks. Callers
// hold s.mu.
func (s *Service) saveRemovalsLocked(ctx context.Context, dc draftContext, d domain.GeneratedDraft, doc documentInputs, changes []domain.EntryChange, actorID string) (domain.GeneratedDraft, error) {
	answer := d.Answer.ApplyEntryChanges(changes, nil)
	warnings, failed := doc.checkDocument(answer)
	if len(failed) > 0 {
		return domain.GeneratedDraft{}, &domain.ValidationError{Fields: []domain.FieldError{{Field: "entries",
			Message: "removing these entries would leave the document incomplete (" + strings.Join(failed, " ") + "); fix one of them instead"}}}
	}
	next := d.NextRevision(domain.Revision{Kind: domain.RevisionFix, At: s.now(), By: actorID, Entries: d.Answer.ChangedEntries(changes)})
	doc.setContent(&next, answer, warnings, nil)
	if err := s.store.SaveGeneratedDraft(ctx, next); err != nil {
		return domain.GeneratedDraft{}, err
	}
	s.recordFixed(ctx, next, changes, actorID)
	return next, nil
}

// recordFixed records a fix revision. Callers hold s.mu.
func (s *Service) recordFixed(ctx context.Context, d domain.GeneratedDraft, changes []domain.EntryChange, actorID string) {
	fixed, removed := 0, 0
	for _, c := range changes {
		if c.Action == domain.EntryFix {
			fixed++
		} else {
			removed++
		}
	}
	var parts []string
	if fixed > 0 {
		parts = append(parts, "fixed "+countText(fixed, "entry", "entries"))
	}
	if removed > 0 {
		parts = append(parts, "removed "+countText(removed, "entry", "entries"))
	}
	if err := s.recordEvent(ctx, domain.ActivityEvent{ProductID: d.ProductID, ActorID: actorID, Kind: domain.ActivityDraftFixed, DraftID: d.ID, Role: d.Role,
		Summary: fmt.Sprintf("Revision %d of %s: %s.", d.Revision, d.ID, strings.Join(parts, " and "))}); err != nil {
		s.log.Error("append event", "product", d.ProductID, "kind", domain.ActivityDraftFixed, "draft", d.ID, "error", err)
	}
}

func sectionNames(ids []domain.SectionID) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = draftSectionTitle(id)
	}
	return strings.Join(names, ", ")
}

func draftIDsOf(drafts []domain.GeneratedDraft) []string {
	ids := make([]string, len(drafts))
	for i, d := range drafts {
		ids[i] = d.ID
	}
	return ids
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
// every draft of the product and each role's scope.
type draftContext struct {
	snap      snapshot
	mc        domain.MainContext
	drafts    []domain.GeneratedDraft
	scopes    []domain.RoleScope // one per product role, in the product's order
	aiEnabled bool               // AI is on and the product isn't local-only
	ai        AIStatus
	running   bool // a generation is running for the product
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
	dc := draftContext{snap: snap, mc: mc, drafts: drafts, aiEnabled: s.ai != nil && !snap.product.LocalOnly, ai: s.AI(), running: s.generating[snap.product.ID]}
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
	who := "its members"
	switch p.RoleTeam(roleID) {
	case domain.TeamProduct:
		who += " and the Product Manager"
	case domain.TeamTech:
		who += " and the " + p.SupervisorTitle
	}
	return fmt.Errorf("%w: the %s role's instructions are shown only to %s", domain.ErrForbidden, roleName(p, roleID), who)
}

func (dc draftContext) history(d domain.GeneratedDraft) domain.DocumentHistory {
	return domain.History(dc.drafts, d.Kind, d.Role)
}

func (dc draftContext) mainHistory() domain.DocumentHistory {
	return domain.History(dc.drafts, domain.DraftMainContext, "")
}

// activeMainContext returns the active main-context version, if any.
func (dc draftContext) activeMainContext() (domain.GeneratedDraft, bool) {
	return dc.mainHistory().Active()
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
		return domain.RoleDraftLabel(d, dc.freshness(d))
	}
	return domain.MainContextLabel(dc.history(d), d, dc.freshness(d))
}

// approveCheck says how the person would approve the draft, or why they
// can't: a 403 when they may not approve it, a 409 when it isn't approvable
// or they already approved its current revision.
func (dc draftContext) approveCheck(d domain.GeneratedDraft, actorID string) (domain.ApproverRole, error) {
	p := dc.snap.product
	if d.Kind == domain.DraftRoleInstructions {
		if err := dc.checkRoleSupervisor(d.Role, actorID, "approves"); err != nil {
			return "", err
		}
		as, _ := domain.RoleApprover(p, d.Role)
		return as, domain.CheckRoleApprovable(d, dc.freshness(d))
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

// ApproveDraft records the acting person's approval of a draft's current
// revision, which must be the one they saw when they name it. A
// main-context draft becomes the active version with the Product Manager's
// and the Engineering Manager's approvals of the same revision; role
// instructions are approved by the role's team supervisor alone.
// Everything is checked under the lock and written as one file; nothing is
// approved or generated automatically.
func (s *Service) ApproveDraft(ctx context.Context, actorID, productID, draftID string, in RevisionInput) (DraftView, error) {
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
	if in.Revision > 0 {
		if err := d.CheckRevision(in.Revision); err != nil {
			return DraftView{}, err
		}
	}
	required := domain.RequiredApprovers(dc.snap.product, d)
	next, completed, err := d.Approve(actorID, as, s.now(), required)
	if err != nil {
		return DraftView{}, err
	}
	if err := s.store.SaveGeneratedDraft(ctx, next); err != nil {
		return DraftView{}, err
	}
	p := dc.snap.product
	s.recordSupplementaryEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: actorID, Kind: domain.ActivityDraftApproved, DraftID: d.ID, Role: d.Role,
		Summary: fmt.Sprintf("Approved revision %d of %s as %s (%d of %d).", d.Revision, d.ID, approverTitle(p, as), len(next.CurrentApprovals()), len(required))})
	if completed {
		summary := fmt.Sprintf("%s is now the active main context.", d.ID)
		if d.Kind == domain.DraftRoleInstructions {
			summary = fmt.Sprintf("%s is now the approved %s instructions, built from %s.", d.ID, roleName(p, d.Role), d.BuiltFrom())
		}
		s.recordSupplementaryEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: actorID, Kind: domain.ActivityDocumentApproved, DraftID: d.ID, Role: d.Role, Summary: summary})
	}
	return s.draftViewLocked(ctx, actorID, productID, d.ID)
}

// recordSupplementaryEvent appends an event after the draft write it
// describes, logging a failure (see recordSupplementary). Callers hold s.mu.
func (s *Service) recordSupplementaryEvent(ctx context.Context, e domain.ActivityEvent) {
	if err := s.recordEvent(ctx, e); err != nil {
		s.log.Error("append event", "product", e.ProductID, "kind", e.Kind, "draft", e.DraftID, "error", err)
	}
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
	attachDocument(&view, dc, actorID)
	return view, nil
}

// attachDocument adds the AI-written main context's active version, its
// open draft and whether the acting person can generate a new one.
func attachDocument(view *MainContextView, dc draftContext, actorID string) {
	h := dc.mainHistory()
	if a, ok := h.Active(); ok {
		view.Active = dc.activeView(a)
	}
	if d, ok := h.OpenDraft(); ok {
		view.OpenDraft = dc.openDraftView(d, actorID)
	}
	view.Generate = dc.generateStatus(actorID)
}

func (dc draftContext) generateStatus(actorID string) *GenerateStatusView {
	st := dc.ai
	g := &GenerateStatusView{Enabled: st.Enabled, Provider: st.Provider, Model: st.Model, Running: dc.running}
	p := dc.snap.product
	switch {
	case !st.Enabled:
		g.Reason = "AI generation is off (see the README)."
	case p.LocalOnly:
		g.Reason = localOnlyReason
	case !p.IsLead(actorID):
		g.Reason = fmt.Sprintf("Only the Product Manager or the %s can generate the main context.", p.SupervisorTitle)
	case dc.running:
		g.Reason = "A generation is already running."
	case len(ai.WrittenSections(dc.mc)) == 0:
		g.Reason = "No approved context yet."
	default:
		if err := dc.checkCanGenerateMainContext(); err != nil {
			g.Reason = userText(err)
			return g
		}
		task, plan, err := dc.mainContextTask(nil)
		if err != nil {
			g.Reason = userText(err)
			return g
		}
		g.Allowed = true
		g.Items = len(task.Sources)
		g.Request = requestSizeView(dc.snap.main, task.Size())
		if active, ok := dc.activeMainContext(); ok {
			g.BasedOn = active.ID
			g.Keep = sectionRefs(plan.Keep)
			g.Rewrite = sectionRefs(plan.rewritten())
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
	return string(as)
}
