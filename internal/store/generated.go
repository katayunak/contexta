package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"contexta/internal/domain"
)

// Generated drafts: one JSON file per draft in generated/, e.g.
// generated/MCD-004.json or generated/RID-002.json. Files are never deleted,
// and the file of an approved main-context draft or of generated role
// instructions is never written again. The latest role-instruction batch is
// role-instructions.json in the product's directory.

type generatedRecord struct {
	ID          string           `json:"id"`
	ProductID   string           `json:"productId"`
	Kind        string           `json:"kind"`
	Role        string           `json:"role,omitempty"`
	Status      string           `json:"status"`
	CreatedAt   time.Time        `json:"createdAt"`
	CreatedBy   string           `json:"createdBy"`
	Inputs      inputsRecord     `json:"inputs"`
	Sources     []draftSource    `json:"sources"`
	Sections    []sectionHash    `json:"sections"`
	ContentHash string           `json:"contentHash"`
	Findings    findingsRecord   `json:"findings"`
	Generation  generationInfo   `json:"generation"`
	Answer      answerRecord     `json:"answer"`
	Warnings    []warningRecord  `json:"warnings"`
	Markdown    string           `json:"markdown"`
	Approvals   []approvalRecord `json:"approvals"`
	ApprovedAt  *time.Time       `json:"approvedAt,omitempty"`
	Rejection   *rejectionRecord `json:"rejection,omitempty"`
	Trigger     *triggerRecord   `json:"trigger,omitempty"`
}

type inputsRecord struct {
	SourceFingerprint     string          `json:"sourceFingerprint"`
	SourceRevision        int             `json:"sourceRevision"`
	MainContext           *mainContextRef `json:"mainContext,omitempty"`
	MainContextSections   []sectionHash   `json:"mainContextSections,omitempty"`
	RoleFingerprint       string          `json:"roleFingerprint,omitempty"`
	ReadingFingerprint    string          `json:"readingFingerprint,omitempty"`
	DependencyFingerprint string          `json:"dependencyFingerprint,omitempty"`
}

type mainContextRef struct {
	Draft             string `json:"draft"`
	ContentHash       string `json:"contentHash"`
	SourceFingerprint string `json:"sourceFingerprint"`
	PromptVersion     string `json:"promptVersion"`
}

type triggerRecord struct {
	MainContextDraft string    `json:"mainContextDraft"`
	ApprovedBy       string    `json:"approvedBy"`
	StartedAt        time.Time `json:"startedAt"`
}

type draftSource struct {
	ItemID      string `json:"itemId"`
	Version     int    `json:"version"`
	ContentHash string `json:"contentHash"`
	Scope       string `json:"scope,omitempty"`
}

type sectionHash struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
}

type findingsRecord struct {
	Conflicts     []conflictRecord `json:"conflicts"`
	Gaps          []gapRecord      `json:"gaps"`
	Assumptions   []noteRecord     `json:"assumptions"`
	OpenQuestions []noteRecord     `json:"openQuestions"`
	StaleLinks    []linkRecord     `json:"staleLinks"`
}

type conflictRecord struct {
	Key    string        `json:"key"`
	Claims []claimRecord `json:"claims"`
}

type claimRecord struct {
	ItemID  string `json:"itemId"`
	Version int    `json:"version"`
	Value   string `json:"value"`
}

type gapRecord struct {
	Kind         string `json:"kind"`
	Section      string `json:"section,omitempty"`
	CapabilityID string `json:"capabilityId,omitempty"`
	ItemID       string `json:"itemId,omitempty"`
	Message      string `json:"message"`
}

type noteRecord struct {
	ItemID    string `json:"itemId"`
	ItemTitle string `json:"itemTitle"`
	OwnerID   string `json:"ownerId"`
	Text      string `json:"text"`
}

type linkRecord struct {
	From           string `json:"from"`
	To             string `json:"to"`
	Type           string `json:"type"`
	PinnedVersion  int    `json:"pinnedVersion"`
	CurrentVersion int    `json:"currentVersion"`
}

type generationInfo struct {
	Provider      string      `json:"provider"`
	Model         string      `json:"model"`
	ModelVersion  string      `json:"modelVersion"`
	PromptVersion string      `json:"promptVersion"`
	Usage         usageRecord `json:"usage"`
	DurationMs    int64       `json:"durationMs"`
}

