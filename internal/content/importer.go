package content

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"contexta/internal/domain"
)

// MaxImportChars is the largest file that can be imported: the size limit of
// an item's body.
const MaxImportChars = 50_000

// ImportedDraft is the content read from an uploaded or pasted file. Parsing
// is deterministic: values come from the file's frontmatter or from simple
// Markdown rules, never from guessing. Anything the file does not say is left
// empty for the contributor to fill in.
type ImportedDraft struct {
	Title         string
	Summary       string
	Body          string
	Category      domain.Category
	Capability    string
	Platforms     []domain.Platform
	PlatformsSet  bool // the frontmatter lists platforms; an empty list means shared
	Epistemic     domain.Epistemic
	References    []domain.Reference
	Facts         []domain.Fact
	Assumptions   []string
	OpenQuestions []string
	Relations     []domain.Relation // declared in the frontmatter; Contexta proposes them to the product leads
	Warnings      []string
}

// importFrontmatter lists the frontmatter keys an import may set.
type importFrontmatter struct {
	Title         string         `yaml:"title"`
	Summary       string         `yaml:"summary"`
	Category      string         `yaml:"category"`
	Capability    string         `yaml:"capability"`
	Platforms     stringList     `yaml:"platforms"`
	Epistemic     string         `yaml:"epistemic"`
	References    []ReferenceDoc `yaml:"references"`
	Facts         []FactDoc      `yaml:"facts"`
	Assumptions   stringList     `yaml:"assumptions"`
	OpenQuestions stringList     `yaml:"open_questions"`
	Relations     []RelationDecl `yaml:"relations"`
}

// RelationDecl is a relationship declared in an imported file's frontmatter,
// such as `- { type: depends_on, target: API-002 }`. Pinned versions are
// set by Contexta, so any in the file are ignored.
type RelationDecl struct {
	Type          string `yaml:"type"`
	Target        string `yaml:"target"`
	PinnedVersion int    `yaml:"pinned_version"`
}

var importKeys = map[string]bool{
	"title": true, "summary": true, "category": true, "capability": true, "platforms": true, "epistemic": true,
	"references": true, "facts": true, "assumptions": true, "open_questions": true, "relations": true,
}

// controlledKeys are set by Contexta itself, so an import never takes them
// from the file, for example when re-importing an exported item.
var controlledKeys = map[string]bool{
	"id": true, "product": true, "owner": true, "version": true, "lifecycle": true, "provenance": true,
	"updated": true, "approved": true, "archived": true,
}

// stringList accepts a YAML list or a single value, so `platforms: ios`
// works as well as `platforms: [ios, android]`.
type stringList []string

func (l *stringList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		if v := strings.TrimSpace(n.Value); v != "" {
			*l = stringList{v}
		}
		return nil
	}
	var values []string
	if err := n.Decode(&values); err != nil {
		return err
	}
	*l = values
	return nil
}

// ParseImport reads one file. The name decides the format: .md, .markdown
// and .txt (or no name, for pasted text) are read as Markdown; .json, .yaml
// and .yml are kept verbatim in a fenced code block.
func ParseImport(name, text string) (ImportedDraft, error) {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\uFEFF")
	if strings.TrimSpace(text) == "" {
		return ImportedDraft{}, errors.New("the file is empty")
	}
	if !utf8.ValidString(text) {
		return ImportedDraft{}, errors.New("the file is not UTF-8 text")
	}
	if len(text) > MaxImportChars {
		return ImportedDraft{}, fmt.Errorf("the file has %d characters; split it into files of at most %d", len(text), MaxImportChars)
	}

	var d ImportedDraft
	switch ext := strings.ToLower(filepath.Ext(name)); ext {
	case "", ".md", ".markdown", ".txt":
		d = parseMarkdown(text)
	case ".json", ".yaml", ".yml":
		lang := strings.TrimPrefix(ext, ".")
		if lang == "yml" {
			lang = "yaml"
		}
		d.Body = "```" + lang + "\n" + strings.TrimSpace(text) + "\n```"
	default:
		return ImportedDraft{}, fmt.Errorf("%s files are not supported; use .md, .markdown, .txt, .json, .yaml or .yml", ext)
	}
	if len(d.Body) > MaxImportChars {
		return ImportedDraft{}, fmt.Errorf("the content is longer than %d characters; split it into smaller files", MaxImportChars)
	}

	if d.Title == "" {
		d.Title = titleFromFileName(name)
	}
	if d.Title == "" {
		d.warn("Add a title: the text has no title and no leading # heading.")
	}
	if len(d.Title) > 120 {
		d.Title = truncate(d.Title, 120)
		d.warn("The title was shortened to 120 characters.")
	}
	if d.Summary == "" {
		d.Summary = firstParagraph(d.Body)
	}
	if len(d.Summary) > 280 {
		d.Summary = truncate(d.Summary, 280)
		d.warn("The summary was shortened to 280 characters.")
	}
	if d.Summary == "" {
		d.warn("Add a summary: one or two sentences for lists and the main context.")
	}
	return d, nil
}

func (d *ImportedDraft) warn(msg string) { d.Warnings = append(d.Warnings, msg) }

func parseMarkdown(text string) ImportedDraft {
	var d ImportedDraft
	body := text
	if strings.HasPrefix(text, "---\n") {
		header, rest, err := splitFrontmatter([]byte(text))
		if err == nil {
			err = d.applyFrontmatter(header)
		}
		if err != nil {
			d.warn("The frontmatter could not be read (" + err.Error() + "), so the whole file is used as content.")
		} else {
			body = rest
		}
	}
	body = strings.TrimSpace(body)
	if d.Title == "" {
		if title, rest, ok := leadingHeading(body); ok {
			d.Title, body = title, rest
		}
	}
	d.Body = body
	return d
}

