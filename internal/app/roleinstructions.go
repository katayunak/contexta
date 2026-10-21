package app

import (
	"context"
	"fmt"

	"contexta/internal/ai"
	"contexta/internal/domain"
	"contexta/internal/export"
)

// Role instructions are generated when one of the role's members or its
// team's supervisor asks, for the active main context: one draft per role
// per main context, generated in a run like the main context (airun.go).
// The team's supervisor fixes and approves the draft. Nothing is generated
// automatically. See docs/05-one-draft-teams-role-scope.md, sections 4 and
// 13.

// scope returns the role's scope.
func (dc draftContext) scope(roleID string) (domain.RoleScope, bool) {
	for _, sc := range dc.scopes {
		if sc.Role.ID == roleID {
			return sc, true
		}
	}
	return domain.RoleScope{}, false
}

// roleState decides one role's status (section 4 of the proposal).
func (dc draftContext) roleState(sc domain.RoleScope) domain.RoleState {
	in := domain.RoleStateInput{
		HasContext: len(sc.Context) > 0,
		History:    domain.History(dc.drafts, domain.DraftRoleInstructions, sc.Role.ID),
		AIEnabled:  dc.aiEnabled,
	}
	if a, ok := dc.activeMainContext(); ok {
		in.Active = &a
	}
	return domain.RoleInstructionsState(in)
}

// GenerateRoleInstructions asks the AI provider for one role's
// instructions, built from the active main context and the role's scope.
// One of the role's members or its team's supervisor asks; the role needs a
// team and approved context, and at most one draft exists per role per
// active main context (fix it instead). The draft waits for the team
// supervisor's approval. The provider is called in a run. Any failure
// saves nothing.
func (s *Service) GenerateRoleInstructions(ctx context.Context, actorID, productID, roleID string) (RunView, error) {
	return s.startRun(ctx, func() (*generation, error) {
		dc, err := s.loadDrafts(ctx, actorID, productID)
		if err != nil {
			return nil, err
		}
		p := dc.snap.product
		role, ok := p.Role(roleID)
		if !ok {
			return nil, fmt.Errorf("role %q of %s: %w", roleID, p.Name, domain.ErrNotFound)
		}
		if err := dc.checkRoleVisible(role.ID, actorID); err != nil {
			return nil, err
		}
		if err := s.checkCanGenerateLocked(dc.snap); err != nil {
			return nil, err
		}
		active, err := dc.checkCanGenerateRole(role)
		if err != nil {
			return nil, err
		}
		sc, _ := dc.scope(role.ID)
		task, ok, err := ai.NewRoleTask(dc.snap.main, sc, active)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("%w: the %s role has no approved context yet, so there is nothing to write", domain.ErrConflict, role.Name)
		}
		g := &generation{actorID: actorID, productID: productID, document: domain.DraftRoleInstructions, action: domain.RunGenerate,
			role: role.ID, request: task.Request, what: fmt.Sprintf("Generating %s instructions from %s", role.Name, active.ID)}
		g.save = func(ctx context.Context, res ai.Result) (domain.GeneratedDraft, error) {
			answer, warnings, err := task.Check(res.JSON)
			if err != nil {
				return domain.GeneratedDraft{}, err
			}
			drafts, err := s.store.GeneratedDrafts(ctx, productID)
			if err != nil {
				return domain.GeneratedDraft{}, err
			}
			if now, ok := domain.History(drafts, domain.DraftMainContext, "").Active(); !ok || now.ID != active.ID {
				return domain.GeneratedDraft{}, fmt.Errorf("%w: another main context became active while the %s instructions were generated from %s; nothing was saved", domain.ErrConflict, role.Name, active.ID)
			}
			if d, ok := domain.History(drafts, domain.DraftRoleInstructions, role.ID).BuiltFrom(active.ID); ok {
				return domain.GeneratedDraft{}, fmt.Errorf("%w: %s was created meanwhile; nothing was saved", domain.ErrConflict, d.ID)
			}
			gen := generationInfo(res, task.Request.Task)
			d := domain.GeneratedDraft{
				ID:        domain.NextID(domain.DraftRoleInstructions.Prefix(), draftIDsOf(drafts)),
				ProductID: productID,
				Kind:      domain.DraftRoleInstructions,
				Role:      role.ID,
				Status:    domain.DraftReady,
				CreatedAt: s.now(),
				CreatedBy: actorID,
				Revision:  1,
				Revisions: []domain.Revision{{Revision: 1, Kind: domain.RevisionGenerated, At: s.now(), By: actorID, Generation: &gen}},
			}
			dc.setRoleContent(&d, sc, active, task, answer, warnings, &gen)
			if err := s.store.SaveGeneratedDraft(ctx, d); err != nil {
				return domain.GeneratedDraft{}, ai.Internal("save the role instructions: " + err.Error())
			}
			s.recordSupplementaryEvent(ctx, domain.ActivityEvent{ProductID: productID, ActorID: actorID, Kind: domain.ActivityRoleInstructionsGenerated,
				DraftID: d.ID, Role: role.ID, Summary: fmt.Sprintf("Generated %s instructions %s from %s with %s.", role.Name, d.ID, active.ID, export.WrittenBy(gen))})
			return d, nil
		}
		return g, nil
	})
}