type usageRecord struct {
	Input    int `json:"input"`
	Output   int `json:"output"`
	Thinking int `json:"thinking"`
}

type answerRecord struct {
	Summary  []paragraphRecord     `json:"summary"`
	Sections []answerSectionRecord `json:"sections"`
}

type answerSectionRecord struct {
	ID         string            `json:"id"`
	Paragraphs []paragraphRecord `json:"paragraphs"`
}

type paragraphRecord struct {
	Text    string   `json:"text"`
	Sources []string `json:"sources"`
}

type warningRecord struct {
	Entry   string `json:"entry,omitempty"`
	Kind    string `json:"kind"`
	Message string `json:"message"`
}

type approvalRecord struct {
	PersonID string    `json:"personId"`
	As       string    `json:"as"`
	At       time.Time `json:"at"`
}

type rejectionRecord struct {
	PersonID string    `json:"personId"`
	At       time.Time `json:"at"`
	Feedback string    `json:"feedback"`
}

func (s *FS) generatedDir(productID string) (string, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "generated"), nil
}

// GeneratedDrafts returns every draft of the product, ordered by ID.
func (s *FS) GeneratedDrafts(ctx context.Context, productID string) ([]domain.GeneratedDraft, error) {
	dir, err := s.generatedDir(productID)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []domain.GeneratedDraft
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if e.IsDir() || !ok || !domain.ValidItemID(id) {
			continue
		}
		d, err := s.readDraft(productID, filepath.Join(dir, e.Name()), id)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// GeneratedDraft returns one draft.
func (s *FS) GeneratedDraft(ctx context.Context, productID, id string) (domain.GeneratedDraft, error) {
	dir, err := s.generatedDir(productID)
	if err != nil {
		return domain.GeneratedDraft{}, err
	}
	if !domain.ValidItemID(id) {
		return domain.GeneratedDraft{}, fmt.Errorf("draft %q: %w", id, domain.ErrNotFound)
	}
	return s.readDraft(productID, filepath.Join(dir, id+".json"), id)
}

func (s *FS) readDraft(productID, path, id string) (domain.GeneratedDraft, error) {
	var rec generatedRecord
	ok, err := readJSON(path, &rec)
	if err != nil {
		return domain.GeneratedDraft{}, err
	}
	if !ok {
		return domain.GeneratedDraft{}, fmt.Errorf("draft %q: %w", id, domain.ErrNotFound)
	}
	d := rec.toDomain()
	if d.ID != id || d.ProductID != productID {
		return domain.GeneratedDraft{}, fmt.Errorf("%s: id %q and product %q must match the file's location", path, d.ID, d.ProductID)
	}
	if err := d.Validate(); err != nil {
		return domain.GeneratedDraft{}, fmt.Errorf("%s: %w", path, err)
	}
	return d, nil
}

// SaveGeneratedDraft writes a draft as one file. It refuses to overwrite an
// approved main-context draft or generated role instructions: they never
// change.
func (s *FS) SaveGeneratedDraft(ctx context.Context, d domain.GeneratedDraft) error {
	dir, err := s.generatedDir(d.ProductID)
	if err != nil {
		return err
	}
	if err := d.Validate(); err != nil {
		return err
	}
	path := filepath.Join(dir, d.ID+".json")
	var existing generatedRecord
	ok, err := readJSON(path, &existing)
	if err != nil {
		return err
	}
	if ok && domain.DraftStatus(existing.Status).Final() {
		return fmt.Errorf("%w: %s is %s and never changes", domain.ErrConflict, d.ID, existing.Status)
	}
	return writeJSON(path, generatedFromDomain(d))
}

func generatedFromDomain(d domain.GeneratedDraft) generatedRecord {
	rec := generatedRecord{
		ID: d.ID, ProductID: d.ProductID, Kind: string(d.Kind), Role: d.Role, Status: string(d.Status),
		CreatedAt: d.CreatedAt.UTC(), CreatedBy: d.CreatedBy,
		Inputs:      inputsFromDomain(d.Inputs),
		Sources:     []draftSource{},
		Sections:    []sectionHash{},
		ContentHash: d.ContentHash,
		Findings: findingsRecord{
			Conflicts: []conflictRecord{}, Gaps: []gapRecord{}, Assumptions: []noteRecord{}, OpenQuestions: []noteRecord{}, StaleLinks: []linkRecord{},
		},
		Generation: generationInfo{
			Provider: d.Generation.Provider, Model: d.Generation.Model, ModelVersion: d.Generation.ModelVersion, PromptVersion: d.Generation.PromptVersion,
			Usage:      usageRecord{Input: d.Generation.Usage.Input, Output: d.Generation.Usage.Output, Thinking: d.Generation.Usage.Thinking},
			DurationMs: d.Generation.DurationMs,
		},
		Answer:    answerRecord{Summary: paragraphRecords(d.Answer.Summary), Sections: []answerSectionRecord{}},
		Warnings:  []warningRecord{},
		Markdown:  d.Markdown,
		Approvals: []approvalRecord{},
	}
	for _, src := range d.Sources {
		rec.Sources = append(rec.Sources, draftSource{ItemID: src.ItemID, Version: src.Version, ContentHash: src.ContentHash, Scope: src.Scope})
	}
	for _, h := range d.Sections {
		rec.Sections = append(rec.Sections, sectionHash{ID: string(h.ID), Hash: h.Hash})
	}
	f := d.Findings
	for _, cf := range f.Conflicts {
		cr := conflictRecord{Key: cf.Key, Claims: []claimRecord{}}
		for _, cl := range cf.Claims {
			cr.Claims = append(cr.Claims, claimRecord{ItemID: cl.ItemID, Version: cl.Version, Value: cl.Value})
		}
		rec.Findings.Conflicts = append(rec.Findings.Conflicts, cr)
	}
	for _, g := range f.Gaps {
		rec.Findings.Gaps = append(rec.Findings.Gaps, gapRecord{Kind: string(g.Kind), Section: string(g.Section), CapabilityID: g.CapabilityID, ItemID: g.ItemID, Message: g.Message})
	}
	note := func(n domain.ContextNote) noteRecord {
		return noteRecord{ItemID: n.ItemID, ItemTitle: n.ItemTitle, OwnerID: n.OwnerID, Text: n.Text}
	}
	for _, n := range f.Assumptions {
		rec.Findings.Assumptions = append(rec.Findings.Assumptions, note(n))
	}
	for _, n := range f.OpenQuestions {
		rec.Findings.OpenQuestions = append(rec.Findings.OpenQuestions, note(n))
	}
	for _, l := range f.StaleLinks {
		rec.Findings.StaleLinks = append(rec.Findings.StaleLinks, linkRecord{From: l.From, To: l.To, Type: string(l.Type), PinnedVersion: l.PinnedVersion, CurrentVersion: l.CurrentVersion})
	}
	for _, s := range d.Answer.Sections {
		rec.Answer.Sections = append(rec.Answer.Sections, answerSectionRecord{ID: string(s.ID), Paragraphs: paragraphRecords(s.Paragraphs)})
	}
	for _, w := range d.Warnings {
		rec.Warnings = append(rec.Warnings, warningRecord{Entry: w.Entry, Kind: string(w.Kind), Message: w.Message})
	}
	for _, a := range d.Approvals {
		rec.Approvals = append(rec.Approvals, approvalRecord{PersonID: a.PersonID, As: string(a.As), At: a.At.UTC()})
	}
	if d.ApprovedAt != nil {
		at := d.ApprovedAt.UTC()
		rec.ApprovedAt = &at
	}
	if d.Rejection != nil {
		rec.Rejection = &rejectionRecord{PersonID: d.Rejection.PersonID, At: d.Rejection.At.UTC(), Feedback: d.Rejection.Feedback}
	}
	if d.Trigger != nil {
		rec.Trigger = &triggerRecord{MainContextDraft: d.Trigger.MainContextDraft, ApprovedBy: d.Trigger.ApprovedBy, StartedAt: d.Trigger.StartedAt.UTC()}
	}
	return rec
}

func inputsFromDomain(in domain.DraftInputs) inputsRecord {
	rec := inputsRecord{
		SourceFingerprint: in.SourceFingerprint, SourceRevision: in.SourceRevision,
		RoleFingerprint: in.RoleFingerprint, ReadingFingerprint: in.ReadingFingerprint, DependencyFingerprint: in.DependencyFingerprint,
	}
	if m := in.MainContext; m != nil {
		rec.MainContext = &mainContextRef{Draft: m.Draft, ContentHash: m.ContentHash, SourceFingerprint: m.SourceFingerprint, PromptVersion: m.PromptVersion}
		rec.MainContextSections = []sectionHash{}
	}
	for _, h := range in.MainContextSections {
		rec.MainContextSections = append(rec.MainContextSections, sectionHash{ID: string(h.ID), Hash: h.Hash})
	}
	return rec
}

func (rec inputsRecord) toDomain() domain.DraftInputs {
	in := domain.DraftInputs{
		SourceFingerprint: rec.SourceFingerprint, SourceRevision: rec.SourceRevision,
		RoleFingerprint: rec.RoleFingerprint, ReadingFingerprint: rec.ReadingFingerprint, DependencyFingerprint: rec.DependencyFingerprint,
	}
	if m := rec.MainContext; m != nil {
		in.MainContext = &domain.MainContextRef{Draft: m.Draft, ContentHash: m.ContentHash, SourceFingerprint: m.SourceFingerprint, PromptVersion: m.PromptVersion}
	}
	for _, h := range rec.MainContextSections {
		in.MainContextSections = append(in.MainContextSections, domain.SectionHash{ID: domain.SectionID(h.ID), Hash: h.Hash})
	}
	return in
}

func paragraphRecords(ps []domain.Paragraph) []paragraphRecord {
	out := []paragraphRecord{}
	for _, p := range ps {
		out = append(out, paragraphRecord{Text: p.Text, Sources: append([]string{}, p.Sources...)})
	}
	return out
}

func (rec generatedRecord) toDomain() domain.GeneratedDraft {
	d := domain.GeneratedDraft{
		ID: rec.ID, ProductID: rec.ProductID, Kind: domain.DraftKind(rec.Kind), Role: rec.Role, Status: domain.DraftStatus(rec.Status),
		CreatedAt: rec.CreatedAt, CreatedBy: rec.CreatedBy,
		Inputs:      rec.Inputs.toDomain(),
		ContentHash: rec.ContentHash,
		Generation: domain.GenerationInfo{
			Provider: rec.Generation.Provider, Model: rec.Generation.Model, ModelVersion: rec.Generation.ModelVersion, PromptVersion: rec.Generation.PromptVersion,
			Usage:      domain.Usage{Input: rec.Generation.Usage.Input, Output: rec.Generation.Usage.Output, Thinking: rec.Generation.Usage.Thinking},
			DurationMs: rec.Generation.DurationMs,
		},
		Answer:     domain.DraftAnswer{Summary: domainParagraphs(rec.Answer.Summary)},
		Markdown:   rec.Markdown,
		ApprovedAt: rec.ApprovedAt,
	}
	for _, src := range rec.Sources {
		d.Sources = append(d.Sources, domain.DraftSource{ItemID: src.ItemID, Version: src.Version, ContentHash: src.ContentHash, Scope: src.Scope})
	}
	for _, h := range rec.Sections {
		d.Sections = append(d.Sections, domain.SectionHash{ID: domain.SectionID(h.ID), Hash: h.Hash})
	}
	for _, cf := range rec.Findings.Conflicts {
		fc := domain.FactConflict{Key: cf.Key}
		for _, cl := range cf.Claims {
			fc.Claims = append(fc.Claims, domain.FactClaim{ItemID: cl.ItemID, Version: cl.Version, Value: cl.Value})
		}
		d.Findings.Conflicts = append(d.Findings.Conflicts, fc)
	}
	for _, g := range rec.Findings.Gaps {
		d.Findings.Gaps = append(d.Findings.Gaps, domain.Gap{Kind: domain.GapKind(g.Kind), Section: domain.SectionID(g.Section), CapabilityID: g.CapabilityID, ItemID: g.ItemID, Message: g.Message})
	}
	note := func(n noteRecord) domain.ContextNote {
		return domain.ContextNote{ItemID: n.ItemID, ItemTitle: n.ItemTitle, OwnerID: n.OwnerID, Text: n.Text}
	}
	for _, n := range rec.Findings.Assumptions {
		d.Findings.Assumptions = append(d.Findings.Assumptions, note(n))
	}
	for _, n := range rec.Findings.OpenQuestions {
		d.Findings.OpenQuestions = append(d.Findings.OpenQuestions, note(n))
	}
	for _, l := range rec.Findings.StaleLinks {
		d.Findings.StaleLinks = append(d.Findings.StaleLinks, domain.Link{From: l.From, To: l.To, Type: domain.RelationType(l.Type), PinnedVersion: l.PinnedVersion, CurrentVersion: l.CurrentVersion, Stale: true})
	}
	for _, s := range rec.Answer.Sections {
		d.Answer.Sections = append(d.Answer.Sections, domain.AnswerSection{ID: domain.SectionID(s.ID), Paragraphs: domainParagraphs(s.Paragraphs)})
	}
	for _, w := range rec.Warnings {
		d.Warnings = append(d.Warnings, domain.DraftWarning{Entry: w.Entry, Kind: domain.WarningKind(w.Kind), Message: w.Message})
	}
	for _, a := range rec.Approvals {
		d.Approvals = append(d.Approvals, domain.Approval{PersonID: a.PersonID, As: domain.ApproverRole(a.As), At: a.At})
	}
	if rec.Rejection != nil {
		d.Rejection = &domain.Rejection{PersonID: rec.Rejection.PersonID, At: rec.Rejection.At, Feedback: rec.Rejection.Feedback}
	}
	if rec.Trigger != nil {
		d.Trigger = &domain.RoleTrigger{MainContextDraft: rec.Trigger.MainContextDraft, ApprovedBy: rec.Trigger.ApprovedBy, StartedAt: rec.Trigger.StartedAt}
	}
	return d
}

func domainParagraphs(ps []paragraphRecord) []domain.Paragraph {
	var out []domain.Paragraph
	for _, p := range ps {
		out = append(out, domain.Paragraph{Text: p.Text, Sources: p.Sources})
	}
	return out
}

type roleBatchRecord struct {
	MainContextDraft string                 `json:"mainContextDraft"`
	StartedAt        time.Time              `json:"startedAt"`
	StartedBy        string                 `json:"startedBy"`
	Roles            []roleBatchEntryRecord `json:"roles"`
}

type roleBatchEntryRecord struct {
	Role   string     `json:"role"`
	Status string     `json:"status"`
	Kind   string     `json:"kind,omitempty"`
	Draft  string     `json:"draft,omitempty"`
	At     *time.Time `json:"at,omitempty"`
}

func (s *FS) roleBatchPath(productID string) (string, error) {
	dir, err := s.productDir(productID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "role-instructions.json"), nil
}

// RoleBatch returns the product's latest role-instruction batch, or nil
// before the first one.
func (s *FS) RoleBatch(ctx context.Context, productID string) (*domain.RoleBatch, error) {
	path, err := s.roleBatchPath(productID)
	if err != nil {
		return nil, err
	}
	var rec roleBatchRecord
	ok, err := readJSON(path, &rec)
	if err != nil || !ok {
		return nil, err
	}
	b := domain.RoleBatch{MainContextDraft: rec.MainContextDraft, StartedAt: rec.StartedAt, StartedBy: rec.StartedBy}
	for _, e := range rec.Roles {
		b.Roles = append(b.Roles, domain.RoleBatchEntry{Role: e.Role, Status: domain.RoleBatchStatus(e.Status), Kind: e.Kind, Draft: e.Draft, At: e.At})
	}
	if err := b.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &b, nil
}

// SaveRoleBatch replaces the product's batch record in one atomic write.
func (s *FS) SaveRoleBatch(ctx context.Context, productID string, b domain.RoleBatch) error {
	if err := b.Validate(); err != nil {
		return err
	}
	path, err := s.roleBatchPath(productID)
	if err != nil {
		return err
	}
	rec := roleBatchRecord{MainContextDraft: b.MainContextDraft, StartedAt: b.StartedAt.UTC(), StartedBy: b.StartedBy, Roles: []roleBatchEntryRecord{}}
	for _, e := range b.Roles {
		er := roleBatchEntryRecord{Role: e.Role, Status: string(e.Status), Kind: e.Kind, Draft: e.Draft}
		if e.At != nil {
			at := e.At.UTC()
			er.At = &at
		}
		rec.Roles = append(rec.Roles, er)
	}
	return writeJSON(path, rec)
}
