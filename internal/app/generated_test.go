package app_test

import (
	"bytes"
	"errors"
	"fmt"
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
	d, err := awaitRun(svc, actor)(svc.GenerateMainContext(ctx, actor, "bill"))
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return d
}

// awaitRun returns the draft a started run saved, or why nothing was
// saved: the error the request was refused with, or the run's.
func awaitRun(svc *app.Service, actor string) func(app.RunView, error) (app.DraftView, error) {
	return func(run app.RunView, err error) (app.DraftView, error) {
		if err != nil {
			return app.DraftView{}, err
		}
		return svc.Await(ctx, actor, "bill", run.ID)
	}
}

// awaitFix is awaitRun for a fix: removals alone are saved at once.
func awaitFix(svc *app.Service, actor string) func(app.FixResult, error) (app.DraftView, error) {
	return func(res app.FixResult, err error) (app.DraftView, error) {
		switch {
		case err != nil:
			return app.DraftView{}, err
		case res.Draft != nil:
			return *res.Draft, nil
		}
		return svc.Await(ctx, actor, "bill", res.Run.ID)
	}
}

// approve records one approval of a draft's current revision.
func approve(t *testing.T, svc *app.Service, actor, id string) app.DraftView {
	t.Helper()
	d, err := svc.ApproveDraft(ctx, actor, "bill", id, app.RevisionInput{})
	if err != nil {
		t.Fatalf("approve %s as %s: %v", id, actor, err)
	}
	return d
}

var outdates int

// outdate merges a new backend item, which outdates every main-context
// draft, and returns its ID.
func outdate(t *testing.T, svc *app.Service) string {
	t.Helper()
	outdates++
	return approveNew(t, svc, "daniel", fields(domain.CategoryDatabase, fmt.Sprintf("Payments table %d", outdates)))
}

