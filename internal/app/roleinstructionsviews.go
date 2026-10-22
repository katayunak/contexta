package app

import (
	"context"
	"fmt"
	"time"

	"contexta/internal/ai"
	"contexta/internal/domain"
	"contexta/internal/export"
)

// RoleInstructionsView is the instructions of the roles the acting person
// is shown, for the Role instructions page: each role's label (section 4
// of the proposal), what the person may do with it, and the active main
// context they follow, with its freshness.
type RoleInstructionsView struct {
	ProductID   string                `json:"productId"`
	MainContext *ActiveMainContextRef `json:"mainContext"` // the active main context; nil while none is approved
	AI          AIStatus              `json:"ai"`
	Running     bool                  `json:"running"` // a run is running for the product
	// Run is the product's running or latest role-instructions run, unless
	// it is done, when the person is shown its role.
	Run      *RunView              `json:"run,omitempty"`
	Roles    []RoleInstructionsRow `json:"roles"`
	Identity string                `json:"identity"`
	// Visibility says that the roles listed are only those the acting
	// person is shown, which isn't access control without sign-in.
	Visibility string `json:"visibility"`
}

// VisibilityNote is shown with role instructions: each role's are shown to
// its members and its team's supervisor.
const VisibilityNote = "Each role's instructions are shown to its members and its team's supervisor: the Product Manager for the product team, the Engineering Manager for the tech team. " +
	"Without sign-in, anyone can act as anyone, so this only decides what each person is shown."

// ActiveMainContextRef is the active main context with its own freshness,
// shown next to every role.
type ActiveMainContextRef struct {
	Draft      string        `json:"draft"`
	ApprovedAt time.Time     `json:"approvedAt"`
	Freshness  FreshnessView `json:"freshness"`
}

// RoleInstructionsRow is one role.
type RoleInstructionsRow struct {
	Role       string            `json:"role"`
	Name       string            `json:"name"`
	Custom     bool              `json:"custom"`
	Team       domain.Team       `json:"team"`
	Status     domain.RoleStatus `json:"status"`
	HasContext bool              `json:"hasContext"`
	// Draft is the role's draft for the active main context, waiting for
	// approval or approved, at Revision; Approved the newest approved
	// instructions, whatever main context they were built from (BuiltFrom).
	Draft     string `json:"draft,omitempty"`
	Revision  int    `json:"revision,omitempty"`
	Approved  string `json:"approved,omitempty"`
	BuiltFrom string `json:"builtFrom,omitempty"`
	// Approver is who approves the role's instructions: its team's
	// supervisor, e.g. "Engineering Manager".
	Approver   string `json:"approver,omitempty"`
	CanApprove bool   `json:"canApprove"`
	// Notice is shown with Generate when the active main context has no
	// draft for the role, e.g. "MCD-004 was approved on 2026-10-20".
	Notice   string              `json:"notice,omitempty"`
	Generate *GenerateStatusView `json:"generate"`
	// Note says what the exported instructions are, or why the role gets
	// the rules-engine view.
	Note         string `json:"note"`
	ContextItems int    `json:"contextItems"`
	Reading      int    `json:"reading"` // items the role reads from other roles
	Dependencies int    `json:"dependencies"`
	File         string `json:"file"` // the export's file name
}

