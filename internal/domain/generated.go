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

// Generated documents are written by an AI provider from approved context
// and approved by people. Each document has at most one open draft: the
// main context one at a time, a role's instructions one per active main
// context. A draft that isn't right is fixed in place: its next revision
// keeps every entry the reviewer didn't select exactly as it was, and the
// approvals of earlier revisions no longer count. A main-context draft is
// approved by the Product Manager and the Engineering Manager, which turns
// it into a version; the newest approved version is the active main
// context. A role's instructions are approved by its team's supervisor and
// are current while the main context they were built from is active. What
// a draft is (active, superseded, current, approvable) is always derived
// from the stored drafts and the current catalog, never stored. See
// docs/05-one-draft-teams-role-scope.md, section 4.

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

// DraftStatus is a draft's stored status. Approved drafts never change.
type DraftStatus string

const (
	DraftReady    DraftStatus = "ready"
	DraftApproved DraftStatus = "approved"
	// DraftRejected is kept for main-context drafts rejected before fixes
	// replaced Reject. They stay readable in the history and never change.
	DraftRejected DraftStatus = "rejected"
)

// Valid reports whether the status exists for drafts of the kind.
func (s DraftStatus) Valid(kind DraftKind) bool {
	switch s {
	case DraftReady, DraftApproved:
		return true
	case DraftRejected:
		return kind == DraftMainContext
	}
	return false
}

// Final reports whether a draft with this status may never be written again.
func (s DraftStatus) Final() bool { return s == DraftApproved || s == DraftRejected }

// ApproverRole is the capacity in which a person approved a draft.
type ApproverRole string

const (
	ApproverProductManager ApproverRole = "product_manager"
	// ApproverSupervisor is the Engineering Manager, the product's
	// supervisor.
	ApproverSupervisor ApproverRole = "supervisor"
)

func (r ApproverRole) Valid() bool { return r == ApproverProductManager || r == ApproverSupervisor }

// Approval is one person's approval of one revision of a draft. Identities
// are the "acting as" person: Contexta has no sign-in, so they are not
// verified.
type Approval struct {
	PersonID string
	As       ApproverRole
	At       time.Time
	Revision int
}

// Rejection is the feedback of a main-context draft rejected before fixes
// replaced Reject.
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

// AnswerSection is the AI-written text of one section.
type AnswerSection struct {
	ID         SectionID
	Paragraphs []Paragraph
}

// DraftAnswer is the checked answer of the AI: for the main context, "In
// short" and one text per covered section; for role instructions, the six
// sections. Every entry cites the items it comes from.
type DraftAnswer struct {
	Summary  []Paragraph
	Sections []AnswerSection
}

// SummarySection identifies "In short" among a draft's section hashes.
const SummarySection SectionID = "summary"

// SectionHash fingerprints the AI-written text of one section, or, among a
// main-context draft's section inputs, what was sent for it.
type SectionHash struct {
	ID   SectionID
	Hash string
}

