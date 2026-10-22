package app

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"contexta/internal/ai"
	"contexta/internal/domain"
	"contexta/internal/export"
)

// IdentityNote is shown wherever approvals are recorded or listed.
const IdentityNote = "Approvals are recorded for the person selected in Acting as. " +
	"Without sign-in, Contexta can't verify that two different people approved."

// ActiveVersionView is a document's active version on the main-context
// response: what was approved, by whom, and whether it is still current.
type ActiveVersionView struct {
	Draft      string         `json:"draft"`
	ApprovedAt time.Time      `json:"approvedAt"`
	Approvals  []ApprovalView `json:"approvals"`
	Freshness  FreshnessView  `json:"freshness"`
	WrittenBy  string         `json:"writtenBy"`
}

// OpenDraftView is the main context's open draft: its revision, its label
// (waiting for approval, or outdated: Update), the approvals of its current
// revision, who is missing, and what the acting person may do.
type OpenDraftView struct {
	Draft       string                `json:"draft"`
	Revision    int                   `json:"revision"`
	Label       domain.DraftLabel     `json:"label"`
	Freshness   FreshnessView         `json:"freshness"`
	Approvals   []ApprovalView        `json:"approvals"`
	Missing     []MissingApproverView `json:"missing"`
	Permissions DraftPermissions      `json:"permissions"`
}

// GenerateStatusView says whether the acting person can generate a new
// draft now, and if not, why.
type GenerateStatusView struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
	Allowed  bool   `json:"allowed"`
	Reason   string `json:"reason,omitempty"`
	Running  bool   `json:"running"`
	Items    int    `json:"items,omitempty"` // approved items that would be sent, for the data notice
	// Request is the size of the request Generate would send, for the data
	// notice; set when the person may generate.
	Request *RequestSizeView `json:"request,omitempty"`
	// A new main context starts from the active version (BasedOn): the
	// sections it keeps exactly and those the AI rewrites, "In short" first.
	BasedOn string       `json:"basedOn,omitempty"`
	Keep    []SectionRef `json:"keep,omitempty"`
	Rewrite []SectionRef `json:"rewrite,omitempty"`
}

// RequestSizeView is a request's size before it is sent, for the data
// notice: what Contexta can compute locally, since counting tokens would
// send the content to the provider.
type RequestSizeView struct {
	Full      int             `json:"full"`      // items sent in full
	Summaries int             `json:"summaries"` // items sent as summaries, without their body
	Bytes     int             `json:"bytes"`
	Text      string          `json:"text"` // e.g. "6 items in full, 9 as summaries, 42 KB"
	Largest   []ItemShareView `json:"largest"`
}

// ItemShareView is one of the items taking the largest share of a request.
type ItemShareView struct {
	ItemID  string `json:"itemId"`
	Title   string `json:"title"`
	Bytes   int    `json:"bytes"`
	Percent int    `json:"percent"`
	Text    string `json:"text"` // e.g. "BR-001 is 31% of this request"
}

type FreshnessView struct {
	Current bool     `json:"current"`
	Reasons []string `json:"reasons"`
}

type ApprovalView struct {
	Person  ActorRef            `json:"person"`
	As      domain.ApproverRole `json:"as"`
	AsLabel string              `json:"asLabel"`
	At      time.Time           `json:"at"`
}

// MissingApproverView is an approval a draft still needs, with the person
// who currently holds that responsibility.
type MissingApproverView struct {
	As      domain.ApproverRole `json:"as"`
	AsLabel string              `json:"asLabel"`
	Person  *ActorRef           `json:"person,omitempty"`
}

type RejectionView struct {
	Person   ActorRef  `json:"person"`
	At       time.Time `json:"at"`
	Feedback string    `json:"feedback"`
}

