package export

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"contexta/internal/domain"
)

const (
	// SourceAIApproved marks an export of an approved AI-written document.
	SourceAIApproved = "ai-approved"
	// StatusActive means the document has an active, approved version.
	StatusActive = "active"
	// FreshnessOutdated: approved context changed after the version was made.
	FreshnessOutdated = "outdated"
	// RulesEngineMarker labels the parts of an AI document that Contexta
	// wrote itself.
	RulesEngineMarker = "From the rules engine"
)

// MainContextDraftInput is everything a main-context draft is rendered from:
// the state the request was built from and the checked answer.
type MainContextDraftInput struct {
	Catalog     *domain.Catalog // main at generation time
	MainContext domain.MainContext
	Answer      domain.DraftAnswer
	Generation  domain.GenerationInfo // the latest revision written with AI
	People      map[string]domain.Person
	Revision    int    // the draft's revision; 0 or 1 for the first
	BasedOn     string // the active version whose unchanged sections were copied, if any
}

// MainContextDraft renders a main-context draft as the Markdown people
// review and that is exported, unchanged, once approved. The AI wrote "In
// short" and the covered sections; everything under "From the rules engine"
// (capabilities, key facts, findings, uncovered sections and sources) is
// written by Contexta from the same items.
func MainContextDraft(in MainContextDraftInput) string {
	mc := in.MainContext
	p := in.Catalog.Product()
	n := names{catalog: in.Catalog, people: in.People}
	version := map[string]int{}
	for _, s := range mc.Sources {
		version[s.ItemID] = s.Version
	}

	var b bytes.Buffer
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	g := in.Generation
	w("# %s: main context\n\n", inline(p.Name))
	if in.Revision <= 1 && in.BasedOn == "" {
		w("> **AI-written.** %s / %s wrote the paragraphs below from %d approved, merged %s (rules-engine revision %d) with the prompt %s. ",
			g.Provider, g.ModelVersion, len(mc.Sources), pluralWord(len(mc.Sources), "item", "items"), mc.Revision, g.PromptVersion)
	} else {
		w("> **AI-written** from %d approved, merged %s (rules-engine revision %d). The latest paragraphs were written by %s / %s with the prompt %s. ",
			len(mc.Sources), pluralWord(len(mc.Sources), "item", "items"), mc.Revision, g.Provider, g.ModelVersion, g.PromptVersion)
		if in.BasedOn != "" {
			w("Sections whose items didn't change are copied from %s. ", in.BasedOn)
		}
		if in.Revision > 1 {
			w("This is revision %d: paragraphs nobody asked to change are kept exactly as they were. ", in.Revision)
		}
	}
	w("Each paragraph ends with the items it comes from. Parts marked **%s** were written by Contexta without AI. ", RulesEngineMarker)
	w("The frontmatter says whether this version is approved and current.\n\n")

	paragraphs := func(ps []domain.Paragraph) {
		for _, para := range ps {
			cites := make([]string, len(para.Sources))
			for i, id := range para.Sources {
				cites[i] = fmt.Sprintf("%s v%d", id, version[id])
			}
			w("%s [%s]\n\n", strings.TrimSpace(para.Text), strings.Join(cites, ", "))
		}
	}
	w("## In short\n\n")
	paragraphs(in.Answer.Summary)
	for _, s := range in.Answer.Sections {
		w("## %s\n\n", sectionTitle(s.ID))
		paragraphs(s.Paragraphs)
	}

	w("## %s\n\n", RulesEngineMarker)
	w("Contexta wrote this part from the same approved items, without AI. Values that disagree are listed as conflicts, never resolved, and nothing missing is filled in.\n\n")

	w("### Capabilities\n\n")
	if len(mc.Capabilities) == 0 {
		w("None defined.\n\n")
	} else {
		for _, cp := range mc.Capabilities {
			if len(cp.ItemIDs) == 0 {
				w("- **%s**: no approved context\n", inline(cp.Name))
			} else {
				w("- **%s**: %s\n", inline(cp.Name), strings.Join(cp.ItemIDs, ", "))
			}
		}
		w("\n")
	}

	conflicting := map[string]bool{}
	for _, cf := range mc.Conflicts {
		conflicting[cf.Key] = true
	}
	w("### Key facts\n\n")
	facts := 0
	for _, it := range in.Catalog.ActiveItems() {
		for _, f := range it.Facts {
			note := ""
			if conflicting[f.Key] {
				note = " · conflict, see below"
			}
			w("- `%s` = %s (%s v%d%s)\n", f.Key, inline(f.Value), it.ID, it.Version, note)
			facts++
		}
	}
	if facts == 0 {
		w("None.\n")
	}
	w("\n")

	var gaps []domain.Gap
	for _, g := range mc.Gaps {
		if g.Kind != domain.GapEmptySection {
			gaps = append(gaps, g)
		}
	}
	writeFindings(&b, n, "###", mc.Conflicts, mc.Assumptions, mc.OpenQuestions, gaps, mc.StaleLinks)

	cov := mc.Coverage()
	w("### Not covered yet\n\n")
	if len(cov.Missing) == 0 {
		w("None: every section has approved context.\n\n")
	} else {
		w("No approved context exists for these sections. Nothing about them is inferred.\n\n")
		for _, id := range cov.Missing {
			w("- %s\n", sectionTitle(id))
		}
		w("\n")
	}

	w("### Sources\n\n")
	w("| Item | Title | Version | Content hash |\n|---|---|---|---|\n")
	for _, s := range mc.Sources {
		w("| %s | %s | %d | `%s` |\n", s.ItemID, cell(n.title(s.ItemID)), s.Version, s.ContentHash)
	}
	return b.String()
}

