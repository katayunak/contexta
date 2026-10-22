package ai_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"contexta/internal/ai"
	"contexta/internal/domain"
)

func ownedItem(id string, cat domain.Category, role string) domain.Item {
	it := testItem(id, cat, 1)
	it.Owner = domain.Owner{PersonID: "owner-person-id", RoleID: role}
	return it
}

// roleProduct has backend context (an architecture item and an API contract
// that disagree on a timeout), a QA scenario validating the API, a business
// rule, a UX design in another capability and an operations item. The
// backend developer writes the first two, depends on the QA scenario and
// reads the business rule.
func roleProduct() (*domain.Catalog, domain.GeneratedDraft) {
	p := product()
	p.Capabilities = append(p.Capabilities, domain.Capability{ID: "profiles", Name: "PROFILES-CAP"})
	arch := ownedItem("ARCH-001", domain.CategoryArchitecture, "backend-developer")
	arch.Facts = []domain.Fact{{Key: "provider.timeout_seconds", Value: "5"}}
	api := ownedItem("API-001", domain.CategoryAPIContract, "backend-developer")
	api.Version = 2
	api.Body = "POST /payments with `idempotency_key`. Times out after 3 seconds."
	api.Facts = []domain.Fact{{Key: "provider.timeout_seconds", Value: "3"}}
	api.Relations = []domain.Relation{{Type: domain.RelationDependsOn, Target: "ARCH-001", PinnedVersion: 1}}
	qa := ownedItem("QA-001", domain.CategoryQAScenario, "qa-engineer")
	qa.Relations = []domain.Relation{{Type: domain.RelationValidates, Target: "API-001", PinnedVersion: 2}}
	br := ownedItem("BR-001", domain.CategoryBusinessRule, domain.RoleProductManager)
	br.Body = "BR-BODY-TEXT: a late fee of 42 applies."
	des := ownedItem("DES-001", domain.CategoryUXDesign, "designer")
	des.Capability = "profiles"
	des.Body = "DES-BODY-TEXT"
	ops := ownedItem("OPS-001", domain.CategoryOperations, "devops-engineer")
	ops.Body = "OPS-BODY-TEXT"
	c := domain.NewCatalog(p, []domain.Item{arch, api, qa, br, des, ops})

	mc := domain.GeneratedDraft{ID: "MCD-004", ProductID: "bill", Kind: domain.DraftMainContext, Status: domain.DraftApproved}
	mc.Answer = domain.DraftAnswer{
		Summary: []domain.Paragraph{{Text: "SUMMARY-PARAGRAPH", Sources: []string{"ARCH-001"}}},
		Sections: []domain.AnswerSection{
			{ID: domain.SectionBusinessRule, Paragraphs: []domain.Paragraph{{Text: "BUSINESS-PARAGRAPH", Sources: []string{"BR-001"}}}},
			{ID: domain.SectionUX, Paragraphs: []domain.Paragraph{{Text: "UNRELATED-UX-PARAGRAPH", Sources: []string{"DES-001"}}}},
			{ID: domain.SectionBackend, Paragraphs: []domain.Paragraph{
				{Text: "BACKEND-PARAGRAPH: the API depends on the architecture.", Sources: []string{"API-001", "ARCH-001"}},
				{Text: "Operations alert after 9 failures.", Sources: []string{"OPS-001"}},
			}},
			{ID: domain.SectionQA, Paragraphs: []domain.Paragraph{{Text: "QA-PARAGRAPH", Sources: []string{"QA-001"}}}},
		},
	}
	for _, it := range c.ActiveItems() {
		mc.Sources = append(mc.Sources, domain.DraftSource{ItemID: it.ID, Version: it.Version, ContentHash: it.ContentHash()})
	}
	mc.Sections = mc.Answer.SectionHashes(mc.Sources)
	return c, mc
}

func roleGuide() domain.Guide {
	start := []string{"Start here"}
	return domain.Guide{Roles: []domain.RoleGuide{
		{Role: "backend-developer", Categories: []domain.Category{domain.CategoryAPIContract, domain.CategoryArchitecture}, Reads: []domain.Category{domain.CategoryBusinessRule}, Start: start},
		{Role: domain.GeneralRole, Categories: []domain.Category{domain.CategoryTechnicalDecision}, Start: start},
	}}
}

