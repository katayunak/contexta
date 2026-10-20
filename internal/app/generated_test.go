package app_test

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"contexta/internal/ai"
	"contexta/internal/app"
	"contexta/internal/domain"
	"contexta/internal/store"
)

// syncBuffer collects log output from several goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type aiFixture struct {
	svc  *app.Service
	st   *store.FS
	fake *ai.Fake
	log  *syncBuffer
}

// aiBill is Bill with AI on (the fake provider) and approved backend
// context: an architecture item and an API contract.
func aiBill(t *testing.T) aiFixture {
	t.Helper()
	fake := ai.NewFake()
	logs := &syncBuffer{}
	svc, st := newServiceWith(t, app.WithAI(fake, 5*time.Second), app.WithAIRetryDelay(0),
		app.WithLogger(slog.New(slog.NewTextHandler(logs, nil))))
	createBill(t, svc)
	arch := fields(domain.CategoryArchitecture, "Payment service")
	arch.Body = "The payment service owns SECRET-BODY-TEXT."
	approveNew(t, svc, "daniel", arch)
	approveNew(t, svc, "daniel", fields(domain.CategoryAPIContract, "Submit payment"))
	return aiFixture{svc: svc, st: st, fake: fake, log: logs}
}

func generate(t *testing.T, svc *app.Service, actor string) app.DraftView {
	t.Helper()
	d, err := svc.GenerateMainContext(ctx, actor, "bill")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return d
}

// approve records one approval and waits for the role instructions an
// activation starts in the background.
func approve(t *testing.T, svc *app.Service, actor, id string) app.DraftView {
	t.Helper()
	d, err := svc.ApproveDraft(ctx, actor, "bill", id)
	if err != nil {
		t.Fatalf("approve %s as %s: %v", id, actor, err)
	}
	svc.WaitForBackground()
	return d
}

func approveBoth(t *testing.T, svc *app.Service, id string) app.DraftView {
	t.Helper()
	approve(t, svc, "maya", id)
	return approve(t, svc, "marcus", id)
}

func mainContextFor(t *testing.T, svc *app.Service, actor string) app.MainContextView {
	t.Helper()
	mc, err := svc.MainContextFor(ctx, actor, "bill")
	if err != nil {
		t.Fatal(err)
	}
	return mc
}

func requireKind(t *testing.T, err error, kind ai.Kind) {
	t.Helper()
	if ai.KindOf(err) != kind {
		t.Fatalf("expected %s, got %v", kind, err)
	}
}

// draftIDs lists the stored drafts of a kind.
func draftIDs(t *testing.T, st *store.FS, kind domain.DraftKind) []string {
	t.Helper()
	drafts, err := st.GeneratedDrafts(ctx, "bill")
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, d := range drafts {
		if d.Kind == kind {
			ids = append(ids, d.ID)
		}
	}
	return ids
}

func TestGenerateNeedsAIALeadAndApprovedContext(t *testing.T) {
	off := backendOnlyBill(t)
	_, err := off.GenerateMainContext(ctx, "maya", "bill")
	requireKind(t, err, ai.KindDisabled)
	if st := off.AI(); st.Enabled || st.Provider != "off" {
		t.Fatalf("AI is off by default: %+v", st)
	}
	if g := mainContextFor(t, off, "maya").Generate; g == nil || g.Enabled || g.Allowed || g.Reason != "AI generation is off (see the README)." {
		t.Fatalf("leads see that AI is off: %+v", g)
	}

	f := aiBill(t)
	_, err = f.svc.GenerateMainContext(ctx, "", "bill")
	requireErr(t, err, domain.ErrUnauthenticated)
	_, err = f.svc.GenerateMainContext(ctx, "daniel", "bill")
	requireErr(t, err, domain.ErrForbidden)
	_, err = f.svc.GenerateMainContext(ctx, "noah", "bill")
	requireErr(t, err, domain.ErrForbidden)
	if g := mainContextFor(t, f.svc, "daniel").Generate; g.Allowed || !strings.Contains(g.Reason, "Only the Product Manager or the Engineering Manager") {
		t.Fatalf("members see why they can't generate: %+v", g)
	}
	if g := mainContextFor(t, f.svc, "marcus").Generate; !g.Allowed || g.Provider != "fake" || g.Items != 2 {
		t.Fatalf("the supervisor can generate from 2 items: %+v", g)
	}

	empty, _ := newServiceWith(t, app.WithAI(ai.NewFake(), time.Second))
	createBill(t, empty)
	_, err = empty.GenerateMainContext(ctx, "maya", "bill")
	requireErr(t, err, domain.ErrConflict)
}

