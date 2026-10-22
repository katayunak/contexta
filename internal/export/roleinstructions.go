package export

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"contexta/internal/domain"
)

// RoleInstructionsDraftInput is everything role instructions are rendered
// from: the state the request was built from and the checked answer.
type RoleInstructionsDraftInput struct {
	Catalog     *domain.Catalog // main at generation time
	Scope       domain.RoleScope
	MainContext domain.GeneratedDraft // the active main-context version they were built from
	Sections    []domain.SectionHash  // the relevant sections (S) of that version
	Sources     []domain.DraftSource  // R, N, D and the items cited in S, with their scope
	Answer      domain.DraftAnswer
	Generation  domain.GenerationInfo // the latest revision written with AI
	People      map[string]domain.Person
	// Approver names who approves the role's instructions: its team's
	// supervisor, e.g. "Engineering Manager".
	Approver string
	Revision int // the draft's revision; 0 or 1 for the first
}

// RoleInstructionsDraft renders role instructions as the Markdown that is
// reviewed and, once approved, exported unchanged. The AI wrote the entries of the six
// sections; everything under "From the rules engine" (the findings with
// owners, the fixed rule for missing information and the sources) is written
// by Contexta.
func RoleInstructionsDraft(in RoleInstructionsDraftInput) string {
	sc := in.Scope
	p := in.Catalog.Product()
	n := names{catalog: in.Catalog, people: in.People}
	version := map[string]int{}
	for _, s := range in.Sources {
		version[s.ItemID] = s.Version
	}

	var b bytes.Buffer
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	g := in.Generation
	w("# %s: %s instructions\n\n", inline(p.Name), inline(sc.Role.Name))
	approver := in.Approver
	if approver == "" {
		approver = "role's team supervisor"
	}
	w("> **AI-written from the approved main context %s; approved by the %s before it is exported.** ", in.MainContext.ID, inline(approver))
	w("%s / %s wrote the entries below with the prompt %s, from %d approved, merged %s selected for this role. ",
		g.Provider, g.ModelVersion, g.PromptVersion, len(in.Sources), pluralWord(len(in.Sources), "item", "items"))
	if in.Revision > 1 {
		w("This is revision %d: entries nobody asked to change are kept exactly as they were. ", in.Revision)
	}
	w("Each entry ends with the items it comes from. ")
	w("Parts marked **%s** were written by Contexta without AI. The frontmatter says who approved these instructions and whether they are current.\n\n", RulesEngineMarker)

	for _, s := range in.Answer.Sections {
		title, _ := domain.RoleInstructionSectionTitle(s.ID)
		w("## %s\n\n", title)
		if len(s.Paragraphs) == 0 {
			w("Nothing in the approved context for this role.\n\n")
			continue
		}
		for _, e := range s.Paragraphs {
			cites := make([]string, len(e.Sources))
			for i, id := range e.Sources {
				cites[i] = fmt.Sprintf("%s v%d", id, version[id])
			}
			w("- %s [%s]\n", inline(e.Text), strings.Join(cites, ", "))
		}
		w("\n")
	}

	w("## %s\n\n", RulesEngineMarker)
	w("Contexta wrote this part from the same approved items, without AI. Values that disagree are listed as conflicts, never resolved, and nothing missing is filled in.\n\n")

	f := sc.Findings
	w("### Conflicts, assumptions and open questions\n\n")
	writeFindings(&b, n, "####", f.Conflicts, f.Assumptions, f.OpenQuestions, f.Gaps, f.StaleLinks)

	w("### When information is missing, ambiguous or contradictory\n\n%s\n\n", MissingInformationRule)

	w("### Sources\n\n")
	w("Built from the main context %s (content hash `%s`).", in.MainContext.ID, in.MainContext.ContentHash)
	if len(in.Sections) == 0 {
		w(" None of its sections relate to this role.\n\n")
	} else {
		parts := make([]string, len(in.Sections))
		for i, h := range in.Sections {
			parts[i] = fmt.Sprintf("%s `%s`", sectionTitle(h.ID), h.Hash)
		}
		w(" Sections used: %s.\n\n", strings.Join(parts, ", "))
	}
	w("| Item | Title | Version | Content hash | Owner | Scope |\n|---|---|---|---|---|---|\n")
	for _, s := range in.Sources {
		owner := ""
		if it, ok := in.Catalog.Item(s.ItemID); ok {
			owner = n.owner(it.Owner)
		}
		w("| %s | %s | %d | `%s` | %s | %s |\n", s.ItemID, cell(n.title(s.ItemID)), s.Version, s.ContentHash, cell(owner), scopeLabel(s.Scope))
	}
	return b.String()
}

