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

// OpenDraftView is the newest draft when it isn't an approved version: its
// label (waiting for approval, outdated or rejected), its approvals, who is
// missing, and what the acting person may do.
type OpenDraftView struct {
	Draft       string                `json:"draft"`
	Label       domain.DraftLabel     `json:"label"`
	Freshness   FreshnessView         `json:"freshness"`
	Approvals   []ApprovalView        `json:"approvals"`
	Missing     []MissingApproverView `json:"missing"`
	Rejection   *RejectionView        `json:"rejection,omitempty"`
	Permissions DraftPermissions      `json:"permissions"`
}

// GenerateStatusView says whether the acting person can generate a new
// main-context draft now, and if not, why.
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

// DraftPermissions says what the acting person may do with a draft.
type DraftPermissions struct {
	CanApprove bool `json:"canApprove"`
	CanReject  bool `json:"canReject"`
	// Reason explains why the person can't approve, when they can't.
	Reason string `json:"reason,omitempty"`
	// Activates says that the person's approval would make the draft the
	// active main context, which starts generating role instructions.
	Activates bool `json:"activates,omitempty"`
	// RoleInstructions is the data notice for the role instructions that
	// approval would generate, set when Activates is.
	RoleInstructions *RoleNoticeView `json:"roleInstructions,omitempty"`
}

// RoleNoticeView is the data notice of the approval that makes a main
// context active: the role instructions it generates, and with what.
type RoleNoticeView struct {
	Enabled  bool   `json:"enabled"`
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
	Roles    int    `json:"roles"` // roles with approved context
}

// ReviewNote is shown with role instructions, which no person reviews.
func ReviewNote(mainContextDraft string) string {
	return "AI-written from the approved main context " + mainContextDraft + "; not reviewed by a person. " +
		"Regenerated automatically when a new main context becomes active."
}

