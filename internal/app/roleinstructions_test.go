package app_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"contexta/internal/ai"
	"contexta/internal/app"
	"contexta/internal/domain"
)

func roleRequests(f *ai.Fake) []ai.Request {
	var out []ai.Request
	for _, r := range f.Completions() {
		if r.Task == ai.RoleInstructionsPrompt || r.Task == ai.RoleInstructionsFixPrompt {
			out = append(out, r)
		}
	}
	return out
}

func instructionsView(t *testing.T, svc *app.Service, actor string) app.RoleInstructionsView {
	t.Helper()
	v, err := svc.RoleInstructions(ctx, actor, "bill")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// allInstructions is every role's instructions as the PM and the EM see them
// together: each is shown their own team's roles. Rows follow the product's
// role order.
func allInstructions(t *testing.T, svc *app.Service) app.RoleInstructionsView {
	t.Helper()
	pm, em := instructionsView(t, svc, "maya"), instructionsView(t, svc, "marcus")
	rows := map[string]app.RoleInstructionsRow{}
	for _, r := range append(append([]app.RoleInstructionsRow{}, pm.Roles...), em.Roles...) {
		rows[r.Role] = r
	}
	p, err := svc.GetProduct(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	out := em
	out.Roles = nil
	for _, r := range p.Roles {
		if row, ok := rows[r.ID]; ok {
			out.Roles = append(out.Roles, row)
		}
	}
	return out
}

// supervisorOf is who supervises a template role's team in the test Bill.
func supervisorOf(role string) string {
	if domain.TemplateTeam(role) == domain.TeamProduct {
		return "maya"
	}
	return "marcus"
}

func roleRow(t *testing.T, v app.RoleInstructionsView, role string) app.RoleInstructionsRow {
	t.Helper()
	for _, r := range v.Roles {
		if r.Role == role {
			return r
		}
	}
	t.Fatalf("no role %s in %+v", role, v.Roles)
	return app.RoleInstructionsRow{}
}

func statuses(v app.RoleInstructionsView) string {
	var out []string
	for _, r := range v.Roles {
		out = append(out, r.Role+":"+string(r.Status))
	}
	return strings.Join(out, " ")
}

func exportRole(t *testing.T, svc *app.Service, role, draftID string) (map[string]any, string) {
	t.Helper()
	file, err := svc.ExportRole(ctx, supervisorOf(role), "bill", role, draftID)
	if err != nil {
		t.Fatalf("export %s: %v", role, err)
	}
	return frontmatterOf(t, file.Data), string(file.Data)
}

func countEvents(t *testing.T, svc *app.Service, kind domain.ActivityKind) []app.ActivityView {
	t.Helper()
	events, err := svc.Activity(ctx, "bill", app.ActivityFilter{Limit: 500})
	if err != nil {
		t.Fatal(err)
	}
	var out []app.ActivityView
	for _, e := range events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

// activate generates the main context and has the PM and the EM approve
// it, which makes it the active main context.
func activate(t *testing.T, svc *app.Service) app.DraftView {
	t.Helper()
	d := generate(t, svc, "maya")
	approve(t, svc, "maya", d.ID)
	return approve(t, svc, "marcus", d.ID)
}

func generateRole(t *testing.T, svc *app.Service, actor, role string) app.DraftView {
	t.Helper()
	d, err := awaitRun(svc, actor)(svc.GenerateRoleInstructions(ctx, actor, "bill", role))
	if err != nil {
		t.Fatalf("generate %s as %s: %v", role, actor, err)
	}
	return d
}

func TestRoleInstructionsAreGeneratedOnRequestAndApprovedByTheTeamsSupervisor(t *testing.T) {
	f := aiBill(t)
	ux := fields(domain.CategoryUXDesign, "Checkout flow")
	ux.Body = "UX-ONLY-TEXT"
	approveNew(t, f.svc, "lena", ux)
	pending := fields(domain.CategoryArchitecture, "Pending idea")
	pending.Body = "PENDING-ONLY-TEXT"
	submit(t, f.svc, "daniel", draft(t, f.svc, "daniel", pending).ID)

	row := roleRow(t, instructionsView(t, f.svc, "daniel"), "backend-developer")
	if row.Status != domain.RoleNone || row.Generate.Allowed || !strings.Contains(row.Generate.Reason, "No main context is active yet") {
		t.Fatalf("nothing to build from before a main context is approved: %+v %+v", row, row.Generate)
	}
	_, err := awaitRun(f.svc, "daniel")(f.svc.GenerateRoleInstructions(ctx, "daniel", "bill", "backend-developer"))
	requireErr(t, err, domain.ErrConflict)

	mc := activate(t, f.svc)
	if len(roleRequests(f.fake)) != 0 {
		t.Fatal("approving a main context generates no role instructions")
	}
	v := allInstructions(t, f.svc)
	want := "product-manager:new_main_context associate-product-manager:new_main_context engineering-manager:new_main_context backend-developer:new_main_context " +
		"frontend-developer:no_context ios-developer:no_context android-developer:no_context qa-engineer:no_context designer:new_main_context devops-engineer:no_context"
	if statuses(v) != want || v.MainContext == nil || v.MainContext.Draft != mc.ID {
		t.Fatalf("each role with context shows the new main context:\n%s", statuses(v))
	}
	row = roleRow(t, instructionsView(t, f.svc, "daniel"), "backend-developer")
	if !strings.HasPrefix(row.Notice, "MCD-001 was approved on ") || !row.Generate.Allowed || row.Generate.BasedOn != "MCD-001" || row.Generate.Request == nil ||
		row.Approver != "Engineering Manager" || row.Team != domain.TeamTech || !strings.Contains(row.Note, "There are no role instructions for MCD-001 yet.") {
		t.Fatalf("a member sees the notice and can generate: %+v %+v", row, row.Generate)
	}
	if fm, body := exportRole(t, f.svc, "backend-developer", ""); fm["source"] != "rules-engine" || !strings.Contains(body, "There are no role instructions for MCD-001 yet.") {
		t.Fatalf("the export is the rules-engine view, saying why:\n%s", body)
	}

	_, err = awaitRun(f.svc, "lena")(f.svc.GenerateRoleInstructions(ctx, "lena", "bill", "backend-developer"))
	requireErr(t, err, domain.ErrForbidden) // the designer isn't shown the backend developer's instructions
	_, err = awaitRun(f.svc, "noah")(f.svc.GenerateRoleInstructions(ctx, "noah", "bill", "backend-developer"))
	requireErr(t, err, domain.ErrForbidden)
	_, err = awaitRun(f.svc, "daniel")(f.svc.GenerateRoleInstructions(ctx, "daniel", "bill", "poet"))
	requireErr(t, err, domain.ErrNotFound)
	_, err = awaitRun(f.svc, "marcus")(f.svc.GenerateRoleInstructions(ctx, "marcus", "bill", "qa-engineer"))
	requireErr(t, err, domain.ErrConflict) // no approved context

	rd := generateRole(t, f.svc, "daniel", "backend-developer")
	if rd.ID != "RID-001" || rd.Status != domain.DraftReady || rd.Label != domain.LabelWaitingForApproval || rd.Revision != 1 || rd.CreatedBy.ID != "daniel" ||
		!rd.Approvable || rd.Permissions.CanApprove || len(rd.Missing) != 1 || rd.Missing[0].Person.ID != "marcus" ||
		rd.RoleNote != "AI-written from the approved main context MCD-001; waiting for the Engineering Manager's approval." {
		t.Fatalf("a member's request gives a draft waiting for the EM: %+v %q", rd.DraftSummary, rd.RoleNote)
	}
	if rd.RoleInputs == nil || rd.RoleInputs.MainContext.Draft != "MCD-001" || len(rd.RoleInputs.MainContextSections) == 0 || rd.RoleInputs.RoleFingerprint == "" ||
		rd.MainContextFreshness == nil || !rd.MainContextFreshness.Current {
		t.Fatalf("the recorded inputs: %+v", rd.RoleInputs)
	}
	if rd.Generation.PromptVersion != "role-instructions-v3" || len(rd.Answer.Sections) != 6 || rd.Answer.Sections[0].Title != "Role and scope" ||
		!strings.Contains(rd.Markdown, "approved by the Engineering Manager before it is exported") || rd.RulesEngine == "" {
		t.Fatalf("the instructions: %+v", rd.Answer.Sections)
	}
	_, err = awaitRun(f.svc, "marcus")(f.svc.GenerateRoleInstructions(ctx, "marcus", "bill", "backend-developer"))
	requireErr(t, err, domain.ErrConflict)
	if !strings.Contains(err.Error(), "RID-001 already holds the Backend Developer instructions for MCD-001; fix it instead") {
		t.Fatalf("one draft per role per main context: %v", err)
	}
	if row := roleRow(t, instructionsView(t, f.svc, "marcus"), "backend-developer"); row.Status != domain.RoleWaitingForApproval || row.Draft != "RID-001" ||
		!row.CanApprove || row.Generate.Allowed || row.Notice != "" || row.Note != "RID-001 (revision 1) waits for the Engineering Manager's approval." {
		t.Fatalf("the EM sees the draft waiting for his approval: %+v", row)
	}
	if fm, body := exportRole(t, f.svc, "backend-developer", ""); fm["source"] != "rules-engine" || !strings.Contains(body, "RID-001 (revision 1) waits for the Engineering Manager's approval.") {
		t.Fatalf("until approved, the export is the rules-engine view:\n%s", body)
	}
	_, err = f.svc.ExportRole(ctx, "marcus", "bill", "backend-developer", "RID-001")
	requireErr(t, err, domain.ErrConflict) // not approved

	// Only the role's inputs reach the provider: no people, no unmerged
	// work, no unrelated section.
	reqs := roleRequests(f.fake)
	if len(reqs) != 1 {
		t.Fatalf("one request: %d", len(reqs))
	}
	for _, leak := range []string{"PENDING-ONLY-TEXT", "Pending idea", "Maya Chen", "Marcus Lee", "Daniel Okafor", "Lena Park", "UX-ONLY-TEXT", "Checkout flow"} {
		if strings.Contains(reqs[0].Prompt, leak) {
			t.Errorf("the role request contains %q", leak)
		}
	}

	_, err = f.svc.ApproveDraft(ctx, "daniel", "bill", "RID-001", app.RevisionInput{})
	requireErr(t, err, domain.ErrForbidden)
	if !strings.Contains(err.Error(), "only the Engineering Manager approves the Backend Developer role's instructions") {
		t.Fatalf("the 403 says who approves: %v", err)
	}
	_, err = f.svc.ApproveDraft(ctx, "maya", "bill", "RID-001", app.RevisionInput{})
	requireErr(t, err, domain.ErrForbidden) // the PM isn't even shown a tech-team role
	waiting, _ := f.svc.Drafts(ctx, "marcus", "bill", app.DraftFilter{Kind: domain.DraftRoleInstructions})
	if len(waiting) != 1 || !waiting[0].CanApprove {
		t.Fatalf("the draft waits for the EM's approval: %+v", waiting)
	}
	approved := approve(t, f.svc, "marcus", "RID-001")
	if approved.Status != domain.DraftApproved || approved.Label != domain.LabelCurrent || approved.Permissions.CanFix ||
		!strings.HasPrefix(approved.RoleNote, "AI-written from the approved main context MCD-001; approved by Marcus Lee (Engineering Manager) on ") {
		t.Fatalf("one approval by the team's supervisor approves: %+v %q", approved.DraftSummary, approved.RoleNote)
	}
	if row := roleRow(t, instructionsView(t, f.svc, "daniel"), "backend-developer"); row.Status != domain.RoleApprovedCurrent || row.Approved != "RID-001" || row.BuiltFrom != "MCD-001" {
		t.Fatalf("approved and current: %+v", row)
	}
	fm, body := exportRole(t, f.svc, "backend-developer", "")
	by, _ := fm["approved_by"].(map[string]any)
	if fm["source"] != "ai-approved" || fm["format"] != 2 || fm["revision"] != 1 || fm["generated_from"] != "MCD-001" || fm["draft"] != "RID-001" ||
		by["person"] != "marcus" || by["as"] != "engineering_manager" || fm["reviewed"] != nil ||
		fm["freshness"] != "current" || fm["main_context_freshness"] != "current" || fm["identity"] != "simulated" || !strings.HasSuffix(body, approved.Markdown) {
		t.Fatalf("the export is the approved Markdown: %v", fm)
	}
	if generated := countEvents(t, f.svc, domain.ActivityRoleInstructionsGenerated); len(generated) != 1 || generated[0].Role != "backend-developer" ||
		generated[0].DraftID != "RID-001" || generated[0].Actor.ID != "daniel" {
		t.Fatalf("the generation is recorded with the role: %+v", generated)
	}
	if !hasSummary(countEvents(t, f.svc, domain.ActivityDocumentApproved), domain.ActivityDocumentApproved, "RID-001 is now the approved Backend Developer instructions, built from MCD-001.") {
		t.Fatal("the approval is recorded")
	}

	// Product-team roles: the designer generates her own, the PM approves.
	designer := generateRole(t, f.svc, "lena", "designer")
	_, err = f.svc.Draft(ctx, "marcus", "bill", designer.ID)
	requireErr(t, err, domain.ErrForbidden)
	_, err = f.svc.ApproveDraft(ctx, "lena", "bill", designer.ID, app.RevisionInput{})
	requireErr(t, err, domain.ErrForbidden)
	if d := approve(t, f.svc, "maya", designer.ID); d.Status != domain.DraftApproved || d.Approvals[0].As != domain.ApproverProductManager {
		t.Fatalf("the PM approves the product team's instructions: %+v", d.Approvals)
	}
	file, err := f.svc.ExportManifest(ctx, "marcus", "bill")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"status": "approved_current"`, `"source": "ai-approved"`, `"generated_from": "MCD-001"`, `"as": "engineering_manager"`, `"status": "no_context"`} {
		if !strings.Contains(string(file.Data), want) {
			t.Errorf("manifest must contain %s", want)
		}
	}
	if strings.Contains(string(file.Data), `"role": "designer"`) {
		t.Error("the EM's manifest lists only the roles he is shown")
	}
}

func TestANewMainContextOutdatesApprovedRoleInstructions(t *testing.T) {
	f := aiBill(t)
	activate(t, f.svc)
	generateRole(t, f.svc, "daniel", "backend-developer")
	approve(t, f.svc, "marcus", "RID-001")
	path := filepath.Join(f.st.Root(), "products", "bill", "generated", "RID-001.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// A merge outdates the main context, not the role instructions.
	added := outdate(t, f.svc)
	row := roleRow(t, instructionsView(t, f.svc, "daniel"), "backend-developer")
	v := instructionsView(t, f.svc, "daniel")
	if row.Status != domain.RoleApprovedCurrent || v.MainContext.Freshness.Current || v.MainContext.Freshness.Reasons[0] != added+" added" {
		t.Fatalf("still current; the main context shows it is outdated: %+v %+v", row, v.MainContext)
	}
	if fm, _ := exportRole(t, f.svc, "backend-developer", ""); fm["freshness"] != "current" || fm["main_context_freshness"] != "outdated" {
		t.Fatalf("the export says the main context is outdated: %v", fm)
	}

	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-002")
	row = roleRow(t, instructionsView(t, f.svc, "daniel"), "backend-developer")
	if row.Status != domain.RoleApprovedOutdated || row.Approved != "RID-001" || row.BuiltFrom != "MCD-001" || row.Draft != "" ||
		!strings.HasPrefix(row.Notice, "MCD-002 was approved on ") || !row.Generate.Allowed {
		t.Fatalf("approved for an earlier main context, with Generate for the new one: %+v", row)
	}
	fm, body := exportRole(t, f.svc, "backend-developer", "")
	if fm["source"] != "rules-engine" || !strings.Contains(body, "The approved role instructions, RID-001, were built from MCD-001, but MCD-002 is now the active main context.") {
		t.Fatalf("outdated instructions are never exported as current:\n%s", body)
	}
	fm, body = exportRole(t, f.svc, "backend-developer", "RID-001")
	if fm["draft"] != "RID-001" || fm["freshness"] != "outdated" || !strings.Contains(body, "> **Outdated.** Built from MCD-001; MCD-002 is now the active main context.") {
		t.Fatalf("an earlier version on request, labelled outdated: %v", fm)
	}
	_, err = awaitFix(f.svc, "marcus")(f.svc.FixDraft(ctx, "marcus", "bill", "RID-001", app.FixInput{Revision: 1, Entries: []app.FixEntryInput{{Ref: "role_scope.1", Action: domain.EntryRemove}}}))
	requireErr(t, err, domain.ErrConflict)

	next := generateRole(t, f.svc, "marcus", "backend-developer")
	if next.ID != "RID-002" || next.RoleInputs.MainContext.Draft != "MCD-002" || next.CreatedBy.ID != "marcus" {
		t.Fatalf("the EM generates the instructions for the new main context: %+v", next.DraftSummary)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("approved role instructions are never rewritten")
	}
	history, err := f.svc.Drafts(ctx, "daniel", "bill", app.DraftFilter{Kind: domain.DraftRoleInstructions, Role: "backend-developer"})
	if err != nil {
		t.Fatal(err)
	}
	labels := []string{}
	for _, h := range history {
		labels = append(labels, h.ID+":"+string(h.Label))
	}
	if strings.Join(labels, " ") != "RID-002:waiting_for_approval RID-001:outdated" {
		t.Fatalf("history: %v", labels)
	}
}

func TestFixingRoleInstructions(t *testing.T) {
	f := aiBill(t)
	approveNew(t, f.svc, "lena", fields(domain.CategoryUXDesign, "Checkout flow"))
	activate(t, f.svc)
	rd := generateRole(t, f.svc, "daniel", "backend-developer")
	fixScope := app.FixEntryInput{Ref: "role_scope.1", Action: domain.EntryFix, Note: "Say which service this is."}

	_, err := awaitFix(f.svc, "daniel")(f.svc.FixDraft(ctx, "daniel", "bill", rd.ID, app.FixInput{Revision: 1, Entries: []app.FixEntryInput{fixScope}}))
	requireErr(t, err, domain.ErrForbidden) // only the team's supervisor fixes
	_, err = awaitFix(f.svc, "maya")(f.svc.FixDraft(ctx, "maya", "bill", rd.ID, app.FixInput{Revision: 1, Entries: []app.FixEntryInput{fixScope}}))
	requireErr(t, err, domain.ErrForbidden)
	_, err = awaitFix(f.svc, "marcus")(f.svc.FixDraft(ctx, "marcus", "bill", rd.ID, app.FixInput{Revision: 1, Entries: []app.FixEntryInput{{Ref: "role_scope.1", Action: domain.EntryFix, Note: "Lena Park disagrees."}}}))
	requireField(t, err, "entries[0].note")
	if p := rd.Permissions; p.CanFix || p.FixReason == "" {
		t.Fatalf("a member can't fix, and sees why: %+v", p)
	}
	if d, _ := f.svc.Draft(ctx, "marcus", "bill", rd.ID); !d.Permissions.CanFix || d.Notice == nil || d.Notice.Fix != nil {
		t.Fatalf("the EM can fix, and the draft names the provider: %+v %+v", d.Permissions, d.Notice)
	}
	if n, err := f.svc.DraftNotice(ctx, "marcus", "bill", rd.ID); err != nil || n.Fix == nil || n.Fix.Full != 2 {
		t.Fatalf("the data notice shows the size of a fix: %v %+v", err, n)
	}

	approve(t, f.svc, "marcus", rd.ID)
	// An approved draft is never fixed; fixes happen before approval.
	_, err = awaitFix(f.svc, "marcus")(f.svc.FixDraft(ctx, "marcus", "bill", rd.ID, app.FixInput{Revision: 1, Entries: []app.FixEntryInput{fixScope}}))
	requireErr(t, err, domain.ErrConflict)

	designer := generateRole(t, f.svc, "lena", "designer")
	sent := len(f.fake.Completions())
	fixed := fix(t, f.svc, "maya", designer.ID, 1, app.FixEntryInput{Ref: "role_scope.1", Action: domain.EntryFix, Note: "Mention the checkout."})
	if len(f.fake.Completions()) != sent+1 || f.fake.Completions()[sent].Task != ai.RoleInstructionsFixPrompt {
		t.Fatal("a role fix is one request with the fix prompt")
	}
	if fixed.Revision != 2 || !strings.HasPrefix(fixed.Answer.Sections[0].Paragraphs[0].Text, "Fixed by Contexta's fake provider: ") {
		t.Fatalf("the PM fixes the product team's instructions: %+v", fixed.Answer.Sections[0])
	}
	for i := 1; i < len(fixed.Answer.Sections); i++ {
		if fmt.Sprint(fixed.Answer.Sections[i]) != fmt.Sprint(designer.Answer.Sections[i]) {
			t.Fatalf("every other section is kept exactly: %+v", fixed.Answer.Sections[i])
		}
	}
	if !strings.Contains(fixed.Markdown, "This is revision 2") {
		t.Fatal("the Markdown says which revision it is")
	}
	_, err = f.svc.ApproveDraft(ctx, "maya", "bill", designer.ID, app.RevisionInput{Revision: 1})
	requireErr(t, err, domain.ErrConflict) // she reviewed revision 1
	if d, err := f.svc.ApproveDraft(ctx, "maya", "bill", designer.ID, app.RevisionInput{Revision: 2}); err != nil || d.Status != domain.DraftApproved {
		t.Fatalf("revision 2 is approved: %v", err)
	}

	// A role whose approved context changed can't be fixed: the kept
	// entries were written from the earlier context.
	f2 := aiBill(t)
	activate(t, f2.svc)
	rd = generateRole(t, f2.svc, "daniel", "backend-developer")
	approveNew(t, f2.svc, "daniel", fields(domain.CategoryAPIContract, "Refund payment"))
	_, err = awaitFix(f2.svc, "marcus")(f2.svc.FixDraft(ctx, "marcus", "bill", rd.ID, app.FixInput{Revision: 1, Entries: []app.FixEntryInput{fixScope}}))
	requireErr(t, err, domain.ErrConflict)
	if !strings.Contains(err.Error(), "changed since") || !strings.Contains(err.Error(), "added") {
		t.Fatalf("the 409 says what changed: %v", err)
	}
	if d, _ := f2.svc.Draft(ctx, "marcus", "bill", rd.ID); d.Permissions.CanFix || !d.Permissions.CanApprove {
		t.Fatalf("it can still be approved, but not fixed: %+v", d.Permissions)
	}
}

func TestRoleGenerationFailuresSaveNothing(t *testing.T) {
	f := aiBill(t)
	activate(t, f.svc)
	// A wait longer than a run waits for: not retried.
	f.fake.Answer = ai.Script(ai.Step{Err: ai.RateLimitedAfter(3 * time.Minute)}, ai.Step{JSON: `{"sections": []}`})
	_, err := awaitRun(f.svc, "daniel")(f.svc.GenerateRoleInstructions(ctx, "daniel", "bill", "backend-developer"))
	requireKind(t, err, ai.KindRateLimited)
	_, err = awaitRun(f.svc, "daniel")(f.svc.GenerateRoleInstructions(ctx, "daniel", "bill", "backend-developer"))
	requireKind(t, err, ai.KindInvalidOutput)
	if ids := draftIDs(t, f.st, domain.DraftRoleInstructions); len(ids) != 0 {
		t.Fatalf("nothing is saved: %v", ids)
	}
	failed := countEvents(t, f.svc, domain.ActivityGenerationFailed)
	if len(failed) != 2 || failed[0].Role != "backend-developer" || !strings.Contains(failed[1].Summary, "Generating Backend Developer instructions from MCD-001 failed (rate_limited)") {
		t.Fatalf("each failure is recorded with the role: %+v", failed)
	}
	if row := roleRow(t, instructionsView(t, f.svc, "daniel"), "backend-developer"); row.Status != domain.RoleNewMainContext || !row.Generate.Allowed {
		t.Fatalf("Generate is offered again: %+v", row)
	}
	if d := generateRole(t, f.svc, "daniel", "backend-developer"); d.ID != "RID-001" {
		t.Fatal(d.ID)
	}
}

func TestRoleInstructionsWithAIOff(t *testing.T) {
	svc := backendOnlyBill(t)
	row := roleRow(t, instructionsView(t, svc, "daniel"), "backend-developer")
	if row.Status != domain.RoleNone || row.Generate.Enabled || row.Generate.Allowed || row.Generate.Reason != "AI generation is off (see the README)." {
		t.Fatalf("AI off: the rules-engine view and why Generate is off: %+v %+v", row, row.Generate)
	}
	_, err := awaitRun(svc, "daniel")(svc.GenerateRoleInstructions(ctx, "daniel", "bill", "backend-developer"))
	requireKind(t, err, ai.KindDisabled)
	file, err := svc.ExportRole(ctx, "daniel", "bill", "backend-developer", "")
	if err != nil || frontmatterOf(t, file.Data)["source"] != "rules-engine" {
		t.Fatalf("the rules-engine role view: %v", err)
	}
}

func TestTheGenerateNoticeOnlyComesWithGenerate(t *testing.T) {
	f := aiBill(t)
	activate(t, f.svc)
	if row := roleRow(t, instructionsView(t, f.svc, "daniel"), "backend-developer"); row.Status != domain.RoleNewMainContext || row.Notice == "" {
		t.Fatalf("a new main context comes with the notice: %+v", row)
	}
	if _, err := f.svc.SetLocalOnly(ctx, "maya", "bill", app.LocalOnlyInput{LocalOnly: true}); err != nil {
		t.Fatal(err)
	}
	// Nothing can be generated for a local-only product, so the role is None, without the notice.
	if row := roleRow(t, instructionsView(t, f.svc, "daniel"), "backend-developer"); row.Status != domain.RoleNone || row.Notice != "" || row.Generate.Allowed {
		t.Fatalf("no notice without Generate: %+v", row)
	}
}

func TestRolesReadOtherRolesContextAsSummaries(t *testing.T) {
	f := aiBill(t)
	rule := fields(domain.CategoryBusinessRule, "Payment cut-off")
	rule.Summary = "Payments after 18:00 are sent the next day."
	rule.Body = "RULE-BODY-ONLY"
	approveNew(t, f.svc, "maya", rule)
	ux := fields(domain.CategoryUXDesign, "Checkout flow")
	ux.Body = "UX-ONLY-TEXT"
	approveNew(t, f.svc, "lena", ux)

	g := mainContextFor(t, f.svc, "maya").Generate
	if g.Request == nil || g.Request.Full != 4 || g.Request.Summaries != 0 || !strings.HasPrefix(g.Request.Text, "4 items in full, ") ||
		len(g.Request.Largest) != 3 || g.Request.Largest[0].Title == "" {
		t.Fatalf("the Generate notice shows the size of the request: %+v", g.Request)
	}
	activate(t, f.svc)

	row := roleRow(t, instructionsView(t, f.svc, "marcus"), "backend-developer")
	if row.ContextItems != 2 || row.Reading != 1 || row.Generate.Request == nil || row.Generate.Request.Full != 2 || row.Generate.Request.Summaries != 1 ||
		!strings.HasPrefix(row.Generate.Request.Text, "2 items in full, 1 as summaries, ") || !strings.HasSuffix(row.Generate.Request.Largest[0].Text, "% of this request") {
		t.Fatalf("each role shows the size of its request: %+v %+v", row, row.Generate.Request)
	}
	rd := generateRole(t, f.svc, "daniel", "backend-developer")
	reqs := roleRequests(f.fake)
	backend := reqs[len(reqs)-1]
	if !strings.Contains(backend.Prompt, "Payments after 18:00 are sent the next day.") || strings.Contains(backend.Prompt, "RULE-BODY-ONLY") {
		t.Error("the backend developer reads the business rule as a summary, without its body")
	}
	if strings.Contains(backend.Prompt, "UX-ONLY-TEXT") || strings.Contains(backend.Prompt, "Checkout flow") {
		t.Error("nothing from what the role neither writes, reads nor links to")
	}
	scopes := map[string]string{}
	for _, s := range rd.Sources {
		scopes[s.ItemID] = s.Scope
	}
	if scopes["BR-001"] != "reads" || rd.RoleInputs == nil || rd.RoleInputs.ReadingFingerprint == "" {
		t.Fatalf("the instructions record what the role read: %v %+v", scopes, rd.RoleInputs)
	}
	approve(t, f.svc, "marcus", rd.ID)
	if fm, _ := exportRole(t, f.svc, "backend-developer", ""); fm["reads"] == nil {
		t.Fatalf("the export lists what the role read: %v", fm)
	}
}
