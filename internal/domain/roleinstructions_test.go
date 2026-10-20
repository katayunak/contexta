package domain_test

import (
	"strings"
	"testing"

	"contexta/internal/domain"
)

// mainContextVersion is an approved main-context version with In short and
// three sections: Backend cites the API contract, QA cites a QA scenario,
// and Business rules cites a rule nobody on the backend links to.
func mainContextVersion(id string) domain.GeneratedDraft {
	d := draftAt(id, domain.DraftApproved, at(10))
	d.Answer = domain.DraftAnswer{
		Summary: []domain.Paragraph{{Text: "Bill pays bills.", Sources: []string{"API-001"}}},
		Sections: []domain.AnswerSection{
			{ID: domain.SectionBusinessRule, Paragraphs: []domain.Paragraph{{Text: "Late fees apply.", Sources: []string{"BR-001"}}}},
			{ID: domain.SectionBackend, Paragraphs: []domain.Paragraph{{Text: "The API takes payments.", Sources: []string{"API-001"}}}},
			{ID: domain.SectionQA, Paragraphs: []domain.Paragraph{{Text: "QA checks payments.", Sources: []string{"QA-001", "API-001"}}}},
		},
	}
	d.Sections = d.Answer.SectionHashes(nil)
	return d
}

func TestRelevantSectionsAreMappedOrCitingTheRole(t *testing.T) {
	api := item("API-001", domain.CategoryAPIContract, 1)
	qa := item("QA-001", domain.CategoryQAScenario, 1, rel(domain.RelationValidates, "API-001", 1))
	br := item("BR-001", domain.CategoryBusinessRule, 1)
	sc := scope(t, "backend-developer", api, qa, br)
	mc := mainContextVersion("MCD-004")

	sections, hashes := domain.RelevantSections(sc, mc)
	var ids []string
	for _, s := range sections {
		ids = append(ids, string(s.ID))
	}
	if strings.Join(ids, " ") != "backend qa_acceptance" {
		t.Fatalf("Backend is mapped from the guide, QA cites the role's API contract; In short and Business rules are left out: %v", ids)
	}
	if len(hashes) != 2 || hashes[0].ID != domain.SectionBackend || hashes[0].Hash != mc.Sections[2].Hash || hashes[1].Hash != mc.Sections[3].Hash {
		t.Fatalf("each section comes with its hash in the main context: %+v", hashes)
	}

	qaScope := scope(t, "qa-engineer", api, qa, br)
	sections, _ = domain.RelevantSections(qaScope, mc)
	ids = nil
	for _, s := range sections {
		ids = append(ids, string(s.ID))
	}
	if strings.Join(ids, " ") != "backend qa_acceptance" {
		t.Fatalf("QA is mapped; Backend cites QA's dependency API-001: %v", ids)
	}
}

func roleDraft(id, role, builtFrom string) domain.GeneratedDraft {
	d := domain.GeneratedDraft{
		ID: id, ProductID: "bill", Kind: domain.DraftRoleInstructions, Role: role, Status: domain.DraftGenerated,
		Inputs:   domain.DraftInputs{MainContext: &domain.MainContextRef{Draft: builtFrom}},
		Trigger:  &domain.RoleTrigger{MainContextDraft: builtFrom, ApprovedBy: "em", StartedAt: t0},
		Markdown: "# " + id,
	}
	d.ContentHash = domain.MarkdownHash(d.Markdown)
	return d
}

func TestRoleInstructionsAreCurrentWhileTheirMainContextIsActive(t *testing.T) {
	d := roleDraft("RID-001", "backend-developer", "MCD-004")
	active := mainContextVersion("MCD-004")
	if f := domain.RoleInstructionsFreshness(d, &active); !f.Current || len(f.Reasons) != 0 || domain.RoleInstructionsLabel(f) != domain.LabelCurrent {
		t.Fatalf("built from the active main context: %+v", f)
	}
	newer := mainContextVersion("MCD-005")
	f := domain.RoleInstructionsFreshness(d, &newer)
	if f.Current || len(f.Reasons) != 1 || f.Reasons[0] != "Built from MCD-004; MCD-005 is now the active main context" || domain.RoleInstructionsLabel(f) != domain.LabelOutdated {
		t.Fatalf("a newer active main context outdates them: %+v", f)
	}
	if d.BuiltFrom() != "MCD-004" {
		t.Fatal(d.BuiltFrom())
	}
}

