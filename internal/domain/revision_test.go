package domain_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"contexta/internal/domain"
)

// threeSections is a main-context answer with In short, two Backend
// paragraphs and one QA paragraph.
func threeSections() domain.DraftAnswer {
	return domain.DraftAnswer{
		Summary: []domain.Paragraph{{Text: "Bill pays bills.", Sources: []string{"API-001"}}},
		Sections: []domain.AnswerSection{
			{ID: domain.SectionBackend, Paragraphs: []domain.Paragraph{
				{Text: "The API takes payments.", Sources: []string{"API-001"}},
				{Text: "Payments are stored.", Sources: []string{"DB-001", "API-001"}},
			}},
			{ID: domain.SectionQA, Paragraphs: []domain.Paragraph{{Text: "QA checks payments.", Sources: []string{"QA-001"}}}},
		},
	}
}

func TestEntryReferences(t *testing.T) {
	a := threeSections()
	var refs []string
	for _, e := range a.Entries() {
		refs = append(refs, e.Ref)
	}
	if strings.Join(refs, " ") != "summary.1 backend.1 backend.2 qa_acceptance.1" {
		t.Fatalf("In short first, then each section's entries from 1: %v", refs)
	}
	if e, ok := a.Entry("backend.2"); !ok || e.Text != "Payments are stored." || e.Section != domain.SectionBackend {
		t.Fatalf("entry by reference: %+v", e)
	}
	if _, ok := a.Entry("backend.3"); ok {
		t.Fatal("no third Backend entry")
	}
	if domain.EntryRef(domain.RoleSectionRequirements, 2) != "requirements.3" {
		t.Fatal(domain.EntryRef(domain.RoleSectionRequirements, 2))
	}
}

func TestCheckEntryChanges(t *testing.T) {
	a := threeSections()
	changes, err := a.CheckEntryChanges([]domain.EntryChange{
		{Ref: "backend.1", Action: domain.EntryFix, Note: "  The API also refunds.  "},
		{Ref: "qa_acceptance.1", Action: domain.EntryRemove},
	})
	if err != nil || changes[0].Note != "The API also refunds." {
		t.Fatalf("a fix with a note and a removal without one: %+v %v", changes, err)
	}

	long := strings.Repeat("é", domain.MaxNoteChars+1)
	for name, tc := range map[string]struct {
		changes []domain.EntryChange
		field   string
	}{
		"nothing selected": {nil, "entries"},
		"unknown entry":    {[]domain.EntryChange{{Ref: "backend.9", Action: domain.EntryRemove}}, "entries[0].ref"},
		"selected twice": {[]domain.EntryChange{
			{Ref: "backend.1", Action: domain.EntryRemove}, {Ref: "backend.1", Action: domain.EntryFix, Note: "x"}}, "entries[1].ref"},
		"unknown action":   {[]domain.EntryChange{{Ref: "backend.1", Action: "rewrite"}}, "entries[0].action"},
		"fix without note": {[]domain.EntryChange{{Ref: "backend.1", Action: domain.EntryFix, Note: "   "}}, "entries[0].note"},
		"note too long":    {[]domain.EntryChange{{Ref: "backend.1", Action: domain.EntryFix, Note: long}}, "entries[0].note"},
	} {
		_, err := a.CheckEntryChanges(tc.changes)
		var verr *domain.ValidationError
		if !errors.As(err, &verr) || verr.Fields[0].Field != tc.field {
			t.Errorf("%s: want a 422 on %s, got %v", name, tc.field, err)
		}
	}
	if _, err := a.CheckEntryChanges([]domain.EntryChange{{Ref: "backend.1", Action: domain.EntryFix, Note: strings.Repeat("é", domain.MaxNoteChars)}}); err != nil {
		t.Fatalf("500 characters, not bytes, are allowed: %v", err)
	}
}

