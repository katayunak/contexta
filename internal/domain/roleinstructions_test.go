package domain_test

import (
	"errors"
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
		ID: id, ProductID: "bill", Kind: domain.DraftRoleInstructions, Role: role, Status: domain.DraftReady,
		Revision: 1, Revisions: []domain.Revision{{Revision: 1, Kind: domain.RevisionGenerated, At: t0, By: "dev"}},
		Inputs:   domain.DraftInputs{MainContext: &domain.MainContextRef{Draft: builtFrom}},
		Markdown: "# " + id,
	}
	d.ContentHash = domain.MarkdownHash(d.Markdown)
	return d
}

func TestRoleInstructionsAreCurrentWhileTheirMainContextIsActive(t *testing.T) {
	d := roleDraft("RID-001", "backend-developer", "MCD-004")
	active := mainContextVersion("MCD-004")
	f := domain.RoleInstructionsFreshness(d, &active)
	if !f.Current || len(f.Reasons) != 0 || domain.RoleDraftLabel(d, f) != domain.LabelWaitingForApproval {
		t.Fatalf("built from the active main context, waiting for approval: %+v", f)
	}
	if err := domain.CheckRoleApprovable(d, f); err != nil {
		t.Fatalf("a ready draft built from the active main context is approvable: %v", err)
	}
	approved := d
	approved.Status, approved.ApprovedAt = domain.DraftApproved, at(20)
	if domain.RoleDraftLabel(approved, f) != domain.LabelCurrent {
		t.Fatal("approved and built from the active main context: current")
	}
	if err := domain.CheckRoleApprovable(approved, f); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("approved drafts never change: %v", err)
	}

	newer := mainContextVersion("MCD-005")
	f = domain.RoleInstructionsFreshness(d, &newer)
	if f.Current || len(f.Reasons) != 1 || f.Reasons[0] != "Built from MCD-004; MCD-005 is now the active main context" ||
		domain.RoleDraftLabel(d, f) != domain.LabelOutdated || domain.RoleDraftLabel(approved, f) != domain.LabelOutdated {
		t.Fatalf("a newer active main context outdates them: %+v", f)
	}
	if err := domain.CheckRoleApprovable(d, f); !errors.Is(err, domain.ErrConflict) || !strings.Contains(err.Error(), "generate instructions for the active main context") {
		t.Fatalf("a draft built from an earlier main context can never be approved: %v", err)
	}
	if d.BuiltFrom() != "MCD-004" {
		t.Fatal(d.BuiltFrom())
	}
}

func TestRoleInstructionsState(t *testing.T) {
	mc4, mc5 := mainContextVersion("MCD-004"), mainContextVersion("MCD-005")
	approvedOld := roleDraft("RID-001", "backend-developer", "MCD-004")
	approvedOld.Status, approvedOld.ApprovedAt = domain.DraftApproved, at(15)
	readyOld := roleDraft("RID-001", "backend-developer", "MCD-004")
	waiting := roleDraft("RID-002", "backend-developer", "MCD-005")
	approvedNew := waiting
	approvedNew.Status, approvedNew.ApprovedAt = domain.DraftApproved, at(40)

	for _, tc := range []struct {
		name     string
		in       domain.RoleStateInput
		status   domain.RoleStatus
		draft    string
		approved string
		current  bool
	}{
		{"no context", domain.RoleStateInput{HasContext: false, Active: &mc5, History: domain.DocumentHistory{approvedNew}, AIEnabled: true}, domain.RoleNoContext, "", "RID-002", false},
		{"no main context yet", domain.RoleStateInput{HasContext: true, AIEnabled: true}, domain.RoleNone, "", "", false},
		{"approved and current", domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{approvedNew, approvedOld}, AIEnabled: true}, domain.RoleApprovedCurrent, "RID-002", "RID-002", true},
		{"waiting for approval", domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{waiting, approvedOld}, AIEnabled: true}, domain.RoleWaitingForApproval, "RID-002", "RID-001", false},
		{"approved for an earlier main context", domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{approvedOld}, AIEnabled: true}, domain.RoleApprovedOutdated, "", "RID-001", false},
		{"approved earlier, AI off", domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{approvedOld}}, domain.RoleApprovedOutdated, "", "RID-001", false},
		{"a new main context", domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{readyOld}, AIEnabled: true}, domain.RoleNewMainContext, "", "", false},
		{"never generated", domain.RoleStateInput{HasContext: true, Active: &mc4, AIEnabled: true}, domain.RoleNewMainContext, "", "", false},
		{"never generated, AI off", domain.RoleStateInput{HasContext: true, Active: &mc4}, domain.RoleNone, "", "", false},
	} {
		st := domain.RoleInstructionsState(tc.in)
		draft, approved := "", ""
		if st.Draft != nil {
			draft = st.Draft.ID
		}
		if st.Approved != nil {
			approved = st.Approved.ID
		}
		cur, ok := st.Current()
		if st.Status != tc.status || draft != tc.draft || approved != tc.approved || ok != tc.current || (ok && cur.ID != draft) {
			t.Errorf("%s: %+v", tc.name, st)
		}
	}
	st := domain.RoleInstructionsState(domain.RoleStateInput{HasContext: true, Active: &mc5, History: domain.DocumentHistory{readyOld}, AIEnabled: true})
	if st.Latest == nil || st.Latest.ID != "RID-001" {
		t.Fatalf("the latest instructions are reported, whatever they were built from: %+v", st.Latest)
	}
}

func TestRoleInstructionDrafts(t *testing.T) {
	d := roleDraft("RID-001", "backend-developer", "MCD-004")
	if err := d.Validate(); err != nil {
		t.Fatalf("a ready role draft is valid: %v", err)
	}
	approved := d
	approved.Status, approved.ApprovedAt = domain.DraftApproved, at(1)
	approved.Approvals = []domain.Approval{{PersonID: "em", As: domain.ApproverSupervisor, At: t0, Revision: 1}}
	if err := approved.Validate(); err != nil {
		t.Fatalf("an approved role draft is valid: %v", err)
	}
	for name, mutate := range map[string]func(*domain.GeneratedDraft){
		"rejected": func(d *domain.GeneratedDraft) {
			d.Status, d.Rejection = domain.DraftRejected, &domain.Rejection{PersonID: "em", At: t0, Feedback: "x"}
		},
		"no inputs":   func(d *domain.GeneratedDraft) { d.Inputs.MainContext = nil },
		"no role":     func(d *domain.GeneratedDraft) { d.Role = "" },
		"main prefix": func(d *domain.GeneratedDraft) { d.ID = "MCD-001" },
		"an update": func(d *domain.GeneratedDraft) {
			*d = d.NextRevision(domain.Revision{Kind: domain.RevisionUpdate, At: t0, By: "em"})
		},
	} {
		bad := roleDraft("RID-001", "backend-developer", "MCD-004")
		mutate(&bad)
		if bad.Validate() == nil {
			t.Errorf("%s: an invalid role draft is accepted", name)
		}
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
