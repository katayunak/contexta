package domain

import (
	"fmt"
	"strings"
)

// Role instructions are a short instruction file for a coding agent working
// for one role. They are derived from the active main context and the
// role's scope (see RoleScope), generated when a role's member or its
// team's supervisor asks, one draft per role per active main context, and
// approved by the team's supervisor. They are current exactly while the
// main context they were built from is the active one. See
// docs/05-one-draft-teams-role-scope.md, sections 4 and 5.

// The sections of role instructions that the AI writes. A role-instructions
// answer is a DraftAnswer without "In short" whose sections use these IDs.
const (
	RoleSectionScope            SectionID = "role_scope"
	RoleSectionRequirements     SectionID = "requirements"
	RoleSectionResponsibilities SectionID = "responsibilities"
	RoleSectionDependencies     SectionID = "dependencies"
	RoleSectionConstraints      SectionID = "constraints"
	RoleSectionTests            SectionID = "tests"
)

// RoleInstructionSections lists the AI-written sections in display order,
// with what each one holds.
var RoleInstructionSections = []struct {
	ID      SectionID
	Title   string
	Content string
}{
	{RoleSectionScope, "Role and scope", "What this agent works on in this product"},
	{RoleSectionRequirements, "Requirements and decisions", "Product requirements and decisions that bind this role"},
	{RoleSectionResponsibilities, "Responsibilities and boundaries", "What this role owns, and what it must not change"},
	{RoleSectionDependencies, "Dependencies and contracts", "Interfaces and contracts with other roles, and what this role provides or consumes"},
	{RoleSectionConstraints, "Constraints and conventions", "Technical constraints, conventions and tools"},
	{RoleSectionTests, "Tests and acceptance criteria", "What must be tested, and how it is accepted"},
}

// RoleInstructionSectionTitle returns the title of a role-instructions
// section.
func RoleInstructionSectionTitle(id SectionID) (string, bool) {
	for _, s := range RoleInstructionSections {
		if s.ID == id {
			return s.Title, true
		}
	}
	return "", false
}

// RelevantSections selects the sections of a main-context version that
// matter to a role (S): the sections its guide categories map to, plus every
// section with a paragraph citing an item in the role's context, what it
// reads or its dependencies, so each item sent as a summary comes with the
// approved paragraphs that cite it. "In short" and unrelated sections are
// left out. Sections keep the version's order and come with their section
// hashes.
func RelevantSections(sc RoleScope, mc GeneratedDraft) ([]AnswerSection, []SectionHash) {
	mapped := map[SectionID]bool{}
	for _, cat := range sc.Categories {
		mapped[cat.Info().Section] = true
	}
	used := map[string]bool{}
	for _, it := range sc.Context {
		used[it.ID] = true
	}
	for _, d := range sc.Summarized() {
		used[d.Item.ID] = true
	}
	hash := map[SectionID]string{}
	for _, h := range mc.Sections {
		hash[h.ID] = h.Hash
	}

	var sections []AnswerSection
	var hashes []SectionHash
	for _, s := range mc.Answer.Sections {
		if s.ID == SummarySection || !(mapped[s.ID] || citesAnyOf(s.Paragraphs, used)) {
			continue
		}
		sections = append(sections, s)
		hashes = append(hashes, SectionHash{ID: s.ID, Hash: hash[s.ID]})
	}
	return sections, hashes
}

func citesAnyOf(ps []Paragraph, ids map[string]bool) bool {
	for _, p := range ps {
		for _, id := range p.Sources {
			if ids[id] {
				return true
			}
		}
	}
	return false
}

// RoleInstructionsFreshness says whether role instructions are current:
// exactly when the main context they were built from is the active version.
// Merges, archiving or guide changes never outdate them on their own; they
// outdate the active main context instead.
func RoleInstructionsFreshness(d GeneratedDraft, active *GeneratedDraft) Freshness {
	built := ""
	if d.Inputs.MainContext != nil {
		built = d.Inputs.MainContext.Draft
	}
	switch {
	case active == nil:
		return Freshness{Reasons: []string{fmt.Sprintf("Built from %s; no main context is active", built)}}
	case active.ID == built:
		return Freshness{Current: true}
	}
	return Freshness{Reasons: []string{fmt.Sprintf("Built from %s; %s is now the active main context", built, active.ID)}}
}