func (d *ImportedDraft) applyFrontmatter(header []byte) error {
	var keys map[string]any
	if err := yaml.Unmarshal(header, &keys); err != nil {
		return err
	}
	var fm importFrontmatter
	if err := yaml.Unmarshal(header, &fm); err != nil {
		return err
	}
	var ignored, unknown []string
	for k := range keys {
		switch {
		case importKeys[k]:
		case controlledKeys[k]:
			ignored = append(ignored, k)
		default:
			unknown = append(unknown, k)
		}
	}
	sort.Strings(ignored)
	sort.Strings(unknown)
	if len(ignored) > 0 {
		d.warn("Ignored " + strings.Join(ignored, ", ") + ": Contexta sets these itself.")
	}
	if len(unknown) > 0 {
		d.warn("Ignored unknown frontmatter keys: " + strings.Join(unknown, ", ") + ".")
	}

	d.Title = strings.TrimSpace(fm.Title)
	d.Summary = strings.Join(strings.Fields(fm.Summary), " ")
	d.Capability = strings.TrimSpace(fm.Capability)
	if c := domain.Category(strings.TrimSpace(fm.Category)); c != "" {
		if c.Valid() {
			d.Category = c
		} else {
			d.warn(fmt.Sprintf("Category %q is not a Contexta category; choose one.", c))
		}
	}
	for _, v := range fm.Platforms {
		p := domain.Platform(strings.ToLower(strings.TrimSpace(v)))
		if p.Valid() {
			d.Platforms = append(d.Platforms, p)
		} else {
			d.warn(fmt.Sprintf("Platform %q is not one of backend, frontend, android or ios, so it was dropped.", v))
		}
	}
	d.Platforms = domain.NormalizePlatforms(d.Platforms)
	_, d.PlatformsSet = keys["platforms"]
	if e := domain.Epistemic(strings.TrimSpace(fm.Epistemic)); e != "" {
		if e.Valid() {
			d.Epistemic = e
		} else {
			d.warn(fmt.Sprintf("Epistemic state %q is not decided, assumption or unresolved, so it was ignored.", e))
		}
	}
	for _, r := range fm.References {
		d.References = append(d.References, domain.Reference{Label: strings.TrimSpace(r.Label), URL: strings.TrimSpace(r.URL)})
	}
	for _, f := range fm.Facts {
		d.Facts = append(d.Facts, domain.Fact{Key: strings.TrimSpace(f.Key), Value: strings.TrimSpace(f.Value)})
	}
	d.Assumptions = trimmed(fm.Assumptions)
	d.OpenQuestions = trimmed(fm.OpenQuestions)
	for _, r := range fm.Relations {
		d.Relations = append(d.Relations, domain.Relation{
			Type:   domain.RelationType(strings.ToLower(strings.TrimSpace(r.Type))),
			Target: strings.ToUpper(strings.TrimSpace(r.Target)),
		})
	}
	return nil
}

// leadingHeading returns the text of a `# heading` on the first line, and the
// text after it.
func leadingHeading(body string) (string, string, bool) {
	first, rest, _ := strings.Cut(body, "\n")
	title, ok := strings.CutPrefix(strings.TrimSpace(first), "# ")
	title = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(title), "#"))
	if !ok || title == "" {
		return "", "", false
	}
	return title, strings.TrimSpace(rest), true
}

// firstParagraph returns the first block of prose, skipping headings, code
// blocks, tables, quotes, lists and HTML.
func firstParagraph(body string) string {
	var para []string
	inFence := false
	for _, line := range strings.Split(body, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
			if len(para) > 0 {
				break
			}
			continue
		}
		if inFence {
			continue
		}
		if t == "" || isBlockMarkup(t) {
			if len(para) > 0 {
				break
			}
			continue
		}
		para = append(para, t)
	}
	return strings.Join(strings.Fields(strings.Join(para, " ")), " ")
}

func isBlockMarkup(line string) bool {
	for _, prefix := range []string{"#", "|", ">", "<", "- ", "* ", "+ ", "---", "***", "==="} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	// Ordered list items such as "1. Step".
	digits := strings.TrimLeftFunc(line, unicode.IsDigit)
	return len(digits) < len(line) && (strings.HasPrefix(digits, ". ") || strings.HasPrefix(digits, ") "))
}

// titleFromFileName turns "payments-api_v2.md" into "Payments api v2".
func titleFromFileName(name string) string {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	if base == "." || base == "/" {
		return ""
	}
	words := strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(base))
	if len(words) == 0 {
		return ""
	}
	title := strings.Join(words, " ")
	r, size := utf8.DecodeRuneInString(title)
	return string(unicode.ToUpper(r)) + title[size:]
}

// truncate shortens s to at most max bytes at a word boundary, ending with "…".
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	const ellipsis = "…"
	cut := max - len(ellipsis)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	if i := strings.LastIndexByte(s[:cut], ' '); i > cut/2 {
		cut = i
	}
	return strings.TrimRight(s[:cut], " ,.;:") + ellipsis
}

func trimmed(values []string) []string {
	var out []string
	for _, v := range values {
		if t := strings.TrimSpace(v); t != "" {
			out = append(out, t)
		}
	}
	return out
}