func scopeLabel(scope string) string {
	if scope == "main_context_section" {
		return "main context"
	}
	return scope
}

// RoleDocumentInput is approved role instructions to export.
type RoleDocumentInput struct {
	Product domain.Product
	Draft   domain.GeneratedDraft // approved role instructions
	// Freshness is the draft's own: current while it was built from the
	// active main context.
	Freshness domain.Freshness
	// MainContextFreshness is the active main context's freshness.
	MainContextFreshness domain.Freshness
	ExportedAt           time.Time
}

// RoleApproval is the approval of role instructions' current revision, as
// exported: who, in which capacity and when.
func RoleApproval(d domain.GeneratedDraft) (person, as string, at time.Time, ok bool) {
	for _, a := range d.CurrentApprovals() {
		return a.PersonID, approverKey(a.As), a.At.UTC(), true
	}
	return "", "", time.Time{}, false
}

// ApprovedRoleInstructions exports approved role instructions: frontmatter
// saying they were AI-written from the approved main context and who
// approved them, warnings when they or the main context are outdated, then
// their Markdown exactly as approved.
func ApprovedRoleInstructions(in RoleDocumentInput) ([]byte, error) {
	d := in.Draft
	person, as, at, approved := RoleApproval(d)
	if d.Kind != domain.DraftRoleInstructions || d.Status != domain.DraftApproved || d.Inputs.MainContext == nil || !approved {
		return nil, fmt.Errorf("export %s: only approved role instructions are exported", d.ID)
	}
	mc := d.Inputs.MainContext
	role, reads, deps := recordedGroups(d)
	sections := []sectionHash{}
	for _, h := range d.Inputs.MainContextSections {
		sections = append(sections, sectionHash{ID: string(h.ID), Hash: h.Hash})
	}
	approvedAt := d.ApprovedAt.UTC()

	var b bytes.Buffer
	if err := writeFrontmatter(&b, frontmatter{
		Contexta:                   "role-instructions",
		Format:                     Format,
		Product:                    in.Product.ID,
		Role:                       d.Role,
		Source:                     SourceAIApproved,
		Draft:                      d.ID,
		Revision:                   d.Revision,
		GeneratedFrom:              mc.Draft,
		Freshness:                  freshnessText(in.Freshness),
		OutdatedReasons:            in.Freshness.Reasons,
		MainContextFreshness:       freshnessText(in.MainContextFreshness),
		MainContextOutdatedReasons: in.MainContextFreshness.Reasons,
		ApprovedBy:                 &approvalRef{Person: person, As: as, At: at},
		ApprovedAt:                 &approvedAt,
		Identity:                   IdentitySimulated,
		ContentHash:                d.ContentHash,
		MainContext:                &mainContextRef{Draft: mc.Draft, ContentHash: mc.ContentHash, SourceFingerprint: mc.SourceFingerprint},
		MainContextSections:        sections,
		RoleContext:                role,
		Reads:                      reads,
		Dependencies:               deps,
		WrittenBy:                  WrittenBy(d.Generation),
		ExportedAt:                 in.ExportedAt.UTC(),
	}); err != nil {
		return nil, err
	}
	if !in.Freshness.Current {
		fmt.Fprintf(&b, "> **Outdated.** %s. These instructions follow an earlier main context; ask for a current export before relying on them.\n\n",
			strings.Join(in.Freshness.Reasons, "; "))
	}
	if in.Freshness.Current && !in.MainContextFreshness.Current {
		fmt.Fprintf(&b, "> **The main context is outdated.** Approved context changed after %s was generated: %s. "+
			"These instructions follow %s; ask for a current export before relying on what changed.\n\n",
			mc.Draft, strings.Join(in.MainContextFreshness.Reasons, "; "), mc.Draft)
	}
	b.WriteString(d.Markdown)
	return b.Bytes(), nil
}