// RoleDraftLabel labels a role-instructions draft: an approved draft is
// current while built from the active main context and outdated
// otherwise; a ready draft waits for approval while it is current, and is
// outdated (it can never be approved) otherwise.
func RoleDraftLabel(d GeneratedDraft, f Freshness) DraftLabel {
	switch {
	case !f.Current:
		return LabelOutdated
	case d.Status == DraftApproved:
		return LabelCurrent
	}
	return LabelWaitingForApproval
}

// CheckRoleApprovable returns why role instructions cannot be approved now,
// or nil: they must be ready and built from the active main context.
func CheckRoleApprovable(d GeneratedDraft, f Freshness) error {
	switch {
	case d.Status == DraftApproved:
		return conflict("%s is already approved", d.ID)
	case !f.Current:
		return conflict("%s is outdated (%s); generate instructions for the active main context instead", d.ID, strings.Join(f.Reasons, "; "))
	}
	return nil
}

// BuiltFrom returns the main-context draft the role instructions were built
// from.
func (d GeneratedDraft) BuiltFrom() string {
	if d.Inputs.MainContext == nil {
		return ""
	}
	return d.Inputs.MainContext.Draft
}

// RoleStatus is what people see for one role's instructions (section 4 of
// the proposal).
type RoleStatus string

const (
	// RoleNone: no main context is active, or AI is off and nothing was
	// approved: the rules-engine view.
	RoleNone RoleStatus = "none"
	// RoleNoContext: the role has no approved context (R is empty).
	RoleNoContext RoleStatus = "no_context"
	// RoleNewMainContext: the active main context has no draft for the
	// role, and none was approved before: Generate.
	RoleNewMainContext RoleStatus = "new_main_context"
	// RoleWaitingForApproval: the draft for the active main context waits
	// for the team's supervisor.
	RoleWaitingForApproval RoleStatus = "waiting_for_approval"
	// RoleApprovedCurrent: approved and built from the active main context.
	RoleApprovedCurrent RoleStatus = "approved_current"
	// RoleApprovedOutdated: the newest approved instructions were built from
	// an earlier main context, and the active one has no draft yet:
	// Generate.
	RoleApprovedOutdated RoleStatus = "approved_outdated"
)

// RoleStateInput is what deciding a role's status needs.
type RoleStateInput struct {
	HasContext bool            // the role's context (R) is not empty
	Active     *GeneratedDraft // the active main context, if any
	History    DocumentHistory // the role's instructions, newest first
	AIEnabled  bool            // AI is on and the product isn't local-only
}

// RoleState is one role's status with the drafts it refers to.
type RoleState struct {
	Status RoleStatus
	// Draft is the role's draft for the active main context, waiting for
	// approval or approved.
	Draft *GeneratedDraft
	// Approved is the newest approved instructions, whatever main context
	// they were built from.
	Approved *GeneratedDraft
	// Latest is the newest draft.
	Latest *GeneratedDraft
}

// Current returns the approved instructions built from the active main
// context: the ones exported.
func (st RoleState) Current() (GeneratedDraft, bool) {
	if st.Status == RoleApprovedCurrent && st.Draft != nil {
		return *st.Draft, true
	}
	return GeneratedDraft{}, false
}

// RoleInstructionsState decides a role's status. Without context or an
// active main context there is nothing to build from. Otherwise the role's
// draft for the active main context decides; without one, older approved
// instructions are outdated, and the role can generate while AI is on.
func RoleInstructionsState(in RoleStateInput) RoleState {
	var st RoleState
	if d, ok := in.History.Newest(); ok {
		st.Latest = &d
	}
	for _, d := range in.History {
		if d.Status == DraftApproved {
			st.Approved = &d
			break
		}
	}
	switch {
	case !in.HasContext:
		st.Status = RoleNoContext
		return st
	case in.Active == nil:
		st.Status = RoleNone
		return st
	}
	if d, ok := in.History.BuiltFrom(in.Active.ID); ok {
		st.Draft = &d
		st.Status = RoleWaitingForApproval
		if d.Status == DraftApproved {
			st.Status = RoleApprovedCurrent
		}
		return st
	}
	switch {
	case st.Approved != nil:
		st.Status = RoleApprovedOutdated
	case in.AIEnabled:
		st.Status = RoleNewMainContext
	default:
		st.Status = RoleNone
	}
	return st
}