// RulesEnginePart returns the part of a main-context draft's Markdown that
// Contexta wrote without AI, below its "From the rules engine" heading, or
// "" when there is none.
func RulesEnginePart(markdown string) string {
	heading := "## " + RulesEngineMarker + "\n"
	i := strings.Index(markdown, "\n"+heading)
	if i < 0 {
		return ""
	}
	return strings.TrimLeft(markdown[i+1+len(heading):], "\n")
}

// DocumentInput is an approved version to export.
type DocumentInput struct {
	Product    domain.Product
	Draft      domain.GeneratedDraft // approved
	ActiveID   string                // the active version; Draft is superseded when they differ
	Freshness  domain.Freshness      // computed at export time
	ExportedAt time.Time
}

// ApprovedMainContext exports an approved main-context version: frontmatter,
// a warning when it is outdated or superseded, then its Markdown exactly as
// approved.
func ApprovedMainContext(in DocumentInput) ([]byte, error) {
	d := in.Draft
	if d.Status != domain.DraftApproved || d.ApprovedAt == nil {
		return nil, fmt.Errorf("export %s: only approved versions are exported", d.ID)
	}
	active := d.ID == in.ActiveID
	sources := make([]string, len(d.Sources))
	for i, s := range d.Sources {
		sources[i] = itemRef(s.ItemID, s.Version)
	}
	sections := make([]sectionHash, len(d.Sections))
	for i, s := range d.Sections {
		sections[i] = sectionHash{ID: string(s.ID), Hash: s.Hash}
	}
	approvedAt := d.ApprovedAt.UTC()

	var b bytes.Buffer
	if err := writeFrontmatter(&b, frontmatter{
		Contexta:          "main-context",
		Format:            Format,
		Product:           in.Product.ID,
		Source:            SourceAIApproved,
		Draft:             d.ID,
		Revision:          d.Revision,
		Active:            &active,
		Freshness:         freshnessText(in.Freshness),
		OutdatedReasons:   in.Freshness.Reasons,
		ApprovedBy:        ApprovedBy(d),
		ApprovedAt:        &approvedAt,
		Identity:          IdentitySimulated,
		SourceRevision:    d.Inputs.SourceRevision,
		SourceFingerprint: d.Inputs.SourceFingerprint,
		ContentHash:       d.ContentHash,
		Sections:          sections,
		Sources:           sources,
		WrittenBy:         WrittenBy(d.Generation),
		ExportedAt:        in.ExportedAt.UTC(),
	}); err != nil {
		return nil, err
	}
	if !active {
		fmt.Fprintf(&b, "> **Superseded.** This is %s, approved %s. The active version is %s; use it unless you need this one.\n\n",
			d.ID, approvedAt.Format("2006-01-02"), in.ActiveID)
	}
	if !in.Freshness.Current {
		fmt.Fprintf(&b, "> **Outdated.** Approved context changed after this version was generated: %s. Ask for a current version before relying on it.\n\n",
			strings.Join(in.Freshness.Reasons, "; "))
	}
	b.WriteString(d.Markdown)
	return b.Bytes(), nil
}

// ApprovedBy lists the approvals of a draft's current revision as
// "person-id (capacity)".
func ApprovedBy(d domain.GeneratedDraft) []string {
	approvals := d.CurrentApprovals()
	out := make([]string, len(approvals))
	for i, a := range approvals {
		out[i] = fmt.Sprintf("%s (%s)", a.PersonID, approverLabel(a.As))
	}
	return out
}

func approverLabel(as domain.ApproverRole) string {
	switch as {
	case domain.ApproverProductManager:
		return "Product Manager"
	case domain.ApproverSupervisor:
		return "supervisor"
	}
	return string(as)
}

// approverKey names a capacity in role-instruction exports:
// product_manager or engineering_manager (the supervisor holds the
// Engineering Manager role).
func approverKey(as domain.ApproverRole) string {
	if as == domain.ApproverSupervisor {
		return "engineering_manager"
	}
	return string(as)
}

// WrittenBy names what wrote an AI document: provider, model version and
// prompt version.
func WrittenBy(g domain.GenerationInfo) string {
	return g.Provider + " / " + g.ModelVersion + " / " + g.PromptVersion
}

func freshnessText(f domain.Freshness) string {
	if f.Current {
		return FreshnessCurrent
	}
	return FreshnessOutdated
}

type sectionHash struct {
	ID   string `yaml:"id" json:"id"`
	Hash string `yaml:"hash" json:"hash"`
}
