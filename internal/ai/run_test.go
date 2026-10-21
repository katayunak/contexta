package ai_test

import (
	"context"
	"errors"
	"fmt"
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
	_, err := runner(f).Generate(context.Background(), testRequest(), nil)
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
	if _, err := runner(f).Generate(context.Background(), testRequest(), nil); err != nil {
		t.Fatal(err)
	}
	if got := f.Completions()[0].MaxTokens; got != 4096 {
		t.Fatalf("thinking counts toward the output limit, so it is the maximum: %d", got)
	}
}

// waits records the runner's waits instead of waiting.
func waits(r *ai.Runner) *[]time.Duration {
	var got []time.Duration
	r.Sleep = func(ctx context.Context, d time.Duration) bool {
		got = append(got, d)
		return ctx.Err() == nil
	}
	return &got
}

func TestRunnerRetriesUnavailableAndShortRateLimits(t *testing.T) {
	unavailable := ai.Step{Err: ai.Fail(ai.KindUnavailable)}
	f := ai.NewFake()
	f.Answer = ai.Script(unavailable, unavailable, unavailable, ai.Step{JSON: `{"ok":true}`})
	r := runner(f)
	waited := waits(r)
	var retries []ai.Retry
	res, err := r.Generate(context.Background(), testRequest(), func(x ai.Retry) { retries = append(retries, x) })
	if err != nil || string(res.JSON) != `{"ok":true}` || len(f.Completions()) != 4 || res.Tries != 4 {
		t.Fatalf("the fourth try succeeds: %v, %d calls", err, len(f.Completions()))
	}
	if fmt.Sprint(*waited) != "[10s 30s 1m30s]" {
		t.Fatalf("waits 10 s, 30 s and 90 s: %v", *waited)
	}
	if len(retries) != 3 || retries[0].Try != 1 || retries[2].Try != 3 || retries[0].Tries != 4 || retries[1].Err.Kind != ai.KindUnavailable ||
		retries[1].Err.HTTPStatus != 503 || retries[2].Delay != 90*time.Second {
		t.Fatalf("each retry is reported before its wait: %+v", retries)
	}

	f = ai.NewFake()
	f.Answer = ai.Script(unavailable, unavailable, unavailable, unavailable, ai.Step{JSON: `{}`})
	_, err = runner(f).Generate(context.Background(), testRequest(), nil)
	if kindOf(t, err) != ai.KindUnavailable || len(f.Completions()) != 4 {
		t.Fatalf("the fourth failure is reported: %v, %d calls", err, len(f.Completions()))
	}

	for _, tc := range []struct {
		step  ai.Step
		calls int
		waits string
	}{
		{ai.Step{Err: ai.RateLimitedAfter(17 * time.Second)}, 2, "[17s]"},
		{ai.Step{Err: ai.Fail(ai.KindRateLimited)}, 2, "[30s]"},       // without Retry-After
		{ai.Step{Err: ai.RateLimitedAfter(3 * time.Minute)}, 1, "[]"}, // longer than a run waits
	} {
		f = ai.NewFake()
		f.Answer = ai.Script(tc.step, ai.Step{JSON: `{}`})
		r := runner(f)
		waited := waits(r)
		_, err := r.Generate(context.Background(), testRequest(), nil)
		if len(f.Completions()) != tc.calls || fmt.Sprint(*waited) != tc.waits || (tc.calls == 1) != (err != nil) {
			t.Fatalf("%v: %d calls, waits %v, %v", tc.step.Err, len(f.Completions()), *waited, err)
		}
	}

	f = ai.NewFake()
	f.Answer = ai.Script(unavailable, ai.Step{Err: ai.RateLimitedAfter(5 * time.Second)}, unavailable, unavailable, ai.Step{JSON: `{}`})
	if _, err := runner(f).Generate(context.Background(), testRequest(), nil); kindOf(t, err) != ai.KindUnavailable || len(f.Completions()) != 4 {
		t.Fatalf("both kinds share the three retries: %v, %d calls", err, len(f.Completions()))
	}

	for _, kind := range []ai.Kind{ai.KindQuotaExhausted, ai.KindMisconfigured, ai.KindBlocked, ai.KindTruncated, ai.KindInvalidOutput, ai.KindTimeout} {
		f = ai.NewFake()
		f.Answer = ai.Script(ai.Step{Err: ai.Fail(kind)}, ai.Step{JSON: `{}`})
		_, err = runner(f).Generate(context.Background(), testRequest(), nil)
		if kindOf(t, err) != kind || len(f.Completions()) != 1 {
			t.Fatalf("%s is not retried: %v, %d calls", kind, err, len(f.Completions()))
		}
	}

	f = ai.NewFake()
	f.CountErr = ai.Fail(ai.KindUnavailable)
	if _, err := runner(f).Generate(context.Background(), testRequest(), nil); kindOf(t, err) != ai.KindUnavailable || len(f.Completions()) != 0 {
		t.Fatalf("a size check that keeps failing stops before generating: %v", err)
	}
}

func TestRunnerTimesOutAndCancels(t *testing.T) {
	f := ai.NewFake()
	f.Answer = ai.Script(ai.Step{Wait: make(chan struct{})})
	r := runner(f)
	r.Timeout = 20 * time.Millisecond
	if _, err := r.Generate(context.Background(), testRequest(), nil); kindOf(t, err) != ai.KindTimeout || len(f.Completions()) != 1 {
		t.Fatalf("expected one try that timed out, got %v", err)
	}

	// The timeout bounds each try, not the waits between them.
	f = ai.NewFake()
	f.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindUnavailable)}, ai.Step{JSON: `{}`})
	r = runner(f)
	r.Timeout = 50 * time.Millisecond
	r.Sleep = func(ctx context.Context, d time.Duration) bool { time.Sleep(80 * time.Millisecond); return true }
	if _, err := r.Generate(context.Background(), testRequest(), nil); err != nil {
		t.Fatalf("the next try has its own time: %v", err)
	}

	f = ai.NewFake()
	f.Answer = ai.Script(ai.Step{Wait: make(chan struct{})})
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(10 * time.Millisecond); cancel() }()
	if _, err := runner(f).Generate(ctx, testRequest(), nil); kindOf(t, err) != ai.KindCanceled {
		t.Fatalf("canceling the run cancels the try: %v", err)
	}

	// Canceled while waiting for a retry.
	f = ai.NewFake()
	f.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindUnavailable)})
	r = ai.NewRunner(f, time.Second)
	r.RetryDelays = []time.Duration{time.Hour}
	ctx, cancel = context.WithCancel(context.Background())
	go func() { time.Sleep(10 * time.Millisecond); cancel() }()
	if _, err := r.Generate(ctx, testRequest(), nil); kindOf(t, err) != ai.KindCanceled || len(f.Completions()) != 1 {
		t.Fatalf("canceling stops the wait: %v", err)
	}
}

func TestRunnerReportsBugsAsInternal(t *testing.T) {
	f := ai.NewFake()
	f.Answer = func(context.Context, ai.Request) (ai.Response, error) { return ai.Response{}, errors.New("boom") }
	if _, err := runner(f).Generate(context.Background(), testRequest(), nil); kindOf(t, err) != ai.KindInternal {
		t.Fatalf("an error that is not an *ai.Error is a bug: %v", err)
	}
}