func roleTask(t *testing.T, roleID string) (*ai.RoleTask, bool) {
	t.Helper()
	c, mc := roleProduct()
	role, ok := c.Product().Role(roleID)
	if !ok {
		t.Fatalf("no role %s", roleID)
	}
	rules := domain.MainContextGenerator{}.Generate(c)
	tk, ok, err := ai.NewRoleTask(c, domain.ScopeRole(c, rules, roleGuide(), role), mc)
	if err != nil {
		t.Fatal(err)
	}
	return tk, ok
}

func TestRoleRequestSendsOnlyTheRolesInputs(t *testing.T) {
	tk, ok := roleTask(t, "backend-developer")
	if !ok {
		t.Fatal("the backend developer has context")
	}
	req := tk.Request
	if req.Task != ai.RoleInstructionsPrompt || !strings.Contains(req.System, "Never resolve a conflict") || !strings.Contains(req.System, "tell the agent to ask") {
		t.Fatalf("the versioned prompt is the system instruction: %q", req.Task)
	}
	for _, want := range []string{
		"ARCH-001 body text.", "`idempotency_key`", // R in full
		"BR-001 summary.", "QA-001 summary.", `"reads":["Business rule"]`, // N and D as summaries
		"BACKEND-PARAGRAPH", "QA-PARAGRAPH", "BUSINESS-PARAGRAPH", "Operations alert after 9 failures.", // S with citations
		"provider.timeout_seconds", "Payments fail silently.", "Backend Developer", "role_scope", "Tests and acceptance criteria",
		`"from":"QA-001"`, `"type":"validates"`,
	} {
		if !strings.Contains(req.Prompt, want) {
			t.Errorf("the prompt must contain %q", want)
		}
	}
	for _, leak := range []string{
		"UNRELATED-UX-PARAGRAPH", "SUMMARY-PARAGRAPH", // unrelated sections and In short
		"BR-BODY-TEXT", "QA-001 body text.", // N and D without their bodies
		"DES-BODY-TEXT", "OPS-BODY-TEXT", "PROFILES-CAP", // items and capabilities outside the scope
		"owner-person-id", "author-person-id", "reviewer-person-id", // people
		"\n ", // compact JSON: no indentation tokens
	} {
		if strings.Contains(req.Prompt, leak) {
			t.Errorf("the prompt must not contain %q", leak)
		}
	}

	var got []string
	for _, s := range tk.Sources {
		got = append(got, fmt.Sprintf("%s@%d:%s", s.ItemID, s.Version, s.Scope))
	}
	if strings.Join(got, " ") != "API-001@2:role ARCH-001@1:role BR-001@1:reads QA-001@1:dependency OPS-001@1:main_context_section" {
		t.Fatalf("R, N, D and the other items cited in S, with their scope: %v", got)
	}
	if len(tk.Sections) != 3 || tk.Sections[0].ID != domain.SectionBusinessRule || tk.Sections[1].ID != domain.SectionBackend || tk.Sections[2].ID != domain.SectionQA || len(tk.Hashes) != 3 {
		t.Fatalf("S is Business rules (cites what the role reads), Backend (mapped) and QA (cites a dependency): %+v", tk.Sections)
	}
	schema := string(req.Schema)
	for _, want := range []string{`"OPS-001"`, `"QA-001"`, `"role_scope"`, `"tests"`} {
		if !strings.Contains(schema, want) {
			t.Errorf("the schema allows %s", want)
		}
	}
	if strings.Contains(schema, "DES-001") || !strings.Contains(schema, "BR-001") || strings.Contains(schema, "maxItems") {
		t.Fatalf("the schema allows only the items sent and states no lengths: %s", schema)
	}

	if _, ok := roleTask(t, "frontend-developer"); ok {
		t.Fatal("a role without context gets no request")
	}
}

type roleEntry struct {
	Text    string   `json:"text"`
	Sources []string `json:"sources"`
}