// DraftPermissions says what the acting person may do with a draft, and
// why not.
type DraftPermissions struct {
	CanApprove bool `json:"canApprove"`
	// Reason explains why the person can't approve, when they can't.
	Reason string `json:"reason,omitempty"`
	// CanFix: the person may select entries to fix or remove.
	CanFix    bool   `json:"canFix"`
	FixReason string `json:"fixReason,omitempty"`
	// CanUpdate: the person may update an outdated open main-context draft.
	CanUpdate    bool   `json:"canUpdate"`
	UpdateReason string `json:"updateReason,omitempty"`
	// AIReason says why entries can be removed but not fixed now: AI is
	// off, the product is local-only, or a generation is running.
	AIReason string `json:"aiReason,omitempty"`
	// Activates says that the person's approval would make the draft the
	// active main context.
	Activates bool `json:"activates,omitempty"`
}

// DataNoticeView is the data notice shown before Fix or Update: the
// provider and model, and the size of what would be sent. A draft carries
// only the provider and model; the sizes, which mean building the whole
// request, come from GET …/generated/{d}/notice when the person opens the
// notice.
type DataNoticeView struct {
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
	// Update is the size of the update request, set when the person may
	// update.
	Update *RequestSizeView `json:"update,omitempty"`
	// Fix is the size of a fix request keeping every entry, set when the
	// person may fix: a fix sends the same inputs as a generation plus the
	// entries kept and to fix.
	Fix *RequestSizeView `json:"fix,omitempty"`
}

// RoleNote says what role instructions are: AI-written from the approved
// main context, and approved by the role's team supervisor or waiting for
// that approval.
func RoleNote(p domain.Product, d domain.GeneratedDraft, people map[string]domain.Person) string {
	note := "AI-written from the approved main context " + d.BuiltFrom() + "; "
	as, ok := domain.RoleApprover(p, d.Role)
	switch {
	case d.Status == domain.DraftApproved:
		for _, a := range d.CurrentApprovals() {
			name := a.PersonID
			if person, ok := people[a.PersonID]; ok {
				name = person.Name
			}
			return note + fmt.Sprintf("approved by %s (%s) on %s.", name, approverTitle(p, a.As), a.At.Format("2006-01-02"))
		}
		return note + "approved."
	case ok:
		return note + "waiting for the " + approverTitle(p, as) + "'s approval."
	}
	return note + "the role has no team, so nobody approves it yet."
}

// DraftSummary is one row of the history.
type DraftSummary struct {
	ID         string             `json:"id"`
	Kind       domain.DraftKind   `json:"kind"`
	Role       string             `json:"role,omitempty"`
	Revision   int                `json:"revision"`
	Status     domain.DraftStatus `json:"status"`
	Label      domain.DraftLabel  `json:"label"`
	Active     bool               `json:"active"`
	Freshness  FreshnessView      `json:"freshness"`
	CreatedAt  time.Time          `json:"createdAt"`
	CreatedBy  ActorRef           `json:"createdBy"`
	ApprovedAt *time.Time         `json:"approvedAt,omitempty"`
	Approvals  []ApprovalView     `json:"approvals"` // of the current revision
	WrittenBy  string             `json:"writtenBy"`
	// CanApprove says whether the acting person may approve the draft now,
	// for "Waiting for your approval" lists.
	CanApprove bool `json:"canApprove"`
}

