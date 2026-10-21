package domain

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// A draft that isn't right is fixed in place. The reviewer selects entries
// by their reference ("summary.1", "backend.2", "requirements.3"), each
// with a note saying what is wrong, or marks them for removal. The AI
// rewrites only the entries to fix; Contexta builds the next revision
// itself, copying every other entry exactly. An outdated main-context draft
// is updated the same way, rewriting only the sections whose sources
// changed. See docs/05-one-draft-teams-role-scope.md, section 4.

// MaxNoteChars bounds a reviewer's note on one entry.
const MaxNoteChars = 500

// EntryRef names one AI-written entry of a revision: its section and its
// position from 1, e.g. "summary.1" or "requirements.3". Warnings use the
// same names. A reference is stable within a revision only: removing an
// entry renumbers the entries after it in the next one.
func EntryRef(section SectionID, i int) string {
	return string(section) + "." + strconv.Itoa(i+1)
}

// AnswerEntry is one AI-written entry with its reference.
type AnswerEntry struct {
	Ref     string
	Section SectionID
	Paragraph
}

// Entries lists every AI-written entry, "In short" first, then the sections
// in order.
func (a DraftAnswer) Entries() []AnswerEntry {
	var out []AnswerEntry
	for i, p := range a.Summary {
		out = append(out, AnswerEntry{Ref: EntryRef(SummarySection, i), Section: SummarySection, Paragraph: p})
	}
	for _, s := range a.Sections {
		for i, p := range s.Paragraphs {
			out = append(out, AnswerEntry{Ref: EntryRef(s.ID, i), Section: s.ID, Paragraph: p})
		}
	}
	return out
}

// Entry returns the entry with the reference.
func (a DraftAnswer) Entry(ref string) (AnswerEntry, bool) {
	for _, e := range a.Entries() {
		if e.Ref == ref {
			return e, true
		}
	}
	return AnswerEntry{}, false
}

// Section returns the section's paragraphs.
func (a DraftAnswer) Section(id SectionID) ([]Paragraph, bool) {
	if id == SummarySection {
		return a.Summary, true
	}
	for _, s := range a.Sections {
		if s.ID == id {
			return s.Paragraphs, true
		}
	}
	return nil, false
}

// EntryChange is what a reviewer asks for one entry: fix it, with a note
// saying what is wrong, or remove it.
type EntryChange struct {
	Ref    string
	Action EntryAction
	Note   string
}

// CheckEntryChanges checks a reviewer's selection against the revision's
// entries: at least one entry; each a reference to an entry of the answer,
// selected once; the action fix or remove; a note of 1–500 characters for a
// fix and at most 500 for a removal. It returns the changes with trimmed
// notes.
func (a DraftAnswer) CheckEntryChanges(changes []EntryChange) ([]EntryChange, error) {
	var errs ValidationError
	if len(changes) == 0 {
		errs.Add("entries", "select at least one entry to fix or remove")
		return nil, &errs
	}
	seen := map[string]bool{}
	out := make([]EntryChange, len(changes))
	for i, c := range changes {
		field := fmt.Sprintf("entries[%d]", i)
		c.Note = strings.TrimSpace(c.Note)
		out[i] = c
		if _, ok := a.Entry(c.Ref); !ok {
			errs.Addf(field+".ref", "%q is not an entry of this revision", safeRef(c.Ref))
		} else if seen[c.Ref] {
			errs.Addf(field+".ref", "%s is selected more than once", c.Ref)
		}
		seen[c.Ref] = true
		switch c.Action {
		case EntryFix:
			if c.Note == "" {
				errs.Add(field+".note", "is required: say what is wrong with the entry")
			}
		case EntryRemove:
		default:
			errs.Add(field+".action", "must be fix or remove")
		}
		if n := len([]rune(c.Note)); n > MaxNoteChars {
			errs.Addf(field+".note", "must be at most %d characters", MaxNoteChars)
		}
	}
	return out, errs.OrNil()
}

// safeRef repeats a reference from a request only when it is short.
func safeRef(ref string) string {
	if len(ref) > 60 {
		return ref[:60] + "…"
	}
	return ref
}

// Fixes returns the changes that the AI rewrites.
func Fixes(changes []EntryChange) []EntryChange {
	var out []EntryChange
	for _, c := range changes {
		if c.Action == EntryFix {
			out = append(out, c)
		}
	}
	return out
}

// ApplyEntryChanges builds the next revision's answer: each entry to fix
// replaced by its replacement, removed entries dropped, every other entry
// copied exactly. Sections keep their order, and a section may end up
// empty; the document checks decide whether that is allowed.
func (a DraftAnswer) ApplyEntryChanges(changes []EntryChange, replacements map[string]Paragraph) DraftAnswer {
	action := map[string]EntryAction{}
	for _, c := range changes {
		action[c.Ref] = c.Action
	}
	apply := func(section SectionID, ps []Paragraph) []Paragraph {
		out := []Paragraph{}
		for i, p := range ps {
			ref := EntryRef(section, i)
			switch action[ref] {
			case EntryRemove:
				continue
			case EntryFix:
				p = replacements[ref]
			}
			out = append(out, copyParagraph(p))
		}
		return out
	}
	next := DraftAnswer{}
	if a.Summary != nil {
		next.Summary = apply(SummarySection, a.Summary)
	}
	for _, s := range a.Sections {
		next.Sections = append(next.Sections, AnswerSection{ID: s.ID, Paragraphs: apply(s.ID, s.Paragraphs)})
	}
	return next
}

func copyParagraph(p Paragraph) Paragraph {
	return Paragraph{Text: p.Text, Sources: append([]string(nil), p.Sources...)}
}

