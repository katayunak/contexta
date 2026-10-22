package app_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"contexta/internal/ai"
	"contexta/internal/app"
	"contexta/internal/domain"
)

// Runs (docs/05 section 13): generations run on the server, so the request
// that starts one ends at once.

// lastEvent returns the newest event of a kind (Activity lists newest
// first).
func lastEvent(t *testing.T, svc *app.Service, kind domain.ActivityKind) app.ActivityView {
	t.Helper()
	events := countEvents(t, svc, kind)
	if len(events) == 0 {
		t.Fatalf("no %s event", kind)
	}
	return events[0]
}

func TestRunOutlivesTheRequestThatStartedIt(t *testing.T) {
	f := aiBill(t)
	release := make(chan struct{})
	f.fake.Answer = ai.Script(ai.Step{Wait: release})

	request, closePage := context.WithCancel(ctx)
	run, err := f.svc.GenerateMainContext(request, "maya", "bill")
	if err != nil {
		t.Fatal(err)
	}
	closePage()
	if run.State != domain.RunRunning || run.What != "Generating the main context" || run.By.ID != "maya" || run.Provider != "fake" ||
		!run.CanCancel || run.Try != 1 || run.MaxTries != 4 || run.Result != nil {
		t.Fatalf("the request answers with the running run: %+v", run)
	}
	waitForCompletions(t, f.fake, 1)
	if got, err := f.svc.Run(ctx, "daniel", "bill"); err != nil || got == nil || got.ID != run.ID || got.State != domain.RunRunning || got.CanCancel {
		t.Fatalf("members see the run; only its starter and the leads cancel it: %+v, %v", got, err)
	}
	if _, err := f.svc.Run(ctx, "noah", "bill"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("non-members don't: %v", err)
	}
	mc := mainContextFor(t, f.svc, "marcus")
	if mc.Run == nil || mc.Run.ID != run.ID || !mc.Generate.Running || mc.Generate.Allowed ||
		mc.Generate.Reason != "Generating the main context is running for Bill, started by Maya Chen." {
		t.Fatalf("the main context shows the run and why Generate waits: %+v %+v", mc.Run, mc.Generate)
	}
	_, err = f.svc.GenerateMainContext(ctx, "marcus", "bill")
	requireErr(t, err, domain.ErrConflict)
	if !strings.Contains(err.Error(), "started by Maya Chen; wait for it to finish or cancel it") {
		t.Fatalf("the 409 says what is running: %v", err)
	}

	close(release)
	d, err := f.svc.Await(ctx, "maya", "bill", run.ID)
	if err != nil || d.ID != "MCD-001" {
		t.Fatalf("closing the page changed nothing: %v", err)
	}
	got, _ := f.svc.Run(ctx, "maya", "bill")
	if got.State != domain.RunDone || got.Result == nil || got.Result.Draft != "MCD-001" || got.Result.Revision != 1 || got.EndedAt == nil || got.CanCancel {
		t.Fatalf("the run is done and names its draft: %+v", got)
	}
	if mc := mainContextFor(t, f.svc, "maya"); mc.Run != nil || mc.OpenDraft == nil || mc.OpenDraft.Draft != "MCD-001" || mc.Generate.Running {
		t.Fatalf("a done run shows as its draft: %+v", mc.Run)
	}
	if stored, err := f.st.AIRun(ctx, "bill"); err != nil || stored == nil || stored.ID != run.ID || stored.State != domain.RunDone {
		t.Fatalf("ai-run.json holds the latest run: %+v, %v", stored, err)
	}
}

func TestRunRetriesAndRecordsEachTry(t *testing.T) {
	f := aiBill(t)
	f.fake.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindUnavailable)}, ai.Step{Err: ai.RateLimitedAfter(20 * time.Second)})
	d, err := awaitRun(f.svc, "maya")(f.svc.GenerateMainContext(ctx, "maya", "bill"))
	if err != nil || d.ID != "MCD-001" {
		t.Fatalf("the third try succeeds: %v", err)
	}
	run, _ := f.svc.Run(ctx, "maya", "bill")
	if run.State != domain.RunDone || run.Try != 3 || len(run.Retries) != 2 || run.NextTryAt != nil ||
		run.Retries[0].Kind != ai.KindUnavailable || run.Retries[0].HTTPStatus != 503 || run.Retries[1].Kind != ai.KindRateLimited {
		t.Fatalf("the run records the tries it retried: %+v", run)
	}
	if n := len(f.fake.Completions()); n != 3 {
		t.Fatalf("three requests: %d", n)
	}
	if ids := draftIDs(t, f.st, domain.DraftMainContext); len(ids) != 1 {
		t.Fatalf("one draft: %v", ids)
	}
	if failed := countEvents(t, f.svc, domain.ActivityGenerationFailed); len(failed) != 0 {
		t.Fatalf("a retried try is not a failure: %+v", failed)
	}
	logs := f.log.String()
	for _, want := range []string{"ai generation try failed", "kind=unavailable", "http_status=503", "retry_in=10s", "retry_in=20s", "tries=3"} {
		if !strings.Contains(logs, want) {
			t.Errorf("the log records %q", want)
		}
	}
}

