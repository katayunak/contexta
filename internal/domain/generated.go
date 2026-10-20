package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Generated documents are written by an AI provider from approved context.
// Each generation result is one immutable draft. A main-context draft is
// approved by people, which turns it into a version; the newest approved
// version is the active main context. Role instructions are derived from the
// active main context and need no approval: they are stored once, as
// generated, and are current while the main context they were built from is
// active. What a draft is (active, superseded, current, approvable) is always
// derived from the stored drafts and the current catalog, never stored. See
// docs/04-ai-main-context.md.

// DraftKind is the kind of document a draft belongs to.
type DraftKind string

const (
	DraftMainContext      DraftKind = "main_context"
	DraftRoleInstructions DraftKind = "role_instructions"
)

func (k DraftKind) Valid() bool { return k == DraftMainContext || k == DraftRoleInstructions }

// Prefix is the ID prefix of the kind's drafts, e.g. MCD for MCD-004.
func (k DraftKind) Prefix() string {
	if k == DraftRoleInstructions {
		return "RID"
	}
	return "MCD"
}

// DraftStatus is a draft's stored status. Approved main-context drafts and
// generated role instructions never change.
type DraftStatus string

const (
	DraftReady    DraftStatus = "ready"
	DraftApproved DraftStatus = "approved"
	DraftRejected DraftStatus = "rejected"
	// DraftGenerated is the only status of role instructions: they are
	// published as generated, without approval.
	DraftGenerated DraftStatus = "generated"
)

// Valid reports whether the status exists for drafts of the kind.
func (s DraftStatus) Valid(kind DraftKind) bool {
	if kind == DraftRoleInstructions {
		return s == DraftGenerated
	}
	return s == DraftReady || s == DraftApproved || s == DraftRejected
}

// Final reports whether a draft with this status may never be written again.
func (s DraftStatus) Final() bool { return s == DraftApproved || s == DraftGenerated }

// ApproverRole is the capacity in which a person approved a draft.
type ApproverRole string

const (
	ApproverProductManager ApproverRole = "product_manager"
	ApproverSupervisor     ApproverRole = "supervisor"
	ApproverRoleMember     ApproverRole = "role_member"
)

func (r ApproverRole) Valid() bool {
	return r == ApproverProductManager || r == ApproverSupervisor || r == ApproverRoleMember
}

// Approval is one person's approval of a draft. Identities are the "acting
// as" person: Contexta has no sign-in, so they are not verified.
type Approval struct {
	PersonID string
	As       ApproverRole
	At       time.Time
}

type Rejection struct {
	PersonID string
	At       time.Time
	Feedback string
}

// Paragraph is one cited entry of an AI answer.
type Paragraph struct {
	Text    string
	Sources []string // item IDs
}

// AnswerSection is the AI-written text of one main-context section.
type AnswerSection struct {
	ID         SectionID
	Paragraphs []Paragraph
}

// DraftAnswer is the checked answer of the AI: "In short" and one text per
// covered section, every paragraph citing the items it comes from.
type DraftAnswer struct {
	Summary  []Paragraph
	Sections []AnswerSection
}

// SummarySection identifies "In short" among a draft's section hashes.
const SummarySection SectionID = "summary"

// SectionHash fingerprints the AI-written text of one section.
type SectionHash struct {
	ID   SectionID
	Hash string
}

// DraftSource is an item version a draft was built from. Scope says why a
// role-instructions draft used it; it is empty for the main context.
type DraftSource struct {
	ItemID      string
	Version     int
	ContentHash string
	Scope       string
}

// WarningKind classifies what the answer checks noticed without rejecting
// the answer.
type WarningKind string

const (
	WarningUncitedItem        WarningKind = "uncited_item"
	WarningUnsupportedNumber  WarningKind = "unsupported_number"
	WarningUnsupportedCode    WarningKind = "unsupported_code"
	WarningConflictSide       WarningKind = "conflict_side"
	WarningOutOfScopeCitation WarningKind = "out_of_scope_citation"
)

