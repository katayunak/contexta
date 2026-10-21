package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"contexta/internal/domain"
)

func answer(paragraphs ...domain.Paragraph) domain.DraftAnswer {
	return domain.DraftAnswer{
		Summary:  []domain.Paragraph{{Text: "Bill pays bills.", Sources: []string{"GOAL-001"}}},
		Sections: []domain.AnswerSection{{ID: domain.SectionBackend, Paragraphs: paragraphs}},
	}
}

var hashSources = []domain.DraftSource{
	{ItemID: "GOAL-001", Version: 1, ContentHash: "aaa"},
	{ItemID: "API-001", Version: 2, ContentHash: "bbb"},
	{ItemID: "DB-001", Version: 1, ContentHash: "ccc"},
}

func backendHash(a domain.DraftAnswer, sources []domain.DraftSource) string {
	for _, h := range a.SectionHashes(sources) {
		if h.ID == domain.SectionBackend {
			return h.Hash
		}
	}
	return ""
}

func TestSectionHash(t *testing.T) {
	base := answer(domain.Paragraph{Text: "Payments go through the provider API.", Sources: []string{"API-001", "DB-001"}})
	hashes := base.SectionHashes(hashSources)
	if len(hashes) != 2 || hashes[0].ID != domain.SummarySection || hashes[1].ID != domain.SectionBackend || len(hashes[1].Hash) != 64 {
		t.Fatalf("In short first, then the sections, as full SHA-256: %+v", hashes)
	}
	h := backendHash(base, hashSources)

	whitespace := answer(domain.Paragraph{Text: "  Payments go\n through   the provider API. ", Sources: []string{"DB-001", "API-001"}})
	if backendHash(whitespace, hashSources) != h {
		t.Fatal("whitespace and citation order alone must not change the hash")
	}
	reworded := answer(domain.Paragraph{Text: "Payments use the provider API.", Sources: []string{"API-001", "DB-001"}})
	if backendHash(reworded, hashSources) == h {
		t.Fatal("rewording changes the hash")
	}
	added := answer(
		domain.Paragraph{Text: "Payments go through the provider API.", Sources: []string{"API-001", "DB-001"}},
		domain.Paragraph{Text: "More.", Sources: []string{"API-001"}},
	)
	if backendHash(added, hashSources) == h {
		t.Fatal("an added paragraph changes the hash")
	}
	bumped := append([]domain.DraftSource{}, hashSources...)
	bumped[1].Version = 3
	if backendHash(base, bumped) == h {
		t.Fatal("a changed citation version changes the hash")
	}
	rehashed := append([]domain.DraftSource{}, hashSources...)
	rehashed[2].ContentHash = "ddd"
	if backendHash(base, rehashed) == h {
		t.Fatal("a changed citation content hash changes the hash")
	}
}

func draftAt(id string, status domain.DraftStatus, approvedAt *time.Time) domain.GeneratedDraft {
	d := domain.GeneratedDraft{ID: id, ProductID: "bill", Kind: domain.DraftMainContext, Status: status, ApprovedAt: approvedAt, Markdown: "# " + id,
		Revision: 1, Revisions: []domain.Revision{{Revision: 1, Kind: domain.RevisionGenerated, At: t0, By: "pm"}}}
	if status == domain.DraftRejected {
		d.Rejection = &domain.Rejection{PersonID: "em", At: t0, Feedback: "Rejected before fixes existed."}
	}
	d.ContentHash = domain.MarkdownHash(d.Markdown)
	return d
}

func at(minutes int) *time.Time {
	t := t0.Add(time.Duration(minutes) * time.Minute)
	return &t
}

