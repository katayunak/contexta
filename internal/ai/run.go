package ai

import (
	"context"
	"errors"
	"time"
)

const (
	// DefaultTimeout bounds one try: the model's limits, the token count and
	// the answer.
	DefaultTimeout = 300 * time.Second
	// MaxRateLimitWait is the longest Retry-After a run waits for; a longer
	// one fails the run as rate_limited.
	MaxRateLimitWait = 120 * time.Second
	// DefaultRateLimitWait is the wait after a rate limit without
	// Retry-After.
	DefaultRateLimitWait = 30 * time.Second
)

// DefaultRetryDelays are the waits before the retries of a call that failed
// as unavailable: up to three more tries, after 10 s, 30 s and 90 s.
var DefaultRetryDelays = []time.Duration{10 * time.Second, 30 * time.Second, 90 * time.Second}

// Runner runs one generation: it reads the model's limits, counts the
// tokens of the complete request and refuses it when it is too large
// (nothing is ever truncated), then asks for the answer with the output
// limit as the maximum. A call that fails as unavailable or rate_limited is
// tried again after a wait, up to len(RetryDelays) times per generation; no
// other failure is retried. Timeout bounds each try.
type Runner struct {
	Provider    Provider
	Timeout     time.Duration
	RetryDelays []time.Duration
	// Sleep waits d and reports whether ctx is still live. Tests replace it
	// to skip the waits; nil waits for real.
	Sleep func(ctx context.Context, d time.Duration) bool
}

// NewRunner returns a runner with the default retry delays.
func NewRunner(p Provider, timeout time.Duration) *Runner {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &Runner{Provider: p, Timeout: timeout, RetryDelays: append([]time.Duration(nil), DefaultRetryDelays...)}
}

// Tries is the most tries a generation makes.
func (r *Runner) Tries() int { return len(r.RetryDelays) + 1 }

// Result is a successful generation.
type Result struct {
	Response
	Info        Info
	InputTokens int // the counted size of the request
	InputLimit  int
	Duration    time.Duration
	Tries       int
}

// Retry is a failed try that is tried again after Delay.
type Retry struct {
	Try   int    // the try that failed, from 1
	Tries int    // the most tries the generation makes
	Err   *Error // unavailable or rate_limited, with the provider's status for the log
	Delay time.Duration
}

// Generate runs the request. Every error is an *Error. onRetry, if set, is
// called before each wait for a retry.
func (r *Runner) Generate(parent context.Context, req Request, onRetry func(Retry)) (Result, error) {
	start := time.Now()
	t := &tries{r: r, parent: parent, onRetry: onRetry}
	t.begin()
	defer func() { t.cancel() }() // the current try's, which retries replace
	res := Result{Info: r.Provider.Info()}
	fail := func(err error) (Result, error) {
		res.Duration, res.Tries = time.Since(start), t.try
		return res, t.normalize(err)
	}

	limits, err := retrying(t, func(ctx context.Context) (Limits, error) { return r.Provider.Limits(ctx) })
	if err != nil {
		return fail(err)
	}
	if limits.InputTokens <= 0 || limits.OutputTokens <= 0 {
		return fail(Internal("the provider reported no token limits for the model"))
	}
	req.MaxTokens = limits.OutputTokens
	res.InputLimit = limits.InputTokens

	tokens, err := retrying(t, func(ctx context.Context) (int, error) { return r.Provider.CountTokens(ctx, req) })
	if err != nil {
		return fail(err)
	}
	res.InputTokens = tokens
	if tokens > limits.InputTokens {
		return fail(inputTooLarge(tokens, limits.InputTokens))
	}

	resp, err := retrying(t, func(ctx context.Context) (Response, error) { return r.Provider.Complete(ctx, req) })
	if err != nil {
		return fail(err)
	}
	res.Response = resp
	res.Duration, res.Tries = time.Since(start), t.try
	return res, nil
}

// tries is one generation's tries: the current try's context, bounded by
// the runner's timeout, and how many tries were made.
type tries struct {
	r       *Runner
	parent  context.Context
	onRetry func(Retry)
	ctx     context.Context
	cancel  context.CancelFunc
	try     int // the current try, from 1
}

func (t *tries) begin() {
	t.try++
	t.ctx, t.cancel = context.WithTimeout(t.parent, t.r.Timeout)
}

// retry decides whether a failed call is tried again. If so, it waits and
// starts the next try. A call that ended with its try (timeout or
// cancellation) is never retried.
func (t *tries) retry(err error) bool {
	var e *Error
	if t.ctx.Err() != nil || t.try >= t.r.Tries() || !errors.As(err, &e) {
		return false
	}
	var delay time.Duration
	switch e.Kind {
	case KindUnavailable:
		delay = t.r.RetryDelays[t.try-1]
	case KindRateLimited:
		delay = e.RetryAfter
		if delay == 0 {
			delay = DefaultRateLimitWait
		}
		if delay > MaxRateLimitWait {
			return false
		}
	default:
		return false
	}
	if t.onRetry != nil {
		t.onRetry(Retry{Try: t.try, Tries: t.r.Tries(), Err: e, Delay: delay})
	}
	t.cancel()
	if !t.r.sleep(t.parent, delay) {
		return false // canceled while waiting: normalize reports it
	}
	t.begin()
	return true
}

// retrying calls f with the current try's context, again after each retry.
func retrying[T any](t *tries, f func(ctx context.Context) (T, error)) (T, error) {
	for {
		v, err := f(t.ctx)
		if err == nil || !t.retry(err) {
			return v, err
		}
	}
}

// normalize turns every failure into an *Error: an ended context becomes a
// timeout (the try's deadline) or a cancellation (the run was canceled or
// the server stopped), and an error that is not an *Error is a bug.
func (t *tries) normalize(err error) error {
	switch {
	case t.parent.Err() != nil:
		return Canceled()
	case errors.Is(t.ctx.Err(), context.DeadlineExceeded):
		return timedOut(t.r.Timeout)
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return Internal(err.Error())
}

func (r *Runner) sleep(ctx context.Context, d time.Duration) bool {
	if r.Sleep != nil {
		return r.Sleep(ctx, d)
	}
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