// DraftView is one draft in full, as reviewed on the draft page.
type DraftView struct {
	DraftSummary
	ProductID     string                `json:"productId"`
	Approvable    bool                  `json:"approvable"`
	NotApprovable string                `json:"notApprovable,omitempty"`
	Missing       []MissingApproverView `json:"missing"`
	Rejection     *RejectionView        `json:"rejection,omitempty"`
	Inputs        DraftInputsView       `json:"inputs"`
	Sources       []DraftSourceView     `json:"sources"`
	Sections      []DraftSectionView    `json:"sections"`
	Comparison    *ComparisonView       `json:"comparison"`
	Answer        AnswerView            `json:"answer"`
	Warnings      []WarningView         `json:"warnings"`
	Findings      FindingsView          `json:"findings"`
	Generation    GenerationView        `json:"generation"`
	ContentHash   string                `json:"contentHash"`
	Markdown      string                `json:"markdown"`
	// RulesEngine is the part of Markdown that Contexta wrote without AI,
	// below its "From the rules engine" heading.
	RulesEngine string           `json:"rulesEngine"`
	Permissions DraftPermissions `json:"permissions"`
	// Notice is the data notice for Fix and Update, when the person may
	// do either with AI: the provider and model, without the sizes.
	Notice *DataNoticeView `json:"notice,omitempty"`
	// Running says that a run is running for the product: nothing can be
	// fixed or updated until it ends.
	Running bool `json:"running"`
	// Run is a fix or an update of this draft, running or ended without
	// saving.
	Run          *RunView       `json:"run,omitempty"`
	Revisions    []RevisionView `json:"revisions"` // oldest first
	Identity     string         `json:"identity"`
	IdentityNote string         `json:"identityNote"`

	// Role instructions only: what they were built from, the active main
	// context's own freshness and the note saying who approves them.
	RoleInputs           *RoleInputsView `json:"roleInputs,omitempty"`
	MainContextFreshness *FreshnessView  `json:"mainContextFreshness,omitempty"`
	RoleNote             string          `json:"roleNote,omitempty"`
}

// RevisionView is one revision of a draft: how it came about, what it
// changed, with what, and the approvals given to it.
type RevisionView struct {
	Revision   int                 `json:"revision"`
	Kind       domain.RevisionKind `json:"kind"`
	At         time.Time           `json:"at"`
	By         ActorRef            `json:"by"`
	BasedOn    string              `json:"basedOn,omitempty"`
	Sections   []SectionRef        `json:"sections"` // rewritten by an update, or by a draft based on a version
	Dropped    []SectionRef        `json:"dropped"`
	Entries    []RevisionEntryView `json:"entries"`
	Generation *GenerationView     `json:"generation,omitempty"` // nil when no AI ran
	Approvals  []ApprovalView      `json:"approvals"`
	Current    bool                `json:"current"`
}

// RevisionEntryView is an entry a revision changed, as it was before.
type RevisionEntryView struct {
	Ref    string             `json:"ref"`
	Action domain.EntryAction `json:"action"`
	Note   string             `json:"note,omitempty"`
	Before ParagraphView      `json:"before"`
}

// RoleInputsView is what role instructions recorded about their inputs.
type RoleInputsView struct {
	MainContext           MainContextRefView `json:"mainContext"`
	MainContextSections   []DraftSectionView `json:"mainContextSections"`
	RoleFingerprint       string             `json:"roleFingerprint"`
	ReadingFingerprint    string             `json:"readingFingerprint,omitempty"`
	DependencyFingerprint string             `json:"dependencyFingerprint"`
}

type MainContextRefView struct {
	Draft             string `json:"draft"`
	ContentHash       string `json:"contentHash"`
	SourceFingerprint string `json:"sourceFingerprint"`
	PromptVersion     string `json:"promptVersion"`
}

type DraftInputsView struct {
	SourceFingerprint string `json:"sourceFingerprint"`
	SourceRevision    int    `json:"sourceRevision"`
}

type DraftSourceView struct {
	ItemID      string `json:"itemId"`
	Title       string `json:"title"`
	Version     int    `json:"version"`
	ContentHash string `json:"contentHash"`
	Scope       string `json:"scope,omitempty"`
}

// SectionChange compares a draft's section with the active version's.
type SectionChange string

const (
	SectionNew       SectionChange = "new"
	SectionChanged   SectionChange = "changed"
	SectionUnchanged SectionChange = "unchanged"
)

type DraftSectionView struct {
	ID    domain.SectionID `json:"id"`
	Title string           `json:"title"`
	Hash  string           `json:"hash"`
	// Change is set when the draft is compared with an active version.
	Change SectionChange `json:"change,omitempty"`
}

// ComparisonView compares a draft with the active version, by section hash
// and by source item versions.
type ComparisonView struct {
	Against         string       `json:"against"`
	SourceChanges   []string     `json:"sourceChanges"`
	RemovedSections []SectionRef `json:"removedSections"`
}