func TestActiveVersionIsTheLatestApproval(t *testing.T) {
	drafts := []domain.GeneratedDraft{
		draftAt("MCD-001", domain.DraftApproved, at(10)),
		draftAt("MCD-002", domain.DraftApproved, at(30)),
		draftAt("MCD-003", domain.DraftRejected, nil),
		draftAt("MCD-004", domain.DraftReady, nil),
		{ID: "RID-001", Kind: domain.DraftRoleInstructions, Role: "qa-engineer", Status: domain.DraftApproved, ApprovedAt: at(60)},
	}
	h := domain.History(drafts, domain.DraftMainContext, "")
	if len(h) != 4 || h[0].ID != "MCD-004" {
		t.Fatalf("history holds the main context's drafts, newest first: %+v", h)
	}
	active, ok := h.Active()
	if !ok || active.ID != "MCD-002" {
		t.Fatalf("the latest approval is active, got %s", active.ID)
	}
	if !h.Superseded(drafts[0]) || h.Superseded(drafts[1]) {
		t.Fatal("an older approved version is superseded; the active one is not")
	}
	if open, ok := h.OpenDraft(); !ok || open.ID != "MCD-004" {
		t.Fatalf("the newest unapproved draft is open: %+v", open)
	}

	tie := domain.History([]domain.GeneratedDraft{draftAt("MCD-007", domain.DraftApproved, at(5)), draftAt("MCD-012", domain.DraftApproved, at(5))}, domain.DraftMainContext, "")
	if a, _ := tie.Active(); a.ID != "MCD-012" {
		t.Fatalf("on a tie the higher ID is active (numerically), got %s", a.ID)
	}
	if _, ok := domain.History(nil, domain.DraftMainContext, "").Active(); ok {
		t.Fatal("no drafts, no active version")
	}
}

func TestReadyDraftIsSupersededByANewerDraft(t *testing.T) {
	older, newer := draftAt("MCD-001", domain.DraftReady, nil), draftAt("MCD-002", domain.DraftRejected, nil)
	h := domain.History([]domain.GeneratedDraft{older, newer}, domain.DraftMainContext, "")
	current := domain.Freshness{Current: true}
	if !h.Superseded(older) || domain.MainContextLabel(h, older, current) != domain.LabelSuperseded {
		t.Fatal("a ready draft with a newer draft is superseded, even if the newer one was rejected")
	}
	err := domain.CheckMainContextApprovable(h, older, current)
	if !errors.Is(err, domain.ErrConflict) || !strings.Contains(err.Error(), "superseded by MCD-002") {
		t.Fatalf("a superseded draft can't be approved: %v", err)
	}
	if domain.MainContextLabel(h, newer, current) != domain.LabelRejected {
		t.Fatal("rejected drafts are labelled rejected")
	}
}

func TestMainContextLabels(t *testing.T) {
	ready := draftAt("MCD-001", domain.DraftReady, nil)
	h := domain.History([]domain.GeneratedDraft{ready}, domain.DraftMainContext, "")
	if got := domain.MainContextLabel(h, ready, domain.Freshness{Current: true}); got != domain.LabelWaitingForApproval {
		t.Fatalf("a current ready draft waits for approval, got %s", got)
	}
	if got := domain.MainContextLabel(h, ready, domain.Freshness{Reasons: []string{"x"}}); got != domain.LabelDraftOutdated {
		t.Fatalf("an outdated ready draft is outdated, got %s", got)
	}
	approved := draftAt("MCD-001", domain.DraftApproved, at(1))
	h = domain.History([]domain.GeneratedDraft{approved}, domain.DraftMainContext, "")
	if got := domain.MainContextLabel(h, approved, domain.Freshness{Reasons: []string{"x"}}); got != domain.LabelActive {
		t.Fatalf("the active version stays active when outdated, got %s", got)
	}
}

