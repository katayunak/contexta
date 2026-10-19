package ai_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"contexta/internal/ai"
)

func kindOf(t *testing.T, err error) ai.Kind {
	t.Helper()
	var e *ai.Error
	if !errors.As(err, &e) {
		t.Fatalf("expected an *ai.Error, got %v", err)
	}
	return e.Kind
}

func TestRunnerRefusesTooLargeInputWithoutGenerating(t *testing.T) {
	f := ai.NewFake()
	f.InputLimit = 100
	f.Tokens = func(ai.Request) int { return 101 }
	_, err := runner(f).Generate(context.Background(), testRequest())
	var e *ai.Error
	if !errors.As(err, &e) || e.Kind != ai.KindInputTooLarge || e.Tokens != 101 || e.InputLimit != 100 {
		t.Fatalf("expected input_too_large with the counts, got %v", err)
	}
	if len(f.Completions()) != 0 {
		t.Fatal("nothing is sent to generate when the input is too large")
	}
}

func TestRunnerSetsTheOutputLimitAsMaximum(t *testing.T) {
	f := ai.NewFake()
	f.OutputLimit = 4096
	f.Answer = ai.Script(ai.Step{JSON: `{}`})
	if _, err := runner(f).Generate(context.Background(), testRequest()); err != nil {
		t.Fatal(err)
	}
	if got := f.Completions()[0].MaxTokens; got != 4096 {
		t.Fatalf("thinking counts toward the output limit, so it is the maximum: %d", got)
	}
}

func TestRunnerRetriesOnlyUnavailableAndOnlyOnce(t *testing.T) {
	f := ai.NewFake()
	f.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindUnavailable)}, ai.Step{JSON: `{"ok":true}`})
	res, err := runner(f).Generate(context.Background(), testRequest())
	if err != nil || string(res.JSON) != `{"ok":true}` || len(f.Completions()) != 2 {
		t.Fatalf("one automatic retry succeeds: %v, %d calls", err, len(f.Completions()))
	}

	f = ai.NewFake()
	f.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindUnavailable)}, ai.Step{Err: ai.Fail(ai.KindUnavailable)}, ai.Step{JSON: `{}`})
	_, err = runner(f).Generate(context.Background(), testRequest())
	if kindOf(t, err) != ai.KindUnavailable || len(f.Completions()) != 2 {
		t.Fatalf("a second failure is reported: %v, %d calls", err, len(f.Completions()))
	}

	for _, kind := range []ai.Kind{ai.KindRateLimited, ai.KindQuotaExhausted, ai.KindMisconfigured, ai.KindBlocked, ai.KindTruncated, ai.KindInvalidOutput} {
		f = ai.NewFake()
		f.Answer = ai.Script(ai.Step{Err: ai.Fail(kind)}, ai.Step{JSON: `{}`})
		_, err = runner(f).Generate(context.Background(), testRequest())
		if kindOf(t, err) != kind || len(f.Completions()) != 1 {
			t.Fatalf("%s is not retried: %v, %d calls", kind, err, len(f.Completions()))
		}
	}

	f = ai.NewFake()
	f.CountErr = ai.Fail(ai.KindUnavailable)
	if _, err := runner(f).Generate(context.Background(), testRequest()); kindOf(t, err) != ai.KindUnavailable || len(f.Completions()) != 0 {
		t.Fatalf("a failed size check stops before generating: %v", err)
	}
}

func TestRunnerTimesOutAndCancels(t *testing.T) {
	f := ai.NewFake()
	f.Answer = ai.Script(ai.Step{Wait: make(chan struct{})})
	r := runner(f)
	r.Timeout = 20 * time.Millisecond
	if _, err := r.Generate(context.Background(), testRequest()); kindOf(t, err) != ai.KindTimeout {
		t.Fatalf("expected a timeout, got %v", err)
	}

	f = ai.NewFake()
	f.Answer = ai.Script(ai.Step{Wait: make(chan struct{})})
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(10 * time.Millisecond); cancel() }()
	if _, err := runner(f).Generate(ctx, testRequest()); kindOf(t, err) != ai.KindCanceled {
		t.Fatalf("closing the page cancels: %v", err)
	}
}

func TestRunnerReportsBugsAsInternal(t *testing.T) {
	f := ai.NewFake()
	f.Answer = func(context.Context, ai.Request) (ai.Response, error) { return ai.Response{}, errors.New("boom") }
	if _, err := runner(f).Generate(context.Background(), testRequest()); kindOf(t, err) != ai.KindInternal {
		t.Fatalf("an error that is not an *ai.Error is a bug: %v", err)
	}
}