type AnswerView struct {
	Summary  []ParagraphView     `json:"summary"`
	Sections []AnswerSectionView `json:"sections"`
}

type AnswerSectionView struct {
	ID         domain.SectionID `json:"id"`
	Title      string           `json:"title"`
	Paragraphs []ParagraphView  `json:"paragraphs"`
}

type ParagraphView struct {
	Entry   string   `json:"entry"` // e.g. backend.2, as named by warnings
	Text    string   `json:"text"`
	Sources []string `json:"sources"`
}

type WarningView struct {
	Entry   string             `json:"entry,omitempty"`
	Kind    domain.WarningKind `json:"kind"`
	Message string             `json:"message"`
}

// FindingsView is what the rules engine found when the draft was generated.
type FindingsView struct {
	Conflicts     []ConflictView `json:"conflicts"`
	Gaps          []GapView      `json:"gaps"`
	Assumptions   []NoteView     `json:"assumptions"`
	OpenQuestions []NoteView     `json:"openQuestions"`
	StaleLinks    []LinkView     `json:"staleLinks"`
}

type GenerationView struct {
	Provider      string    `json:"provider"`
	Model         string    `json:"model"`
	ModelVersion  string    `json:"modelVersion"`
	PromptVersion string    `json:"promptVersion"`
	Usage         UsageView `json:"usage"`
	DurationMs    int64     `json:"durationMs"`
}

type UsageView struct {
	Input    int `json:"input"`
	Output   int `json:"output"`
	Thinking int `json:"thinking"`
}

func freshnessView(f domain.Freshness) FreshnessView {
	return FreshnessView{Current: f.Current, Reasons: orEmpty(f.Reasons)}
}

// approvals lists the approvals of the draft's current revision.
func (dc draftContext) approvals(d domain.GeneratedDraft) []ApprovalView {
	return dc.approvalViews(d.CurrentApprovals())
}

func (dc draftContext) approvalViews(list []domain.Approval) []ApprovalView {
	v := views{dc.snap}
	out := []ApprovalView{}
	for _, a := range list {
		out = append(out, ApprovalView{Person: v.person(a.PersonID), As: a.As, AsLabel: approverTitle(dc.snap.product, a.As), At: a.At})
	}
	return out
}

// missing lists the approvals a ready draft's current revision still
// needs, with the person who holds each responsibility now.
func (dc draftContext) missing(d domain.GeneratedDraft) []MissingApproverView {
	out := []MissingApproverView{}
	if d.Status != domain.DraftReady {
		return out
	}
	v := views{dc.snap}
	p := dc.snap.product
	for _, as := range d.MissingApprovers(domain.RequiredApprovers(p, d)) {
		m := MissingApproverView{As: as, AsLabel: approverTitle(p, as)}
		if id := domain.ApproverPerson(p, as); id != "" {
			ref := v.person(id)
			m.Person = &ref
		}
		out = append(out, m)
	}
	return out
}

func (dc draftContext) rejection(d domain.GeneratedDraft) *RejectionView {
	if d.Rejection == nil {
		return nil
	}
	return &RejectionView{Person: views{dc.snap}.person(d.Rejection.PersonID), At: d.Rejection.At, Feedback: d.Rejection.Feedback}
}

// fixCheck says why the person can't fix or remove entries of the draft
// now, or nil.
func (dc draftContext) fixCheck(d domain.GeneratedDraft, actorID string) error {
	if err := checkOpen(dc, d); err != nil {
		return err
	}
	if err := dc.checkCanFix(d, actorID); err != nil {
		return err
	}
	if d.Kind == domain.DraftRoleInstructions {
		_, err := dc.documentFor(d)
		return err
	}
	return nil
}

