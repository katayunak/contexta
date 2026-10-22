// Package export renders a product's derived documents as Markdown files
// with YAML frontmatter, plus a JSON manifest listing them, so a team can
// commit them next to its code and point coding agents at them.
//
// A document with an approved, AI-written version is exported exactly as
// approved, with its freshness in the frontmatter. Until a version is
// approved, the export is the rules engine's view, labelled as such. The
// output depends only on the input: the same state and export time always
// give the same bytes.
package export

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"contexta/internal/domain"
)

const (
	// Format is the version of the export format, recorded in every file.
	// Format 2 added the revision of AI documents and the approval of role
	// instructions, and renamed the rules engine's revision to
	// source_revision.
	Format = 2
	// IdentitySimulated says approvals were recorded against the "acting as"
	// person, which Contexta cannot verify without sign-in.
	IdentitySimulated = "simulated"
	// SourceRulesEngine marks an export built by the rules engine, not an
	// approved AI document.
	SourceRulesEngine = "rules-engine"
	// StatusNone means no version of a document has been approved yet.
	StatusNone = "none"
	// FreshnessCurrent: the export matches the product's current state.
	FreshnessCurrent = "current"

	// RulesEngineTitle labels every rules-engine export.
	RulesEngineTitle = "Rules-engine view (not an approved AI document)"
)

// MissingInformationRule tells an agent what to do when the context does not
// answer its question.
const MissingInformationRule = "Don't guess. If something you need is not here or in the cited items, stop and ask (owners listed in Sources). " +
	"If sources disagree, don't pick one; ask. Treat assumptions as unconfirmed. " +
	"If this file is marked outdated, ask for a current export before relying on it."

func MainContextFileName(productID string) string { return productID + "-main-context.md" }

func RoleFileName(productID, roleID string) string {
	return productID + "-" + roleID + "-instructions.md"
}

func ManifestFileName(productID string) string { return productID + "-contexta-manifest.json" }

// writtenBy names what wrote a rules-engine export.
func writtenBy(generator string) string { return SourceRulesEngine + " / " + generator }

// frontmatter is the YAML header of every export. Fields that do not apply
// to a document are left out.
type frontmatter struct {
	Contexta        string   `yaml:"contexta"`
	Format          int      `yaml:"format"`
	Product         string   `yaml:"product"`
	Role            string   `yaml:"role,omitempty"`
	Source          string   `yaml:"source"`
	Draft           string   `yaml:"draft,omitempty"`
	Revision        int      `yaml:"revision,omitempty"`       // the AI document's revision
	GeneratedFrom   string   `yaml:"generated_from,omitempty"` // role instructions: the main context they were built from
	Active          *bool    `yaml:"active,omitempty"`
	Freshness       string   `yaml:"freshness"`
	OutdatedReasons []string `yaml:"outdated_reasons,flow"`
	// The active main context's own freshness, next to role instructions.
	MainContextFreshness       string   `yaml:"main_context_freshness,omitempty"`
	MainContextOutdatedReasons []string `yaml:"main_context_outdated_reasons,omitempty,flow"`
	// ApprovedBy lists the main context's approvals as "person-id
	// (capacity)", or holds the one approvalRef of role instructions.
	ApprovedBy          any             `yaml:"approved_by,omitempty,flow"`
	ApprovedAt          *time.Time      `yaml:"approved_at,omitempty"`
	Identity            string          `yaml:"identity"`
	SourceRevision      int             `yaml:"source_revision,omitempty"` // the rules engine's revision
	SourceFingerprint   string          `yaml:"source_fingerprint,omitempty"`
	ContentHash         string          `yaml:"content_hash,omitempty"`
	MainContext         *mainContextRef `yaml:"main_context,omitempty,flow"`
	MainContextSections []sectionHash   `yaml:"main_context_sections,omitempty,flow"`
	Sections            []sectionHash   `yaml:"sections,omitempty,flow"`
	Coverage            *coverage       `yaml:"coverage,omitempty,flow"`
	Sources             []string        `yaml:"sources,omitempty,flow"`
	RoleContext         *itemGroup      `yaml:"role_context,omitempty,flow"`
	Reads               *itemGroup      `yaml:"reads,omitempty,flow"`
	Dependencies        *itemGroup      `yaml:"dependencies,omitempty,flow"`
	WrittenBy           string          `yaml:"written_by"`
	ExportedAt          time.Time       `yaml:"exported_at"`
}

// approvalRef is the approval of role instructions: who, in which
// capacity (engineering_manager or product_manager) and when.
type approvalRef struct {
	Person string    `yaml:"person" json:"person"`
	As     string    `yaml:"as" json:"as"`
	At     time.Time `yaml:"at" json:"at"`
}

// mainContextRef names the main-context version role instructions were
// built from.
type mainContextRef struct {
	Draft             string `yaml:"draft" json:"draft"`
	ContentHash       string `yaml:"content_hash" json:"content_hash"`
	SourceFingerprint string `yaml:"source_fingerprint" json:"source_fingerprint"`
}

type coverage struct {
	Covered int `yaml:"covered" json:"covered"`
	Total   int `yaml:"total" json:"total"`
}

type itemGroup struct {
	Fingerprint string   `yaml:"fingerprint" json:"fingerprint"`
	Items       []string `yaml:"items" json:"items"`
}