func TestMainContextApprovalNeedsThePMAndTheSupervisor(t *testing.T) {
	p := testProduct()
	if as, ok := domain.MainContextApprover(p, "pm"); !ok || as != domain.ApproverProductManager {
		t.Fatal("the PM approves as Product Manager")
	}
	if as, ok := domain.MainContextApprover(p, "em"); !ok || as != domain.ApproverSupervisor {
		t.Fatal("the supervisor approves as supervisor")
	}
	if _, ok := domain.MainContextApprover(p, "dev"); ok {
		t.Fatal("members may not approve the main context")
	}
	required := domain.RequiredApprovers(p, draftAt("MCD-001", domain.DraftReady, nil))
	if len(required) != 2 || required[0] != domain.ApproverProductManager || required[1] != domain.ApproverSupervisor {
		t.Fatalf("the main context needs the PM and the EM: %v", required)
	}

	d := draftAt("MCD-001", domain.DraftReady, nil)
	d, done, err := d.Approve("pm", domain.ApproverProductManager, t0, required)
	if err != nil || done || d.Status != domain.DraftReady || len(d.MissingApprovers(required)) != 1 || d.MissingApprovers(required)[0] != domain.ApproverSupervisor {
		t.Fatalf("one approval is not enough: %+v %v", d, err)
	}
	if d.Approvals[0].Revision != 1 {
		t.Fatalf("an approval records the revision it approves: %+v", d.Approvals)
	}
	if _, _, err := d.Approve("pm", domain.ApproverProductManager, t0, required); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("approving twice changes nothing: %v", err)
	}
	approved, done, err := d.Approve("em", domain.ApproverSupervisor, t0.Add(time.Hour), required)
	if err != nil || !done || approved.Status != domain.DraftApproved || approved.ApprovedAt == nil || !approved.ApprovedAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("the second valid approval approves: %+v %v", approved, err)
	}
	if len(d.Approvals) != 1 {
		t.Fatal("Approve must not modify the draft it was called on")
	}
	if _, _, err := approved.Approve("dev", domain.ApproverProductManager, t0, required); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("an approved draft never changes: %v", err)
	}

	supervisorOnly, _, _ := draftAt("MCD-002", domain.DraftReady, nil).Approve("em", domain.ApproverSupervisor, t0, required)
	if supervisorOnly.Status != domain.DraftReady {
		t.Fatal("the supervisor alone does not approve")
	}
	if _, _, err := supervisorOnly.Approve("someone-else", domain.ApproverSupervisor, t0, required); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("two approvals in the same capacity don't approve: %v", err)
	}
}

func TestApprovalsCountOnlyForTheCurrentRevision(t *testing.T) {
	required := domain.MainContextApprovers
	d, _, err := draftAt("MCD-001", domain.DraftReady, nil).Approve("pm", domain.ApproverProductManager, t0, required)
	if err != nil {
		t.Fatal(err)
	}
	next := d.NextRevision(domain.Revision{Kind: domain.RevisionFix, At: t0, By: "em",
		Entries: []domain.RevisionEntry{{Ref: "summary.1", Action: domain.EntryRemove}}})
	if next.ID != d.ID || next.Revision != 2 || len(next.Revisions) != 2 || next.Revisions[1].Revision != 2 || next.Status != domain.DraftReady {
		t.Fatalf("the next revision keeps the draft's ID and status: %+v", next)
	}
	if len(next.Approvals) != 1 || len(next.CurrentApprovals()) != 0 || next.ApprovedBy("pm") {
		t.Fatalf("approvals of the earlier revision stay as history but no longer count: %+v", next.Approvals)
	}
	if missing := next.MissingApprovers(required); len(missing) != 2 {
		t.Fatalf("both approvals are needed again: %v", missing)
	}
	if len(d.Revisions) != 1 {
		t.Fatal("NextRevision must not modify the draft it was called on")
	}
	again, _, err := next.Approve("pm", domain.ApproverProductManager, t0, required)
	if err != nil || len(again.CurrentApprovals()) != 1 || again.CurrentApprovals()[0].Revision != 2 {
		t.Fatalf("the PM approves the new revision: %+v %v", again.Approvals, err)
	}
	if err := next.CheckRevision(1); !errors.Is(err, domain.ErrConflict) || !strings.Contains(err.Error(), "revision 2, not 1") {
		t.Fatalf("a request about an earlier revision is refused: %v", err)
	}
	if err := next.CheckRevision(2); err != nil {
		t.Fatal(err)
	}
}