// DraftSummary is one row of the history.
type DraftSummary struct {
	ID         string             `json:"id"`
	Kind       domain.DraftKind   `json:"kind"`
	Role       string             `json:"role,omitempty"`
	Status     domain.DraftStatus `json:"status"`
	Label      domain.DraftLabel  `json:"label"`
	Active     bool               `json:"active"`
	Freshness  FreshnessView      `json:"freshness"`
	CreatedAt  time.Time          `json:"createdAt"`
	CreatedBy  ActorRef           `json:"createdBy"`
	ApprovedAt *time.Time         `json:"approvedAt,omitempty"`
	Approvals  []ApprovalView     `json:"approvals"`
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
	RulesEngine  string           `json:"rulesEngine"`
	Permissions  DraftPermissions `json:"permissions"`
	Identity     string           `json:"identity"`
	IdentityNote string           `json:"identityNote"`

	// Role instructions only: what they were built from, the activation
	// that started them, the active main context's own freshness and the
	// note that no person reviewed them.
	RoleInputs           *RoleInputsView `json:"roleInputs,omitempty"`
	Trigger              *TriggerView    `json:"trigger,omitempty"`
	MainContextFreshness *FreshnessView  `json:"mainContextFreshness,omitempty"`
	ReviewNote           string          `json:"reviewNote,omitempty"`

	// RoleInstructions answers the approval that made a main context
	// active: the role instructions it started.
	RoleInstructions *RoleInstructionsStart `json:"roleInstructions,omitempty"`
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

// TriggerView is the activation, retry or restart that started generating
// role instructions.
type TriggerView struct {
	MainContextDraft string    `json:"mainContextDraft"`
	StartedBy        ActorRef  `json:"startedBy"`
	StartedAt        time.Time `json:"startedAt"`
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

func (dc draftContext) approvals(d domain.GeneratedDraft) []ApprovalView {
	v := views{dc.snap}
	out := []ApprovalView{}
	for _, a := range d.Approvals {
		out = append(out, ApprovalView{Person: v.person(a.PersonID), As: a.As, AsLabel: approverTitle(dc.snap.product, a.As), At: a.At})
	}
	return out
}

func (dc draftContext) missing(d domain.GeneratedDraft) []MissingApproverView {
	out := []MissingApproverView{}
	if d.Status != domain.DraftReady {
		return out
	}
	v := views{dc.snap}
	p := dc.snap.product
	for _, as := range d.MissingApprovers() {
		m := MissingApproverView{As: as, AsLabel: approverTitle(p, as)}
		var id string
		switch as {
		case domain.ApproverProductManager:
			id = p.ProductManagerID
		case domain.ApproverSupervisor:
			id = p.SupervisorID
		}
		if id != "" {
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

func (dc draftContext) permissions(d domain.GeneratedDraft, actorID string) DraftPermissions {
	var p DraftPermissions
	if _, err := dc.approveCheck(d, actorID); err == nil {
		p.CanApprove = true
	} else {
		p.Reason = userText(err)
	}
	p.CanReject = dc.rejectCheck(d, actorID) == nil
	if p.CanApprove && len(d.MissingApprovers()) == 1 {
		p.Activates = true
		p.RoleInstructions = &RoleNoticeView{Enabled: dc.ai.Enabled, Provider: dc.ai.Provider, Model: dc.ai.Model, Roles: len(dc.rolesWithContext())}
	}
	return p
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
		Label:       dc.label(d),
		Freshness:   freshnessView(dc.freshness(d)),
		Approvals:   dc.approvals(d),
		Missing:     dc.missing(d),
		Rejection:   dc.rejection(d),
		Permissions: dc.permissions(d, actorID),
	}
}

func (dc draftContext) draftSummary(d domain.GeneratedDraft, actorID string) DraftSummary {
	_, cannot := dc.approveCheck(d, actorID)
	active, ok := dc.history(d).Active()
	return DraftSummary{
		ID:         d.ID,
		Kind:       d.Kind,
		Role:       d.Role,
		Status:     d.Status,
		Label:      dc.label(d),
		Active:     ok && active.ID == d.ID,
		Freshness:  freshnessView(dc.freshness(d)),
		CreatedAt:  d.CreatedAt,
		CreatedBy:  views{dc.snap}.person(d.CreatedBy),
		ApprovedAt: d.ApprovedAt,
		Approvals:  dc.approvals(d),
		WrittenBy:  export.WrittenBy(d.Generation),
		CanApprove: cannot == nil,
	}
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
		Generation: GenerationView{
			Provider: d.Generation.Provider, Model: d.Generation.Model, ModelVersion: d.Generation.ModelVersion, PromptVersion: d.Generation.PromptVersion,
			Usage:      UsageView{Input: d.Generation.Usage.Input, Output: d.Generation.Usage.Output, Thinking: d.Generation.Usage.Thinking},
			DurationMs: d.Generation.DurationMs,
		},
		ContentHash:  d.ContentHash,
		Markdown:     d.Markdown,
		RulesEngine:  export.RulesEnginePart(d.Markdown),
		Permissions:  dc.permissions(d, actorID),
		Identity:     export.IdentitySimulated,
		IdentityNote: IdentityNote,
	}
	if d.Kind == domain.DraftMainContext {
		if err := domain.CheckMainContextApprovable(dc.history(d), d, dc.freshness(d)); err != nil {
			out.NotApprovable = userText(err)
		} else {
			out.Approvable = true
		}
	} else {
		out.NotApprovable = userText(errNoRoleApproval("approved"))
		dc.addRoleParts(&out, d)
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
// draft: their inputs, the activation that started them, the active main
// context's freshness and the review note.
func (dc draftContext) addRoleParts(out *DraftView, d domain.GeneratedDraft) {
	in := d.Inputs
	ri := &RoleInputsView{MainContextSections: []DraftSectionView{}, RoleFingerprint: in.RoleFingerprint, ReadingFingerprint: in.ReadingFingerprint, DependencyFingerprint: in.DependencyFingerprint}
	if m := in.MainContext; m != nil {
		ri.MainContext = MainContextRefView{Draft: m.Draft, ContentHash: m.ContentHash, SourceFingerprint: m.SourceFingerprint, PromptVersion: m.PromptVersion}
		out.ReviewNote = ReviewNote(m.Draft)
	}
	for _, h := range in.MainContextSections {
		ri.MainContextSections = append(ri.MainContextSections, DraftSectionView{ID: h.ID, Title: draftSectionTitle(h.ID), Hash: h.Hash})
	}
	out.RoleInputs = ri
	if t := d.Trigger; t != nil {
		out.Trigger = &TriggerView{MainContextDraft: t.MainContextDraft, StartedBy: views{dc.snap}.person(t.ApprovedBy), StartedAt: t.StartedAt}
	}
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
