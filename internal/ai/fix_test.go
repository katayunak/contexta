package ai_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"contexta/internal/ai"
	"contexta/internal/domain"
)

// currentAnswer is a checked main-context answer for backendProduct: In
// short, one Business rules paragraph and two Backend paragraphs.
func currentAnswer() domain.DraftAnswer {
	return domain.DraftAnswer{
		Summary: []domain.Paragraph{{Text: "Bill pays household bills.", Sources: []string{"BR-001"}}},
		Sections: []domain.AnswerSection{
			{ID: domain.SectionBusinessRule, Paragraphs: []domain.Paragraph{{Text: "Refunds are an open question.", Sources: []string{"BR-001"}}}},
			{ID: domain.SectionBackend, Paragraphs: []domain.Paragraph{
				{Text: "Payments go through the API.", Sources: []string{"API-001"}},
				{Text: "KEEP-THIS: the architecture is in ARCH-001.", Sources: []string{"ARCH-001"}},
			}},
		},
	}
}

func TestMainContextRevisionKeepsSections(t *testing.T) {
	c := backendProduct()
	mc := domain.MainContextGenerator{}.Generate(c)
	full := task(t, c)
	kept := map[domain.SectionID][]domain.Paragraph{domain.SectionBusinessRule: currentAnswer().Sections[0].Paragraphs}
	tk, ok, err := ai.NewMainContextRevision(c, mc, kept)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if fmt.Sprint(tk.Sections) != "[backend]" || fmt.Sprint(tk.All) != "[business_rules backend]" {
		t.Fatalf("the AI writes the sections not kept: %v of %v", tk.Sections, tk.All)
	}
	if fmt.Sprint(tk.SectionInputs) != fmt.Sprint(full.SectionInputs) || len(tk.SectionInputs) != 2 {
		t.Fatalf("keeping a section doesn't change what its inputs are: %v %v", tk.SectionInputs, full.SectionInputs)
	}
	for _, s := range tk.Sources {
		if s.Section == "" {
			t.Fatalf("every source records its section: %+v", s)
		}
	}
	if !strings.Contains(tk.Request.Prompt, `"keep":[{"text":"Refunds are an open question.","sources":["BR-001"]}]`) ||
		!strings.Contains(tk.Request.Prompt, `Sections with "keep" are already written`) || !strings.Contains(tk.Request.Prompt, "BR-001 body text.") {
		t.Fatalf("kept sections are sent as they are, read-only, with their items:\n%s", tk.Request.Prompt)
	}
	if tk.Request.Task != "main-context-v2" || !strings.Contains(tk.Request.System, "`keep`") {
		t.Fatalf("prompt v2 describes kept sections: %s", tk.Request.Task)
	}
	var schema struct {
		Properties struct {
			Sections struct {
				Items struct {
					Properties struct {
						ID struct {
							Enum []string `json:"enum"`
						} `json:"id"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"sections"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(tk.Request.Schema, &schema); err != nil || fmt.Sprint(schema.Properties.Sections.Items.Properties.ID.Enum) != "[backend]" {
		t.Fatalf("only the sections to write can be answered: %s", tk.Request.Schema)
	}

	answer := `{"summary": [{"text": "Bill pays bills.", "sources": ["BR-001"]}],
	 "sections": [{"id": "backend", "paragraphs": [{"text": "API-001 depends on ARCH-001.", "sources": ["API-001", "ARCH-001"]}]}]}`
	a, _, err := tk.Check(json.RawMessage(answer))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Sections) != 2 || fmt.Sprint(a.Sections[0]) != fmt.Sprint(currentAnswer().Sections[0]) || a.Sections[1].ID != domain.SectionBackend {
		t.Fatalf("the document holds the kept section exactly, in display order: %+v", a.Sections)
	}
	rewritten := `{"summary": [{"text": "Bill.", "sources": ["BR-001"]}], "sections": [
	 {"id": "business_rules", "paragraphs": [{"text": "Changed.", "sources": ["BR-001"]}]},
	 {"id": "backend", "paragraphs": [{"text": "API.", "sources": ["API-001"]}]}]}`
	if _, _, err := tk.Check(json.RawMessage(rewritten)); err == nil || !strings.Contains(strings.Join(checksOf(err), " "), "Section business_rules is not one of the sections to write.") {
		t.Fatalf("a kept section can't be rewritten: %v", err)
	}

	echo, err := ai.Echo(tk.Request)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(echo), `"business_rules"`) {
		t.Fatalf("the fake writes only the sections to write: %s", echo)
	}
	if _, _, err := tk.Check(echo); err != nil {
		t.Fatalf("the fake's revision passes the checks: %v", err)
	}

	all := map[domain.SectionID][]domain.Paragraph{
		domain.SectionBusinessRule: currentAnswer().Sections[0].Paragraphs,
		domain.SectionBackend:      currentAnswer().Sections[1].Paragraphs,
	}
	summaryOnly, _, err := ai.NewMainContextRevision(c, mc, all)
	if err != nil || len(summaryOnly.Sections) != 0 || strings.Contains(string(summaryOnly.Request.Schema), `"sections"`) {
		t.Fatalf("with every section kept, only In short is written: %v %s", err, summaryOnly.Request.Schema)
	}
	a, _, err = summaryOnly.Check(json.RawMessage(`{"summary": [{"text": "Bill.", "sources": ["BR-001"]}]}`))
	if err != nil || len(a.Sections) != 2 {
		t.Fatalf("In short alone completes the document: %+v %v", a, err)
	}
	if echo, err := ai.Echo(summaryOnly.Request); err != nil {
		t.Fatal(err)
	} else if _, _, err := summaryOnly.Check(echo); err != nil {
		t.Fatalf("the fake writes In short only: %v", err)
	}
}

// checksOf lists the failed checks of an invalid_output error.
func checksOf(err error) []string {
	var e *ai.Error
	if errors.As(err, &e) {
		return e.Checks
	}
	return nil
}

func fixTask(t *testing.T, changes ...domain.EntryChange) *ai.FixTask {
	t.Helper()
	c := backendProduct()
	tk, ok, err := ai.NewMainContextFixTask(c, domain.MainContextGenerator{}.Generate(c), currentAnswer(), changes)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	return tk
}

func TestMainContextFixRewritesOnlyTheSelectedEntries(t *testing.T) {
	changes := []domain.EntryChange{
		{Ref: "backend.1", Action: domain.EntryFix, Note: "Name the endpoint."},
		{Ref: "backend.2", Action: domain.EntryRemove},
	}
	tk := fixTask(t, changes...)
	req := tk.Request
	if req.Task != ai.MainContextFixPrompt || !strings.Contains(req.System, "rewrite only those paragraphs") {
		t.Fatalf("the fix prompt: %s", req.Task)
	}
	for _, want := range []string{
		`"ref":"summary.1","text":"Bill pays household bills."`, `"ref":"business_rules.1"`, `"ref":"backend.1","text":"Payments go through the API."`,
		`"fix":[{"ref":"backend.1","note":"Name the endpoint."}]`, "ARCH-001 body text.", "BR-001 body text.",
	} {
		if !strings.Contains(req.Prompt, want) {
			t.Errorf("the fix sends the generation's inputs, the entries kept and to fix, and the notes: missing %q", want)
		}
	}
	if strings.Contains(req.Prompt, "KEEP-THIS") || strings.Contains(req.Prompt, "person-id") {
		t.Fatalf("removed entries and people are never sent:\n%s", req.Prompt)
	}
	if !strings.Contains(string(req.Schema), `"enum":["backend.1"]`) {
		t.Fatalf("only the entries to fix can be answered: %s", req.Schema)
	}

	a, warnings, err := tk.Check(json.RawMessage(`{"entries": [{"ref": "backend.1", "text": "Submit payments with POST /payments.", "sources": ["API-001"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	cur := currentAnswer()
	if fmt.Sprint(a.Summary) != fmt.Sprint(cur.Summary) || fmt.Sprint(a.Sections[0]) != fmt.Sprint(cur.Sections[0]) {
		t.Fatalf("every entry nobody selected is kept exactly: %+v", a)
	}
	if len(a.Sections[1].Paragraphs) != 1 || a.Sections[1].Paragraphs[0].Text != "Submit payments with POST /payments." {
		t.Fatalf("the fix replaces backend.1 and backend.2 is removed: %+v", a.Sections[1])
	}
	if len(warnings) != 1 || warnings[0].Message != "ARCH-001 is not cited anywhere." {
		t.Fatalf("warnings are those of the whole new revision: %+v", warnings)
	}

	for name, tc := range map[string]struct{ answer, check string }{
		"missing":       {`{"entries": []}`, "Entry backend.1 is missing."},
		"not selected":  {`{"entries": [{"ref": "summary.1", "text": "Bill.", "sources": ["BR-001"]}, {"ref": "backend.1", "text": "API.", "sources": ["API-001"]}]}`, "Entry 1 of the answer is not one of the entries to fix."},
		"twice":         {`{"entries": [{"ref": "backend.1", "text": "API.", "sources": ["API-001"]}, {"ref": "backend.1", "text": "API.", "sources": ["API-001"]}]}`, "Entry backend.1 appears more than once."},
		"unknown item":  {`{"entries": [{"ref": "backend.1", "text": "API.", "sources": ["XYZ-001"]}]}`, "Entry backend.1 cites XYZ-001, which is not one of the items sent."},
		"uncited":       {`{"entries": [{"ref": "backend.1", "text": "API.", "sources": []}]}`, "Entry backend.1 cites no items."},
		"too long":      {`{"entries": [{"ref": "backend.1", "text": "` + strings.Repeat("x", 1501) + `", "sources": ["API-001"]}]}`, "longer than 1500 characters"},
		"not JSON":      {`{"entries": [`, "The answer is not valid JSON."},
		"unknown field": {`{"entries": [], "summary": []}`, "does not match the expected format"},
	} {
		_, _, err := tk.Check(json.RawMessage(tc.answer))
		if ai.KindOf(err) != ai.KindInvalidOutput || !strings.Contains(strings.Join(checksOf(err), " | "), tc.check) {
			t.Errorf("%s: want %q, got %v", name, tc.check, err)
		}
	}

	emptied := fixTask(t, domain.EntryChange{Ref: "business_rules.1", Action: domain.EntryRemove}, domain.EntryChange{Ref: "backend.1", Action: domain.EntryFix, Note: "x"})
	_, _, err = emptied.Check(json.RawMessage(`{"entries": [{"ref": "backend.1", "text": "API.", "sources": ["API-001"]}]}`))
	if ai.KindOf(err) != ai.KindInvalidOutput || !strings.Contains(strings.Join(checksOf(err), " "), "Section business_rules has no paragraphs.") {
		t.Fatalf("the new revision must pass the document checks: %v", err)
	}
}

func TestFakeFixesPassTheChecks(t *testing.T) {
	tk := fixTask(t, domain.EntryChange{Ref: "summary.1", Action: domain.EntryFix, Note: "Ask NOTE-SECRET about it."})
	data, err := ai.Echo(tk.Request)
	if err != nil {
		t.Fatal(err)
	}
	a, _, err := tk.Check(data)
	if err != nil {
		t.Fatalf("the fake's fix passes the checks: %v", err)
	}
	if a.Summary[0].Text != "Fixed by Contexta's fake provider: Bill pays household bills." || strings.Contains(string(data), "NOTE-SECRET") {
		t.Fatalf("the fake repeats the entry and says so, never the note: %s", data)
	}

	rt, ok := roleTask(t, "backend-developer")
	if !ok {
		t.Fatal("no role task")
	}
	echo, _ := ai.Echo(rt.Request)
	current, _, err := rt.Check(echo)
	if err != nil {
		t.Fatal(err)
	}
	c, mc := roleProduct()
	role, _ := c.Product().Role("backend-developer")
	sc := domain.ScopeRole(c, domain.MainContextGenerator{}.Generate(c), roleGuide(), role)
	fix, ok, err := ai.NewRoleFixTask(c, sc, mc, current, []domain.EntryChange{{Ref: "role_scope.1", Action: domain.EntryFix, Note: "Say it is the backend."}})
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if fix.Request.Task != ai.RoleInstructionsFixPrompt || !strings.Contains(fix.Request.Prompt, `"fix":[{"ref":"role_scope.1","note":"Say it is the backend."}]`) ||
		!strings.Contains(fix.Request.Prompt, `"sectionsToWrite"`) || strings.Contains(fix.Request.Prompt, "DES-BODY-TEXT") || strings.Contains(fix.Request.Prompt, "BR-BODY-TEXT") {
		t.Fatalf("a role fix sends the role's inputs only, its entries and the note:\n%s", fix.Request.Prompt)
	}
	fixedData, err := ai.Echo(fix.Request)
	if err != nil {
		t.Fatal(err)
	}
	fixed, _, err := fix.Check(fixedData)
	if err != nil {
		t.Fatalf("the fake's role fix passes the checks: %v", err)
	}
	if !strings.HasPrefix(fixed.Sections[0].Paragraphs[0].Text, "Fixed by Contexta's fake provider: ") || len([]rune(fixed.Sections[0].Paragraphs[0].Text)) > 400 {
		t.Fatalf("role entries stay within 400 characters: %q", fixed.Sections[0].Paragraphs[0].Text)
	}
	for i := 1; i < len(fixed.Sections); i++ {
		if fmt.Sprint(fixed.Sections[i]) != fmt.Sprint(current.Sections[i]) {
			t.Fatalf("every other section is kept exactly: %+v", fixed.Sections[i])
		}
	}
	if _, failed := rt.CheckDocument(domain.DraftAnswer{Sections: current.Sections[1:]}); len(failed) == 0 {
		t.Fatal("a document without Role and scope fails")
	}
}

func TestRemovalsAreCheckedWithoutAI(t *testing.T) {
	tk := task(t, backendProduct())
	cur := currentAnswer()
	next := cur.ApplyEntryChanges([]domain.EntryChange{{Ref: "backend.2", Action: domain.EntryRemove}}, nil)
	warnings, failed := tk.CheckDocument(next)
	if len(failed) != 0 || len(warnings) != 1 || warnings[0].Message != "ARCH-001 is not cited anywhere." {
		t.Fatalf("removing one Backend paragraph leaves a valid document: %v %+v", failed, warnings)
	}
	next = cur.ApplyEntryChanges([]domain.EntryChange{{Ref: "summary.1", Action: domain.EntryRemove}}, nil)
	if _, failed := tk.CheckDocument(next); !strings.Contains(strings.Join(failed, " "), "In short has no paragraphs.") {
		t.Fatalf("In short can't be emptied: %v", failed)
	}
	if _, failed := tk.CheckDocument(domain.DraftAnswer{Summary: cur.Summary, Sections: cur.Sections[1:]}); len(failed) == 0 {
		t.Fatal("a document missing a section fails")
	}
}