func fix(t *testing.T, svc *app.Service, actor, id string, revision int, entries ...app.FixEntryInput) app.DraftView {
	t.Helper()
	d, err := awaitFix(svc, actor)(svc.FixDraft(ctx, actor, "bill", id, app.FixInput{Revision: revision, Entries: entries}))
	if err != nil {
		t.Fatalf("fix %s as %s: %v", id, actor, err)
	}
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
	_, err := awaitRun(off, "maya")(off.GenerateMainContext(ctx, "maya", "bill"))
	requireKind(t, err, ai.KindDisabled)
	if st := off.AI(); st.Enabled || st.Provider != "off" {
		t.Fatalf("AI is off by default: %+v", st)
	}
	if g := mainContextFor(t, off, "maya").Generate; g == nil || g.Enabled || g.Allowed || g.Reason != "AI generation is off (see the README)." {
		t.Fatalf("leads see that AI is off: %+v", g)
	}

	f := aiBill(t)
	_, err = awaitRun(f.svc, "")(f.svc.GenerateMainContext(ctx, "", "bill"))
	requireErr(t, err, domain.ErrUnauthenticated)
	_, err = awaitRun(f.svc, "daniel")(f.svc.GenerateMainContext(ctx, "daniel", "bill"))
	requireErr(t, err, domain.ErrForbidden)
	_, err = awaitRun(f.svc, "noah")(f.svc.GenerateMainContext(ctx, "noah", "bill"))
	requireErr(t, err, domain.ErrForbidden)
	if g := mainContextFor(t, f.svc, "daniel").Generate; g.Allowed || !strings.Contains(g.Reason, "Only the Product Manager or the Engineering Manager") {
		t.Fatalf("members see why they can't generate: %+v", g)
	}
	if g := mainContextFor(t, f.svc, "marcus").Generate; !g.Allowed || g.Provider != "fake" || g.Items != 2 {
		t.Fatalf("the supervisor can generate from 2 items: %+v", g)
	}

	empty, _ := newServiceWith(t, app.WithAI(ai.NewFake(), time.Second))
	createBill(t, empty)
	_, err = awaitRun(empty, "maya")(empty.GenerateMainContext(ctx, "maya", "bill"))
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
	if d.Revision != 1 || len(d.Revisions) != 1 || d.Revisions[0].Kind != domain.RevisionGenerated || d.Revisions[0].By.ID != "maya" || d.Revisions[0].BasedOn != "" {
		t.Fatalf("a first draft is revision 1, generated by the PM: %+v", d.Revisions)
	}
	if d.Generation.Provider != "fake" || d.Generation.PromptVersion != "main-context-v2" || d.Generation.ModelVersion != "fake-echo-1" {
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
	if p := mainContextFor(t, f.svc, "daniel").OpenDraft.Permissions; p.CanApprove || p.CanFix || p.CanUpdate || p.Reason == "" || p.FixReason == "" {
		t.Fatalf("members can't approve or fix, and see why: %+v", p)
	}
	if p := mainContextFor(t, f.svc, "marcus").OpenDraft.Permissions; !p.CanFix || p.CanUpdate || !strings.Contains(p.UpdateReason, "is current") || p.AIReason != "" {
		t.Fatalf("a lead can fix a current draft; there is nothing to update: %+v", p)
	}
	ov, err := f.svc.OverviewFor(ctx, "marcus", "bill")
	if err != nil || ov.MainContext.OpenDraft == nil || !ov.MainContext.OpenDraft.Permissions.CanApprove || ov.MainContext.Generate.Allowed ||
		!strings.Contains(ov.MainContext.Generate.Reason, "MCD-001 waits for approval; fix it instead of generating a new draft") {
		t.Fatalf("the Overview says what the acting person may do: %v %+v %+v", err, ov.MainContext.OpenDraft, ov.MainContext.Generate)
	}
	_, err = awaitRun(f.svc, "marcus")(f.svc.GenerateMainContext(ctx, "marcus", "bill"))
	requireErr(t, err, domain.ErrConflict)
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

	_, err = f.svc.ApproveDraft(ctx, "daniel", "bill", "MCD-001", app.RevisionInput{})
	requireErr(t, err, domain.ErrForbidden)
	_, err = f.svc.ApproveDraft(ctx, "noah", "bill", "MCD-001", app.RevisionInput{})
	requireErr(t, err, domain.ErrForbidden)
	_, err = f.svc.ApproveDraft(ctx, "maya", "bill", "MCD-001", app.RevisionInput{Revision: 2})
	requireErr(t, err, domain.ErrConflict) // not the revision she saw

	d = approve(t, f.svc, "maya", "MCD-001")
	if d.Status != domain.DraftReady || len(d.Approvals) != 1 || len(d.Missing) != 1 || d.Missing[0].As != domain.ApproverSupervisor || d.Permissions.CanApprove {
		t.Fatalf("one approval of two: %+v", d)
	}
	if got := waiting("maya"); len(got) != 0 {
		t.Fatalf("after approving, the PM's approval is no longer awaited: %v", got)
	}
	_, err = f.svc.ApproveDraft(ctx, "maya", "bill", "MCD-001", app.RevisionInput{})
	requireErr(t, err, domain.ErrConflict)
	if d2, _ := f.svc.Draft(ctx, "maya", "bill", "MCD-001"); len(d2.Approvals) != 1 {
		t.Fatal("a repeated approval has no effect")
	}

	if p := mainContextFor(t, f.svc, "marcus").OpenDraft.Permissions; !p.Activates {
		t.Fatalf("the second approval activates the draft: %+v", p)
	}
	sent := len(f.fake.Completions())
	d = approve(t, f.svc, "marcus", "MCD-001")
	if d.Status != domain.DraftApproved || d.Label != domain.LabelActive || !d.Active || d.ApprovedAt == nil || d.Permissions.CanFix {
		t.Fatalf("PM and supervisor approve; an approved draft never changes: %+v", d.DraftSummary)
	}
	if len(f.fake.Completions()) != sent {
		t.Fatal("approving generates nothing: role instructions are generated on request")
	}
	if g := mainContextFor(t, f.svc, "maya").Generate; g.Allowed || !strings.Contains(g.Reason, "MCD-001 is the active main context and is current") {
		t.Fatalf("nothing new to generate while the active version is current: %+v", g)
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
		d, err := awaitRun(f.svc, "maya")(f.svc.GenerateMainContext(ctx, "maya", "bill"))
		done <- result{d, err}
	}()
	waitForCompletions(t, f.fake, 1)

	// The lock is free while the provider works: a second generation is
	// refused, and merging still works.
	_, err := awaitRun(f.svc, "marcus")(f.svc.GenerateMainContext(ctx, "marcus", "bill"))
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
	_, err = f.svc.ApproveDraft(ctx, "maya", "bill", d.ID, app.RevisionInput{})
	requireErr(t, err, domain.ErrConflict)
	if !strings.Contains(err.Error(), added+" added") || !strings.Contains(err.Error(), "update it first") {
		t.Fatalf("the 409 says why: %v", err)
	}
	if g := mainContextFor(t, f.svc, "marcus").Generate; g.Running || g.Allowed || !strings.Contains(g.Reason, "update it instead") {
		t.Fatalf("the generation flag is cleared, and the open draft is updated rather than replaced: %+v", g)
	}
	if p := mainContextFor(t, f.svc, "marcus").OpenDraft.Permissions; !p.CanUpdate || p.CanFix || !strings.Contains(p.FixReason, "update it first") {
		t.Fatalf("an outdated draft is updated, not fixed: %+v", p)
	}
}

func TestMergeBetweenApprovalsBlocksTheSecond(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approve(t, f.svc, "maya", "MCD-001")
	added := outdate(t, f.svc)
	_, err := f.svc.ApproveDraft(ctx, "marcus", "bill", "MCD-001", app.RevisionInput{})
	requireErr(t, err, domain.ErrConflict)
	if mc := mainContextFor(t, f.svc, "maya"); mc.Active != nil || mc.OpenDraft.Label != domain.LabelDraftOutdated {
		t.Fatalf("nothing is approved; the draft is outdated: %+v", mc.OpenDraft)
	}

	_, err = awaitRun(f.svc, "daniel")(f.svc.UpdateDraft(ctx, "daniel", "bill", "MCD-001", app.RevisionInput{}))
	requireErr(t, err, domain.ErrForbidden)
	_, err = awaitRun(f.svc, "marcus")(f.svc.UpdateDraft(ctx, "marcus", "bill", "MCD-001", app.RevisionInput{Revision: 2}))
	requireErr(t, err, domain.ErrConflict)
	d, err := awaitRun(f.svc, "marcus")(f.svc.UpdateDraft(ctx, "marcus", "bill", "MCD-001", app.RevisionInput{Revision: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "MCD-001" || d.Revision != 2 || !d.Freshness.Current || d.Label != domain.LabelWaitingForApproval || len(d.Approvals) != 0 || len(d.Missing) != 2 {
		t.Fatalf("the update is the next revision of the same draft, current, and the PM's earlier approval no longer counts: %+v", d.DraftSummary)
	}
	if r := d.Revisions; len(r) != 2 || r[1].Kind != domain.RevisionUpdate || r[1].By.ID != "marcus" || len(r[0].Approvals) != 1 || r[0].Approvals[0].Person.ID != "maya" ||
		r[1].Generation == nil || !strings.Contains(fmt.Sprint(r[1].Sections), "backend") {
		t.Fatalf("the revisions record the update and the approval of revision 1: %+v", r)
	}
	if !strings.Contains(d.Markdown, added) {
		t.Fatalf("the updated draft covers %s", added)
	}
	_, err = awaitRun(f.svc, "marcus")(f.svc.UpdateDraft(ctx, "marcus", "bill", "MCD-001", app.RevisionInput{}))
	requireErr(t, err, domain.ErrConflict) // current: nothing to update
	approveBoth(t, f.svc, "MCD-001")
	if mc := mainContextFor(t, f.svc, "maya"); mc.Active == nil || mc.Active.Draft != "MCD-001" || len(mc.Active.Approvals) != 2 {
		t.Fatalf("the PM and the EM approve revision 2: %+v", mc.Active)
	}
	if ids := draftIDs(t, f.st, domain.DraftMainContext); len(ids) != 1 {
		t.Fatalf("one draft: %v", ids)
	}
}

func TestFailedGenerationSavesNothing(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")
	outdate(t, f.svc)

	for _, step := range []ai.Step{
		{Err: ai.RateLimitedAfter(3 * time.Minute)}, // longer than a run waits for: not retried
		{Err: ai.Fail(ai.KindQuotaExhausted)},
		{Err: ai.Fail(ai.KindBlocked)},
		{JSON: `{"summary": []}`},
		{JSON: `not json`},
	} {
		f.fake.Answer = ai.Script(step)
		_, err := awaitRun(f.svc, "maya")(f.svc.GenerateMainContext(ctx, "maya", "bill"))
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

	unavailable := ai.Step{Err: ai.Fail(ai.KindUnavailable)}
	f.fake.Answer = ai.Script(unavailable, unavailable, unavailable, unavailable)
	_, err := awaitRun(f.svc, "maya")(f.svc.GenerateMainContext(ctx, "maya", "bill"))
	requireKind(t, err, ai.KindUnavailable)
	run, err := f.svc.Run(ctx, "maya", "bill")
	if err != nil || run.State != domain.RunFailed || run.Try != 4 || run.MaxTries != 4 || len(run.Retries) != 3 || run.Retries[0].Kind != ai.KindUnavailable ||
		run.Error == nil || run.Error.Code != "ai_unavailable" || run.Result != nil {
		t.Fatalf("the run tried four times and failed as unavailable: %+v, %v", run, err)
	}
	if mc := mainContextFor(t, f.svc, "maya"); mc.Run == nil || mc.Run.ID != run.ID || mc.Run.State != domain.RunFailed {
		t.Fatalf("the main context shows the failed run: %+v", mc.Run)
	}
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

// twoSections is aiBill with a business rule, so the main context has a
// Business rules section besides Backend.
func twoSections(t *testing.T) aiFixture {
	t.Helper()
	f := aiBill(t)
	rule := fields(domain.CategoryBusinessRule, "Payment cut-off")
	rule.Summary = "Payments after 18:00 are sent the next day."
	approveNew(t, f.svc, "maya", rule)
	return f
}

func paragraphs(d app.DraftView, id domain.SectionID) string {
	for _, s := range d.Answer.Sections {
		if s.ID == id {
			return fmt.Sprint(s.Paragraphs)
		}
	}
	return ""
}

func TestOneDraftAtATimeAndApprovedVersionsNeverChange(t *testing.T) {
	f := twoSections(t)
	first := generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")
	path := filepath.Join(f.st.Root(), "products", "bill", "generated", "MCD-001.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = awaitRun(f.svc, "maya")(f.svc.GenerateMainContext(ctx, "maya", "bill"))
	requireErr(t, err, domain.ErrConflict) // the active version is current

	added := outdate(t, f.svc)
	g := mainContextFor(t, f.svc, "maya").Generate
	if !g.Allowed || g.BasedOn != "MCD-001" || fmt.Sprint(g.Keep) != fmt.Sprint([]app.SectionRef{{ID: domain.SectionBusinessRule, Title: "Business rules and decisions"}}) ||
		len(g.Rewrite) != 2 || g.Rewrite[0].ID != domain.SummarySection || g.Rewrite[1].ID != domain.SectionBackend {
		t.Fatalf("Generate says what the next main context keeps and rewrites: %+v", g)
	}
	sent := len(f.fake.Completions())
	next := generate(t, f.svc, "maya")
	req := f.fake.Completions()[sent]
	if !strings.Contains(req.Prompt, `"keep":[`) || !strings.Contains(req.Prompt, "Payments after 18:00 are sent the next day.") {
		t.Fatal("the kept section is sent read-only, with its items")
	}
	if next.ID != "MCD-002" || next.Revisions[0].BasedOn != "MCD-001" || fmt.Sprint(next.Revisions[0].Sections) != fmt.Sprint(g.Rewrite) {
		t.Fatalf("the next main context starts from the active one: %+v", next.Revisions)
	}
	if paragraphs(next, domain.SectionBusinessRule) != paragraphs(first, domain.SectionBusinessRule) || paragraphs(next, domain.SectionBackend) == paragraphs(first, domain.SectionBackend) ||
		!strings.Contains(paragraphs(next, domain.SectionBackend), added) {
		t.Fatalf("Business rules is copied exactly; Backend is rewritten with %s", added)
	}
	if !strings.Contains(next.Markdown, "Sections whose items didn't change are copied from MCD-001.") {
		t.Fatal("the draft says what it copied")
	}
	changes := map[domain.SectionID]app.SectionChange{}
	for _, s := range next.Sections {
		changes[s.ID] = s.Change
	}
	if next.Comparison == nil || next.Comparison.Against != "MCD-001" || changes[domain.SectionBusinessRule] != app.SectionUnchanged || changes[domain.SectionBackend] != app.SectionChanged {
		t.Fatalf("drafts compare with the active version by section hash: %+v %v", next.Comparison, changes)
	}

	_, err = awaitRun(f.svc, "marcus")(f.svc.GenerateMainContext(ctx, "marcus", "bill"))
	requireErr(t, err, domain.ErrConflict) // MCD-002 is open
	_, err = f.svc.ApproveDraft(ctx, "maya", "bill", "MCD-001", app.RevisionInput{})
	requireErr(t, err, domain.ErrConflict)
	if mc := mainContextFor(t, f.svc, "maya"); mc.Active.Draft != "MCD-001" || mc.OpenDraft.Draft != "MCD-002" {
		t.Fatalf("the active version stays until a newer one is approved: %+v %+v", mc.Active, mc.OpenDraft)
	}

	approveBoth(t, f.svc, "MCD-002")
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("an approved draft is byte-identical after newer approvals")
	}
	_, err = awaitFix(f.svc, "maya")(f.svc.FixDraft(ctx, "maya", "bill", "MCD-001", app.FixInput{Revision: 1, Entries: []app.FixEntryInput{{Ref: "summary.1", Action: domain.EntryRemove}}}))
	requireErr(t, err, domain.ErrConflict)
	history, err := f.svc.Drafts(ctx, "lena", "bill", app.DraftFilter{Kind: domain.DraftMainContext})
	if err != nil {
		t.Fatal(err)
	}
	labels := []string{}
	for _, h := range history {
		labels = append(labels, h.ID+":"+string(h.Label))
	}
	if strings.Join(labels, " ") != "MCD-002:active MCD-001:superseded" {
		t.Fatalf("history, newest first: %v", labels)
	}
	_, err = f.svc.Drafts(ctx, "noah", "bill", app.DraftFilter{})
	requireErr(t, err, domain.ErrForbidden)
	_, err = f.svc.Drafts(ctx, "lena", "bill", app.DraftFilter{Kind: "poem"})
	requireField(t, err, "kind")
}

func TestUpdateRewritesOnlyTheChangedSections(t *testing.T) {
	f := twoSections(t)
	first := generate(t, f.svc, "maya")
	approve(t, f.svc, "maya", "MCD-001")
	added := outdate(t, f.svc)

	open := mainContextFor(t, f.svc, "marcus").OpenDraft
	if open.Label != domain.LabelDraftOutdated || !open.Permissions.CanUpdate {
		t.Fatalf("an outdated open draft can be updated: %+v", open)
	}
	if d, _ := f.svc.Draft(ctx, "marcus", "bill", "MCD-001"); d.Notice == nil || d.Notice.Provider != "fake" || d.Notice.Update != nil || d.Running {
		t.Fatalf("the draft names the provider; sizes come with the notice: %+v", d.Notice)
	}
	if n, err := f.svc.DraftNotice(ctx, "marcus", "bill", "MCD-001"); err != nil || n.Update == nil || n.Provider != "fake" || n.Fix != nil {
		t.Fatalf("the data notice shows the size of the update: %v %+v", err, n)
	}
	_, err := f.svc.DraftNotice(ctx, "daniel", "bill", "MCD-001")
	requireErr(t, err, domain.ErrConflict)
	sent := len(f.fake.Completions())
	d, err := awaitRun(f.svc, "maya")(f.svc.UpdateDraft(ctx, "maya", "bill", "MCD-001", app.RevisionInput{}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.fake.Completions()[sent].Prompt, `"keep":[`) {
		t.Fatal("the unchanged section is sent as kept")
	}
	if d.Revision != 2 || paragraphs(d, domain.SectionBusinessRule) != paragraphs(first, domain.SectionBusinessRule) || !strings.Contains(paragraphs(d, domain.SectionBackend), added) {
		t.Fatalf("Business rules is kept exactly; Backend is rewritten: %+v", d.Answer)
	}
	rev := d.Revisions[1]
	refs := []string{}
	for _, e := range rev.Entries {
		refs = append(refs, e.Ref)
		if e.Action != domain.EntryRewrite || e.Before.Text == "" {
			t.Fatalf("an update records the entries it rewrote, as they were: %+v", e)
		}
	}
	if strings.Join(refs, " ") != "summary.1 backend.1 backend.2" || rev.Generation.PromptVersion != "main-context-v2" {
		t.Fatalf("In short and Backend were rewritten: %v", refs)
	}
	if updated := countEvents(t, f.svc, domain.ActivityDraftUpdated); len(updated) != 1 || updated[0].DraftID != "MCD-001" ||
		!strings.Contains(updated[0].Summary, "kept 1 section, rewrote In short, Backend") {
		t.Fatalf("the update is recorded: %+v", updated)
	}
	if len(d.Approvals) != 0 || len(d.Missing) != 2 {
		t.Fatalf("the PM's approval of revision 1 no longer counts: %+v", d.Missing)
	}
}

func TestFixingSelectedEntries(t *testing.T) {
	f := aiBill(t)
	first := generate(t, f.svc, "maya")
	approve(t, f.svc, "maya", "MCD-001")
	backend2 := first.Answer.Sections[0].Paragraphs[1]
	entry := func(ref string, action domain.EntryAction, note string) app.FixEntryInput {
		return app.FixEntryInput{Ref: ref, Action: action, Note: note}
	}

	_, err := awaitFix(f.svc, "daniel")(f.svc.FixDraft(ctx, "daniel", "bill", "MCD-001", app.FixInput{Revision: 1, Entries: []app.FixEntryInput{entry("backend.1", domain.EntryFix, "x")}}))
	requireErr(t, err, domain.ErrForbidden)
	_, err = awaitFix(f.svc, "marcus")(f.svc.FixDraft(ctx, "marcus", "bill", "MCD-001", app.FixInput{Entries: []app.FixEntryInput{entry("backend.1", domain.EntryFix, "x")}}))
	requireField(t, err, "revision")
	_, err = awaitFix(f.svc, "marcus")(f.svc.FixDraft(ctx, "marcus", "bill", "MCD-001", app.FixInput{Revision: 2, Entries: []app.FixEntryInput{entry("backend.1", domain.EntryFix, "x")}}))
	requireErr(t, err, domain.ErrConflict)
	_, err = awaitFix(f.svc, "marcus")(f.svc.FixDraft(ctx, "marcus", "bill", "MCD-001", app.FixInput{Revision: 1, Entries: []app.FixEntryInput{entry("backend.1", domain.EntryFix, " ")}}))
	requireField(t, err, "entries[0].note")
	_, err = awaitFix(f.svc, "marcus")(f.svc.FixDraft(ctx, "marcus", "bill", "MCD-001", app.FixInput{Revision: 1, Entries: []app.FixEntryInput{entry("backend.9", domain.EntryRemove, "")}}))
	requireField(t, err, "entries[0].ref")
	for _, note := range []string{"Daniel Okafor wrote this.", "Ask daniel.okafor@example.com.", "Okafor disagrees."} {
		_, err = awaitFix(f.svc, "marcus")(f.svc.FixDraft(ctx, "marcus", "bill", "MCD-001", app.FixInput{Revision: 1, Entries: []app.FixEntryInput{entry("backend.1", domain.EntryFix, note)}}))
		requireField(t, err, "entries[0].note")
		if !strings.Contains(err.Error(), "names Daniel Okafor, a member of Bill") {
			t.Fatalf("the 422 says whom the note names: %v", err)
		}
	}
	if len(draftRevisions(t, f, "MCD-001")) != 1 {
		t.Fatal("a refused fix changes nothing")
	}

	sent := len(f.fake.Completions())
	d := fix(t, f.svc, "marcus", "MCD-001", 1, entry("backend.1", domain.EntryFix, "Name the service; the timeout is wrong."))
	req := f.fake.Completions()[sent]
	if req.Task != ai.MainContextFixPrompt || !strings.Contains(req.Prompt, "Name the service; the timeout is wrong.") {
		t.Fatalf("the fix sends the note: %s", req.Task)
	}
	for _, leak := range []string{"Maya Chen", "Marcus Lee", "Daniel Okafor", "maya.chen@"} {
		if strings.Contains(req.Prompt, leak) {
			t.Errorf("a fix request contains %q", leak)
		}
	}
	if d.ID != "MCD-001" || d.Revision != 2 || d.Status != domain.DraftReady || len(d.Approvals) != 0 || len(d.Missing) != 2 {
		t.Fatalf("the next revision of the same draft; the PM's approval of revision 1 no longer counts: %+v", d.DraftSummary)
	}
	backend := d.Answer.Sections[0].Paragraphs
	if !strings.HasPrefix(backend[0].Text, "Fixed by Contexta's fake provider: ") || fmt.Sprint(backend[1]) != fmt.Sprint(app.ParagraphView{Entry: "backend.2", Text: backend2.Text, Sources: backend2.Sources}) ||
		fmt.Sprint(d.Answer.Summary) != fmt.Sprint(first.Answer.Summary) {
		t.Fatalf("only the selected entry is rewritten; the others are kept exactly: %+v", d.Answer)
	}
	line := backend2.Text + " ["
	if !strings.Contains(first.Markdown, line) || !strings.Contains(d.Markdown, line) {
		t.Fatal("the kept entry is rendered the same way")
	}
	rev := d.Revisions[1]
	if rev.Kind != domain.RevisionFix || rev.By.ID != "marcus" || len(rev.Entries) != 1 || rev.Entries[0].Note != "Name the service; the timeout is wrong." ||
		rev.Entries[0].Before.Text != first.Answer.Sections[0].Paragraphs[0].Text || rev.Generation == nil || rev.Generation.PromptVersion != ai.MainContextFixPrompt {
		t.Fatalf("the revision records who asked, the note, the earlier text and the prompt: %+v", rev)
	}
	if fixed := countEvents(t, f.svc, domain.ActivityDraftFixed); len(fixed) != 1 || fixed[0].Summary != "Revision 2 of MCD-001: fixed 1 entry." {
		t.Fatalf("the fix is recorded: %+v", fixed)
	}

	// Removals need no AI.
	sent = len(f.fake.Completions())
	_, err = awaitFix(f.svc, "maya")(f.svc.FixDraft(ctx, "maya", "bill", "MCD-001", app.FixInput{Revision: 2, Entries: []app.FixEntryInput{entry("summary.1", domain.EntryRemove, "")}}))
	requireField(t, err, "entries")
	if !strings.Contains(err.Error(), "In short has no paragraphs") {
		t.Fatalf("In short can't be emptied: %v", err)
	}
	d = fix(t, f.svc, "maya", "MCD-001", 2, entry("backend.2", domain.EntryRemove, "Repeats backend.1."))
	if len(f.fake.Completions()) != sent || d.Revision != 3 || len(d.Answer.Sections[0].Paragraphs) != 1 || d.Revisions[2].Generation != nil ||
		d.Generation.PromptVersion != ai.MainContextFixPrompt {
		t.Fatalf("a removal is a revision without AI: %+v", d.Revisions[2])
	}
	approveBoth(t, f.svc, "MCD-001")
	if mc := mainContextFor(t, f.svc, "maya"); mc.Active == nil || mc.Active.Draft != "MCD-001" {
		t.Fatalf("revision 3 is approved: %+v", mc.Active)
	}
	if ids := draftIDs(t, f.st, domain.DraftMainContext); len(ids) != 1 {
		t.Fatalf("fixes never create a new draft: %v", ids)
	}
}

func draftRevisions(t *testing.T, f aiFixture, id string) []domain.Revision {
	t.Helper()
	d, err := f.st.GeneratedDraft(ctx, "bill", id)
	if err != nil {
		t.Fatal(err)
	}
	return d.Revisions
}

func TestOutdatedActiveVersionIsNeverReplacedByAnOlderOne(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")
	outdate(t, f.svc)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-002")
	added := outdate(t, f.svc)

	mc := mainContextFor(t, f.svc, "maya")
	if mc.Active.Draft != "MCD-002" || mc.Active.Freshness.Current || mc.Active.Freshness.Reasons[0] != added+" added" {
		t.Fatalf("the active version is shown as outdated, with reasons: %+v", mc.Active)
	}
	old, _ := f.svc.Draft(ctx, "maya", "bill", "MCD-001")
	if old.Label != domain.LabelSuperseded || old.Active {
		t.Fatalf("an older version is never presented as current: %+v", old.DraftSummary)
	}
}

func TestDraftsRejectedEarlierStayReadable(t *testing.T) {
	f := aiBill(t)
	d := generate(t, f.svc, "maya")
	stored, err := f.st.GeneratedDraft(ctx, "bill", d.ID)
	if err != nil {
		t.Fatal(err)
	}
	// A draft rejected before fixes replaced Reject.
	path := filepath.Join(f.st.Root(), "products", "bill", "generated", d.ID+".json")
	data, _ := os.ReadFile(path)
	data = bytes.Replace(data, []byte(`"status": "ready"`), []byte(`"status": "rejected"`), 1)
	data = bytes.Replace(data, []byte(`"approvals": []`), []byte(`"approvals": [], "rejection": {"personId": "marcus", "at": "2026-10-19T09:00:00Z", "feedback": "Vague."}`), 1)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := f.svc.Draft(ctx, "maya", "bill", stored.ID)
	if err != nil || r.Status != domain.DraftRejected || r.Label != domain.LabelRejected || r.Rejection == nil || r.Rejection.Feedback != "Vague." || r.Permissions.CanFix {
		t.Fatalf("a rejected draft stays readable and never changes: %+v %v", r.DraftSummary, err)
	}
	mc := mainContextFor(t, f.svc, "maya")
	if mc.OpenDraft != nil || !mc.Generate.Allowed {
		t.Fatalf("a rejected draft is not open, so a new draft can be generated: %+v %+v", mc.OpenDraft, mc.Generate)
	}
	_, err = f.svc.ApproveDraft(ctx, "marcus", "bill", d.ID, app.RevisionInput{})
	requireErr(t, err, domain.ErrConflict)
	if next := generate(t, f.svc, "maya"); next.ID != "MCD-002" {
		t.Fatal(next.ID)
	}
}

func TestAuditEventsNeverDecideState(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-001")
	outdate(t, f.svc)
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
				if _, err := f.svc.ApproveDraft(ctx, who, "bill", "MCD-001", app.RevisionInput{}); err == nil {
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
	if fm["source"] != "ai-approved" || fm["draft"] != "MCD-001" || fm["revision"] != 1 || fm["format"] != 2 || fm["active"] != true || fm["freshness"] != "current" ||
		fm["identity"] != "simulated" || fm["content_hash"] != stored.ContentHash || fm["written_by"] != "fake / fake-echo-1 / main-context-v2" {
		t.Fatalf("active and current: %v", fm)
	}
	if by := fm["approved_by"].([]any); len(by) != 2 || by[0] != "maya (Product Manager)" || by[1] != "marcus (supervisor)" {
		t.Fatalf("approved_by: %v", by)
	}
	if !strings.HasSuffix(string(file.Data), "---\n\n"+stored.Markdown) {
		t.Fatal("the approved Markdown is exported exactly as approved")
	}

	outdate(t, f.svc)
	generate(t, f.svc, "maya")
	approveBoth(t, f.svc, "MCD-002")
	added := outdate(t, f.svc)
	generate(t, f.svc, "maya")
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
		`"id": "MCD-003"`, `"label": "waiting_for_approval"`, `"identity": "simulated"`, `"content_hash"`, `"id": "summary"`, `"format": 2`} {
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