// updateCheck says why the person can't update the draft now, or nil.
func (dc draftContext) updateCheck(d domain.GeneratedDraft, actorID string) error {
	p := dc.snap.product
	switch {
	case d.Kind != domain.DraftMainContext:
		return fmt.Errorf("%w: role instructions are not updated; generate instructions for the active main context instead", domain.ErrConflict)
	case !p.IsLead(actorID):
		return fmt.Errorf("%w: only the Product Manager or the %s can update the main context", domain.ErrForbidden, p.SupervisorTitle)
	}
	if err := checkOpen(dc, d); err != nil {
		return err
	}
	if dc.freshness(d).Current {
		return fmt.Errorf("%w: %s is current; there is nothing to update", domain.ErrConflict, d.ID)
	}
	return dc.aiCheck()
}

// aiCheck says why AI can't be used for the product now, or nil.
func (dc draftContext) aiCheck() error {
	switch {
	case !dc.ai.Enabled:
		return ai.Disabled()
	case dc.snap.product.LocalOnly:
		return localOnlyError(dc.snap.product)
	case dc.running:
		return fmt.Errorf("%w: %s; wait for it to finish", domain.ErrConflict, runningText(dc.snap, *dc.run))
	}
	return nil
}

func (dc draftContext) permissions(d domain.GeneratedDraft, actorID string) DraftPermissions {
	var p DraftPermissions
	if _, err := dc.approveCheck(d, actorID); err == nil {
		p.CanApprove = true
		p.Activates = d.Kind == domain.DraftMainContext && len(d.MissingApprovers(domain.MainContextApprovers)) == 1
	} else {
		p.Reason = userText(err)
	}
	if err := dc.fixCheck(d, actorID); err == nil {
		p.CanFix = true
		if err := dc.aiCheck(); err != nil {
			p.AIReason = aiReasonText(err) + " You can remove entries, but not fix them."
		}
	} else {
		p.FixReason = userText(err)
	}
	if d.Kind == domain.DraftMainContext {
		if err := dc.updateCheck(d, actorID); err == nil {
			p.CanUpdate = true
		} else {
			p.UpdateReason = aiReasonText(err)
		}
	}
	return p
}

// aiReasonText words an error for people, AI errors included.
func aiReasonText(err error) string {
	if ai.KindOf(err) == ai.KindDisabled {
		return "AI generation is off (see the README)."
	}
	return userText(err)
}

// notice is the data notice for Fix and Update, set when the person may do
// either with AI. With sizes, it also builds the requests to measure them.
func (dc draftContext) notice(d domain.GeneratedDraft, perms DraftPermissions, sizes bool) *DataNoticeView {
	canFixWithAI := perms.CanFix && perms.AIReason == ""
	if !canFixWithAI && !perms.CanUpdate {
		return nil
	}
	n := &DataNoticeView{Provider: dc.ai.Provider, Model: dc.ai.Model}
	if !sizes {
		return n
	}
	if perms.CanUpdate {
		if task, _, err := dc.mainContextTask(&d); err == nil {
			n.Update = requestSizeView(dc.snap.main, task.Size())
		}
	}
	if canFixWithAI {
		if doc, err := dc.documentFor(d); err == nil {
			if task, err := doc.fixTask(d, nil); err == nil {
				n.Fix = requestSizeView(dc.snap.main, task.Size())
			}
		}
	}
	return n
}

func (dc draftContext) activeView(d domain.GeneratedDraft) *ActiveVersionView {
	return &ActiveVersionView{
		Draft:      d.ID,
		ApprovedAt: *d.ApprovedAt,
		Approvals:  dc.approvals(d),
		Freshness:  freshnessView(dc.freshness(d)),
		WrittenBy:  export.WrittenBy(d.Generation),
	}
}

func (dc draftContext) openDraftView(d domain.GeneratedDraft, actorID string) *OpenDraftView {
	return &OpenDraftView{
		Draft:       d.ID,
		Revision:    d.Revision,
		Label:       dc.label(d),
		Freshness:   freshnessView(dc.freshness(d)),
		Approvals:   dc.approvals(d),
		Missing:     dc.missing(d),
		Permissions: dc.permissions(d, actorID),
	}
}