func TestRoleInstructionsAreApprovedByTheirTeamsSupervisor(t *testing.T) {
	p := testProduct()
	for role, want := range map[string]domain.ApproverRole{
		"backend-developer":           domain.ApproverSupervisor,
		"qa-engineer":                 domain.ApproverSupervisor,
		domain.RoleProductManager:     domain.ApproverProductManager,
		"designer":                    domain.ApproverProductManager,
		"associate-product-manager":   domain.ApproverProductManager,
		domain.RoleEngineeringManager: domain.ApproverSupervisor,
	} {
		as, ok := domain.RoleApprover(p, role)
		if !ok || as != want {
			t.Errorf("%s is approved as %s, got %s", role, want, as)
		}
		if got := domain.RequiredApprovers(p, roleDraft("RID-001", role, "MCD-004")); len(got) != 1 || got[0] != want {
			t.Errorf("%s needs one approval: %v", role, got)
		}
	}
	if domain.ApproverPerson(p, domain.ApproverSupervisor) != "em" || domain.ApproverPerson(p, domain.ApproverProductManager) != "pm" {
		t.Fatal("the capacities are held by the EM and the PM")
	}
	p.Roles = append(p.Roles, domain.RoleDef{ID: "tech-lead", Name: "Tech Lead", Custom: true})
	if _, ok := domain.RoleApprover(p, "tech-lead"); ok || len(domain.RequiredApprovers(p, roleDraft("RID-002", "tech-lead", "MCD-004"))) != 0 {
		t.Fatal("a custom role without a team has nobody to approve it")
	}

	d := roleDraft("RID-001", "backend-developer", "MCD-004")
	approved, done, err := d.Approve("em", domain.ApproverSupervisor, t0, domain.RequiredApprovers(p, d))
	if err != nil || !done || approved.Status != domain.DraftApproved {
		t.Fatalf("one approval by the team's supervisor approves: %+v %v", approved, err)
	}
	if _, _, err := d.Approve("pm", domain.ApproverProductManager, t0, domain.RequiredApprovers(p, d)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("the PM doesn't approve a tech-team role: %v", err)
	}
}

func TestRejectedDraftsStayReadableAndFinal(t *testing.T) {
	rejected := draftAt("MCD-001", domain.DraftRejected, nil)
	if err := rejected.Validate(); err != nil {
		t.Fatalf("a draft rejected before fixes existed is still valid: %v", err)
	}
	if !domain.DraftRejected.Final() || !domain.DraftApproved.Final() || domain.DraftReady.Final() {
		t.Fatal("approved and rejected drafts never change")
	}
	h := domain.History([]domain.GeneratedDraft{rejected}, domain.DraftMainContext, "")
	if _, ok := h.OpenDraft(); ok {
		t.Fatal("a rejected draft is not open")
	}
	if err := domain.CheckMainContextApprovable(h, rejected, domain.Freshness{Current: true}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a rejected draft can never be approved: %v", err)
	}
	if _, _, err := rejected.Approve("em", domain.ApproverSupervisor, t0, domain.MainContextApprovers); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("a rejected draft can never be approved: %v", err)
	}
	if domain.DraftRejected.Valid(domain.DraftRoleInstructions) {
		t.Fatal("role instructions were never rejected")
	}
}

