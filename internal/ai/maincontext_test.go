package ai_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"contexta/internal/ai"
	"contexta/internal/domain"
)

var t0 = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

func product() domain.Product {
	return domain.Product{
		ID: "bill", Name: "Bill", Description: "Pay household bills.",
		Brief:            domain.Brief{Problem: "Payments fail silently.", TargetUsers: "Household bill payers.", Goals: []string{"Reliable payments"}},
		ProductManagerID: "pm-person", SupervisorID: "em-person", SupervisorTitle: "Engineering Manager",
		Roles:        domain.RoleTemplates(),
		Capabilities: []domain.Capability{{ID: "payments", Name: "Payments"}},
	}
}

func testItem(id string, cat domain.Category, version int, facts ...domain.Fact) domain.Item {
	return domain.Item{
		ID: id, Product: "bill", Capability: "payments", Category: cat,
		Title: id + " title", Summary: id + " summary.", Body: id + " body text.",
		Owner:     domain.Owner{PersonID: "owner-person-id", RoleID: "backend-developer"},
		Epistemic: domain.EpistemicDecided, Lifecycle: domain.LifecycleActive, Version: version, Facts: facts,
		Provenance: domain.Provenance{Kind: domain.ActorHuman, Author: "author-person-id"},
		Updated:    domain.ChangeRecord{At: t0, By: "author-person-id"},
		Approved:   &domain.ChangeRecord{At: t0, By: "reviewer-person-id"},
	}
}

// backendProduct has a business rule, an architecture item and an API
// contract that disagree on a timeout, plus a deprecated and an archived
// item that must never be sent.
func backendProduct() *domain.Catalog {
	arch := testItem("ARCH-001", domain.CategoryArchitecture, 1, domain.Fact{Key: "provider.timeout_seconds", Value: "5"})
	api := testItem("API-001", domain.CategoryAPIContract, 2, domain.Fact{Key: "provider.timeout_seconds", Value: "3"})
	api.Body = "POST /payments with `idempotency_key`. Times out after 3 seconds."
	api.Relations = []domain.Relation{{Type: domain.RelationDependsOn, Target: "ARCH-001", PinnedVersion: 1}}
	br := testItem("BR-001", domain.CategoryBusinessRule, 1)
	br.OpenQuestions = []string{"Refund failed payments?"}
	br.Epistemic = domain.EpistemicUnresolved
	dep := testItem("DEP-001", domain.CategoryDependencies, 4)
	dep.Body = "DEPRECATED-BODY"
	dep.Lifecycle = domain.LifecycleDeprecated
	old := testItem("BR-009", domain.CategoryBusinessRule, 2)
	old.Body = "ARCHIVED-BODY"
	old.Lifecycle = domain.LifecycleArchived
	return domain.NewCatalog(product(), []domain.Item{arch, api, br, dep, old})
}

func task(t *testing.T, c *domain.Catalog) *ai.MainContextTask {
	t.Helper()
	mc := domain.MainContextGenerator{}.Generate(c)
	tk, ok, err := ai.NewMainContextTask(c, mc)
	if err != nil || !ok {
		t.Fatalf("task: %v %v", ok, err)
	}
	return tk
}