func TestRoleInstructionsState(t *testing.T) {
	mc4, mc5 := mainContextVersion("MCD-004"), mainContextVersion("MCD-005")
	old := roleDraft("RID-001", "backend-developer", "MCD-004")
	cur := roleDraft("RID-002", "backend-developer", "MCD-005")
	pending := &domain.RoleBatch{MainContextDraft: "MCD-005", Roles: []domain.RoleBatchEntry{{Role: "backend-developer", Status: domain.RoleBatchPending}}}
	failed := &domain.RoleBatch{MainContextDraft: "MCD-005", Roles: []domain.RoleBatchEntry{{Role: "backend-developer", Status: domain.RoleBatchFailed, Kind: "rate_limited"}}}
	olderBatch := &domain.RoleBatch{MainContextDraft: "MCD-004", Roles: []domain.RoleBatchEntry{{Role: "backend-developer", Status: domain.RoleBatchFailed, Kind: "blocked"}}}

	for _, tc := range []struct {
		name    string
		in      domain.RoleStateInput
		status  domain.RoleStatus
		current string
		failure string
	}{
		{"no context", domain.RoleStateInput{HasContext: false, Active: &mc5, History: domain.DocumentHistory{cur}}, domain.RoleNoContext, "", ""},
		{"no main context yet", domain.RoleStateInput{HasContext: true, AIEnabled: true}, domain.RoleNone, "", ""},
		{"current", domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{cur, old}, Batch: pending, AIEnabled: true}, domain.RoleCurrent, "RID-002", ""},
		{"generating", domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{old}, Batch: pending, AIEnabled: true}, domain.RoleGenerating, "", ""},
		{"pending with AI off", domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{old}, Batch: pending}, domain.RoleOutdated, "", ""},
		{"failed", domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{old}, Batch: failed, AIEnabled: true}, domain.RoleFailed, "", "rate_limited"},
		{"a batch for an older main context", domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{old}, Batch: olderBatch, AIEnabled: true}, domain.RoleOutdated, "", ""},
		{"never generated", domain.RoleStateInput{HasContext: true, Active: &mc4, AIEnabled: true}, domain.RoleNone, "", ""},
	} {
		tc.in.Role = "backend-developer"
		st := domain.RoleInstructionsState(tc.in)
		gotCurrent := ""
		if st.Current != nil {
			gotCurrent = st.Current.ID
		}
		if st.Status != tc.status || gotCurrent != tc.current || st.Failure != tc.failure {
			t.Errorf("%s: %+v", tc.name, st)
		}
	}
	st := domain.RoleInstructionsState(domain.RoleStateInput{Role: "backend-developer", HasContext: true, Active: &mc5, History: domain.DocumentHistory{old}, Batch: pending, AIEnabled: true})
	if st.Latest == nil || st.Latest.ID != "RID-001" {
		t.Fatalf("the latest instructions are reported, whatever they were built from: %+v", st.Latest)
	}
}

func TestRoleBatch(t *testing.T) {
	at := t0
	b := domain.RoleBatch{MainContextDraft: "MCD-004", StartedAt: t0, StartedBy: "em", Roles: []domain.RoleBatchEntry{
		{Role: "engineering-manager", Status: domain.RoleBatchPending},
		{Role: "backend-developer", Status: domain.RoleBatchPending},
	}}
	if err := b.Validate(); err != nil || strings.Join(b.Pending(), " ") != "engineering-manager backend-developer" {
		t.Fatalf("pending in batch order: %v %v", err, b.Pending())
	}
	b.Set(domain.RoleBatchEntry{Role: "engineering-manager", Status: domain.RoleBatchGenerated, Draft: "RID-001", At: &at})
	b.Set(domain.RoleBatchEntry{Role: "qa-engineer", Status: domain.RoleBatchFailed, Kind: "blocked", At: &at})
	if len(b.Roles) != 3 || b.Count(domain.RoleBatchGenerated) != 1 || b.Count(domain.RoleBatchFailed) != 1 || b.Count(domain.RoleBatchPending) != 1 {
		t.Fatalf("Set replaces or adds: %+v", b.Roles)
	}
	if e, ok := b.Entry("engineering-manager"); !ok || e.Draft != "RID-001" {
		t.Fatalf("entry: %+v", e)
	}
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []domain.RoleBatch{
		{MainContextDraft: "nope"},
		{MainContextDraft: "MCD-004", Roles: []domain.RoleBatchEntry{{Role: "qa-engineer", Status: "maybe"}}},
		{MainContextDraft: "MCD-004", Roles: []domain.RoleBatchEntry{{Role: "qa-engineer", Status: domain.RoleBatchGenerated}}},
		{MainContextDraft: "MCD-004", Roles: []domain.RoleBatchEntry{{Role: "qa-engineer", Status: domain.RoleBatchFailed}}},
		{MainContextDraft: "MCD-004", Roles: []domain.RoleBatchEntry{{Role: "qa-engineer", Status: domain.RoleBatchPending}, {Role: "qa-engineer", Status: domain.RoleBatchPending}}},
	} {
		if bad.Validate() == nil {
			t.Errorf("invalid batch accepted: %+v", bad)
		}
	}
}

