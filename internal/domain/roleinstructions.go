package domain

import (
	"fmt"
	"time"
)

// Role instructions are a short instruction file for a coding agent working
// for one role. They are derived from the active main context and the
// role's scope (see RoleScope), generated automatically when a main context
// becomes active, and published without approval. They are current exactly
// while the main context they were built from is the active one. See
// docs/04-ai-main-context.md, section 6.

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

// RoleInstructionsLabel labels a role-instructions draft: current or
// outdated.
func RoleInstructionsLabel(f Freshness) DraftLabel {
	if f.Current {
		return LabelCurrent
	}
	return LabelOutdated
}

// BuiltFrom returns the main-context draft the role instructions were built
// from.
func (d GeneratedDraft) BuiltFrom() string {
	if d.Inputs.MainContext == nil {
		return ""
	}
	return d.Inputs.MainContext.Draft
}

// RoleBatchStatus is one role's state in the latest role-instruction batch.
type RoleBatchStatus string

const (
	RoleBatchPending   RoleBatchStatus = "pending"
	RoleBatchGenerated RoleBatchStatus = "generated"
	RoleBatchFailed    RoleBatchStatus = "failed"
)

func (s RoleBatchStatus) Valid() bool {
	return s == RoleBatchPending || s == RoleBatchGenerated || s == RoleBatchFailed
}

// RoleBatchEntry is one role of a batch: pending until it is generated or
// fails. Kind is the failure kind; Draft the generated RID.
type RoleBatchEntry struct {
	Role   string
	Status RoleBatchStatus
	Kind   string
	Draft  string
	At     *time.Time
}

// RoleBatch is the latest role-instruction generation of a product: the
// main context whose activation (or a retry) started it and each role's
// state. It is authoritative for "Generating…" and "Failed"; the RID files
// are authoritative for content.
type RoleBatch struct {
	MainContextDraft string
	StartedAt        time.Time
	StartedBy        string
	Roles            []RoleBatchEntry
}

// Entry returns the role's entry.
func (b RoleBatch) Entry(role string) (RoleBatchEntry, bool) {
	for _, e := range b.Roles {
		if e.Role == role {
			return e, true
		}
	}
	return RoleBatchEntry{}, false
}

// Set replaces the role's entry, or adds it.
func (b *RoleBatch) Set(e RoleBatchEntry) {
	for i := range b.Roles {
		if b.Roles[i].Role == e.Role {
			b.Roles[i] = e
			return
		}
	}
	b.Roles = append(b.Roles, e)
}

// Pending lists the roles still to generate, in batch order.
func (b RoleBatch) Pending() []string {
	var out []string
	for _, e := range b.Roles {
		if e.Status == RoleBatchPending {
			out = append(out, e.Role)
		}
	}
	return out
}

// Count returns how many roles have the status.
func (b RoleBatch) Count(st RoleBatchStatus) int {
	n := 0
	for _, e := range b.Roles {
		if e.Status == st {
			n++
		}
	}
	return n
}

// Validate checks a stored batch.
func (b RoleBatch) Validate() error {
	var errs ValidationError
	if !ValidItemID(b.MainContextDraft) {
		errs.Add("mainContextDraft", "must be a main-context draft ID")
	}
	seen := map[string]bool{}
	for i, e := range b.Roles {
		field := fmt.Sprintf("roles[%d]", i)
		switch {
		case !ValidSlug(e.Role) || seen[e.Role]:
			errs.Addf(field, "role %q is invalid or repeated", e.Role)
		case !e.Status.Valid():
			errs.Addf(field, "status %q is invalid", e.Status)
		case e.Status == RoleBatchGenerated && !ValidItemID(e.Draft):
			errs.Add(field, "a generated role needs its draft")
		case e.Status == RoleBatchFailed && e.Kind == "":
			errs.Add(field, "a failed role needs its failure kind")
		}
		seen[e.Role] = true
	}
	return errs.OrNil()
}

// RoleStatus is what people see for one role's instructions (section 3 of
// the proposal).
type RoleStatus string

const (
	RoleCurrent    RoleStatus = "current"    // built from the active main context
	RoleGenerating RoleStatus = "generating" // being generated for the active main context
	RoleFailed     RoleStatus = "failed"     // the generation for the active main context failed
	RoleOutdated   RoleStatus = "outdated"   // built from an earlier main context, and not being generated
	RoleNoContext  RoleStatus = "no_context" // the role has no approved context, so nothing is generated
	RoleNone       RoleStatus = "none"       // no main context is active, or nothing was generated yet: the rules-engine view
)

// RoleStateInput is what deciding a role's status needs.
type RoleStateInput struct {
	Role       string
	HasContext bool            // the role's context (R) is not empty
	Active     *GeneratedDraft // the active main context, if any
	History    DocumentHistory // the role's instructions, newest first
	Batch      *RoleBatch      // the latest batch, if any
	AIEnabled  bool
}

// RoleState is one role's status with the documents it refers to.
type RoleState struct {
	Status  RoleStatus
	Current *GeneratedDraft // built from the active main context
	Latest  *GeneratedDraft // the newest instructions, whatever they were built from
	Failure string          // the failure kind, when failed
}

// RoleInstructionsState decides a role's status. Current instructions win;
// otherwise the batch for the active main context says whether the role is
// being generated (only while AI is on) or failed; older instructions are
// outdated. Without an active main context there is nothing to build from.
func RoleInstructionsState(in RoleStateInput) RoleState {
	var st RoleState
	if d, ok := in.History.Newest(); ok {
		st.Latest = &d
	}
	switch {
	case !in.HasContext:
		st.Status = RoleNoContext
		return st
	case in.Active == nil:
		st.Status = RoleNone
		return st
	}
	for _, d := range in.History {
		if d.BuiltFrom() == in.Active.ID {
			st.Status, st.Current = RoleCurrent, &d
			return st
		}
	}
	if b := in.Batch; b != nil && b.MainContextDraft == in.Active.ID {
		if e, ok := b.Entry(in.Role); ok {
			switch {
			case e.Status == RoleBatchPending && in.AIEnabled:
				st.Status = RoleGenerating
				return st
			case e.Status == RoleBatchFailed:
				st.Status, st.Failure = RoleFailed, e.Kind
				return st
			}
		}
	}
	if st.Latest != nil {
		st.Status = RoleOutdated
	} else {
		st.Status = RoleNone
	}
	return st
}