// roleAnswer writes an answer with every section, the given entries and a
// valid "Role and scope" unless it is given.
func roleAnswer(t *testing.T, entries map[string][]roleEntry) string {
	t.Helper()
	type section struct {
		ID      string      `json:"id"`
		Entries []roleEntry `json:"entries"`
	}
	var a struct {
		Sections []section `json:"sections"`
	}
	for _, s := range domain.RoleInstructionSections {
		es := entries[string(s.ID)]
		if es == nil {
			es = []roleEntry{}
		}
		if s.ID == domain.RoleSectionScope && entries["role_scope"] == nil {
			es = []roleEntry{{Text: "Build the payments API.", Sources: []string{"API-001", "ARCH-001"}}}
		}
		a.Sections = append(a.Sections, section{ID: string(s.ID), Entries: es})
	}
	data, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRoleAnswerChecks(t *testing.T) {
	tk, _ := roleTask(t, "backend-developer")
	data, err := ai.Echo(tk.Request)
	if err != nil {
		t.Fatal(err)
	}
	a, _, err := tk.Check(data)
	if err != nil {
		t.Fatalf("the fake provider's answer passes every check: %v", err)
	}
	var ids []string
	for _, s := range a.Sections {
		ids = append(ids, string(s.ID))
	}
	if strings.Join(ids, " ") != "role_scope requirements responsibilities dependencies constraints tests" || len(a.Summary) != 0 {
		t.Fatalf("six sections in display order, no In short: %v", ids)
	}
	if !strings.Contains(a.Sections[0].Paragraphs[0].Text, "No model wrote these instructions") {
		t.Fatalf("the fake says so: %+v", a.Sections[0])
	}
	if a.Sections[3].Paragraphs[0].Sources[0] != "QA-001" {
		t.Fatalf("dependencies go under Dependencies and contracts: %+v", a.Sections[3])
	}

	long := strings.Repeat("x", 401)
	many := make([]roleEntry, 13)
	for i := range many {
		many[i] = roleEntry{Text: "Do it.", Sources: []string{"API-001"}}
	}
	for _, tc := range []struct {
		name, answer, want string
	}{
		{"not JSON", `{"sections": [`, "The answer is not valid JSON."},
		{"unknown field", `{"sections": [], "summary": []}`, "does not match the expected format"},
		{"trailing data", roleAnswer(t, nil) + `{}`, "does not match the expected format"},
		{"missing section", `{"sections": [{"id": "role_scope", "entries": [{"text": "Build it.", "sources": ["API-001"]}]}]}`, "Section tests is missing."},
		{"unknown section", strings.Replace(roleAnswer(t, nil), `"tests"`, `"poems"`, 1), "Section poems is not one of the sections to write."},
		{"repeated section", strings.Replace(roleAnswer(t, nil), `"tests"`, `"constraints"`, 1), "Section constraints appears more than once."},
		{"empty role and scope", roleAnswer(t, map[string][]roleEntry{"role_scope": {}}), "Section role_scope has no entries."},
		{"too many entries", roleAnswer(t, map[string][]roleEntry{"requirements": many}), "has 13 entries; at most 12 are allowed."},
		{"too long", roleAnswer(t, map[string][]roleEntry{"requirements": {{Text: long, Sources: []string{"API-001"}}}}), "entry 1 is longer than 400 characters."},
		{"empty", roleAnswer(t, map[string][]roleEntry{"requirements": {{Text: " ", Sources: []string{"API-001"}}}}), "entry 1 is empty."},
		{"uncited", roleAnswer(t, map[string][]roleEntry{"requirements": {{Text: "Do it.", Sources: []string{}}}}), "entry 1 cites no items."},
		{"outside the scope", roleAnswer(t, map[string][]roleEntry{"requirements": {{Text: "Do it.", Sources: []string{"DES-001"}}}}), "cites DES-001, which is not one of the items sent."},
		{"garbage citation", roleAnswer(t, map[string][]roleEntry{"requirements": {{Text: "Do it.", Sources: []string{"<script>"}}}}), "cites an invalid ID"},
		{"mention outside the scope", roleAnswer(t, map[string][]roleEntry{"requirements": {{Text: "Follow DES-001 too.", Sources: []string{"API-001"}}}}), "mentions DES-001, which is not one of the items sent."},
	} {
		_, _, err := tk.Check(json.RawMessage(tc.answer))
		var e *ai.Error
		if !asAIError(err, &e) || e.Kind != ai.KindInvalidOutput || !strings.Contains(strings.Join(e.Checks, "\n"), tc.want) {
			t.Errorf("%s: want a failed check %q, got %v", tc.name, tc.want, err)
		}
		if err != nil && strings.Contains(err.Error(), "<script>") {
			t.Errorf("%s: checks never repeat model output", tc.name)
		}
	}
}

func TestRoleAnswerWarnings(t *testing.T) {
	tk, _ := roleTask(t, "backend-developer")
	answer := roleAnswer(t, map[string][]roleEntry{
		"role_scope": {{Text: "Build the payments API.", Sources: []string{"API-001"}}},
		"requirements": {
			{Text: "Time out after 7 seconds.", Sources: []string{"API-001"}},
			{Text: "Send `retry_token` with every call.", Sources: []string{"API-001"}},
			{Text: "Use a 3 second provider timeout.", Sources: []string{"API-001", "QA-001"}},
			{Text: "Charge a late fee of 42.", Sources: []string{"BR-001"}},
		},
		"constraints": {{Text: "Alert after 9 failures.", Sources: []string{"OPS-001"}}},
	})
	_, warnings, err := tk.Check(json.RawMessage(answer))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]domain.WarningKind{}
	for _, w := range warnings {
		got[w.Entry+" "+string(w.Kind)] = w.Kind
	}
	for _, want := range []string{
		"requirements.1 unsupported_number",
		"requirements.2 unsupported_code",
		"requirements.4 unsupported_number", // 42 is only in BR-001's body, which isn't sent
		"constraints.1 out_of_scope_citation",
		" uncited_item",
	} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing warning %q in %+v", want, warnings)
		}
	}
	if _, ok := got["constraints.1 unsupported_number"]; ok {
		t.Error("a number in the cited main-context paragraph is supported")
	}
	for _, w := range warnings {
		if w.Kind == domain.WarningUncitedItem && w.Message != "ARCH-001 is not cited anywhere." {
			t.Errorf("only role items are reported as uncited: %s", w.Message)
		}
	}
}