func TestRoleInstructionDraftsAreGeneratedNeverApproved(t *testing.T) {
	d := roleDraft("RID-001", "backend-developer", "MCD-004")
	if err := d.Validate(); err != nil {
		t.Fatalf("a generated role draft is valid: %v", err)
	}
	if !domain.DraftGenerated.Final() || !domain.DraftApproved.Final() || domain.DraftReady.Final() {
		t.Fatal("approved and generated drafts never change")
	}

	for name, mutate := range map[string]func(*domain.GeneratedDraft){
		"ready":    func(d *domain.GeneratedDraft) { d.Status = domain.DraftReady },
		"approved": func(d *domain.GeneratedDraft) { d.Status, d.ApprovedAt = domain.DraftApproved, at(1) },
		"approvals": func(d *domain.GeneratedDraft) {
			d.Approvals = []domain.Approval{{PersonID: "em", As: domain.ApproverSupervisor, At: t0}}
		},
		"no inputs":   func(d *domain.GeneratedDraft) { d.Inputs.MainContext = nil },
		"no trigger":  func(d *domain.GeneratedDraft) { d.Trigger = nil },
		"no role":     func(d *domain.GeneratedDraft) { d.Role = "" },
		"main prefix": func(d *domain.GeneratedDraft) { d.ID = "MCD-001" },
	} {
		bad := roleDraft("RID-001", "backend-developer", "MCD-004")
		mutate(&bad)
		if bad.Validate() == nil {
			t.Errorf("%s: an invalid role draft is accepted", name)
		}
	}
	mc := draftAt("MCD-001", domain.DraftGenerated, nil)
	if mc.Validate() == nil {
		t.Fatal("main-context drafts are never generated without approval")
	}
}

func TestRoleInstructionSections(t *testing.T) {
	var titles []string
	for _, s := range domain.RoleInstructionSections {
		titles = append(titles, s.Title)
		if got, ok := domain.RoleInstructionSectionTitle(s.ID); !ok || got != s.Title {
			t.Fatalf("title of %s", s.ID)
		}
	}
	want := "Role and scope|Requirements and decisions|Responsibilities and boundaries|Dependencies and contracts|Constraints and conventions|Tests and acceptance criteria"
	if strings.Join(titles, "|") != want {
		t.Fatalf("the six sections in order: %v", titles)
	}
	if _, ok := domain.RoleInstructionSectionTitle(domain.SectionBackend); ok {
		t.Fatal("main-context sections are not role sections")
	}
}

func TestRelevantSectionsIncludeThoseCitingWhatTheRoleReads(t *testing.T) {
	api := item("API-001", domain.CategoryAPIContract, 1)
	br := item("BR-001", domain.CategoryBusinessRule, 1)
	sc := scopeWith(t, testProduct(), readsGuide(), "backend-developer", api, br)
	sections, _ := domain.RelevantSections(sc, mainContextVersion("MCD-004"))
	var ids []string
	for _, s := range sections {
		ids = append(ids, string(s.ID))
	}
	if strings.Join(ids, " ") != "business_rules backend qa_acceptance" {
		t.Fatalf("Business rules cites BR-001, which the role reads, so its approved meaning comes along: %v", ids)
	}
}