func TestMainContextDraftNeedsThePMAndTheSupervisor(t *testing.T) {
	f := aiBill(t)
	d := generate(t, f.svc, "maya")
	if d.ID != "MCD-001" || d.Status != domain.DraftReady || d.Label != domain.LabelWaitingForApproval || !d.Approvable || !d.Freshness.Current {
		t.Fatalf("a new draft waits for approval: %+v", d.DraftSummary)
	}
	if len(d.Missing) != 2 || d.Missing[0].Person.ID != "maya" || d.Missing[1].Person.ID != "marcus" || d.Missing[1].AsLabel != "Engineering Manager" {
		t.Fatalf("both approvals are missing, with who holds them: %+v", d.Missing)
	}
	if d.Identity != "simulated" || !strings.Contains(d.IdentityNote, "can't verify that two different people approved") {
		t.Fatalf("drafts say identities are simulated: %q %q", d.Identity, d.IdentityNote)
	}
	if d.Generation.Provider != "fake" || d.Generation.PromptVersion != "main-context-v1" || d.Generation.ModelVersion != "fake-echo-1" {
		t.Fatalf("the draft records who wrote it: %+v", d.Generation)
	}
	if len(d.Sources) != 2 || len(d.Sections) != 2 || d.Sections[0].ID != domain.SummarySection || d.Sections[1].ID != domain.SectionBackend || d.Comparison != nil {
		t.Fatalf("sources, In short plus Backend (Capabilities is the rules engine's), nothing to compare with yet: %+v", d.Sections)
	}
	if !strings.Contains(d.Markdown, "## From the rules engine") || !strings.Contains(d.Markdown, "No model wrote this draft") {
		t.Fatalf("markdown: %s", d.Markdown)
	}
	if !strings.HasPrefix(d.RulesEngine, "Contexta wrote this part") || !strings.HasSuffix(d.Markdown, d.RulesEngine) {
		t.Fatalf("the draft carries the rules engine's part separately: %q", d.RulesEngine)
	}

	mc := mainContextFor(t, f.svc, "maya")
	if mc.Active != nil || mc.OpenDraft == nil || mc.OpenDraft.Draft != "MCD-001" || mc.OpenDraft.Label != domain.LabelWaitingForApproval || !mc.OpenDraft.Permissions.CanApprove {
		t.Fatalf("no active version yet; the draft is open: %+v %+v", mc.Active, mc.OpenDraft)
	}
	if p := mainContextFor(t, f.svc, "daniel").OpenDraft.Permissions; p.CanApprove || p.CanReject || p.Reason == "" {
		t.Fatalf("members can't approve, and see why: %+v", p)
	}
	ov, err := f.svc.OverviewFor(ctx, "marcus", "bill")
	if err != nil || ov.MainContext.OpenDraft == nil || !ov.MainContext.OpenDraft.Permissions.CanApprove || !ov.MainContext.Generate.Allowed {
		t.Fatalf("the Overview says what the acting person may do: %v %+v", err, ov.MainContext.OpenDraft)
	}
	if ov, _ := f.svc.Overview(ctx, "bill"); ov.MainContext.OpenDraft.Permissions.CanApprove || ov.MainContext.Generate.Allowed {
		t.Fatal("without an acting person, the Overview allows nothing")
	}
	waiting := func(actor string) []string {
		t.Helper()
		drafts, err := f.svc.Drafts(ctx, actor, "bill", app.DraftFilter{})
		if err != nil {
			t.Fatal(err)
		}
		ids := []string{}
		for _, d := range drafts {
			if d.CanApprove {
				ids = append(ids, d.ID)
			}
		}
		return ids
	}
	if got := waiting("maya"); len(got) != 1 || got[0] != "MCD-001" {
		t.Fatalf("the PM's approval is awaited: %v", got)
	}
	if got := waiting("daniel"); len(got) != 0 {
		t.Fatalf("a member's approval is not: %v", got)
	}

	_, err = f.svc.ApproveDraft(ctx, "daniel", "bill", "MCD-001")
	requireErr(t, err, domain.ErrForbidden)
	_, err = f.svc.ApproveDraft(ctx, "noah", "bill", "MCD-001")
	requireErr(t, err, domain.ErrForbidden)

	d = approve(t, f.svc, "maya", "MCD-001")
	if d.Status != domain.DraftReady || len(d.Approvals) != 1 || len(d.Missing) != 1 || d.Missing[0].As != domain.ApproverSupervisor || d.Permissions.CanApprove {
		t.Fatalf("one approval of two: %+v", d)
	}
	if got := waiting("maya"); len(got) != 0 {
		t.Fatalf("after approving, the PM's approval is no longer awaited: %v", got)
	}
	_, err = f.svc.ApproveDraft(ctx, "maya", "bill", "MCD-001")
	requireErr(t, err, domain.ErrConflict)
	if d2, _ := f.svc.Draft(ctx, "maya", "bill", "MCD-001"); len(d2.Approvals) != 1 {
		t.Fatal("a repeated approval has no effect")
	}

	if p := mainContextFor(t, f.svc, "marcus").OpenDraft.Permissions; !p.Activates || p.RoleInstructions == nil ||
		p.RoleInstructions.Roles != 2 || p.RoleInstructions.Provider != "fake" {
		t.Fatalf("the second approval carries the data notice for the role instructions it generates: %+v", p)
	}
	d = approve(t, f.svc, "marcus", "MCD-001")
	if d.Status != domain.DraftApproved || d.Label != domain.LabelActive || !d.Active || d.ApprovedAt == nil {
		t.Fatalf("PM and supervisor approve: %+v", d.DraftSummary)
	}
	if ri := d.RoleInstructions; ri == nil || !ri.Started || strings.Join(ri.Roles, " ") != "engineering-manager backend-developer" {
		t.Fatalf("the approval that activates the main context starts role instructions: %+v", ri)
	}
	mc = mainContextFor(t, f.svc, "maya")
	if mc.Active == nil || mc.Active.Draft != "MCD-001" || !mc.Active.Freshness.Current || len(mc.Active.Approvals) != 2 || mc.OpenDraft != nil {
		t.Fatalf("the approved draft is active and current: %+v %+v", mc.Active, mc.OpenDraft)
	}
	ov, err = f.svc.Overview(ctx, "bill")
	if err != nil || ov.MainContext.Active == nil || ov.MainContext.Active.Draft != "MCD-001" {
		t.Fatalf("the Overview shows the active version: %v", err)
	}

	kinds := activityKinds(t, f.svc)
	for _, k := range []domain.ActivityKind{domain.ActivityDraftCreated, domain.ActivityDraftApproved, domain.ActivityDocumentApproved} {
		if !containsKind(kinds, k) {
			t.Fatalf("missing event %s in %v", k, kinds)
		}
	}
	events, _ := f.svc.Activity(ctx, "bill", app.ActivityFilter{Group: "context"})
	found := false
	for _, e := range events {
		if e.Kind == domain.ActivityDocumentApproved {
			found = true
			if e.DraftID != "MCD-001" {
				t.Fatalf("events carry the draft ID: %+v", e)
			}
		}
	}
	if !found {
		t.Fatalf("no %s event: %+v", domain.ActivityDocumentApproved, events)
	}
}