// checkCanGenerateRole says why a role's instructions can't be generated
// now, or returns the active main context they would be built from: the
// role needs a team, approved context and an active main context, and has
// no draft for it yet.
func (dc draftContext) checkCanGenerateRole(role domain.RoleDef) (domain.GeneratedDraft, error) {
	p := dc.snap.product
	if p.RoleTeam(role.ID) == domain.TeamNone {
		return domain.GeneratedDraft{}, fmt.Errorf("%w: the %s role has no team yet; a lead picks one on Team & Roles before its instructions can be generated", domain.ErrConflict, role.Name)
	}
	active, ok := dc.activeMainContext()
	if !ok {
		return domain.GeneratedDraft{}, fmt.Errorf("%w: no main context is active yet; role instructions are built from the main context the Product Manager and the %s approve",
			domain.ErrConflict, p.SupervisorTitle)
	}
	if d, ok := domain.History(dc.drafts, domain.DraftRoleInstructions, role.ID).BuiltFrom(active.ID); ok {
		return domain.GeneratedDraft{}, fmt.Errorf("%w: %s already holds the %s instructions for %s; fix it instead of generating new ones", domain.ErrConflict, d.ID, role.Name, active.ID)
	}
	if sc, ok := dc.scope(role.ID); !ok || len(sc.Context) == 0 {
		return domain.GeneratedDraft{}, fmt.Errorf("%w: the %s role has no approved context yet, so there is nothing to write", domain.ErrConflict, role.Name)
	}
	return active, nil
}

// setRoleContent fills a role-instructions draft's content from the task
// it was written for and its checked answer: the main context and scope it
// was built from, its sources with their scope, findings and the Markdown,
// whose rules-engine part is recomputed. gen is nil when no AI ran.
func (dc draftContext) setRoleContent(d *domain.GeneratedDraft, sc domain.RoleScope, mc domain.GeneratedDraft, task *ai.RoleTask, answer domain.DraftAnswer, warnings []domain.DraftWarning, gen *domain.GenerationInfo) {
	if gen != nil {
		d.Generation = *gen
	}
	d.Inputs = domain.DraftInputs{
		MainContext: &domain.MainContextRef{
			Draft: mc.ID, ContentHash: mc.ContentHash, SourceFingerprint: mc.Inputs.SourceFingerprint, PromptVersion: mc.Generation.PromptVersion,
		},
		MainContextSections:   task.Hashes,
		RoleFingerprint:       sc.RoleFingerprint,
		ReadingFingerprint:    sc.ReadingFingerprint,
		DependencyFingerprint: sc.DependencyFingerprint,
	}
	d.Sources = task.Sources
	d.Findings = domain.DraftFindings{
		Conflicts: sc.Findings.Conflicts, Gaps: sc.Findings.Gaps, Assumptions: sc.Findings.Assumptions,
		OpenQuestions: sc.Findings.OpenQuestions, StaleLinks: sc.Findings.StaleLinks,
	}
	d.Answer = answer
	d.Warnings = warnings
	approver := ""
	if as, ok := domain.RoleApprover(dc.snap.product, sc.Role.ID); ok {
		approver = approverTitle(dc.snap.product, as)
	}
	d.Markdown = export.RoleInstructionsDraft(export.RoleInstructionsDraftInput{
		Catalog: dc.snap.main, Scope: sc, MainContext: mc, Sections: task.Hashes, Sources: task.Sources,
		Answer: answer, Generation: d.Generation, People: dc.snap.people, Approver: approver, Revision: d.Revision,
	})
	d.ContentHash = domain.MarkdownHash(d.Markdown)
}