// ChangedEntries records the selected entries as they were, for the
// revision history.
func (a DraftAnswer) ChangedEntries(changes []EntryChange) []RevisionEntry {
	out := make([]RevisionEntry, 0, len(changes))
	for _, c := range changes {
		e, _ := a.Entry(c.Ref)
		out = append(out, RevisionEntry{Ref: c.Ref, Action: c.Action, Note: c.Note, Before: copyParagraph(e.Paragraph)})
	}
	return out
}

// MentionedPerson returns the first person of people that text names: by
// the full name or email, ignoring case, by the person ID, or by one part
// of the name of at least three letters written as in the team list (so
// "Lena Park" is found in "ask Park" but not in "park the request").
// Agents are never matched. Notes sent to an AI provider must name nobody.
func MentionedPerson(text string, people []Person) (Person, bool) {
	lower := strings.ToLower(text)
	for _, p := range people {
		if p.Kind == ActorAgent {
			continue
		}
		name := strings.Join(strings.Fields(p.Name), " ")
		switch {
		case name != "" && containsWholeWord(lower, strings.ToLower(name)):
			return p, true
		case p.Email != "" && strings.Contains(lower, strings.ToLower(p.Email)):
			return p, true
		case p.ID != "" && containsWholeWord(lower, p.ID):
			return p, true
		}
		for _, part := range strings.Fields(name) {
			if len([]rune(part)) >= 3 && containsWholeWord(text, part) {
				return p, true
			}
		}
	}
	return Person{}, false
}

// containsWholeWord reports whether text contains word with no letter or
// digit directly before or after it.
func containsWholeWord(text, word string) bool {
	for start := 0; word != ""; {
		i := strings.Index(text[start:], word)
		if i < 0 {
			return false
		}
		i += start
		end := i + len(word)
		before, after := ' ', ' '
		if i > 0 {
			before = lastRune(text[:i])
		}
		if end < len(text) {
			after = firstRune(text[end:])
		}
		if !isWordRune(before) && !isWordRune(after) {
			return true
		}
		start = i + 1
	}
	return false
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

func firstRune(s string) rune {
	for _, r := range s {
		return r
	}
	return ' '
}

func lastRune(s string) rune {
	r := ' '
	for _, c := range s {
		r = c
	}
	return r
}

// SectionPlan says which main-context sections a new revision rewrites. "In
// short" is always rewritten and never listed.
type SectionPlan struct {
	Keep    []SectionID // copied exactly
	Rewrite []SectionID // their inputs changed, or they became covered
	Dropped []SectionID // no longer covered
}

// PlanSections compares the sections a main-context revision was written
// from with what a generation would send now: now fingerprints each section
// the AI writes, in display order, and sources lists every item sent. A
// section is kept when its inputs are unchanged and every item its
// paragraphs cite is still sent at the same version and content hash; it is
// rewritten otherwise, or when it became covered, and dropped when it is no
// longer covered. A draft that recorded no section inputs is rewritten in
// full.
func PlanSections(d GeneratedDraft, now []SectionHash, sources []DraftSource) SectionPlan {
	recorded := map[SectionID]string{}
	for _, h := range d.Inputs.SectionInputs {
		recorded[h.ID] = h.Hash
	}
	was := map[string]DraftSource{}
	for _, s := range d.Sources {
		was[s.ItemID] = s
	}
	is := map[string]DraftSource{}
	for _, s := range sources {
		is[s.ItemID] = s
	}
	unchanged := func(id string) bool {
		a, okA := was[id]
		b, okB := is[id]
		return okA && okB && a.Version == b.Version && a.ContentHash == b.ContentHash
	}

	var plan SectionPlan
	written := map[SectionID]bool{}
	for _, h := range now {
		written[h.ID] = true
		ps, had := d.Answer.Section(h.ID)
		keep := had && h.ID != SummarySection && recorded[h.ID] != "" && recorded[h.ID] == h.Hash
		for _, p := range ps {
			for _, id := range p.Sources {
				keep = keep && unchanged(id)
			}
		}
		if keep {
			plan.Keep = append(plan.Keep, h.ID)
		} else {
			plan.Rewrite = append(plan.Rewrite, h.ID)
		}
	}
	for _, s := range d.Answer.Sections {
		if !written[s.ID] {
			plan.Dropped = append(plan.Dropped, s.ID)
		}
	}
	return plan
}

// Kept returns the answer's sections the plan keeps, in the answer's order.
func (p SectionPlan) Kept(a DraftAnswer) map[SectionID][]Paragraph {
	keep := map[SectionID]bool{}
	for _, id := range p.Keep {
		keep[id] = true
	}
	out := map[SectionID][]Paragraph{}
	for _, s := range a.Sections {
		if keep[s.ID] {
			ps := make([]Paragraph, len(s.Paragraphs))
			for i, para := range s.Paragraphs {
				ps[i] = copyParagraph(para)
			}
			out[s.ID] = ps
		}
	}
	return out
}

// RewrittenEntries records, for an update's history, every entry of the
// sections it rewrote or dropped and of "In short", as they were.
func (p SectionPlan) RewrittenEntries(a DraftAnswer) []RevisionEntry {
	gone := map[SectionID]bool{SummarySection: true}
	for _, id := range append(append([]SectionID{}, p.Rewrite...), p.Dropped...) {
		gone[id] = true
	}
	var out []RevisionEntry
	for _, e := range a.Entries() {
		if gone[e.Section] {
			out = append(out, RevisionEntry{Ref: e.Ref, Action: EntryRewrite, Before: copyParagraph(e.Paragraph)})
		}
	}
	return out
}