func waitForCompletions(t *testing.T, f *ai.Fake, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for len(f.Completions()) < n {
		if time.Now().After(deadline) {
			t.Fatalf("the provider got %d requests, want %d", len(f.Completions()), n)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestMergeDuringGenerationGivesAnOutdatedDraft(t *testing.T) {
	f := aiBill(t)
	release := make(chan struct{})
	f.fake.Answer = ai.Script(ai.Step{Wait: release})

	type result struct {
		d   app.DraftView
		err error
	}
	done := make(chan result, 1)
	go func() {
		d, err := f.svc.GenerateMainContext(ctx, "maya", "bill")
		done <- result{d, err}
	}()
	waitForCompletions(t, f.fake, 1)

	// The lock is free while the provider works: a second generation is
	// refused, and merging still works.
	_, err := f.svc.GenerateMainContext(ctx, "marcus", "bill")
	requireErr(t, err, domain.ErrConflict)
	if g := mainContextFor(t, f.svc, "marcus").Generate; !g.Running || g.Allowed {
		t.Fatalf("a running generation is shown: %+v", g)
	}
	added := approveNew(t, f.svc, "daniel", fields(domain.CategoryDatabase, "Payments table"))
	close(release)

	res := <-done
	if res.err != nil {
		t.Fatal(res.err)
	}
	d := res.d
	if d.Status != domain.DraftReady || d.Label != domain.LabelDraftOutdated || d.Freshness.Current || d.Approvable {
		t.Fatalf("the draft is saved but outdated at once: %+v", d.DraftSummary)
	}
	if len(d.Freshness.Reasons) != 1 || d.Freshness.Reasons[0] != added+" added" {
		t.Fatalf("the reason names the merged item: %v", d.Freshness.Reasons)
	}
	_, err = f.svc.ApproveDraft(ctx, "maya", "bill", d.ID)
	requireErr(t, err, domain.ErrConflict)
	if !strings.Contains(err.Error(), added+" added") {
		t.Fatalf("the 409 says why: %v", err)
	}
	if g := mainContextFor(t, f.svc, "marcus").Generate; g.Running || !g.Allowed {
		t.Fatalf("the generation flag is cleared: %+v", g)
	}
}

func TestMergeBetweenApprovalsBlocksTheSecond(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approve(t, f.svc, "maya", "MCD-001")
	approveNew(t, f.svc, "daniel", fields(domain.CategoryDatabase, "Payments table"))
	_, err := f.svc.ApproveDraft(ctx, "marcus", "bill", "MCD-001")
	requireErr(t, err, domain.ErrConflict)
	if mc := mainContextFor(t, f.svc, "maya"); mc.Active != nil || mc.OpenDraft.Label != domain.LabelDraftOutdated {
		t.Fatalf("nothing is approved; the draft is outdated: %+v", mc.OpenDraft)
	}
}

func TestFailedGenerationSavesNothing(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")

	for _, step := range []ai.Step{
		{Err: ai.RateLimitedAfter(20 * time.Second)},
		{Err: ai.Fail(ai.KindQuotaExhausted)},
		{Err: ai.Fail(ai.KindBlocked)},
		{JSON: `{"summary": []}`},
		{JSON: `not json`},
	} {
		f.fake.Answer = ai.Script(step)
		_, err := f.svc.GenerateMainContext(ctx, "maya", "bill")
		if err == nil {
			t.Fatalf("%+v: expected a failure", step)
		}
	}
	if ids := draftIDs(t, f.st, domain.DraftMainContext); len(ids) != 1 {
		t.Fatalf("nothing is saved after a failure: %v", ids)
	}
	if mc := mainContextFor(t, f.svc, "maya"); mc.Active.Draft != "MCD-001" || mc.OpenDraft != nil {
		t.Fatalf("the active version is untouched: %+v", mc.Active)
	}

	f.fake.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindUnavailable)}, ai.Step{Err: ai.Fail(ai.KindUnavailable)})
	_, err := f.svc.GenerateMainContext(ctx, "maya", "bill")
	requireKind(t, err, ai.KindUnavailable)
	f.fake.Answer = nil
	if d := generate(t, f.svc, "maya"); d.ID != "MCD-002" {
		t.Fatalf("a retry that succeeds is a new draft with a new ID: %s", d.ID)
	}

	failed := 0
	events, _ := f.svc.Activity(ctx, "bill", app.ActivityFilter{})
	for _, e := range events {
		if e.Kind == domain.ActivityGenerationFailed {
			failed++
		}
	}
	if failed != 6 {
		t.Fatalf("each failure is recorded: %d", failed)
	}
	logs := f.log.String()
	for _, want := range []string{"kind=rate_limited", "kind=invalid_output", "http_status=429", "status=RESOURCE_EXHAUSTED"} {
		if !strings.Contains(logs, want) {
			t.Errorf("the log records %q", want)
		}
	}
	if strings.Contains(logs, "SECRET-BODY-TEXT") || strings.Contains(logs, "Payment service") {
		t.Fatal("the log never contains prompt content or model output")
	}
}