func TestMainContextRequestSendsOnlyApprovedActiveItems(t *testing.T) {
	tk := task(t, backendProduct())
	if fmt.Sprint(tk.Sections) != "[business_rules backend]" {
		t.Fatalf("covered sections in display order, without Capabilities: %v", tk.Sections)
	}
	req := tk.Request
	if req.Task != ai.MainContextPrompt || !strings.Contains(req.System, "Never pick a value in a listed conflict") {
		t.Fatalf("the versioned prompt is the system instruction: %q", req.Task)
	}
	for _, want := range []string{"ARCH-001 body text.", "`idempotency_key`", "BR-001 body text.", "Refund failed payments?", "provider.timeout_seconds", "Payments fail silently.", `"pinnedVersion":1`} {
		if !strings.Contains(req.Prompt, want) {
			t.Errorf("the prompt must contain %q", want)
		}
	}
	for _, never := range []string{"DEPRECATED-BODY", "ARCHIVED-BODY", "DEP-001", "BR-009", "person-id", "owner"} {
		if strings.Contains(req.Prompt, never) || strings.Contains(string(req.Schema), never) {
			t.Errorf("the request must not contain %q", never)
		}
	}

	var schema struct {
		Properties struct {
			Sections struct {
				Items struct {
					Properties struct {
						ID struct {
							Enum []string `json:"enum"`
						} `json:"id"`
						Paragraphs struct {
							Items struct {
								Properties struct {
									Sources struct {
										Items struct {
											Enum []string `json:"enum"`
										} `json:"items"`
									} `json:"sources"`
								} `json:"properties"`
							} `json:"items"`
						} `json:"paragraphs"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"sections"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(req.Schema, &schema); err != nil {
		t.Fatal(err)
	}
	ids := schema.Properties.Sections.Items.Properties
	if fmt.Sprint(ids.ID.Enum) != "[business_rules backend]" || fmt.Sprint(ids.Paragraphs.Items.Properties.Sources.Items.Enum) != "[BR-001 API-001 ARCH-001]" {
		t.Fatalf("the schema restricts sections and citations to what was sent: %v %v", ids.ID.Enum, ids.Paragraphs.Items.Properties.Sources.Items.Enum)
	}
	// Gemini refuses nested array limits as an invalid argument; Check enforces them.
	if strings.Contains(string(req.Schema), "minItems") || strings.Contains(string(req.Schema), "maxItems") {
		t.Fatalf("the schema states no array lengths: %s", req.Schema)
	}
}

func TestNoTaskWithoutApprovedContext(t *testing.T) {
	c := domain.NewCatalog(product(), nil)
	if _, ok, err := ai.NewMainContextTask(c, domain.MainContextGenerator{}.Generate(c)); ok || err != nil {
		t.Fatalf("nothing to write about: %v %v", ok, err)
	}
}

const validAnswer = `{
 "summary": [{"text": "Bill pays household bills.", "sources": ["BR-001"]}],
 "sections": [
  {"id": "business_rules", "paragraphs": [{"text": "Whether failed payments are refunded is an open question.", "sources": ["BR-001"]}]},
  {"id": "backend", "paragraphs": [{"text": "API-001 depends on ARCH-001; they disagree on the timeout (3 and 5 seconds).", "sources": ["API-001", "ARCH-001"]}]}
 ]}`

func TestCheckAcceptsAValidAnswer(t *testing.T) {
	tk := task(t, backendProduct())
	a, warnings, err := tk.Check(json.RawMessage(validAnswer))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Summary) != 1 || len(a.Sections) != 2 || a.Sections[1].ID != domain.SectionBackend {
		t.Fatalf("answer: %+v", a)
	}
	if len(warnings) != 0 {
		t.Fatalf("a faithful answer has no warnings: %+v", warnings)
	}
}

func TestCheckRejectsInvalidAnswers(t *testing.T) {
	long := strings.Repeat("x", 1501)
	many := strings.Repeat(`{"text":"API-001.","sources":["API-001"]},`, 12) + `{"text":"API-001.","sources":["API-001"]}`
	section := func(id, paragraphs string) string { return fmt.Sprintf(`{"id":%q,"paragraphs":[%s]}`, id, paragraphs) }
	p := func(text string, sources ...string) string {
		data, _ := json.Marshal(map[string]any{"text": text, "sources": sources})
		return string(data)
	}
	ok := p("Fine.", "BR-001")
	answer := func(summary string, sections ...string) string {
		return fmt.Sprintf(`{"summary":[%s],"sections":[%s]}`, summary, strings.Join(sections, ","))
	}
	both := func(backend string) string {
		return answer(ok, section("business_rules", ok), section("backend", backend))
	}
	cases := []struct{ name, answer, check string }{
		{"malformed JSON", `{"summary": [`, "The answer is not valid JSON."},
		{"wrong type", `{"summary": "text", "sections": []}`, "does not match the expected format"},
		{"unknown field", `{"summary": [], "sections": [], "notes": "x"}`, "does not match the expected format"},
		{"trailing data", validAnswer + `{}`, "does not match the expected format"},
		{"empty summary", answer("", section("business_rules", ok), section("backend", p("A.", "API-001"))), "In short has no paragraphs."},
		{"missing section", answer(ok, section("business_rules", ok)), "Section backend is missing."},
		{"unknown section", answer(ok, section("business_rules", ok), section("backend", ok), section("qa_acceptance", ok)), "Section qa_acceptance is not one of the sections to write."},
		{"repeated section", answer(ok, section("business_rules", ok), section("backend", ok), section("backend", ok)), "Section backend appears more than once."},
		{"empty section", answer(ok, section("business_rules", ok), section("backend", "")), "Section backend has no paragraphs."},
		{"uncited paragraph", both(p("Text.")), "Section backend, paragraph 1 cites no items."},
		{"empty paragraph", both(p(" ", "API-001")), "Section backend, paragraph 1 is empty."},
		{"unknown citation", both(p("Text.", "XYZ-999")), "Section backend, paragraph 1 cites XYZ-999, which is not one of the items sent."},
		{"deprecated citation", both(p("Text.", "DEP-001")), "cites DEP-001, which is not one of the items sent."},
		{"unknown mention", both(p("See BR-777.", "API-001")), "Section backend, paragraph 1 mentions BR-777, which is not one of the items sent."},
		{"garbage citation", both(p("Text.", "<script>alert(1)</script>")), "cites an invalid ID"},
		{"garbage section", answer(ok, section("business_rules", ok), section("backend", ok), section("<b>evil</b>", ok)), "Section with an invalid ID is not one of the sections to write."},
		{"too long", both(p(long, "API-001")), "is longer than 1500 characters"},
		{"too many paragraphs", both(many), "Section backend has 13 paragraphs; at most 12 are allowed."},
	}
	tk := task(t, backendProduct())
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := tk.Check(json.RawMessage(tc.answer))
			var e *ai.Error
			if !asError(err, &e) || e.Kind != ai.KindInvalidOutput {
				t.Fatalf("expected invalid_output, got %v", err)
			}
			joined := strings.Join(e.Checks, " | ")
			if !strings.Contains(joined, tc.check) {
				t.Fatalf("checks %q must contain %q", joined, tc.check)
			}
			if strings.Contains(joined, "<") {
				t.Fatalf("checks must not repeat arbitrary model output: %q", joined)
			}
		})
	}
}

func asError(err error, out **ai.Error) bool {
	e, ok := err.(*ai.Error)
	*out = e
	return ok
}

func TestCheckOrdersSectionsAndWarns(t *testing.T) {
	answer := `{
 "summary": [{"text": "Payments retry for 30 seconds.", "sources": ["API-001", "API-001"]}],
 "sections": [
  {"id": "backend", "paragraphs": [
    {"text": "Calls time out after 5 seconds.", "sources": ["API-001", "ARCH-001"]},
    {"text": "Use the ` + "`retry_policy`" + ` setting and ` + "`idempotency_key`" + `.", "sources": ["API-001"]},
    {"text": "Refunds are undecided.", "sources": ["BR-001"]}
  ]},
  {"id": "business_rules", "paragraphs": [{"text": "Payments are refunded.", "sources": ["ARCH-001"]}]}
 ]}`
	tk := task(t, backendProduct())
	a, warnings, err := tk.Check(json.RawMessage(answer))
	if err != nil {
		t.Fatal(err)
	}
	if a.Sections[0].ID != domain.SectionBusinessRule || a.Sections[1].ID != domain.SectionBackend {
		t.Fatalf("sections come back in display order: %+v", a.Sections)
	}
	if fmt.Sprint(a.Summary[0].Sources) != "[API-001]" {
		t.Fatalf("duplicate citations are removed: %v", a.Summary[0].Sources)
	}
	got := map[string]domain.WarningKind{}
	for _, w := range warnings {
		got[w.Entry+" "+string(w.Kind)] = w.Kind
		if w.Kind == domain.WarningConflictSide && !strings.Contains(w.Message, "names 5 for the conflicting fact provider.timeout_seconds but not 3") {
			t.Errorf("conflict warning: %s", w.Message)
		}
	}
	for _, want := range []string{
		"summary.1 unsupported_number",    // 30 is in no cited item
		"backend.1 conflict_side",         // names 5 but not 3
		"backend.2 unsupported_code",      // retry_policy is in no cited item; idempotency_key is
		"backend.3 out_of_scope_citation", // cites only a business rule
		"business_rules.1 out_of_scope_citation",
	} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing warning %q in %v", want, warnings)
		}
	}
	if len(warnings) != 5 {
		t.Fatalf("expected exactly 5 warnings, got %+v", warnings)
	}

	uncited := `{"summary":[{"text":"Bill.","sources":["BR-001"]}],"sections":[
	 {"id":"business_rules","paragraphs":[{"text":"Refunds are an open question.","sources":["BR-001"]}]},
	 {"id":"backend","paragraphs":[{"text":"There is an API.","sources":["API-001"]}]}]}`
	_, warnings, err = tk.Check(json.RawMessage(uncited))
	if err != nil || len(warnings) != 1 || warnings[0].Kind != domain.WarningUncitedItem || warnings[0].Message != "ARCH-001 is not cited anywhere." {
		t.Fatalf("an uncited input is a warning: %+v %v", warnings, err)
	}
}

func TestEchoAnswerPassesTheChecks(t *testing.T) {
	items := []domain.Item{testItem("BR-001", domain.CategoryBusinessRule, 1)}
	for i := 1; i <= 15; i++ {
		items = append(items, testItem(fmt.Sprintf("API-%03d", i), domain.CategoryAPIContract, 1))
	}
	tk := task(t, domain.NewCatalog(product(), items))
	data, err := ai.Echo(tk.Request)
	if err != nil {
		t.Fatal(err)
	}
	a, warnings, err := tk.Check(data)
	if err != nil {
		t.Fatalf("the fake provider's answer must pass the checks: %v", err)
	}
	if !strings.Contains(a.Summary[0].Text, "No model wrote this draft") {
		t.Fatalf("the fake says it is fake: %q", a.Summary[0].Text)
	}
	if n := len(a.Sections[1].Paragraphs); n != 12 {
		t.Fatalf("15 items fit in 12 paragraphs, got %d", n)
	}
	if len(warnings) != 0 {
		t.Fatalf("every item is cited and nothing is invented: %+v", warnings)
	}
}

func TestMainContextRequestSize(t *testing.T) {
	tk := task(t, backendProduct())
	size, req := tk.Size(), tk.Request
	if size.Full != len(tk.Sources) || size.Summaries != 0 || size.Bytes != len(req.System)+len(req.Prompt)+len(req.Schema) {
		t.Fatalf("every item in full, and every byte sent: %+v", size)
	}
	if len(size.Largest) != 3 || size.Largest[0].ItemID != "API-001" || size.Largest[0].Percent <= 0 {
		t.Fatalf("the largest items first, with their share: %+v", size.Largest)
	}
}