// DraftSource is an item version a draft was built from. Scope says why a
// role-instructions draft used it; Section is the main-context section the
// item was sent for (empty for drafts generated before revisions).
type DraftSource struct {
	ItemID      string
	Version     int
	ContentHash string
	Scope       string
	Section     SectionID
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

// DraftInputs record what the current revision was generated from.
type DraftInputs struct {
	// Main context.
	SourceFingerprint string // the rules engine's fingerprint
	SourceRevision    int    // the rules engine's revision
	// SectionInputs fingerprint, per AI-written section, the items sent for
	// it. Update and the next main context keep the sections whose inputs
	// are unchanged. Empty for drafts generated before revisions.
	SectionInputs []SectionHash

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

type Usage struct {
	Input    int
	Output   int
	Thinking int
}

// GenerationInfo records who wrote a revision: provider, model, the model
// version that answered and the prompt version.
type GenerationInfo struct {
	Provider      string
	Model         string
	ModelVersion  string
	PromptVersion string
	Usage         Usage
	DurationMs    int64
}

// RevisionKind is how a revision came about.
type RevisionKind string

const (
	// RevisionGenerated is a draft's first revision: a full generation, or
	// a main context built from the active version (BasedOn).
	RevisionGenerated RevisionKind = "generated"
	// RevisionFix rewrote or removed the entries a reviewer selected.
	RevisionFix RevisionKind = "fix"
	// RevisionUpdate rewrote the main-context sections whose sources
	// changed, and "In short".
	RevisionUpdate RevisionKind = "update"
)

func (k RevisionKind) Valid() bool {
	return k == RevisionGenerated || k == RevisionFix || k == RevisionUpdate
}

// EntryAction is what a revision did to one entry of the revision before.
type EntryAction string

const (
	EntryFix     EntryAction = "fix"     // rewritten by the AI after the reviewer's note
	EntryRemove  EntryAction = "remove"  // removed at the reviewer's request, without AI
	EntryRewrite EntryAction = "rewrite" // an update rewrote or dropped its section
)

// RevisionEntry is one entry a revision changed, as it was before.
type RevisionEntry struct {
	Ref    string // in the revision before, e.g. "backend.2"
	Action EntryAction
	Note   string // the reviewer's note: required for a fix
	Before Paragraph
}

// Revision records one revision of a draft: who asked for it, when, what it
// changed and, when the AI ran, with what.
type Revision struct {
	Revision int
	Kind     RevisionKind
	At       time.Time
	By       string
	// BasedOn is the active main-context version a new main-context draft
	// was built from; its unchanged sections were copied.
	BasedOn string
	// Sections lists the main-context sections the AI rewrote ("summary"
	// first) when the revision is an update or BasedOn a version; Dropped
	// those no longer covered.
	Sections []SectionID
	Dropped  []SectionID
	Entries  []RevisionEntry
	// Generation is nil when no AI ran: a revision that only removed
	// entries.
	Generation *GenerationInfo
}

// GeneratedDraft is one draft of a document, stored as one file. The
// top-level content is its current revision's; Revisions record how it got
// there.
type GeneratedDraft struct {
	ID        string
	ProductID string
	Kind      DraftKind
	Role      string // role instructions only
	Status    DraftStatus
	CreatedAt time.Time
	CreatedBy string
	Revision  int // the current revision, from 1
	Revisions []Revision
	Inputs    DraftInputs
	Sources   []DraftSource
	Sections  []SectionHash // the AI-written sections, "In short" first
	// ContentHash is the SHA-256 of Markdown.
	ContentHash string
	Findings    DraftFindings
	// Generation is the latest revision written with AI.
	Generation GenerationInfo
	Answer     DraftAnswer
	Warnings   []DraftWarning
	Markdown   string // the rendered document, as reviewed and exported
	// Approvals of every revision; only the current revision's count.
	Approvals  []Approval
	ApprovedAt *time.Time
	Rejection  *Rejection // main-context drafts rejected before fixes replaced Reject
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
	if d.Kind == DraftRoleInstructions && (d.Inputs.MainContext == nil || !ValidItemID(d.Inputs.MainContext.Draft)) {
		errs.Add("inputs.mainContext", "is required for role instructions")
	}
	if d.Revision < 1 || len(d.Revisions) != d.Revision {
		errs.Add("revisions", "must list every revision, from 1 to the current one")
	}
	for i, r := range d.Revisions {
		field := fmt.Sprintf("revisions[%d]", i)
		switch {
		case r.Revision != i+1:
			errs.Addf(field, "must be revision %d", i+1)
		case !r.Kind.Valid() || (r.Kind == RevisionGenerated) != (i == 0):
			errs.Add(field, "only the first revision is generated; later ones are fixes or updates")
		case r.Kind == RevisionUpdate && d.Kind != DraftMainContext:
			errs.Add(field, "only main-context drafts are updated")
		case r.Kind == RevisionFix && len(r.Entries) == 0:
			errs.Add(field, "a fix changes at least one entry")
		}
		for j, e := range r.Entries {
			ok := e.Ref != ""
			switch e.Action {
			case EntryFix:
				ok = ok && r.Kind == RevisionFix && strings.TrimSpace(e.Note) != ""
			case EntryRemove:
				ok = ok && r.Kind == RevisionFix
			case EntryRewrite:
				ok = ok && r.Kind == RevisionUpdate
			default:
				ok = false
			}
			if !ok {
				errs.Addf(fmt.Sprintf("%s.entries[%d]", field, j), "is invalid")
			}
		}
	}
	if (d.Status == DraftApproved) != (d.ApprovedAt != nil) {
		errs.Add("approvedAt", "is set exactly when the draft is approved")
	}
	if (d.Status == DraftRejected) != (d.Rejection != nil) {
		errs.Add("rejection", "is set exactly when the draft is rejected")
	}
	for i, a := range d.Approvals {
		if !a.As.Valid() || a.PersonID == "" || a.Revision < 1 || a.Revision > d.Revision {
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

// SectionHashes fingerprints each AI-written section of a main-context
// answer: "In short" first, then the sections in the answer's order. A
// section's hash covers its ID and, per paragraph in order, the text with
// whitespace collapsed and the sorted citations as ID@version#contentHash.
// Rewording or a changed citation changes it; whitespace alone does not.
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

// OpenDraft returns the main context's open draft: the newest draft, while
// it waits for approval. There is at most one; a rejected or approved
// newest draft leaves none open.
func (h DocumentHistory) OpenDraft() (GeneratedDraft, bool) {
	d, ok := h.Newest()
	if !ok || d.Status != DraftReady {
		return GeneratedDraft{}, false
	}
	return d, true
}

// BuiltFrom returns the newest role-instructions draft built from the
// main-context version: the role's one draft for it.
func (h DocumentHistory) BuiltFrom(mainContextDraft string) (GeneratedDraft, bool) {
	for _, d := range h {
		if d.BuiltFrom() == mainContextDraft {
			return d, true
		}
	}
	return GeneratedDraft{}, false
}

// Superseded reports whether a main-context draft has been replaced: an
// approved draft that is not the active version, or a ready draft with a
// newer draft (only drafts generated before one draft per document can be).
// Rejected drafts are reported as rejected instead.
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

// DraftLabel is what people see for a draft (section 4 of the proposal).
type DraftLabel string

const (
	LabelActive             DraftLabel = "active"
	LabelSuperseded         DraftLabel = "superseded"
	LabelWaitingForApproval DraftLabel = "waiting_for_approval"
	LabelDraftOutdated      DraftLabel = "draft_outdated"
	LabelRejected           DraftLabel = "rejected" // drafts rejected before fixes replaced Reject

	// Approved role instructions: current while built from the active main
	// context, outdated otherwise. A ready draft built from an earlier main
	// context is outdated too: it can never be approved.
	LabelCurrent  DraftLabel = "current"
	LabelOutdated DraftLabel = "outdated"
)

// MainContextLabel labels a main-context draft. A ready draft that is not
// superseded waits for approval while it is current, and is outdated
// (Update) otherwise.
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

// MainContextApprovers are the capacities whose approvals make a
// main-context draft the active version: the Product Manager's and the
// Engineering Manager's.
var MainContextApprovers = []ApproverRole{ApproverProductManager, ApproverSupervisor}

// MainContextApprover is the capacity in which a person approves the main
// context: the Product Manager or the Engineering Manager. Others may not.
func MainContextApprover(p Product, personID string) (ApproverRole, bool) {
	switch {
	case p.IsProductManager(personID):
		return ApproverProductManager, true
	case p.IsSupervisor(personID):
		return ApproverSupervisor, true
	}
	return "", false
}

// RoleApprover is the capacity whose approval publishes a role's
// instructions: its team's supervisor, the Product Manager for the product
// team and the Engineering Manager for the tech team. A role without a
// team has none.
func RoleApprover(p Product, roleID string) (ApproverRole, bool) {
	switch p.RoleTeam(roleID) {
	case TeamProduct:
		return ApproverProductManager, true
	case TeamTech:
		return ApproverSupervisor, true
	}
	return "", false
}

// RequiredApprovers lists the capacities a draft needs, in order: the
// Product Manager and the Engineering Manager for the main context, the
// team's supervisor for role instructions.
func RequiredApprovers(p Product, d GeneratedDraft) []ApproverRole {
	if d.Kind != DraftRoleInstructions {
		return MainContextApprovers
	}
	if as, ok := RoleApprover(p, d.Role); ok {
		return []ApproverRole{as}
	}
	return nil
}

// ApproverPerson is who holds a capacity in the product now.
func ApproverPerson(p Product, as ApproverRole) string {
	if as == ApproverProductManager {
		return p.ProductManagerID
	}
	return p.SupervisorID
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
		return conflict("%s is outdated (%s); update it first", d.ID, strings.Join(f.Reasons, "; "))
	}
	return nil
}

// CheckRevision refuses a request made against another revision than the
// current one: the draft changed since the person opened it.
func (d GeneratedDraft) CheckRevision(seen int) error {
	if seen != d.Revision {
		return conflict("%s is at revision %d, not %d: it changed since you opened it; review it again", d.ID, d.Revision, seen)
	}
	return nil
}

// CurrentApprovals are the approvals of the current revision. A new
// revision clears the earlier ones, which stay as history.
func (d GeneratedDraft) CurrentApprovals() []Approval {
	var out []Approval
	for _, a := range d.Approvals {
		if a.Revision == d.Revision {
			out = append(out, a)
		}
	}
	return out
}

// ApprovedBy reports whether the person has approved the current revision.
func (d GeneratedDraft) ApprovedBy(personID string) bool {
	for _, a := range d.CurrentApprovals() {
		if a.PersonID == personID {
			return true
		}
	}
	return false
}

// MissingApprovers lists the required capacities without an approval of
// the current revision, in order.
func (d GeneratedDraft) MissingApprovers(required []ApproverRole) []ApproverRole {
	var missing []ApproverRole
	for _, need := range required {
		if !d.hasApprovalAs(need) {
			missing = append(missing, need)
		}
	}
	return missing
}

func (d GeneratedDraft) hasApprovalAs(as ApproverRole) bool {
	for _, a := range d.CurrentApprovals() {
		if a.As == as {
			return true
		}
	}
	return false
}

// Approve records one approval of the current revision of a ready draft by
// a person allowed to approve it, in one of the required capacities. One
// person ID counts once. The draft becomes approved when every required
// capacity has approved this revision; completed reports that. Callers
// check that the person may approve and that the draft is approvable
// first.
func (d GeneratedDraft) Approve(personID string, as ApproverRole, at time.Time, required []ApproverRole) (next GeneratedDraft, completed bool, err error) {
	switch {
	case d.Status != DraftReady:
		return d, false, conflict("%s is %s and can't be approved", d.ID, d.Status)
	case !containsApprover(required, as):
		return d, false, conflict("%s doesn't need an approval as %s", d.ID, as)
	case d.ApprovedBy(personID):
		return d, false, conflict("you already approved %s; it needs another person's approval", d.ID)
	case d.hasApprovalAs(as):
		return d, false, conflict("%s already has an approval as %s", d.ID, as)
	}
	next = d
	next.Approvals = append(append([]Approval(nil), d.Approvals...), Approval{PersonID: personID, As: as, At: at, Revision: d.Revision})
	if len(next.MissingApprovers(required)) == 0 {
		next.Status = DraftApproved
		approvedAt := at
		next.ApprovedAt = &approvedAt
		completed = true
	}
	return next, completed, nil
}

func containsApprover(list []ApproverRole, as ApproverRole) bool {
	for _, a := range list {
		if a == as {
			return true
		}
	}
	return false
}

// NextRevision returns the draft with its next revision recorded; the
// caller sets the new content. The draft keeps its ID, its status and its
// approvals, which no longer count because they belong to the revision
// before.
func (d GeneratedDraft) NextRevision(r Revision) GeneratedDraft {
	next := d
	r.Revision = d.Revision + 1
	next.Revision = r.Revision
	next.Revisions = append(append([]Revision(nil), d.Revisions...), r)
	next.Approvals = append([]Approval(nil), d.Approvals...)
	return next
}