func TestNewerDraftsSupersedeAndApprovedVersionsNeverChange(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")
	path := filepath.Join(f.st.Root(), "products", "bill", "generated", "MCD-001.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	generate(t, f.svc, "maya")
	generate(t, f.svc, "marcus")
	_, err = f.svc.ApproveDraft(ctx, "maya", "bill", "MCD-002")
	requireErr(t, err, domain.ErrConflict)
	_, err = f.svc.RejectDraft(ctx, "maya", "bill", "MCD-002", app.RejectInput{Feedback: "old"})
	requireErr(t, err, domain.ErrConflict)
	if mc := mainContextFor(t, f.svc, "maya"); mc.Active.Draft != "MCD-001" || mc.OpenDraft.Draft != "MCD-003" {
		t.Fatalf("the active version stays until a newer one is approved: %+v %+v", mc.Active, mc.OpenDraft)
	}
	d, _ := f.svc.Draft(ctx, "maya", "bill", "MCD-003")
	if d.Comparison == nil || d.Comparison.Against != "MCD-001" || d.Sections[1].Change != app.SectionUnchanged {
		t.Fatalf("drafts compare with the active version by section hash: %+v %+v", d.Comparison, d.Sections)
	}

	approveBoth(t, f.svc, "MCD-003")
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("an approved draft is byte-identical after newer approvals")
	}
	history, err := f.svc.Drafts(ctx, "lena", "bill", app.DraftFilter{Kind: domain.DraftMainContext})
	if err != nil {
		t.Fatal(err)
	}
	labels := []string{}
	for _, h := range history {
		labels = append(labels, h.ID+":"+string(h.Label))
	}
	if strings.Join(labels, " ") != "MCD-003:active MCD-002:superseded MCD-001:superseded" {
		t.Fatalf("history, newest first: %v", labels)
	}
	_, err = f.svc.Drafts(ctx, "noah", "bill", app.DraftFilter{})
	requireErr(t, err, domain.ErrForbidden)
	_, err = f.svc.Drafts(ctx, "lena", "bill", app.DraftFilter{Kind: "poem"})
	requireField(t, err, "kind")
}