func (dc draftContext) draftSummary(d domain.GeneratedDraft, actorID string) DraftSummary {
	_, cannot := dc.approveCheck(d, actorID)
	active := false
	if d.Kind == domain.DraftMainContext {
		a, ok := dc.history(d).Active()
		active = ok && a.ID == d.ID
	}
	return DraftSummary{
		ID:         d.ID,
		Kind:       d.Kind,
		Role:       d.Role,
		Revision:   d.Revision,
		Status:     d.Status,
		Label:      dc.label(d),
		Active:     active,
		Freshness:  freshnessView(dc.freshness(d)),
		CreatedAt:  d.CreatedAt,
		CreatedBy:  views{dc.snap}.person(d.CreatedBy),
		ApprovedAt: d.ApprovedAt,
		Approvals:  dc.approvals(d),
		WrittenBy:  export.WrittenBy(d.Generation),
		CanApprove: cannot == nil,
	}
}

// revisions lists a draft's revisions, oldest first.
func (dc draftContext) revisions(d domain.GeneratedDraft) []RevisionView {
	v := views{dc.snap}
	out := []RevisionView{}
	for _, r := range d.Revisions {
		rv := RevisionView{Revision: r.Revision, Kind: r.Kind, At: r.At, By: v.person(r.By), BasedOn: r.BasedOn,
			Sections: sectionRefs(r.Sections), Dropped: sectionRefs(r.Dropped), Entries: []RevisionEntryView{}, Current: r.Revision == d.Revision}
		for _, e := range r.Entries {
			rv.Entries = append(rv.Entries, RevisionEntryView{Ref: e.Ref, Action: e.Action, Note: e.Note,
				Before: ParagraphView{Entry: e.Ref, Text: e.Before.Text, Sources: orEmpty(e.Before.Sources)}})
		}
		if g := r.Generation; g != nil {
			gv := generationView(*g)
			rv.Generation = &gv
		}
		var approvals []domain.Approval
		for _, a := range d.Approvals {
			if a.Revision == r.Revision {
				approvals = append(approvals, a)
			}
		}
		rv.Approvals = dc.approvalViews(approvals)
		out = append(out, rv)
	}
	return out
}

func generationView(g domain.GenerationInfo) GenerationView {
	return GenerationView{
		Provider: g.Provider, Model: g.Model, ModelVersion: g.ModelVersion, PromptVersion: g.PromptVersion,
		Usage:      UsageView{Input: g.Usage.Input, Output: g.Usage.Output, Thinking: g.Usage.Thinking},
		DurationMs: g.DurationMs,
	}
}

func sectionRefs(ids []domain.SectionID) []SectionRef {
	out := []SectionRef{}
	for _, id := range ids {
		out = append(out, SectionRef{ID: id, Title: draftSectionTitle(id)})
	}
	return out
}