// DraftWarning is shown next to the entry it is about. Entry is empty for
// warnings about the whole draft.
type DraftWarning struct {
	Entry   string // e.g. "backend.2" or "summary.1"
	Kind    WarningKind
	Message string
}

// DraftFindings are the rules engine's findings at generation time.
type DraftFindings struct {
	Conflicts     []FactConflict
	Gaps          []Gap
	Assumptions   []ContextNote
	OpenQuestions []ContextNote
	StaleLinks    []Link
}

// DraftInputs record what a draft was generated from.
type DraftInputs struct {
	// Main context.
	SourceFingerprint string // the rules engine's fingerprint
	SourceRevision    int    // the rules engine's revision

	// Role instructions. They are kept for traceability; freshness depends
	// only on MainContext.Draft (see RoleInstructionsFreshness).
	MainContext           *MainContextRef
	MainContextSections   []SectionHash // the relevant sections (S) of that main context
	RoleFingerprint       string
	ReadingFingerprint    string // empty for role instructions generated before roles read other roles' context
	DependencyFingerprint string
}

// MainContextRef identifies the main-context version role instructions
// were built from.
type MainContextRef struct {
	Draft             string
	ContentHash       string
	SourceFingerprint string
	PromptVersion     string
}

// RoleTrigger is the activation that started a role-instruction
// generation: the main context whose second approval made it active, or a
// retry.
type RoleTrigger struct {
	MainContextDraft string
	ApprovedBy       string // the person whose approval or retry started it; "contexta" after a restart
	StartedAt        time.Time
}

type Usage struct {
	Input    int
	Output   int
	Thinking int
}

// GenerationInfo records who wrote a draft: provider, model, the model
// version that answered and the prompt version.
type GenerationInfo struct {
	Provider      string
	Model         string
	ModelVersion  string
	PromptVersion string
	Usage         Usage
	DurationMs    int64
}

// GeneratedDraft is one generation result, stored as one file.
type GeneratedDraft struct {
	ID          string
	ProductID   string
	Kind        DraftKind
	Role        string // role instructions only
	Status      DraftStatus
	CreatedAt   time.Time
	CreatedBy   string
	Inputs      DraftInputs
	Sources     []DraftSource
	Sections    []SectionHash // the AI-written sections, "In short" first
	ContentHash string        // SHA-256 of Markdown
	Findings    DraftFindings
	Generation  GenerationInfo
	Answer      DraftAnswer
	Warnings    []DraftWarning
	Markdown    string // the rendered document, as reviewed and exported
	Approvals   []Approval
	ApprovedAt  *time.Time
	Rejection   *Rejection
	Trigger     *RoleTrigger // role instructions only
}

// Validate checks a stored draft's invariants.
func (d GeneratedDraft) Validate() error {
	var errs ValidationError
	if !ValidItemID(d.ID) || !strings.HasPrefix(d.ID, d.Kind.Prefix()+"-") {
		errs.Addf("id", "must look like %s-001", d.Kind.Prefix())
	}
	if !d.Kind.Valid() {
		errs.Addf("kind", "%q is invalid", d.Kind)
	}
	if (d.Kind == DraftRoleInstructions) != (d.Role != "") {
		errs.Add("role", "is required for role instructions only")
	}
	if !d.Status.Valid(d.Kind) {
		errs.Addf("status", "%q is invalid for %s", d.Status, d.Kind)
	}
	if d.Kind == DraftRoleInstructions {
		if len(d.Approvals) > 0 {
			errs.Add("approvals", "role instructions are never approved")
		}
		if d.Inputs.MainContext == nil || !ValidItemID(d.Inputs.MainContext.Draft) {
			errs.Add("inputs.mainContext", "is required for role instructions")
		}
		if d.Trigger == nil {
			errs.Add("trigger", "is required for role instructions")
		}
	}
	if (d.Status == DraftApproved) != (d.ApprovedAt != nil) {
		errs.Add("approvedAt", "is set exactly when the draft is approved")
	}
	if (d.Status == DraftRejected) != (d.Rejection != nil) {
		errs.Add("rejection", "is set exactly when the draft is rejected")
	}
	for i, a := range d.Approvals {
		if !a.As.Valid() || a.PersonID == "" {
			errs.Addf(fmt.Sprintf("approvals[%d]", i), "is invalid")
		}
	}
	if d.ContentHash != MarkdownHash(d.Markdown) {
		errs.Add("contentHash", "does not match the Markdown")
	}
	return errs.OrNil()
}

