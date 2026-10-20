package ai

import (
	"fmt"
	"regexp"
	"strings"

	"contexta/internal/domain"
)

var (
	// mentionPattern matches item IDs such as API-002 in free text.
	mentionPattern = regexp.MustCompile(`\b[A-Z][A-Z0-9]{1,9}-[0-9]{3,6}\b`)
	// citedVersionPattern matches version notes such as "v2" next to an ID.
	citedVersionPattern = regexp.MustCompile(`\bv[0-9]+\b`)
	numberPattern       = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)*`)
	codeSpanPattern     = regexp.MustCompile("`([^`\n]+)`")
)

// warnings notices what the checks do not reject. Each warning names the
// entry it is about, e.g. "backend.2" for the second paragraph of Backend.
func (t *MainContextTask) warnings(a domain.DraftAnswer) []domain.DraftWarning {
	var out []domain.DraftWarning
	cited := map[string]bool{}
	visit := func(section domain.SectionID, label string, ps []domain.Paragraph) {
		for i, p := range ps {
			entry := fmt.Sprintf("%s.%d", section, i+1)
			where := fmt.Sprintf("%s, paragraph %d", label, i+1)
			for _, id := range p.Sources {
				cited[id] = true
			}
			out = append(out, t.paragraphWarnings(section, entry, where, p)...)
		}
	}
	visit(domain.SummarySection, "In short", a.Summary)
	for _, s := range a.Sections {
		visit(s.ID, "Section "+t.sectionTitle[s.ID], s.Paragraphs)
	}
	for _, s := range t.Sources {
		if !cited[s.ItemID] {
			out = append(out, domain.DraftWarning{Kind: domain.WarningUncitedItem,
				Message: fmt.Sprintf("%s is not cited anywhere.", s.ItemID)})
		}
	}
	return out
}

func (t *MainContextTask) paragraphWarnings(section domain.SectionID, entry, where string, p domain.Paragraph) []domain.DraftWarning {
	var source strings.Builder
	inSection := false
	for _, id := range p.Sources {
		writeItemText(&source, t.items[id])
		if t.sectionOf[id] == section {
			inSection = true
		}
	}
	out := contentWarnings(entry, where, p, source.String(), t.conflicts)
	if section != domain.SummarySection && !inSection && len(p.Sources) > 0 {
		out = append(out, domain.DraftWarning{Entry: entry, Kind: domain.WarningOutOfScopeCitation,
			Message: fmt.Sprintf("%s cites only items from other sections.", where)})
	}
	return out
}

// contentWarnings notices numbers and code spans that none of an entry's
// cited items contain (sourceText is their text), and an entry naming only
// some of the values of a conflict it cites.
func contentWarnings(entry, where string, p domain.Paragraph, sourceText string, conflicts []domain.FactConflict) []domain.DraftWarning {
	var out []domain.DraftWarning
	warn := func(kind domain.WarningKind, format string, args ...any) {
		out = append(out, domain.DraftWarning{Entry: entry, Kind: kind, Message: fmt.Sprintf(format, args...)})
	}
	sourceNumbers := map[string]bool{}
	for _, n := range numberPattern.FindAllString(sourceText, -1) {
		sourceNumbers[n] = true
	}

	plain := mentionPattern.ReplaceAllString(p.Text, " ")
	plain = citedVersionPattern.ReplaceAllString(plain, " ")
	reported := map[string]bool{}
	for _, n := range numberPattern.FindAllString(plain, -1) {
		if !sourceNumbers[n] && !reported[n] {
			reported[n] = true
			warn(domain.WarningUnsupportedNumber, "%s states %s, which none of its cited items contain.", where, n)
		}
	}
	for _, m := range codeSpanPattern.FindAllStringSubmatch(p.Text, -1) {
		if code := m[1]; !strings.Contains(sourceText, code) && !reported["`"+code] {
			reported["`"+code] = true
			warn(domain.WarningUnsupportedCode, "%s uses the code %s, which none of its cited items contain.", where, quoteCode(code))
		}
	}

	text := normalize(p.Text)
	for _, cf := range conflicts {
		if !citesAny(p, cf) {
			continue
		}
		var named, missing []string
		seen := map[string]bool{}
		for _, cl := range cf.Claims {
			v := normalize(cl.Value)
			if v == "" || seen[v] {
				continue
			}
			seen[v] = true
			if containsWord(text, v) {
				named = append(named, cl.Value)
			} else {
				missing = append(missing, cl.Value)
			}
		}
		if len(named) > 0 && len(missing) > 0 {
			warn(domain.WarningConflictSide, "%s names %s for the conflicting fact %s but not %s.",
				where, strings.Join(named, ", "), cf.Key, strings.Join(missing, ", "))
		}
	}
	return out
}

// writeItemText collects the text of an item that a paragraph may repeat.
func writeItemText(b *strings.Builder, it domain.Item) {
	for _, s := range []string{it.ID, it.Title, it.Summary, it.Body} {
		b.WriteString(s)
		b.WriteByte('\n')
	}
	for _, f := range it.Facts {
		b.WriteString(f.Key + " = " + f.Value + "\n")
	}
	for _, s := range append(append([]string{}, it.Assumptions...), it.OpenQuestions...) {
		b.WriteString(s)
		b.WriteByte('\n')
	}
}

// writeSummaryText writes what a role request sends of an item it reads or
// depends on: no body and no assumptions.
func writeSummaryText(b *strings.Builder, it domain.Item) {
	for _, s := range []string{it.ID, it.Title, it.Summary} {
		b.WriteString(s)
		b.WriteByte('\n')
	}
	for _, f := range it.Facts {
		b.WriteString(f.Key + " = " + f.Value + "\n")
	}
	for _, s := range it.OpenQuestions {
		b.WriteString(s)
		b.WriteByte('\n')
	}
}

func citesAny(p domain.Paragraph, cf domain.FactConflict) bool {
	for _, cl := range cf.Claims {
		if domain.ContainsString(p.Sources, cl.ItemID) {
			return true
		}
	}
	return false
}

func normalize(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// containsWord reports whether text contains v with no letter or digit
// directly before or after it.
func containsWord(text, v string) bool {
	for start := 0; ; {
		i := strings.Index(text[start:], v)
		if i < 0 {
			return false
		}
		i += start
		end := i + len(v)
		if (i == 0 || !isWordByte(text[i-1])) && (end == len(text) || !isWordByte(text[end])) {
			return true
		}
		start = i + 1
	}
}

func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_'
}

// quoteCode shows a code span from the answer, shortened.
func quoteCode(code string) string {
	if r := []rune(code); len(r) > 60 {
		code = string(r[:60]) + "…"
	}
	return "`" + code + "`"
}