// RoleInstructions lists the instructions of the roles the acting product
// member is shown (Product.CanSeeRoleInstructions).
func (s *Service) RoleInstructions(ctx context.Context, actorID, productID string) (RoleInstructionsView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dc, err := s.loadDrafts(ctx, actorID, productID)
	if err != nil {
		return RoleInstructionsView{}, err
	}
	p := dc.snap.product
	out := RoleInstructionsView{ProductID: p.ID, AI: dc.ai, Running: dc.running, Roles: []RoleInstructionsRow{}, Identity: export.IdentitySimulated, Visibility: VisibilityNote}
	out.Run = dc.documentRun(func(r domain.AIRun) bool {
		return r.Document == domain.DraftRoleInstructions && p.CanSeeRoleInstructions(actorID, r.Role)
	}, actorID)
	if active, ok := dc.activeMainContext(); ok {
		out.MainContext = &ActiveMainContextRef{Draft: active.ID, ApprovedAt: *active.ApprovedAt, Freshness: freshnessView(dc.freshness(active))}
	}
	for _, sc := range dc.scopes {
		if !p.CanSeeRoleInstructions(actorID, sc.Role.ID) {
			continue
		}
		st := dc.roleState(sc)
		row := RoleInstructionsRow{
			Role: sc.Role.ID, Name: sc.Role.Name, Custom: sc.Role.Custom, Team: p.RoleTeam(sc.Role.ID), Status: st.Status, HasContext: len(sc.Context) > 0,
			ContextItems: len(sc.Context), Reading: len(sc.Reading), Dependencies: len(sc.Dependencies), File: export.RoleFileName(p.ID, sc.Role.ID),
		}
		if as, ok := domain.RoleApprover(p, sc.Role.ID); ok {
			row.Approver = approverTitle(p, as)
		}
		if d := st.Draft; d != nil {
			row.Draft, row.Revision = d.ID, d.Revision
			_, cannot := dc.approveCheck(*d, actorID)
			row.CanApprove = cannot == nil
		}
		if a := st.Approved; a != nil {
			row.Approved, row.BuiltFrom = a.ID, a.BuiltFrom()
		}
		// The notice comes with Generate: a new main context, or one newer
		// than the approved instructions. With AI off and nothing approved
		// the role is None (the rules-engine view), without a notice.
		if active, ok := dc.activeMainContext(); ok && (st.Status == domain.RoleNewMainContext || st.Status == domain.RoleApprovedOutdated) {
			row.Notice = fmt.Sprintf("%s was approved on %s. Generate the %s instructions for it.", active.ID, active.ApprovedAt.Format("2006-01-02"), sc.Role.Name)
		}
		row.Generate = dc.roleGenerateStatus(sc, actorID)
		if cur, ok := st.Current(); ok {
			row.Note = RoleNote(p, cur, dc.snap.people)
		} else {
			row.Note = dc.fallbackReason(sc, st)
		}
		out.Roles = append(out.Roles, row)
	}
	return out, nil
}

// roleGenerateStatus says whether the acting person can generate the
// role's instructions now, and if not, why; with the size of the request
// for the data notice when they can.
func (dc draftContext) roleGenerateStatus(sc domain.RoleScope, actorID string) *GenerateStatusView {
	st := dc.ai
	g := &GenerateStatusView{Enabled: st.Enabled, Provider: st.Provider, Model: st.Model, Running: dc.running}
	p := dc.snap.product
	var err error
	if !p.CanSeeRoleInstructions(actorID, sc.Role.ID) {
		err = dc.checkRoleVisible(sc.Role.ID, actorID)
	} else if err = dc.aiCheck(); err == nil {
		var active domain.GeneratedDraft
		if active, err = dc.checkCanGenerateRole(sc.Role); err == nil {
			if task, ok, terr := ai.NewRoleTask(dc.snap.main, sc, active); terr == nil && ok {
				g.Allowed = true
				g.Items = len(sc.Context) + len(sc.Reading) + len(sc.Dependencies)
				g.Request = requestSizeView(dc.snap.main, task.Size())
				g.BasedOn = active.ID
				return g
			}
		}
	}
	if err != nil {
		g.Reason = aiReasonText(err)
	}
	return g
}

// fallbackReason says why a role gets the rules-engine view instead of
// approved, current role instructions.
func (dc draftContext) fallbackReason(sc domain.RoleScope, st domain.RoleState) string {
	p := dc.snap.product
	active, hasActive := dc.activeMainContext()
	approver := "role's team supervisor"
	if as, ok := domain.RoleApprover(p, sc.Role.ID); ok {
		approver = approverTitle(p, as)
	}
	switch {
	case st.Status == domain.RoleNoContext:
		return fmt.Sprintf("The %s role has no approved context yet, so it has no role instructions.", sc.Role.Name)
	case !hasActive:
		return fmt.Sprintf("No main context has been approved yet. Role instructions are generated from the main context the Product Manager and the %s approve.", p.SupervisorTitle)
	case st.Status == domain.RoleWaitingForApproval:
		return fmt.Sprintf("%s (revision %d) waits for the %s's approval.", st.Draft.ID, st.Draft.Revision, approver)
	}
	reason := fmt.Sprintf("There are no role instructions for %s yet.", active.ID)
	if st.Approved != nil {
		reason = fmt.Sprintf("The approved role instructions, %s, were built from %s, but %s is now the active main context.", st.Approved.ID, st.Approved.BuiltFrom(), active.ID)
	}
	switch {
	case p.LocalOnly:
		return reason + " " + localOnlyReason
	case !dc.ai.Enabled:
		return reason + " AI generation is off, so none can be generated."
	case p.RoleTeam(sc.Role.ID) == domain.TeamNone:
		return reason + " The role has no team yet; a lead picks one on Team & Roles."
	}
	return reason + fmt.Sprintf(" The role's members or the %s can generate them, and the %s approves them.", approver, approver)
}