func TestOutdatedActiveVersionIsNeverReplacedByAnOlderOne(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-002")
	added := approveNew(t, f.svc, "daniel", fields(domain.CategoryDatabase, "Payments table"))

	mc := mainContextFor(t, f.svc, "maya")
	if mc.Active.Draft != "MCD-002" || mc.Active.Freshness.Current || mc.Active.Freshness.Reasons[0] != added+" added" {
		t.Fatalf("the active version is shown as outdated, with reasons: %+v", mc.Active)
	}
	old, _ := f.svc.Draft(ctx, "maya", "bill", "MCD-001")
	if old.Label != domain.LabelSuperseded || old.Active {
		t.Fatalf("an older version is never presented as current: %+v", old.DraftSummary)
	}
}

func TestRejectingADraft(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approve(t, f.svc, "maya", "MCD-001")
	_, err := f.svc.RejectDraft(ctx, "marcus", "bill", "MCD-001", app.RejectInput{Feedback: "  "})
	requireField(t, err, "feedback")
	_, err = f.svc.RejectDraft(ctx, "daniel", "bill", "MCD-001", app.RejectInput{Feedback: "No."})
	requireErr(t, err, domain.ErrForbidden)

	d, err := f.svc.RejectDraft(ctx, "marcus", "bill", "MCD-001", app.RejectInput{Feedback: "Backend section is vague."})
	if err != nil || d.Status != domain.DraftRejected || d.Label != domain.LabelRejected || d.Rejection.Feedback != "Backend section is vague." || len(d.Approvals) != 1 {
		t.Fatalf("rejected with feedback, keeping the earlier approval: %+v %v", d.DraftSummary, err)
	}
	_, err = f.svc.ApproveDraft(ctx, "marcus", "bill", "MCD-001")
	requireErr(t, err, domain.ErrConflict)
	if mc := mainContextFor(t, f.svc, "maya"); mc.Active != nil || mc.OpenDraft.Label != domain.LabelRejected || mc.OpenDraft.Rejection.Person.ID != "marcus" {
		t.Fatalf("the rejected draft is shown with its feedback: %+v", mc.OpenDraft)
	}
}