// MarkdownHash is the content hash of a draft's Markdown.
func MarkdownHash(markdown string) string {
	sum := sha256.Sum256([]byte(markdown))
	return hex.EncodeToString(sum[:])
}

// SectionHashes fingerprints each AI-written section: "In short" first,
// then the sections in the answer's order. A section's hash covers its ID
// and, per paragraph in order, the text with whitespace collapsed and the
// sorted citations as ID@version#contentHash. Rewording or a changed
// citation changes it; whitespace alone does not.
func (a DraftAnswer) SectionHashes(sources []DraftSource) []SectionHash {
	index := make(map[string]DraftSource, len(sources))
	for _, s := range sources {
		index[s.ItemID] = s
	}
	out := []SectionHash{{ID: SummarySection, Hash: sectionHash(SummarySection, a.Summary, index)}}
	for _, s := range a.Sections {
		out = append(out, SectionHash{ID: s.ID, Hash: sectionHash(s.ID, s.Paragraphs, index)})
	}
	return out
}

func sectionHash(id SectionID, paragraphs []Paragraph, sources map[string]DraftSource) string {
	h := sha256.New()
	fmt.Fprintf(h, "section %s\n", id)
	for _, p := range paragraphs {
		fmt.Fprintf(h, "paragraph %s\n", strings.Join(strings.Fields(p.Text), " "))
		cites := make([]string, len(p.Sources))
		for i, id := range p.Sources {
			if s, ok := sources[id]; ok {
				cites[i] = fmt.Sprintf("%s@%d#%s", id, s.Version, s.ContentHash)
			} else {
				cites[i] = id + "@?"
			}
		}
		sort.Strings(cites)
		for _, c := range cites {
			fmt.Fprintf(h, "cite %s\n", c)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// draftNumber is the numeric part of a draft ID, e.g. 4 for MCD-004.
func draftNumber(id string) int {
	i := strings.LastIndexByte(id, '-')
	n, err := strconv.Atoi(id[i+1:])
	if err != nil {
		return 0
	}
	return n
}

// DocumentHistory is every draft of one document, newest first.
type DocumentHistory []GeneratedDraft

// History selects the drafts of one document (the main context, or one
// role's instructions) and orders them newest first.
func History(drafts []GeneratedDraft, kind DraftKind, role string) DocumentHistory {
	var h DocumentHistory
	for _, d := range drafts {
		if d.Kind == kind && d.Role == role {
			h = append(h, d)
		}
	}
	sort.SliceStable(h, func(i, j int) bool { return draftNumber(h[i].ID) > draftNumber(h[j].ID) })
	return h
}

// Find returns the draft with the given ID.
func (h DocumentHistory) Find(id string) (GeneratedDraft, bool) {
	for _, d := range h {
		if d.ID == id {
			return d, true
		}
	}
	return GeneratedDraft{}, false
}

// Active returns the active version: the approved draft with the latest
// approval time, the higher ID on a tie.
func (h DocumentHistory) Active() (GeneratedDraft, bool) {
	var best GeneratedDraft
	found := false
	for _, d := range h {
		if d.Status != DraftApproved || d.ApprovedAt == nil {
			continue
		}
		if !found || d.ApprovedAt.After(*best.ApprovedAt) ||
			(d.ApprovedAt.Equal(*best.ApprovedAt) && draftNumber(d.ID) > draftNumber(best.ID)) {
			best, found = d, true
		}
	}
	return best, found
}

// Newest returns the most recent draft.
func (h DocumentHistory) Newest() (GeneratedDraft, bool) {
	if len(h) == 0 {
		return GeneratedDraft{}, false
	}
	return h[0], true
}

// OpenDraft returns the newest draft when it is not an approved version:
// the one waiting for approval, outdated or rejected.
func (h DocumentHistory) OpenDraft() (GeneratedDraft, bool) {
	d, ok := h.Newest()
	if !ok || d.Status == DraftApproved {
		return GeneratedDraft{}, false
	}
	return d, true
}

// Superseded reports whether a draft has been replaced: an approved draft
// that is not the active version, or a ready draft with a newer draft of the
// same document. Rejected drafts are reported as rejected instead.
func (h DocumentHistory) Superseded(d GeneratedDraft) bool {
	switch d.Status {
	case DraftApproved:
		active, ok := h.Active()
		return !ok || active.ID != d.ID
	case DraftReady:
		newest, ok := h.Newest()
		return ok && newest.ID != d.ID
	}
	return false
}

// Freshness says whether a draft's recorded inputs still match the current
// approved context. It is computed on every read and never stored.
type Freshness struct {
	Current bool
	Reasons []string
}

// MainContextFreshness compares a main-context draft with the rules
// engine's current main context. It is current exactly when its source
// fingerprint matches; otherwise the reasons name the items added, changed
// or removed since.
func MainContextFreshness(d GeneratedDraft, c *Catalog, mc MainContext) Freshness {
	if d.Inputs.SourceFingerprint == mc.Fingerprint {
		return Freshness{Current: true}
	}
	reasons := SourceChanges(d.Sources, draftSources(mc.Sources), func(id string) string {
		if it, ok := c.Item(id); ok && it.Lifecycle != LifecycleActive {
			return string(it.Lifecycle)
		}
		return "removed"
	})
	if len(reasons) == 0 {
		reasons = []string{"Capabilities or relationships changed"}
	}
	return Freshness{Reasons: reasons}
}

func draftSources(refs []SourceRef) []DraftSource {
	out := make([]DraftSource, len(refs))
	for i, r := range refs {
		out[i] = DraftSource{ItemID: r.ItemID, Version: r.Version, ContentHash: r.ContentHash}
	}
	return out
}

// SourceChanges lists how the items in to differ from those in from, e.g.
// "DB-001 v1 → v2", "API-007 added" or "BR-002 archived". gone names why an
// item of from is missing in to.
func SourceChanges(from, to []DraftSource, gone func(itemID string) string) []string {
	now := make(map[string]DraftSource, len(to))
	for _, s := range to {
		now[s.ItemID] = s
	}
	before := make(map[string]bool, len(from))
	var out []string
	for _, s := range from {
		before[s.ItemID] = true
		cur, ok := now[s.ItemID]
		switch {
		case !ok:
			out = append(out, s.ItemID+" "+gone(s.ItemID))
		case cur.Version != s.Version:
			out = append(out, fmt.Sprintf("%s v%d → v%d", s.ItemID, s.Version, cur.Version))
		case cur.ContentHash != s.ContentHash:
			out = append(out, fmt.Sprintf("%s v%d changed", s.ItemID, s.Version))
		}
	}
	for _, s := range to {
		if !before[s.ItemID] {
			out = append(out, s.ItemID+" added")
		}
	}
	return out
}

// DraftLabel is what people see for a draft (section 3 of the proposal).
type DraftLabel string

const (
	LabelActive             DraftLabel = "active"
	LabelSuperseded         DraftLabel = "superseded"
	LabelWaitingForApproval DraftLabel = "waiting_for_approval"
	LabelDraftOutdated      DraftLabel = "draft_outdated"
	LabelRejected           DraftLabel = "rejected"

	// Role instructions: current while built from the active main context,
	// outdated otherwise.
	LabelCurrent  DraftLabel = "current"
	LabelOutdated DraftLabel = "outdated"
)

// MainContextLabel labels a main-context draft. A ready draft that is not
// superseded waits for approval while it is current, and is outdated
// otherwise.
func MainContextLabel(h DocumentHistory, d GeneratedDraft, f Freshness) DraftLabel {
	switch {
	case d.Status == DraftRejected:
		return LabelRejected
	case h.Superseded(d):
		return LabelSuperseded
	case d.Status == DraftApproved:
		return LabelActive
	case !f.Current:
		return LabelDraftOutdated
	}
	return LabelWaitingForApproval
}

// MainContextApprover is the capacity in which a person approves the main
// context: the Product Manager or the supervisor. Others may not.
func MainContextApprover(p Product, personID string) (ApproverRole, bool) {
	switch {
	case p.IsProductManager(personID):
		return ApproverProductManager, true
	case p.IsSupervisor(personID):
		return ApproverSupervisor, true
	}
	return "", false
}

// CheckMainContextApprovable returns why a main-context draft cannot be
// approved now, or nil: it must be ready, not superseded and current.
func CheckMainContextApprovable(h DocumentHistory, d GeneratedDraft, f Freshness) error {
	switch {
	case d.Status == DraftApproved:
		return conflict("%s is already approved", d.ID)
	case d.Status == DraftRejected:
		return conflict("%s was rejected and can't be approved", d.ID)
	case h.Superseded(d):
		newest, _ := h.Newest()
		return conflict("%s is superseded by %s; review the newer draft", d.ID, newest.ID)
	case !f.Current:
		return conflict("%s is outdated (%s); generate a new draft", d.ID, strings.Join(f.Reasons, "; "))
	}
	return nil
}

// ApprovedBy reports whether the person has approved the draft.
func (d GeneratedDraft) ApprovedBy(personID string) bool {
	for _, a := range d.Approvals {
		if a.PersonID == personID {
			return true
		}
	}
	return false
}

// MissingApprovers lists the capacities whose approval a main-context draft
// still needs, in order.
func (d GeneratedDraft) MissingApprovers() []ApproverRole {
	var missing []ApproverRole
	for _, need := range []ApproverRole{ApproverProductManager, ApproverSupervisor} {
		if !d.hasApprovalAs(need) {
			missing = append(missing, need)
		}
	}
	return missing
}

func (d GeneratedDraft) hasApprovalAs(as ApproverRole) bool {
	for _, a := range d.Approvals {
		if a.As == as {
			return true
		}
	}
	return false
}

// Approve records one approval of a ready draft by a person allowed to
// approve it, in the given capacity. One person ID counts once. The draft
// becomes approved with its second valid approval; completed reports that.
// Callers check that the person may approve and that the draft is
// approvable first.
func (d GeneratedDraft) Approve(personID string, as ApproverRole, at time.Time) (next GeneratedDraft, completed bool, err error) {
	if d.Status != DraftReady {
		return d, false, conflict("%s is %s and can't be approved", d.ID, d.Status)
	}
	if d.ApprovedBy(personID) {
		return d, false, conflict("you already approved %s; it needs another person's approval", d.ID)
	}
	if d.hasApprovalAs(as) {
		return d, false, conflict("%s already has an approval as %s", d.ID, as)
	}
	next = d
	next.Approvals = append(append([]Approval(nil), d.Approvals...), Approval{PersonID: personID, As: as, At: at})
	if len(next.MissingApprovers()) == 0 {
		next.Status = DraftApproved
		approvedAt := at
		next.ApprovedAt = &approvedAt
		completed = true
	}
	return next, completed, nil
}

// Reject records a rejection with feedback. Approvals recorded before stay
// as history; a rejected draft can never be approved.
func (d GeneratedDraft) Reject(personID, feedback string, at time.Time) (GeneratedDraft, error) {
	feedback = strings.TrimSpace(feedback)
	switch {
	case feedback == "":
		return d, invalid("feedback", "is required: say what is wrong so the next draft can be better")
	case len(feedback) > 2000:
		return d, invalid("feedback", "must be at most 2000 characters")
	case d.Status != DraftReady:
		return d, conflict("%s is %s and can't be rejected", d.ID, d.Status)
	}
	next := d
	next.Status = DraftRejected
	next.Rejection = &Rejection{PersonID: personID, At: at, Feedback: feedback}
	return next, nil
}