func TestCancelingARun(t *testing.T) {
	f := aiBill(t)
	f.fake.Answer = ai.Script(ai.Step{Wait: make(chan struct{})})
	run, err := f.svc.GenerateMainContext(ctx, "maya", "bill")
	if err != nil {
		t.Fatal(err)
	}
	waitForCompletions(t, f.fake, 1)

	_, err = f.svc.CancelRun(ctx, "daniel", "bill", app.CancelRunInput{ID: run.ID})
	requireErr(t, err, domain.ErrForbidden)
	var verr *domain.ValidationError
	if _, err = f.svc.CancelRun(ctx, "marcus", "bill", app.CancelRunInput{}); !errors.As(err, &verr) {
		t.Fatalf("the run to cancel is named: %v", err)
	}
	_, err = f.svc.CancelRun(ctx, "marcus", "bill", app.CancelRunInput{ID: "RUN-0"})
	requireErr(t, err, domain.ErrConflict)

	got, err := f.svc.CancelRun(ctx, "marcus", "bill", app.CancelRunInput{ID: run.ID})
	if err != nil || got.State != domain.RunCanceled || got.EndedBy == nil || got.EndedBy.ID != "marcus" || got.CanCancel || got.Error != nil {
		t.Fatalf("a lead cancels the run: %+v, %v", got, err)
	}
	_, err = f.svc.Await(ctx, "maya", "bill", run.ID)
	requireKind(t, err, ai.KindCanceled)
	if ids := draftIDs(t, f.st, domain.DraftMainContext); len(ids) != 0 {
		t.Fatalf("nothing is saved: %v", ids)
	}
	if e := lastEvent(t, f.svc, domain.ActivityGenerationFailed); e.Actor.ID != "marcus" || e.Summary != "Generating the main context was canceled. Nothing was saved." {
		t.Fatalf("the event names who canceled: %+v", e)
	}
	if mc := mainContextFor(t, f.svc, "maya"); mc.Run == nil || mc.Run.State != domain.RunCanceled || !mc.Generate.Allowed {
		t.Fatalf("the canceled run is shown, and Generate is offered again: %+v %+v", mc.Run, mc.Generate)
	}
	_, err = f.svc.CancelRun(ctx, "marcus", "bill", app.CancelRunInput{ID: run.ID})
	requireErr(t, err, domain.ErrConflict)

	f.fake.Answer = nil
	if d := generate(t, f.svc, "maya"); d.ID != "MCD-001" {
		t.Fatal(d.ID)
	}
}

func TestApprovalWaitsForARunRevisingTheDraft(t *testing.T) {
	f := aiBill(t)
	generate(t, f.svc, "maya")
	release := make(chan struct{})
	f.fake.Answer = ai.Script(ai.Step{Wait: release})
	res, err := f.svc.FixDraft(ctx, "marcus", "bill", "MCD-001", app.FixInput{Revision: 1,
		Entries: []app.FixEntryInput{{Ref: "backend.1", Action: domain.EntryFix, Note: "Shorter."}}})
	if err != nil || res.Run == nil || res.Draft != nil || res.Run.Action != domain.RunFix || res.Run.Draft != "MCD-001" || res.Run.Revision != 1 ||
		res.Run.What != "Fixing MCD-001" {
		t.Fatalf("a fix with AI answers with its run: %+v, %v", res, err)
	}
	waitForCompletions(t, f.fake, 2)

	_, err = f.svc.ApproveDraft(ctx, "maya", "bill", "MCD-001", app.RevisionInput{})
	requireErr(t, err, domain.ErrConflict)
	if !strings.Contains(err.Error(), "MCD-001 is being fixed; approve its next revision") {
		t.Fatalf("the 409 says why: %v", err)
	}
	d, _ := f.svc.Draft(ctx, "maya", "bill", "MCD-001")
	if d.Permissions.CanApprove || !strings.Contains(d.Permissions.Reason, "being fixed") || d.Run == nil || d.Run.ID != res.Run.ID {
		t.Fatalf("the draft page shows the run, and Approve waits: %+v %+v", d.Permissions, d.Run)
	}
	_, err = f.svc.FixDraft(ctx, "maya", "bill", "MCD-001", app.FixInput{Revision: 1, Entries: []app.FixEntryInput{{Ref: "backend.1", Action: domain.EntryRemove}}})
	requireErr(t, err, domain.ErrConflict)

	close(release)
	next, err := f.svc.Await(ctx, "marcus", "bill", res.Run.ID)
	if err != nil || next.Revision != 2 || next.Run != nil {
		t.Fatalf("the fix is revision 2: %v", err)
	}
	approve(t, f.svc, "maya", "MCD-001")
}