func writeFrontmatter(b *bytes.Buffer, fm frontmatter) error {
	if fm.OutdatedReasons == nil {
		fm.OutdatedReasons = []string{}
	}
	header, err := yaml.Marshal(fm)
	if err != nil {
		return err
	}
	b.WriteString("---\n")
	b.Write(header)
	b.WriteString("---\n\n")
	return nil
}

// itemRef is the compact form of an item version, e.g. BR-002@3.
func itemRef(id string, version int) string { return fmt.Sprintf("%s@%d", id, version) }

// inline collapses whitespace so user text stays on one Markdown line.
func inline(s string) string { return strings.Join(strings.Fields(s), " ") }

// cell makes user text safe inside a Markdown table cell.
func cell(s string) string { return strings.ReplaceAll(inline(s), "|", `\|`) }

var platformLabels = map[domain.Platform]string{
	domain.PlatformBackend:  "Backend",
	domain.PlatformFrontend: "Frontend",
	domain.PlatformAndroid:  "Android",
	domain.PlatformIOS:      "iOS",
}

func platformsText(ps []domain.Platform) string {
	if len(ps) == 0 {
		return "shared by every platform"
	}
	labels := make([]string, len(ps))
	for i, p := range ps {
		if l, ok := platformLabels[p]; ok {
			labels[i] = l
		} else {
			labels[i] = string(p)
		}
	}
	return strings.Join(labels, ", ")
}

func sectionTitle(id domain.SectionID) string {
	for _, s := range domain.Sections {
		if s.ID == id {
			return s.Title
		}
	}
	return string(id)
}

// names resolves the people and items an export mentions.
type names struct {
	catalog *domain.Catalog
	people  map[string]domain.Person
}

func (n names) person(id string) string {
	if p, ok := n.people[id]; ok {
		return p.Name
	}
	return id
}

func (n names) owner(o domain.Owner) string {
	name := n.person(o.PersonID)
	if r, ok := n.catalog.Product().Role(o.RoleID); ok {
		return name + " (" + r.Name + ")"
	}
	return name
}

func (n names) title(itemID string) string {
	if it, ok := n.catalog.Item(itemID); ok {
		return inline(it.Title)
	}
	return itemID
}

func (n names) capability(id string) string {
	if id == "" {
		return "whole product"
	}
	if c, ok := n.catalog.Product().Capability(id); ok {
		return c.Name
	}
	return id
}

// writeFindings writes conflicts, assumptions, open questions, missing
// information and stale relationships, each with an explicit "None." so an
// agent never mistakes a missing list for an unknown one.
func writeFindings(b *bytes.Buffer, n names, level string, conflicts []domain.FactConflict, assumptions, questions []domain.ContextNote, gaps []domain.Gap, stale []domain.Link) {
	w := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	none := func(empty bool) bool {
		if empty {
			w("None.\n\n")
		}
		return empty
	}

	w("%s Conflicts\n\n", level)
	if !none(len(conflicts) == 0) {
		w("Approved items state different values. Contexta does not pick one; the owners must decide.\n\n")
		for _, cf := range conflicts {
			claims := make([]string, len(cf.Claims))
			for i, cl := range cf.Claims {
				claims[i] = fmt.Sprintf("%q in %s v%d (%s)", inline(cl.Value), cl.ItemID, cl.Version, n.title(cl.ItemID))
			}
			w("- `%s`: %s\n", cf.Key, strings.Join(claims, "; "))
		}
		w("\n")
	}

	notes := func(title string, list []domain.ContextNote) {
		w("%s %s\n\n", level, title)
		if none(len(list) == 0) {
			return
		}
		for _, note := range list {
			w("- %s (%s): %s Owner: %s.\n", note.ItemID, inline(note.ItemTitle), inline(note.Text), n.person(note.OwnerID))
		}
		w("\n")
	}
	notes("Assumptions", assumptions)
	notes("Open questions", questions)

	w("%s Missing information\n\n", level)
	if !none(len(gaps) == 0) {
		for _, g := range gaps {
			w("- %s\n", inline(g.Message))
		}
		w("\n")
	}

	w("%s Stale relationships\n\n", level)
	if !none(len(stale) == 0) {
		for _, l := range stale {
			w("- %s\n", l.StaleReason())
		}
		w("\n")
	}
}

// writeEntry writes one item as a heading, its summary and its details.
func writeEntry(b *bytes.Buffer, n names, it domain.Item, extra ...string) {
	w := func(format string, args ...any) { fmt.Fprintf(b, format, args...) }
	w("### %s · %s (v%d)\n\n", it.ID, inline(it.Title), it.Version)
	w("%s\n\n", inline(it.Summary))
	w("- Category: %s · Capability: %s · Platforms: %s\n", it.Category.Info().Label, n.capability(it.Capability), platformsText(it.Platforms))
	if it.Epistemic != domain.EpistemicDecided {
		w("- Certainty: %s\n", it.Epistemic)
	}
	for _, line := range extra {
		w("- %s\n", line)
	}
	if len(it.Facts) > 0 {
		w("- Facts:\n")
		for _, f := range it.Facts {
			w("  - `%s` = %s\n", f.Key, inline(f.Value))
		}
	}
	w("\n")
}