func TestAuditEventsNeverDecideState(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")
	generate(t, f.svc, "maya")
	approve(t, f.svc, "maya", "MCD-002")
	before := mainContextFor(t, f.svc, "maya")

	if err := os.Remove(filepath.Join(f.st.Root(), "products", "bill", "events.jsonl")); err != nil {
		t.Fatal(err)
	}
	after := mainContextFor(t, f.svc, "maya")
	if after.Active.Draft != before.Active.Draft || after.Active.Freshness.Current != before.Active.Freshness.Current ||
		after.OpenDraft.Draft != "MCD-002" || len(after.OpenDraft.Approvals) != 1 {
		t.Fatalf("approvals, the active version and freshness come from draft files: %+v %+v", after.Active, after.OpenDraft)
	}
}

func TestConcurrentApprovalsAreSerialized(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 10; i++ {
		for _, who := range []string{"maya", "marcus"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := f.svc.ApproveDraft(ctx, who, "bill", "MCD-001"); err == nil {
					mu.Lock()
					ok++
					mu.Unlock()
				} else if !errors.Is(err, domain.ErrConflict) {
					t.Errorf("unexpected error: %v", err)
				}
			}()
		}
	}
	wg.Wait()
	d, _ := f.svc.Draft(ctx, "maya", "bill", "MCD-001")
	if ok != 2 || len(d.Approvals) != 2 || d.Status != domain.DraftApproved {
		t.Fatalf("exactly the two valid approvals are recorded: %d successes, %+v", ok, d.Approvals)
	}
}

func frontmatterOf(t *testing.T, data []byte) map[string]any {
	t.Helper()
	parts := strings.SplitN(string(data), "---\n", 3)
	if len(parts) != 3 {
		t.Fatalf("no frontmatter: %s", data)
	}
	var fm map[string]any
	if err := yaml.Unmarshal([]byte(parts[1]), &fm); err != nil {
		t.Fatal(err)
	}
	return fm
}