func TestApplyEntryChangesKeepsEveryOtherEntryExactly(t *testing.T) {
	a := threeSections()
	changes := []domain.EntryChange{
		{Ref: "backend.1", Action: domain.EntryFix, Note: "Mention refunds."},
		{Ref: "qa_acceptance.1", Action: domain.EntryRemove},
	}
	replacement := domain.Paragraph{Text: "The API takes payments and refunds.", Sources: []string{"API-001"}}
	next := a.ApplyEntryChanges(changes, map[string]domain.Paragraph{"backend.1": replacement})

	if fmt.Sprint(next.Summary) != fmt.Sprint(a.Summary) || next.Sections[0].Paragraphs[1].Text != a.Sections[0].Paragraphs[1].Text ||
		fmt.Sprint(next.Sections[0].Paragraphs[1].Sources) != fmt.Sprint(a.Sections[0].Paragraphs[1].Sources) {
		t.Fatalf("entries nobody selected are copied exactly: %+v", next)
	}
	if next.Sections[0].Paragraphs[0].Text != replacement.Text {
		t.Fatalf("the fixed entry is replaced in place: %+v", next.Sections[0])
	}
	if len(next.Sections) != 2 || next.Sections[1].ID != domain.SectionQA || len(next.Sections[1].Paragraphs) != 0 {
		t.Fatalf("a removed entry is dropped and the section stays, empty, for the checks to decide: %+v", next.Sections)
	}
	next.Summary[0].Sources[0] = "CHANGED"
	if a.Summary[0].Sources[0] != "API-001" {
		t.Fatal("the next revision never shares citations with the one before")
	}

	history := a.ChangedEntries(changes)
	if len(history) != 2 || history[0].Before.Text != "The API takes payments." || history[0].Note != "Mention refunds." ||
		history[1].Action != domain.EntryRemove || history[1].Before.Text != "QA checks payments." {
		t.Fatalf("the revision records the selected entries as they were: %+v", history)
	}
	if fixes := domain.Fixes(changes); len(fixes) != 1 || fixes[0].Ref != "backend.1" {
		t.Fatalf("only fixes go to the AI: %+v", fixes)
	}
}

func TestNotesNamingAMemberAreFound(t *testing.T) {
	people := []domain.Person{
		{ID: "maya-chen", Name: "Maya Chen", Email: "maya.chen@example.com", Kind: domain.ActorHuman},
		{ID: "lena-park", Name: "Lena Park", Email: "lena.park@example.com", Kind: domain.ActorHuman},
		{ID: "bo-li", Name: "Bo Li", Kind: domain.ActorHuman},
		{ID: "claude-code", Name: "Claude Code", Kind: domain.ActorAgent},
	}
	for note, want := range map[string]string{
		"As MAYA CHEN said, refunds are manual.":     "maya-chen",
		"Ask maya.chen@example.com about refunds.":   "maya-chen",
		"See maya-chen's comment.":                   "maya-chen",
		"Park wrote this rule.":                      "lena-park",
		"Maya disagrees.":                            "maya-chen",
		"Don't park the request; return 409.":        "",
		"Leeway of 2 seconds is not in the item.":    "",
		"Bo and Li are too short to be names alone.": "",
		"Claude wrote this entry.":                   "",
		"The timeout is wrong.":                      "",
	} {
		p, ok := domain.MentionedPerson(note, people)
		if got := map[bool]string{true: p.ID, false: ""}[ok]; got != want {
			t.Errorf("%q: want %q, got %q", note, want, got)
		}
	}
}

// planDraft is a main-context revision written from section inputs and
// sources, with threeSections as its answer.
func planDraft(inputs map[domain.SectionID]string) domain.GeneratedDraft {
	d := draftAt("MCD-004", domain.DraftApproved, at(10))
	d.Answer = threeSections()
	for _, id := range []domain.SectionID{domain.SectionBackend, domain.SectionQA} {
		if h, ok := inputs[id]; ok {
			d.Inputs.SectionInputs = append(d.Inputs.SectionInputs, domain.SectionHash{ID: id, Hash: h})
		}
	}
	d.Sources = []domain.DraftSource{
		{ItemID: "API-001", Version: 1, ContentHash: "a1", Section: domain.SectionBackend},
		{ItemID: "DB-001", Version: 1, ContentHash: "d1", Section: domain.SectionBackend},
		{ItemID: "QA-001", Version: 1, ContentHash: "q1", Section: domain.SectionQA},
	}
	return d
}