func TestRoleAnswerWarnsAboutOneSideOfAConflict(t *testing.T) {
	tk, _ := roleTask(t, "backend-developer")
	answer := roleAnswer(t, map[string][]roleEntry{
		"requirements": {{Text: "Use a 3 second provider timeout.", Sources: []string{"API-001", "ARCH-001"}}},
	})
	_, warnings, err := tk.Check(json.RawMessage(answer))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range warnings {
		if w.Entry == "requirements.1" && w.Kind == domain.WarningConflictSide && strings.Contains(w.Message, "provider.timeout_seconds") {
			found = true
		}
	}
	if !found {
		t.Fatalf("naming one value of a conflict is flagged: %+v", warnings)
	}
}

func asAIError(err error, target **ai.Error) bool {
	e, ok := err.(*ai.Error)
	if ok {
		*target = e
	}
	return ok
}

func TestRoleRequestSize(t *testing.T) {
	tk, _ := roleTask(t, "backend-developer")
	size, req := tk.Size(), tk.Request
	if size.Full != 2 || size.Summaries != 2 || size.Bytes != len(req.System)+len(req.Prompt)+len(req.Schema) {
		t.Fatalf("R in full, N and D as summaries, and every byte sent: %+v", size)
	}
	if len(size.Largest) != 3 || size.Largest[0].Bytes < size.Largest[1].Bytes || size.Largest[1].Bytes < size.Largest[2].Bytes {
		t.Fatalf("the three largest items, largest first: %+v", size.Largest)
	}
	for _, l := range size.Largest {
		if l.Percent <= 0 || l.Percent >= 100 || l.Bytes >= size.Bytes {
			t.Errorf("each item's share of the request: %+v", l)
		}
	}
	if size.Largest[0].ItemID != "API-001" {
		t.Errorf("the API contract, sent in full with its body, is the largest: %+v", size.Largest)
	}
}