func (dc draftContext) draftView(d domain.GeneratedDraft, actorID string) DraftView {
	v := views{dc.snap}
	title := func(id string) string {
		if it, ok := dc.snap.main.Item(id); ok {
			return it.Title
		}
		return id
	}
	out := DraftView{
		DraftSummary: dc.draftSummary(d, actorID),
		ProductID:    d.ProductID,
		Missing:      dc.missing(d),
		Rejection:    dc.rejection(d),
		Inputs:       DraftInputsView{SourceFingerprint: d.Inputs.SourceFingerprint, SourceRevision: d.Inputs.SourceRevision},
		Sources:      []DraftSourceView{},
		Sections:     []DraftSectionView{},
		Answer:       AnswerView{Summary: paragraphViews(domain.SummarySection, d.Answer.Summary), Sections: []AnswerSectionView{}},
		Warnings:     []WarningView{},
		Generation:   generationView(d.Generation),
		ContentHash:  d.ContentHash,
		Markdown:     d.Markdown,
		RulesEngine:  export.RulesEnginePart(d.Markdown),
		Permissions:  dc.permissions(d, actorID),
		Revisions:    dc.revisions(d),
		Identity:     export.IdentitySimulated,
		IdentityNote: IdentityNote,
	}
	out.Notice = dc.notice(d, out.Permissions, false)
	out.Running = dc.running
	out.Run = dc.documentRun(func(r domain.AIRun) bool { return r.Draft == d.ID }, actorID)
	var approvable error
	if d.Kind == domain.DraftMainContext {
		approvable = domain.CheckMainContextApprovable(dc.history(d), d, dc.freshness(d))
	} else {
		approvable = domain.CheckRoleApprovable(d, dc.freshness(d))
		dc.addRoleParts(&out, d)
	}
	if approvable != nil {
		out.NotApprovable = userText(approvable)
	} else {
		out.Approvable = true
	}
	for _, s := range d.Sources {
		out.Sources = append(out.Sources, DraftSourceView{ItemID: s.ItemID, Title: title(s.ItemID), Version: s.Version, ContentHash: s.ContentHash, Scope: s.Scope})
	}

	// Compare with the active version, when this draft isn't it.
	var against map[domain.SectionID]string
	if active, ok := dc.history(d).Active(); ok && active.ID != d.ID {
		against = map[domain.SectionID]string{}
		for _, h := range active.Sections {
			against[h.ID] = h.Hash
		}
		cmp := &ComparisonView{
			Against:         active.ID,
			SourceChanges:   orEmpty(domain.SourceChanges(active.Sources, d.Sources, func(string) string { return "removed" })),
			RemovedSections: []SectionRef{},
		}
		mine := map[domain.SectionID]bool{}
		for _, h := range d.Sections {
			mine[h.ID] = true
		}
		for _, h := range active.Sections {
			if !mine[h.ID] {
				cmp.RemovedSections = append(cmp.RemovedSections, SectionRef{ID: h.ID, Title: draftSectionTitle(h.ID)})
			}
		}
		out.Comparison = cmp
	}
	for _, h := range d.Sections {
		sv := DraftSectionView{ID: h.ID, Title: draftSectionTitle(h.ID), Hash: h.Hash}
		if against != nil {
			switch old, ok := against[h.ID]; {
			case !ok:
				sv.Change = SectionNew
			case old != h.Hash:
				sv.Change = SectionChanged
			default:
				sv.Change = SectionUnchanged
			}
		}
		out.Sections = append(out.Sections, sv)
	}

	for _, s := range d.Answer.Sections {
		out.Answer.Sections = append(out.Answer.Sections, AnswerSectionView{ID: s.ID, Title: draftSectionTitle(s.ID), Paragraphs: paragraphViews(s.ID, s.Paragraphs)})
	}
	for _, w := range d.Warnings {
		out.Warnings = append(out.Warnings, WarningView{Entry: w.Entry, Kind: w.Kind, Message: w.Message})
	}

	f := FindingsView{Conflicts: []ConflictView{}, Gaps: []GapView{}, Assumptions: []NoteView{}, OpenQuestions: []NoteView{}, StaleLinks: []LinkView{}}
	for _, cf := range d.Findings.Conflicts {
		cv := ConflictView{Key: cf.Key, Claims: []ClaimView{}}
		for _, cl := range cf.Claims {
			cv.Claims = append(cv.Claims, ClaimView{ItemID: cl.ItemID, ItemTitle: title(cl.ItemID), Version: cl.Version, Value: cl.Value})
		}
		f.Conflicts = append(f.Conflicts, cv)
	}
	for _, g := range d.Findings.Gaps {
		f.Gaps = append(f.Gaps, GapView{Kind: g.Kind, Section: g.Section, CapabilityID: g.CapabilityID, ItemID: g.ItemID, Message: g.Message})
	}
	note := func(n domain.ContextNote) NoteView {
		return NoteView{ItemID: n.ItemID, ItemTitle: n.ItemTitle, Owner: v.person(n.OwnerID), Text: n.Text}
	}
	for _, n := range d.Findings.Assumptions {
		f.Assumptions = append(f.Assumptions, note(n))
	}
	for _, n := range d.Findings.OpenQuestions {
		f.OpenQuestions = append(f.OpenQuestions, note(n))
	}
	for _, l := range d.Findings.StaleLinks {
		f.StaleLinks = append(f.StaleLinks, v.link(l, nil))
	}
	out.Findings = f
	return out
}