func TestExportsOfApprovedVersions(t *testing.T) {
	f := aiBill(t)
	file, err := f.svc.ExportMainContext(ctx, "lena", "bill", "")
	if err != nil || frontmatterOf(t, file.Data)["source"] != "rules-engine" {
		t.Fatalf("without an approved version, the rules-engine view: %v", err)
	}

	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")
	stored, _ := f.svc.Draft(ctx, "lena", "bill", "MCD-001")
	file, err = f.svc.ExportMainContext(ctx, "lena", "bill", "")
	if err != nil {
		t.Fatal(err)
	}
	fm := frontmatterOf(t, file.Data)
	if fm["source"] != "ai-approved" || fm["draft"] != "MCD-001" || fm["active"] != true || fm["freshness"] != "current" ||
		fm["identity"] != "simulated" || fm["content_hash"] != stored.ContentHash || fm["written_by"] != "fake / fake-echo-1 / main-context-v1" {
		t.Fatalf("active and current: %v", fm)
	}
	if by := fm["approved_by"].([]any); len(by) != 2 || by[0] != "maya (Product Manager)" || by[1] != "marcus (supervisor)" {
		t.Fatalf("approved_by: %v", by)
	}
	if !strings.HasSuffix(string(file.Data), "---\n\n"+stored.Markdown) {
		t.Fatal("the approved Markdown is exported exactly as approved")
	}

	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-002")
	generate(t, f.svc, "maya")
	added := approveNew(t, f.svc, "daniel", fields(domain.CategoryDatabase, "Payments table"))
	file, _ = f.svc.ExportMainContext(ctx, "lena", "bill", "")
	fm = frontmatterOf(t, file.Data)
	if fm["draft"] != "MCD-002" || fm["freshness"] != "outdated" || !strings.Contains(string(file.Data), "> **Outdated.** Approved context changed after this version was generated: "+added+" added.") {
		t.Fatalf("active and outdated, with a warning: %v", fm)
	}

	file, err = f.svc.ExportMainContext(ctx, "lena", "bill", "MCD-001")
	if err != nil {
		t.Fatal(err)
	}
	fm = frontmatterOf(t, file.Data)
	if fm["draft"] != "MCD-001" || fm["active"] != false || !strings.Contains(string(file.Data), "> **Superseded.** This is MCD-001") {
		t.Fatalf("an earlier version is labelled superseded: %v", fm)
	}
	_, err = f.svc.ExportMainContext(ctx, "lena", "bill", "MCD-003")
	requireErr(t, err, domain.ErrConflict)
	_, err = f.svc.ExportMainContext(ctx, "lena", "bill", "MCD-999")
	requireErr(t, err, domain.ErrNotFound)

	file, err = f.svc.ExportManifest(ctx, "lena", "bill")
	if err != nil {
		t.Fatal(err)
	}
	m := string(file.Data)
	for _, want := range []string{`"status": "active"`, `"active": "MCD-002"`, `"source": "ai-approved"`, `"freshness": "outdated"`,
		`"id": "MCD-003"`, `"label": "draft_outdated"`, `"identity": "simulated"`, `"content_hash"`, `"id": "summary"`} {
		if !strings.Contains(m, want) {
			t.Errorf("manifest must contain %s", want)
		}
	}
}

func TestAIOffKeepsEverythingElseWorking(t *testing.T) {
	svc := backendOnlyBill(t)
	if _, err := svc.Overview(ctx, "bill"); err != nil {
		t.Fatal(err)
	}
	mc, err := svc.MainContext(ctx, "bill")
	if err != nil || mc.Active != nil || mc.OpenDraft != nil {
		t.Fatalf("no AI documents: %v", err)
	}
	if _, err := svc.ExportManifest(ctx, "maya", "bill"); err != nil {
		t.Fatal(err)
	}
	drafts, err := svc.Drafts(ctx, "maya", "bill", app.DraftFilter{})
	if err != nil || len(drafts) != 0 {
		t.Fatalf("an empty history: %v %v", drafts, err)
	}
}
