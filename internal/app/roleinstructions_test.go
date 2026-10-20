package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"contexta/internal/ai"
	"contexta/internal/app"
	"contexta/internal/domain"
)

// laterClock is a clock for a service restarted over the same data: its
// approvals come after the first service's.
func laterClock() *testClock {
	c := newClock()
	c.t = c.t.Add(24 * time.Hour)
	return c
}

// echoAnswer answers like the fake provider by default.
func echoAnswer(req ai.Request) (ai.Response, error) {
	data, err := ai.Echo(req)
	return ai.Response{JSON: data, ModelVersion: "fake-echo-1"}, err
}

// roleScript answers main-context requests by echoing and role-instruction
// requests with the steps in order, then by echoing.
func roleScript(steps ...ai.Step) func(context.Context, ai.Request) (ai.Response, error) {
	script := ai.Script(steps...)
	return func(ctx context.Context, req ai.Request) (ai.Response, error) {
		if req.Task != ai.RoleInstructionsPrompt {
			return echoAnswer(req)
		}
		return script(ctx, req)
	}
}

func roleRequests(f *ai.Fake) []ai.Request {
	var out []ai.Request
	for _, r := range f.Completions() {
		if r.Task == ai.RoleInstructionsPrompt {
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
// role order, and the batch counts add up.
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
	if pm.Batch != nil && em.Batch != nil {
		b := *em.Batch
		b.Total, b.Generated, b.Failed, b.Pending = b.Total+pm.Batch.Total, b.Generated+pm.Batch.Generated, b.Failed+pm.Batch.Failed, b.Pending+pm.Batch.Pending
		out.Batch = &b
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

func TestActivationGeneratesRoleInstructionsInTheBackground(t *testing.T) {
	f := aiBill(t)
	ux := fields(domain.CategoryUXDesign, "Checkout flow")
	ux.Body = "UX-ONLY-TEXT"
	approveNew(t, f.svc, "lena", ux)
	pending := fields(domain.CategoryArchitecture, "Pending idea")
	pending.Body = "PENDING-ONLY-TEXT"
	submit(t, f.svc, "daniel", draft(t, f.svc, "daniel", pending).ID)

	generate(t, f.svc, "maya")
	release := make(chan struct{})
	f.fake.Answer = func(ctx context.Context, req ai.Request) (ai.Response, error) {
		if req.Task == ai.RoleInstructionsPrompt {
			select {
			case <-release:
			case <-ctx.Done():
				return ai.Response{}, ctx.Err()
			}
		}
		return echoAnswer(req)
	}

	approve(t, f.svc, "maya", "MCD-001")
	v := allInstructions(t, f.svc)
	if v.MainContext != nil || len(roleRequests(f.fake)) != 0 || v.Batch != nil ||
		roleRow(t, v, "backend-developer").Status != domain.RoleNone || roleRow(t, v, "qa-engineer").Status != domain.RoleNoContext {
		t.Fatalf("the first approval alone starts nothing: %s", statuses(v))
	}

	d, err := f.svc.ApproveDraft(ctx, "marcus", "bill", "MCD-001")
	if err != nil {
		t.Fatal(err)
	}
	if ri := d.RoleInstructions; ri == nil || !ri.Started || strings.Join(ri.Roles, " ") != "product-manager associate-product-manager engineering-manager backend-developer designer" {
		t.Fatalf("the approval answers at once with the roles queued: %+v", d.RoleInstructions)
	}
	waitForCompletions(t, f.fake, 2)

	v = allInstructions(t, f.svc)
	want := "product-manager:generating associate-product-manager:generating engineering-manager:generating backend-developer:generating frontend-developer:no_context " +
		"ios-developer:no_context android-developer:no_context qa-engineer:no_context designer:generating devops-engineer:no_context"
	if !v.Running || statuses(v) != want || v.Batch == nil || v.Batch.Total != 5 || v.Batch.Pending != 5 || v.Batch.StartedBy.ID != "marcus" || v.Retry.Allowed {
		t.Fatalf("roles are generated in the background:\n%s\n%+v %+v", statuses(v), v.Batch, v.Retry)
	}
	if v.MainContext == nil || v.MainContext.Draft != "MCD-001" || !strings.Contains(v.Note, "not reviewed by a person") {
		t.Fatalf("every role follows the active main context: %+v %q", v.MainContext, v.Note)
	}
	_, err = f.svc.GenerateMainContext(ctx, "maya", "bill")
	requireErr(t, err, domain.ErrConflict)
	if g := mainContextFor(t, f.svc, "maya").Generate; !g.Running || g.Allowed || !strings.Contains(g.Reason, "Role instructions are being generated") {
		t.Fatalf("a main-context generation waits for the batch: %+v", g)
	}
	_, err = f.svc.RetryRoleInstructions(ctx, "maya", "bill")
	requireErr(t, err, domain.ErrConflict)
	if fm, body := exportRole(t, f.svc, "backend-developer", ""); fm["source"] != "rules-engine" || !strings.Contains(body, "are being generated from MCD-001") {
		t.Fatalf("meanwhile the role export is the rules-engine view, saying why:\n%s", body)
	}

	close(release)
	f.svc.WaitForBackground()
	v = allInstructions(t, f.svc)
	want = strings.ReplaceAll(want, "generating", "current")
	if v.Running || statuses(v) != want || v.Batch.Generated != 5 || v.Batch.Pending != 0 {
		t.Fatalf("every role with context has current instructions:\n%s", statuses(v))
	}
	backend := roleRow(t, v, "backend-developer")
	if backend.Draft == "" || backend.BuiltFrom != "MCD-001" || backend.Freshness == nil || !backend.Freshness.Current || backend.ContextItems != 2 ||
		backend.File != "bill-backend-developer-instructions.md" {
		t.Fatalf("the backend developer's row: %+v", backend)
	}
	if v.Retry.Allowed || !strings.Contains(v.Retry.Reason, "already has instructions for MCD-001") {
		t.Fatalf("nothing to retry: %+v", v.Retry)
	}
	if ids := draftIDs(t, f.st, domain.DraftRoleInstructions); strings.Join(ids, " ") != "RID-001 RID-002 RID-003 RID-004 RID-005" {
		t.Fatalf("one RID per role with context: %v", ids)
	}
	if started := countEvents(t, f.svc, domain.ActivityRoleInstructionsStarted); len(started) != 1 || started[0].DraftID != "MCD-001" {
		t.Fatalf("one batch started: %+v", started)
	}
	generated := countEvents(t, f.svc, domain.ActivityRoleInstructionsGenerated)
	if len(generated) != 5 || generated[0].Role == "" || !strings.HasPrefix(generated[0].DraftID, "RID-") {
		t.Fatalf("one event per role, with the role and the RID: %+v", generated)
	}

	// Only each role's inputs reach the provider: no people, no drafts,
	// and for the backend developer no unrelated section.
	reqs := roleRequests(f.fake)
	if len(reqs) != 5 {
		t.Fatalf("one request per role: %d", len(reqs))
	}
	for _, r := range reqs {
		for _, leak := range []string{"PENDING-ONLY-TEXT", "Pending idea", "Maya Chen", "Marcus Lee", "Daniel Okafor", "Lena Park"} {
			if strings.Contains(r.Prompt, leak) {
				t.Errorf("a role request contains %q", leak)
			}
		}
		if strings.Contains(r.Prompt, `"id":"backend-developer"`) && (strings.Contains(r.Prompt, "UX-ONLY-TEXT") || strings.Contains(r.Prompt, "Checkout flow")) {
			t.Error("the backend developer's request contains the unrelated UX section")
		}
	}

	_, err = f.svc.Draft(ctx, "lena", "bill", backend.Draft)
	requireErr(t, err, domain.ErrForbidden) // the designer isn't shown the backend developer's instructions
	rd, err := f.svc.Draft(ctx, "daniel", "bill", backend.Draft)
	if err != nil {
		t.Fatal(err)
	}
	if rd.Status != domain.DraftGenerated || rd.Label != domain.LabelCurrent || !rd.Freshness.Current || rd.Approvable || rd.Permissions.CanApprove || rd.Permissions.CanReject ||
		!strings.Contains(rd.NotApprovable, "published without approval") || !strings.Contains(rd.ReviewNote, "AI-written from the approved main context MCD-001; not reviewed by a person") {
		t.Fatalf("role instructions are published without approval: %+v", rd.DraftSummary)
	}
	if rd.RoleInputs == nil || rd.RoleInputs.MainContext.Draft != "MCD-001" || len(rd.RoleInputs.MainContextSections) == 0 || rd.RoleInputs.RoleFingerprint == "" ||
		rd.Trigger == nil || rd.Trigger.StartedBy.ID != "marcus" || rd.MainContextFreshness == nil || !rd.MainContextFreshness.Current {
		t.Fatalf("the recorded inputs and the activation: %+v %+v", rd.RoleInputs, rd.Trigger)
	}
	if rd.Generation.PromptVersion != "role-instructions-v2" || len(rd.Answer.Sections) != 6 || rd.Answer.Sections[0].Title != "Role and scope" ||
		!strings.Contains(rd.Markdown, "## From the rules engine") || rd.RulesEngine == "" {
		t.Fatalf("the instructions: %+v", rd.Answer.Sections)
	}
	_, err = f.svc.ApproveDraft(ctx, "marcus", "bill", backend.Draft)
	requireErr(t, err, domain.ErrConflict)
	_, err = f.svc.RejectDraft(ctx, "marcus", "bill", backend.Draft, app.RejectInput{Feedback: "No."})
	requireErr(t, err, domain.ErrConflict)
	if waiting, _ := f.svc.Drafts(ctx, "marcus", "bill", app.DraftFilter{}); len(waiting) == 0 {
		t.Fatal("history")
	} else {
		for _, h := range waiting {
			if h.Kind == domain.DraftRoleInstructions && h.CanApprove {
				t.Fatalf("role instructions never wait for approval: %+v", h)
			}
		}
	}

	fm, body := exportRole(t, f.svc, "backend-developer", "")
	if fm["source"] != "ai-generated" || fm["reviewed"] != false || fm["generated_from"] != "MCD-001" || fm["draft"] != backend.Draft ||
		fm["freshness"] != "current" || fm["main_context_freshness"] != "current" || fm["identity"] != "simulated" || !strings.HasSuffix(body, rd.Markdown) {
		t.Fatalf("the export is the generated Markdown: %v", fm)
	}
	if fm, body := exportRole(t, f.svc, "qa-engineer", ""); fm["source"] != "rules-engine" || !strings.Contains(body, "Why you get this view: The QA Engineer role has no approved context yet") {
		t.Fatalf("a role without context: %v\n%s", fm, body)
	}
	file, err := f.svc.ExportManifest(ctx, "marcus", "bill")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"status": "current"`, `"source": "ai-generated"`, `"generated_from": "MCD-001"`, `"reviewed": false`, `"status": "no_context"`} {
		if !strings.Contains(string(file.Data), want) {
			t.Errorf("manifest must contain %s", want)
		}
	}
}

func TestNewerActiveMainContextOutdatesEveryRoleAndRegeneratesIt(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")
	first := roleRow(t, allInstructions(t, f.svc), "backend-developer")
	path := filepath.Join(f.st.Root(), "products", "bill", "generated", first.Draft+".json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// A merge outdates the main context, never the role instructions.
	added := approveNew(t, f.svc, "daniel", fields(domain.CategoryDatabase, "Payments table"))
	v := allInstructions(t, f.svc)
	if b := roleRow(t, v, "backend-developer"); b.Status != domain.RoleCurrent || b.Draft != first.Draft {
		t.Fatalf("a merge alone never changes their label: %+v", b)
	}
	if v.MainContext.Freshness.Current || v.MainContext.Freshness.Reasons[0] != added+" added" {
		t.Fatalf("every role shows the main context's own reasons: %+v", v.MainContext)
	}
	fm, body := exportRole(t, f.svc, "backend-developer", "")
	if fm["freshness"] != "current" || fm["main_context_freshness"] != "outdated" || !strings.Contains(body, "> **The main context is outdated.**") {
		t.Fatalf("the export carries the main context's freshness: %v", fm)
	}

	generate(t, f.svc, "maya")
	release := make(chan struct{})
	f.fake.Answer = roleScript(ai.Step{Wait: release})
	approve(t, f.svc, "maya", "MCD-002")
	sent := len(f.fake.Completions())
	if _, err := f.svc.ApproveDraft(ctx, "marcus", "bill", "MCD-002"); err != nil {
		t.Fatal(err)
	}
	waitForCompletions(t, f.fake, sent+1)

	v = allInstructions(t, f.svc)
	b := roleRow(t, v, "backend-developer")
	if b.Status != domain.RoleGenerating || b.Draft != "" || b.Latest != first.Draft || b.BuiltFrom != "MCD-001" || b.Freshness.Current ||
		b.Freshness.Reasons[0] != "Built from MCD-001; MCD-002 is now the active main context" {
		t.Fatalf("a newer active main context outdates every role and regenerates it: %+v", b)
	}
	if old, _ := f.svc.Draft(ctx, "marcus", "bill", first.Draft); old.Label != domain.LabelOutdated || old.Freshness.Current {
		t.Fatalf("the older instructions are outdated: %+v", old.DraftSummary)
	}
	if fm, body := exportRole(t, f.svc, "backend-developer", ""); fm["source"] != "rules-engine" || !strings.Contains(body, "being generated from MCD-002") {
		t.Fatalf("never presented as current meanwhile: %v", fm)
	}
	fm, body = exportRole(t, f.svc, "backend-developer", first.Draft)
	if fm["source"] != "ai-generated" || fm["freshness"] != "outdated" || !strings.Contains(body, "> **Outdated.** Built from MCD-001; MCD-002 is now the active main context.") {
		t.Fatalf("an earlier version names the main context it was built from: %v", fm)
	}

	close(release)
	f.svc.WaitForBackground()
	b = roleRow(t, allInstructions(t, f.svc), "backend-developer")
	if b.Status != domain.RoleCurrent || b.Draft == first.Draft || b.BuiltFrom != "MCD-002" {
		t.Fatalf("regenerated from the new main context: %+v", b)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("generated role instructions never change")
	}
	history, err := f.svc.Drafts(ctx, "marcus", "bill", app.DraftFilter{Kind: domain.DraftRoleInstructions, Role: "backend-developer"})
	if err != nil || len(history) != 2 || history[0].Label != domain.LabelCurrent || history[1].Label != domain.LabelOutdated {
		t.Fatalf("the role's history, newest first: %+v %v", history, err)
	}
	_, err = f.svc.Drafts(ctx, "maya", "bill", app.DraftFilter{Kind: domain.DraftRoleInstructions, Role: "backend-developer"})
	requireErr(t, err, domain.ErrForbidden) // the PM isn't shown tech-team roles
	if all, _ := f.svc.Drafts(ctx, "maya", "bill", app.DraftFilter{Kind: domain.DraftRoleInstructions}); len(all) != 0 {
		t.Fatalf("the PM's history lists no tech-team role instructions: %+v", all)
	}
	_, err = f.svc.ExportRole(ctx, "marcus", "bill", "backend-developer", "MCD-001")
	requireErr(t, err, domain.ErrNotFound)
}

func TestResultsBuiltFromAnOlderMainContextAreDiscarded(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	mcRelease, roleRelease := make(chan struct{}), make(chan struct{})
	var mcCalls, roleCalls atomic.Int32
	f.fake.Answer = func(ctx context.Context, req ai.Request) (ai.Response, error) {
		switch req.Task {
		case ai.MainContextPrompt:
			if mcCalls.Add(1) == 1 {
				<-mcRelease
			}
		case ai.RoleInstructionsPrompt:
			if roleCalls.Add(1) == 1 {
				<-roleRelease // answers after a newer activation, ignoring the cancellation
			}
		}
		return echoAnswer(req)
	}

	// MCD-002 is being generated while MCD-001 becomes active: the batch
	// waits for the generation.
	done := make(chan error, 1)
	go func() {
		_, err := f.svc.GenerateMainContext(ctx, "maya", "bill")
		done <- err
	}()
	waitForCompletions(t, f.fake, 2)
	if _, err := f.svc.ApproveDraft(ctx, "maya", "bill", "MCD-001"); err != nil {
		t.Fatal(err)
	}
	if d, err := f.svc.ApproveDraft(ctx, "marcus", "bill", "MCD-001"); err != nil || !d.RoleInstructions.Started {
		t.Fatalf("approval during a generation is allowed: %v", err)
	}
	close(mcRelease)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	waitForCompletions(t, f.fake, 3) // the first role, built from MCD-001

	_, err := f.svc.GenerateMainContext(ctx, "maya", "bill")
	requireErr(t, err, domain.ErrConflict)
	if _, err := f.svc.ApproveDraft(ctx, "maya", "bill", "MCD-002"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ApproveDraft(ctx, "marcus", "bill", "MCD-002"); err != nil {
		t.Fatal(err)
	}
	close(roleRelease)
	f.svc.WaitForBackground()

	drafts, err := f.st.GeneratedDrafts(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range drafts {
		if d.Kind != domain.DraftRoleInstructions {
			continue
		}
		n++
		if d.BuiltFrom() != "MCD-002" {
			t.Fatalf("results built from an older main context are discarded: %s was built from %s", d.ID, d.BuiltFrom())
		}
	}
	if v := allInstructions(t, f.svc); n != 2 || statuses(v) != strings.Join([]string{"product-manager:no_context", "associate-product-manager:no_context", "engineering-manager:current",
		"backend-developer:current", "frontend-developer:no_context", "ios-developer:no_context", "android-developer:no_context",
		"qa-engineer:no_context", "designer:no_context", "devops-engineer:no_context"}, " ") {
		t.Fatalf("both roles are current for MCD-002: %d %s", n, statuses(v))
	}
	if !strings.Contains(f.log.String(), "role instructions discarded") {
		t.Fatal("the discarded result is logged")
	}
}

func TestRoleFailuresRetryAndRateLimits(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approve(t, f.svc, "maya", "MCD-001")

	// The engineering manager's answer fails the checks; the backend
	// developer is rate limited once, waits and succeeds.
	f.fake.Answer = roleScript(ai.Step{JSON: "not json"}, ai.Step{Err: ai.RateLimitedAfter(time.Millisecond)})
	approve(t, f.svc, "marcus", "MCD-001")
	v := allInstructions(t, f.svc)
	em, be := roleRow(t, v, "engineering-manager"), roleRow(t, v, "backend-developer")
	if em.Status != domain.RoleFailed || em.Failure == nil || em.Failure.Kind != "invalid_output" || !strings.Contains(em.Failure.Message, "failed Contexta's checks") || em.Draft != "" {
		t.Fatalf("a failed role: %+v", em)
	}
	if be.Status != domain.RoleCurrent || len(roleRequests(f.fake)) != 3 {
		t.Fatalf("the next role continues; a rate-limited one is tried once more: %+v, %d requests", be, len(roleRequests(f.fake)))
	}
	failed := countEvents(t, f.svc, domain.ActivityGenerationFailed)
	if len(failed) != 1 || failed[0].Role != "engineering-manager" || failed[0].DraftID != "MCD-001" {
		t.Fatalf("the failure is recorded with the role: %+v", failed)
	}
	if v.Batch.Failed != 1 || v.Batch.Generated != 1 || !v.Retry.Allowed || v.Retry.Roles != 1 {
		t.Fatalf("progress and retry: %+v %+v", v.Batch, v.Retry)
	}
	if fm, body := exportRole(t, f.svc, "engineering-manager", ""); fm["source"] != "rules-engine" || !strings.Contains(body, "Generating role instructions from MCD-001 failed (invalid_output).") {
		t.Fatalf("a failed role exports the rules-engine view, saying why:\n%s", body)
	}

	_, err := f.svc.RetryRoleInstructions(ctx, "daniel", "bill")
	requireErr(t, err, domain.ErrForbidden)
	if r := instructionsView(t, f.svc, "daniel").Retry; r.Allowed || !strings.Contains(r.Reason, "Only the Product Manager") {
		t.Fatalf("members see why they can't retry: %+v", r)
	}
	f.fake.Answer = nil
	res, err := f.svc.RetryRoleInstructions(ctx, "maya", "bill")
	if err != nil || res.MainContextDraft != "MCD-001" || strings.Join(res.Roles, " ") != "engineering-manager" {
		t.Fatalf("retry generates only failed and missing roles: %+v %v", res, err)
	}
	f.svc.WaitForBackground()
	if s := statuses(allInstructions(t, f.svc)); !strings.Contains(s, "engineering-manager:current backend-developer:current") {
		t.Fatalf("retried: %s", s)
	}
	_, err = f.svc.RetryRoleInstructions(ctx, "marcus", "bill")
	requireErr(t, err, domain.ErrConflict)

	// A failure that affects every request stops the batch.
	generate(t, f.svc, "maya")
	approve(t, f.svc, "maya", "MCD-002")
	before := len(roleRequests(f.fake))
	f.fake.Answer = roleScript(ai.Step{Err: ai.Fail(ai.KindQuotaExhausted)})
	approve(t, f.svc, "marcus", "MCD-002")
	v = allInstructions(t, f.svc)
	if em, be := roleRow(t, v, "engineering-manager"), roleRow(t, v, "backend-developer"); em.Status != domain.RoleFailed || be.Status != domain.RoleFailed ||
		em.Failure.Kind != "quota_exhausted" || be.Failure.Kind != "quota_exhausted" || len(roleRequests(f.fake)) != before+1 {
		t.Fatalf("quota_exhausted fails every remaining role without more requests: %+v %+v", em, be)
	}

	// Rate limited twice: the role fails and the next continues.
	f.fake.Answer = roleScript(ai.Step{Err: ai.RateLimitedAfter(time.Millisecond)}, ai.Step{Err: ai.RateLimitedAfter(time.Millisecond)})
	if _, err := f.svc.RetryRoleInstructions(ctx, "marcus", "bill"); err != nil {
		t.Fatal(err)
	}
	f.svc.WaitForBackground()
	v = allInstructions(t, f.svc)
	if em, be := roleRow(t, v, "engineering-manager"), roleRow(t, v, "backend-developer"); em.Status != domain.RoleFailed || em.Failure.Kind != "rate_limited" || be.Status != domain.RoleCurrent {
		t.Fatalf("a role rate limited twice fails: %+v %+v", em, be)
	}
	if strings.Contains(f.log.String(), "SECRET-BODY-TEXT") {
		t.Fatal("the log never contains prompt content")
	}
}

func TestRetryNeedsAnActiveMainContext(t *testing.T) {
	f := aiBill(t)
	_, err := f.svc.RetryRoleInstructions(ctx, "maya", "bill")
	requireErr(t, err, domain.ErrConflict)
	_, err = f.svc.RetryRoleInstructions(ctx, "noah", "bill")
	requireErr(t, err, domain.ErrForbidden)
	_, err = f.svc.RoleInstructions(ctx, "noah", "bill")
	requireErr(t, err, domain.ErrForbidden)
	if fm, body := exportRole(t, f.svc, "backend-developer", ""); fm["source"] != "rules-engine" || !strings.Contains(body, "No main context has been approved yet.") {
		t.Fatalf("without a main context, the rules-engine view says why:\n%s", body)
	}
}

func TestAIOffActivatesWithoutRoleInstructions(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")
	first := roleRow(t, allInstructions(t, f.svc), "backend-developer").Draft
	generate(t, f.svc, "maya")

	// The same data, after a restart with AI off.
	off := app.NewService(f.st, app.WithClock(laterClock().now))
	t.Cleanup(off.Close)
	if _, err := off.ApproveDraft(ctx, "maya", "bill", "MCD-002"); err != nil {
		t.Fatal(err)
	}
	d, err := off.ApproveDraft(ctx, "marcus", "bill", "MCD-002")
	if err != nil || d.Status != domain.DraftApproved || d.RoleInstructions == nil || d.RoleInstructions.Started || !strings.Contains(d.RoleInstructions.Reason, "AI generation is off") {
		t.Fatalf("approving works and nothing is generated: %+v %v", d.RoleInstructions, err)
	}
	off.WaitForBackground()
	v := allInstructions(t, off)
	if b := roleRow(t, v, "backend-developer"); b.Status != domain.RoleOutdated || b.Latest != first || v.Retry.Allowed || v.AI.Enabled {
		t.Fatalf("instructions from MCD-001 are outdated: %+v %+v", b, v.Retry)
	}
	_, err = off.RetryRoleInstructions(ctx, "maya", "bill")
	requireKind(t, err, ai.KindDisabled)
	file, err := off.ExportRole(ctx, "marcus", "bill", "backend-developer", "")
	if err != nil || !strings.Contains(string(file.Data), "were built from MCD-001, but MCD-002 is now the active main context. AI generation is off") {
		t.Fatalf("the rules-engine view says why: %v\n%s", err, file.Data)
	}
	if ids := draftIDs(t, f.st, domain.DraftRoleInstructions); len(ids) != 2 {
		t.Fatalf("nothing was generated with AI off: %v", ids)
	}
}

func TestRestartGeneratesMissingRoles(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approve(t, f.svc, "maya", "MCD-001")
	f.fake.Answer = roleScript(ai.Step{Wait: make(chan struct{})})
	if _, err := f.svc.ApproveDraft(ctx, "marcus", "bill", "MCD-001"); err != nil {
		t.Fatal(err)
	}
	waitForCompletions(t, f.fake, 2)

	// Shutdown cancels the role in flight; nothing partial is saved.
	f.svc.Close()
	if ids := draftIDs(t, f.st, domain.DraftRoleInstructions); len(ids) != 0 {
		t.Fatalf("nothing is saved: %v", ids)
	}
	b, err := f.st.RoleBatch(ctx, "bill")
	if err != nil || b == nil || len(b.Pending()) != 2 {
		t.Fatalf("both roles are still pending: %+v %v", b, err)
	}
	if len(countEvents(t, f.svc, domain.ActivityGenerationFailed)) != 0 {
		t.Fatal("a shutdown is not a failure")
	}

	fake := ai.NewFake()
	release := make(chan struct{})
	fake.Answer = roleScript(ai.Step{Wait: release})
	restarted := app.NewService(f.st, app.WithClock(laterClock().now), app.WithAI(fake, 5*time.Second))
	t.Cleanup(restarted.Close)
	if err := restarted.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if err := restarted.ResumeRoleInstructions(ctx); err != nil {
		t.Fatalf("resuming never waits for the provider: %v", err)
	}
	if s := statuses(allInstructions(t, restarted)); !strings.Contains(s, "engineering-manager:generating backend-developer:generating") {
		t.Fatalf("the missing roles are generated again: %s", s)
	}
	close(release)
	restarted.WaitForBackground()
	if s := statuses(allInstructions(t, restarted)); !strings.Contains(s, "engineering-manager:current backend-developer:current") {
		t.Fatalf("after a restart: %s", s)
	}
	started := countEvents(t, restarted, domain.ActivityRoleInstructionsStarted)
	if len(started) != 2 || !strings.Contains(started[0].Summary, "After a restart") {
		t.Fatalf("the restart is recorded: %+v", started)
	}
	if b, _ := f.st.RoleBatch(ctx, "bill"); b.StartedBy != "marcus" {
		t.Fatalf("the batch keeps the activation that started it: %+v", b)
	}
	if err := restarted.ResumeRoleInstructions(ctx); err != nil || len(countEvents(t, restarted, domain.ActivityRoleInstructionsStarted)) != 2 {
		t.Fatalf("nothing is missing anymore: %v", err)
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
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")

	var backend *ai.Request
	for _, r := range roleRequests(f.fake) {
		if strings.Contains(r.Prompt, `"id":"backend-developer"`) {
			backend = &r
		}
	}
	if backend == nil {
		t.Fatal("the backend developer has context, so it gets a request")
	}
	if !strings.Contains(backend.Prompt, "Payments after 18:00 are sent the next day.") || strings.Contains(backend.Prompt, "RULE-BODY-ONLY") {
		t.Error("the backend developer reads the business rule as a summary, without its body")
	}
	if strings.Contains(backend.Prompt, "UX-ONLY-TEXT") || strings.Contains(backend.Prompt, "Checkout flow") {
		t.Error("nothing from what the role neither writes, reads nor links to")
	}

	row := roleRow(t, instructionsView(t, f.svc, "marcus"), "backend-developer")
	if row.ContextItems != 2 || row.Reading != 1 || row.Request == nil || row.Request.Full != 2 || row.Request.Summaries != 1 ||
		!strings.HasPrefix(row.Request.Text, "2 items in full, 1 as summaries, ") || !strings.HasSuffix(row.Request.Largest[0].Text, "% of this request") {
		t.Fatalf("each role shows the size of its request: %+v %+v", row, row.Request)
	}
	rd, err := f.svc.Draft(ctx, "daniel", "bill", row.Draft)
	if err != nil {
		t.Fatal(err)
	}
	scopes := map[string]string{}
	for _, s := range rd.Sources {
		scopes[s.ItemID] = s.Scope
	}
	if scopes["BR-001"] != "reads" || rd.RoleInputs == nil || rd.RoleInputs.ReadingFingerprint == "" {
		t.Fatalf("the instructions record what the role read: %v %+v", scopes, rd.RoleInputs)
	}
	if fm, _ := exportRole(t, f.svc, "backend-developer", ""); fm["reads"] == nil {
		t.Fatalf("the export lists what the role read: %v", fm)
	}
}