func paragraphViews(section domain.SectionID, ps []domain.Paragraph) []ParagraphView {
	out := []ParagraphView{}
	for i, p := range ps {
		out = append(out, ParagraphView{Entry: entryName(section, i), Text: p.Text, Sources: orEmpty(p.Sources)})
	}
	return out
}

func entryName(section domain.SectionID, i int) string {
	return string(section) + "." + strconv.Itoa(i+1)
}

func draftSectionTitle(id domain.SectionID) string {
	if id == domain.SummarySection {
		return "In short"
	}
	if t, ok := domain.RoleInstructionSectionTitle(id); ok {
		return t
	}
	for _, s := range domain.Sections {
		if s.ID == id {
			return s.Title
		}
	}
	return string(id)
}

// userText turns a domain error into a sentence for people, without its
// sentinel prefix ("conflict: ").
func userText(err error) string {
	msg := err.Error()
	for _, sentinel := range []error{domain.ErrConflict, domain.ErrForbidden, domain.ErrNotFound, domain.ErrUnauthenticated} {
		if errors.Is(err, sentinel) {
			msg = strings.Replace(msg, sentinel.Error()+": ", "", 1)
		}
	}
	if msg == "" {
		return msg
	}
	return strings.ToUpper(msg[:1]) + msg[1:] + "."
}

// addRoleParts adds what role instructions record beyond a main-context
// draft: their inputs, the active main context's freshness and the note
// saying who approves them.
func (dc draftContext) addRoleParts(out *DraftView, d domain.GeneratedDraft) {
	in := d.Inputs
	ri := &RoleInputsView{MainContextSections: []DraftSectionView{}, RoleFingerprint: in.RoleFingerprint, ReadingFingerprint: in.ReadingFingerprint, DependencyFingerprint: in.DependencyFingerprint}
	if m := in.MainContext; m != nil {
		ri.MainContext = MainContextRefView{Draft: m.Draft, ContentHash: m.ContentHash, SourceFingerprint: m.SourceFingerprint, PromptVersion: m.PromptVersion}
	}
	for _, h := range in.MainContextSections {
		ri.MainContextSections = append(ri.MainContextSections, DraftSectionView{ID: h.ID, Title: draftSectionTitle(h.ID), Hash: h.Hash})
	}
	out.RoleInputs = ri
	out.RoleNote = RoleNote(dc.snap.product, d, dc.snap.people)
	if a, ok := dc.activeMainContext(); ok {
		f := freshnessView(dc.freshness(a))
		out.MainContextFreshness = &f
	}
}

// requestSizeView words a request's size for the data notice.
func requestSizeView(c *domain.Catalog, size ai.RequestSize) *RequestSizeView {
	v := &RequestSizeView{Full: size.Full, Summaries: size.Summaries, Bytes: size.Bytes, Largest: []ItemShareView{}}
	parts := []string{countText(size.Full, "item", "items") + " in full"}
	if size.Summaries > 0 {
		parts = append(parts, fmt.Sprintf("%d as summaries", size.Summaries))
	}
	v.Text = strings.Join(append(parts, byteText(size.Bytes)), ", ")
	for _, s := range size.Largest {
		title := ""
		if it, ok := c.Item(s.ItemID); ok {
			title = it.Title
		}
		v.Largest = append(v.Largest, ItemShareView{ItemID: s.ItemID, Title: title, Bytes: s.Bytes, Percent: s.Percent,
			Text: fmt.Sprintf("%s is %d%% of this request", s.ItemID, s.Percent)})
	}
	return v
}

func countText(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// byteText gives a size in bytes, KB (1,024 bytes) or MB.
func byteText(n int) string {
	switch {
	case n < 1024:
		return countText(n, "byte", "bytes")
	case n < 1024*1024:
		return fmt.Sprintf("%d KB", int(math.Round(float64(n)/1024)))
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}