func TestStoppingTheServerInterruptsRuns(t *testing.T) {
	f := aiBill(t)
	f.fake.Answer = ai.Script(ai.Step{Wait: make(chan struct{})})
	run, err := f.svc.GenerateMainContext(ctx, "maya", "bill")
	if err != nil {
		t.Fatal(err)
	}
	waitForCompletions(t, f.fake, 1)
	if err := f.svc.Close(ctx); err != nil {
		t.Fatal(err)
	}
	_, err = f.svc.Await(ctx, "maya", "bill", run.ID)
	requireKind(t, err, ai.KindCanceled)
	if got, _ := f.svc.Run(ctx, "maya", "bill"); got.State != domain.RunInterrupted || got.EndedBy != nil {
		t.Fatalf("the run is interrupted: %+v", got)
	}
	if e := lastEvent(t, f.svc, domain.ActivityGenerationFailed); e.Actor.ID != app.SystemActor ||
		e.Summary != "Generating the main context was interrupted: the server stopped. Nothing was saved." {
		t.Fatalf("the event says the server stopped: %+v", e)
	}
	_, err = f.svc.GenerateMainContext(ctx, "maya", "bill")
	requireErr(t, err, domain.ErrConflict)

	// A crash leaves a run stored as running. The next start marks it
	// interrupted and starts nothing.
	crashed := domain.AIRun{ID: "RUN-crashed", ProductID: "bill", Document: domain.DraftMainContext, Action: domain.RunUpdate, Draft: "MCD-009",
		Revision: 1, Provider: "fake", By: "maya", StartedAt: time.Date(2026, 10, 21, 10, 0, 0, 0, time.UTC), State: domain.RunRunning}
	if err := f.st.SaveAIRun(ctx, crashed); err != nil {
		t.Fatal(err)
	}
	fake := ai.NewFake()
	restarted := app.NewService(f.st, app.WithAI(fake, time.Second))
	t.Cleanup(func() { _ = restarted.Close(ctx) })
	if err := restarted.Check(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := restarted.Run(ctx, "maya", "bill")
	if err != nil || got.ID != "RUN-crashed" || got.State != domain.RunInterrupted || got.What != "Updating MCD-009" || got.EndedAt == nil {
		t.Fatalf("the stored run is interrupted: %+v, %v", got, err)
	}
	if len(fake.Completions()) != 0 {
		t.Fatal("nothing starts again on its own")
	}
	if e := lastEvent(t, restarted, domain.ActivityGenerationFailed); e.Summary != "Updating MCD-009 was interrupted: the server stopped. Nothing was saved." {
		t.Fatalf("the interruption is recorded: %+v", e)
	}
}

func TestRoleRunsNameTheRoleOnlyToThoseShownIt(t *testing.T) {
	f := aiBill(t)
	activate(t, f.svc)
	release := make(chan struct{})
	f.fake.Answer = ai.Script(ai.Step{Wait: release})
	run, err := f.svc.GenerateRoleInstructions(ctx, "daniel", "bill", "backend-developer")
	if err != nil || run.Document != domain.DraftRoleInstructions || run.Role != "backend-developer" || run.What != "Generating the Backend Developer instructions" {
		t.Fatalf("the role's run: %+v, %v", run, err)
	}
	waitForCompletions(t, f.fake, 2)
	if got, _ := f.svc.Run(ctx, "maya", "bill"); got.Role != "" || got.What != "Generating role instructions" || got.CanCancel != true {
		t.Fatalf("the PM isn't shown tech-team roles, but may cancel the run: %+v", got)
	}
	if got, _ := f.svc.Run(ctx, "marcus", "bill"); got.Role != "backend-developer" {
		t.Fatalf("the EM is shown the role: %+v", got)
	}
	if v := instructionsView(t, f.svc, "daniel"); v.Run == nil || v.Run.ID != run.ID || !v.Running {
		t.Fatalf("the role's member sees its run: %+v", v.Run)
	}
	if v := instructionsView(t, f.svc, "maya"); v.Run != nil || !v.Running {
		t.Fatalf("others see only that a run is running: %+v", v.Run)
	}
	close(release)
	if d, err := f.svc.Await(ctx, "daniel", "bill", run.ID); err != nil || d.ID != "RID-001" {
		t.Fatalf("the instructions are saved: %v", err)
	}
}
