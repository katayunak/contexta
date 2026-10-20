package app

import (
	"context"
	"fmt"
	"time"

	"contexta/internal/ai"
	"contexta/internal/domain"
	"contexta/internal/export"
)

// RoleInstructionsView is every role's instructions for the Role
// instructions page: each role's label (section 3 of the proposal), the
// active main context they follow and its freshness, the latest batch's
// progress, and whether the acting person may retry failed roles.
type RoleInstructionsView struct {
	ProductID   string                `json:"productId"`
	MainContext *ActiveMainContextRef `json:"mainContext"` // the active main context; nil while none is approved
	AI          AIStatus              `json:"ai"`
	Running     bool                  `json:"running"`
	Batch       *RoleBatchView        `json:"batch"` // the latest batch, when it belongs to the active main context
	Retry       RetryStatusView       `json:"retry"`
	Roles       []RoleInstructionsRow `json:"roles"`
	Note        string                `json:"note,omitempty"` // the review note for the active main context
	Identity    string                `json:"identity"`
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

// RoleBatchView is the progress of the latest batch: "Generating role
// instructions: 3 of 9".
type RoleBatchView struct {
	MainContextDraft string    `json:"mainContextDraft"`
	StartedAt        time.Time `json:"startedAt"`
	StartedBy        ActorRef  `json:"startedBy"`
	Total            int       `json:"total"`
	Generated        int       `json:"generated"`
	Failed           int       `json:"failed"`
	Pending          int       `json:"pending"`
}

// RetryStatusView says whether the acting person can retry failed or
// missing roles now, how many, and if not, why.
type RetryStatusView struct {
	Allowed bool   `json:"allowed"`
	Roles   int    `json:"roles,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// RoleInstructionsRow is one role.
type RoleInstructionsRow struct {
	Role       string            `json:"role"`
	Name       string            `json:"name"`
	Custom     bool              `json:"custom"`
	Status     domain.RoleStatus `json:"status"`
	HasContext bool              `json:"hasContext"`
	// Draft is the current instructions' RID; Latest the newest RID,
	// whatever main context it was built from, and BuiltFrom that main
	// context.
	Draft        string         `json:"draft,omitempty"`
	Latest       string         `json:"latest,omitempty"`
	BuiltFrom    string         `json:"builtFrom,omitempty"`
	Freshness    *FreshnessView `json:"freshness,omitempty"` // the latest instructions'
	Failure      *FailureView   `json:"failure,omitempty"`
	ContextItems int            `json:"contextItems"`
	Reading      int            `json:"reading"` // items the role reads from other roles
	Dependencies int            `json:"dependencies"`
	File         string         `json:"file"` // the export's file name
	// Request is the size of the request for this role from the active
	// main context, for the data notice; set while AI is on and the role
	// has context.
	Request *RequestSizeView `json:"request,omitempty"`
}

// FailureView is why a role's generation failed, safe for clients.
type FailureView struct {
	Kind    string `json:"kind"`
	Message string `json:"message"`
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
	active, hasActive := dc.activeMainContext()
	if hasActive {
		out.MainContext = &ActiveMainContextRef{Draft: active.ID, ApprovedAt: *active.ApprovedAt, Freshness: freshnessView(dc.freshness(active))}
		out.Note = ReviewNote(active.ID)
		if b := dc.batch; b != nil && b.MainContextDraft == active.ID {
			bv := &RoleBatchView{MainContextDraft: b.MainContextDraft, StartedAt: b.StartedAt, StartedBy: views{dc.snap}.person(b.StartedBy)}
			for _, e := range b.Roles {
				if !p.CanSeeRoleInstructions(actorID, e.Role) {
					continue
				}
				bv.Total++
				switch e.Status {
				case domain.RoleBatchGenerated:
					bv.Generated++
				case domain.RoleBatchFailed:
					bv.Failed++
				case domain.RoleBatchPending:
					bv.Pending++
				}
			}
			out.Batch = bv
		}
	}
	out.Retry = dc.retryStatus(actorID)
	for _, sc := range dc.scopes {
		if !p.CanSeeRoleInstructions(actorID, sc.Role.ID) {
			continue
		}
		st := dc.roleState(sc)
		row := RoleInstructionsRow{
			Role: sc.Role.ID, Name: sc.Role.Name, Custom: sc.Role.Custom, Status: st.Status, HasContext: len(sc.Context) > 0,
			ContextItems: len(sc.Context), Reading: len(sc.Reading), Dependencies: len(sc.Dependencies), File: export.RoleFileName(p.ID, sc.Role.ID),
		}
		if hasActive && dc.aiEnabled {
			task, ok, err := ai.NewRoleTask(dc.snap.main, sc, active)
			if err != nil {
				return RoleInstructionsView{}, err
			}
			if ok {
				row.Request = requestSizeView(dc.snap.main, task.Size())
			}
		}
		if st.Current != nil {
			row.Draft = st.Current.ID
		}
		if l := st.Latest; l != nil {
			f := freshnessView(dc.freshness(*l))
			row.Latest, row.BuiltFrom, row.Freshness = l.ID, l.BuiltFrom(), &f
		}
		if st.Status == domain.RoleFailed {
			row.Failure = &FailureView{Kind: st.Failure, Message: ai.MessageFor(ai.Kind(st.Failure))}
		}
		out.Roles = append(out.Roles, row)
	}
	return out, nil
}

func (dc draftContext) retryStatus(actorID string) RetryStatusView {
	p := dc.snap.product
	if !dc.ai.Enabled {
		return RetryStatusView{Reason: "AI generation is off (see the README)."}
	}
	if p.LocalOnly {
		return RetryStatusView{Reason: localOnlyReason}
	}
	if !p.IsLead(actorID) {
		return RetryStatusView{Reason: fmt.Sprintf("Only the Product Manager or the %s can retry role instructions.", p.SupervisorTitle)}
	}
	_, roles, err := dc.retryable()
	if err != nil {
		return RetryStatusView{Reason: userText(err)}
	}
	return RetryStatusView{Allowed: true, Roles: len(roles)}
}

// fallbackReason says why a role gets the rules-engine view instead of
// AI-written role instructions.
func (dc draftContext) fallbackReason(sc domain.RoleScope, st domain.RoleState) string {
	active, hasActive := dc.activeMainContext()
	switch st.Status {
	case domain.RoleNoContext:
		return fmt.Sprintf("The %s role has no approved context yet, so no role instructions are generated for it.", sc.Role.Name)
	case domain.RoleGenerating:
		return fmt.Sprintf("Role instructions for %s are being generated from %s. Download again when they are ready.", sc.Role.Name, active.ID)
	case domain.RoleFailed:
		return fmt.Sprintf("Generating role instructions from %s failed (%s). The Product Manager or the %s can retry.", active.ID, st.Failure, dc.snap.product.SupervisorTitle)
	}
	if !hasActive {
		return fmt.Sprintf("No main context has been approved yet. Role instructions are generated when the Product Manager and the %s approve one.", dc.snap.product.SupervisorTitle)
	}
	reason := fmt.Sprintf("There are no role instructions for %s yet.", active.ID)
	if st.Latest != nil {
		reason = fmt.Sprintf("The latest role instructions, %s, were built from %s, but %s is now the active main context.", st.Latest.ID, st.Latest.BuiltFrom(), active.ID)
	}
	if dc.snap.product.LocalOnly {
		return reason + " " + localOnlyReason
	}
	if !dc.aiEnabled {
		return reason + " AI generation is off, so new ones are not generated."
	}
	return reason + fmt.Sprintf(" The Product Manager or the %s can retry.", dc.snap.product.SupervisorTitle)
}