func TestPlanSections(t *testing.T) {
	d := planDraft(map[domain.SectionID]string{domain.SectionBackend: "b", domain.SectionQA: "q"})
	sources := append([]domain.DraftSource{}, d.Sources...)
	now := []domain.SectionHash{{ID: domain.SectionBackend, Hash: "b"}, {ID: domain.SectionQA, Hash: "q"}}
	plan := domain.PlanSections(d, now, sources)
	if fmt.Sprint(plan.Keep) != "[backend qa_acceptance]" || len(plan.Rewrite) != 0 || len(plan.Dropped) != 0 {
		t.Fatalf("unchanged inputs: every section is kept: %+v", plan)
	}
	kept := plan.Kept(d.Answer)
	if fmt.Sprint(kept[domain.SectionBackend]) != fmt.Sprint(d.Answer.Sections[0].Paragraphs) {
		t.Fatalf("kept sections are their paragraphs exactly: %+v", kept)
	}

	changed := []domain.SectionHash{{ID: domain.SectionBackend, Hash: "b2"}, {ID: domain.SectionQA, Hash: "q"}}
	plan = domain.PlanSections(d, changed, sources)
	if fmt.Sprint(plan.Keep) != "[qa_acceptance]" || fmt.Sprint(plan.Rewrite) != "[backend]" {
		t.Fatalf("a section whose inputs changed is rewritten: %+v", plan)
	}
	entries := plan.RewrittenEntries(d.Answer)
	var refs []string
	for _, e := range entries {
		refs = append(refs, e.Ref+"="+e.Before.Text)
		if e.Action != domain.EntryRewrite {
			t.Fatalf("an update rewrites: %+v", e)
		}
	}
	if strings.Join(refs, "|") != "summary.1=Bill pays bills.|backend.1=The API takes payments.|backend.2=Payments are stored." {
		t.Fatalf("an update records In short and the rewritten sections as they were: %v", refs)
	}

	// QA's own input is unchanged, but its paragraph cites an item whose
	// version changed: it is rewritten too.
	bumped := append([]domain.DraftSource{}, sources...)
	bumped[2].Version = 2
	plan = domain.PlanSections(d, changed, bumped)
	if len(plan.Keep) != 0 || fmt.Sprint(plan.Rewrite) != "[backend qa_acceptance]" {
		t.Fatalf("a section citing a changed item is rewritten: %+v", plan)
	}
	gone := sources[:2]
	plan = domain.PlanSections(d, now, gone)
	if fmt.Sprint(plan.Rewrite) != "[qa_acceptance]" {
		t.Fatalf("a section citing an item no longer sent is rewritten: %+v", plan)
	}

	covered := []domain.SectionHash{{ID: domain.SectionBusinessRule, Hash: "r"}, {ID: domain.SectionBackend, Hash: "b"}}
	plan = domain.PlanSections(d, covered, sources)
	if fmt.Sprint(plan.Keep) != "[backend]" || fmt.Sprint(plan.Rewrite) != "[business_rules]" || fmt.Sprint(plan.Dropped) != "[qa_acceptance]" {
		t.Fatalf("a newly covered section is written and one no longer covered is dropped: %+v", plan)
	}

	legacy := planDraft(nil)
	plan = domain.PlanSections(legacy, now, sources)
	if len(plan.Keep) != 0 || fmt.Sprint(plan.Rewrite) != "[backend qa_acceptance]" {
		t.Fatalf("a draft that recorded no section inputs is rewritten in full: %+v", plan)
	}
}