func TestMainContextFreshnessReasons(t *testing.T) {
	api := item("API-001", domain.CategoryAPIContract, 1)
	db := item("DB-001", domain.CategoryDatabase, 1)
	br := item("BR-001", domain.CategoryBusinessRule, 1)
	c := domain.NewCatalog(testProduct(), []domain.Item{api, db, br})
	mc := domain.MainContextGenerator{}.Generate(c)
	d := draftAt("MCD-001", domain.DraftReady, nil)
	d.Inputs.SourceFingerprint = mc.Fingerprint
	for _, s := range mc.Sources {
		d.Sources = append(d.Sources, domain.DraftSource{ItemID: s.ItemID, Version: s.Version, ContentHash: s.ContentHash})
	}
	if f := domain.MainContextFreshness(d, c, mc); !f.Current || len(f.Reasons) != 0 {
		t.Fatalf("same fingerprint: current, got %+v", f)
	}

	db2 := db
	db2.Version, db2.Summary = 2, "Changed."
	archived := br
	archived.Lifecycle = domain.LifecycleArchived
	added := item("API-007", domain.CategoryAPIContract, 1)
	c2 := domain.NewCatalog(testProduct(), []domain.Item{api, db2, archived, added})
	f := domain.MainContextFreshness(d, c2, domain.MainContextGenerator{}.Generate(c2))
	want := []string{"BR-001 archived", "DB-001 v1 → v2", "API-007 added"}
	if f.Current || strings.Join(f.Reasons, "|") != strings.Join(want, "|") {
		t.Fatalf("reasons name what changed: %q", f.Reasons)
	}

	linked := api
	linked.Relations = []domain.Relation{{Type: domain.RelationDependsOn, Target: "DB-001", PinnedVersion: 1}}
	c3 := domain.NewCatalog(testProduct(), []domain.Item{linked, db, br})
	mc3 := domain.MainContextGenerator{}.Generate(c3)
	// The relation is not part of the content hash, so only the link changed.
	f = domain.MainContextFreshness(d, c3, mc3)
	if f.Current || len(f.Reasons) != 1 || f.Reasons[0] != "Capabilities or relationships changed" {
		t.Fatalf("a link change without item changes: %q", f.Reasons)
	}
}

func TestDraftValidation(t *testing.T) {
	d := draftAt("MCD-001", domain.DraftReady, nil)
	if err := d.Validate(); err != nil {
		t.Fatalf("valid draft: %v", err)
	}
	bad := d
	bad.Markdown += "tampered"
	if err := bad.Validate(); err == nil {
		t.Fatal("the content hash must match the Markdown")
	}
	bad = d
	bad.Status = domain.DraftApproved
	if err := bad.Validate(); err == nil {
		t.Fatal("an approved draft records when")
	}
	bad = d
	bad.ID = "RID-001"
	if err := bad.Validate(); err == nil {
		t.Fatal("main-context drafts are MCD-…")
	}
	for name, mutate := range map[string]func(*domain.GeneratedDraft){
		"no revision":        func(d *domain.GeneratedDraft) { d.Revision = 0 },
		"a revision missing": func(d *domain.GeneratedDraft) { d.Revision = 2 },
		"a fix first":        func(d *domain.GeneratedDraft) { d.Revisions[0].Kind = domain.RevisionFix },
		"an approval too late": func(d *domain.GeneratedDraft) {
			d.Approvals = []domain.Approval{{PersonID: "pm", As: domain.ApproverProductManager, At: t0, Revision: 2}}
		},
		"an approval of nothing": func(d *domain.GeneratedDraft) {
			d.Approvals = []domain.Approval{{PersonID: "pm", As: domain.ApproverProductManager, At: t0}}
		},
	} {
		bad := draftAt("MCD-001", domain.DraftReady, nil)
		mutate(&bad)
		if bad.Validate() == nil {
			t.Errorf("%s: an invalid draft is accepted", name)
		}
	}
	fixed := d.NextRevision(domain.Revision{Kind: domain.RevisionFix, At: t0, By: "pm"})
	if fixed.Validate() == nil {
		t.Fatal("a fix changes at least one entry")
	}
	fixed = d.NextRevision(domain.Revision{Kind: domain.RevisionFix, At: t0, By: "pm", Entries: []domain.RevisionEntry{{Ref: "backend.1", Action: domain.EntryFix}}})
	if fixed.Validate() == nil {
		t.Fatal("a fixed entry needs the reviewer's note")
	}
	fixed = d.NextRevision(domain.Revision{Kind: domain.RevisionFix, At: t0, By: "pm", Entries: []domain.RevisionEntry{{Ref: "backend.1", Action: domain.EntryFix, Note: "Wrong timeout."}}})
	if err := fixed.Validate(); err != nil {
		t.Fatalf("a fix with a note is valid: %v", err)
	}
	updated := d.NextRevision(domain.Revision{Kind: domain.RevisionUpdate, At: t0, By: "pm", Entries: []domain.RevisionEntry{{Ref: "backend.1", Action: domain.EntryRewrite}}})
	if err := updated.Validate(); err != nil {
		t.Fatalf("an update is valid: %v", err)
	}
}
