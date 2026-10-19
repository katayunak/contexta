package ai

import (
	"context"
	"errors"
	"time"
)

const (
	// DefaultTimeout bounds one generation, including the size check.
	DefaultTimeout = 120 * time.Second
	// DefaultRetryDelay is the wait before the one automatic retry of a
	// provider call that failed as unavailable.
	DefaultRetryDelay = 2 * time.Second
)

// Runner runs one generation: it reads the model's limits, counts the
// tokens of the complete request and refuses it when it is too large
// (nothing is ever truncated), then asks for the answer with the output
// limit as the maximum. A provider call that fails as unavailable is retried
// once after RetryDelay; no other failure is retried.
type Runner struct {
	Provider   Provider
	Timeout    time.Duration
	RetryDelay time.Duration
}

// NewRunner returns a runner with the default retry delay.
func NewRunner(p Provider, timeout time.Duration) *Runner {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &Runner{Provider: p, Timeout: timeout, RetryDelay: DefaultRetryDelay}
}

// Result is a successful generation.
type Result struct {
	Response
	Info        Info
	InputTokens int // the counted size of the request
	InputLimit  int
	Duration    time.Duration
}

// Generate runs the request. Every error is an *Error.
func (r *Runner) Generate(parent context.Context, req Request) (Result, error) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(parent, r.Timeout)
	defer cancel()
	res := Result{Info: r.Provider.Info()}
	fail := func(err error) (Result, error) {
		res.Duration = time.Since(start)
		return res, r.normalize(parent, ctx, err)
	}

	limits, err := retryOnce(ctx, r.RetryDelay, func() (Limits, error) { return r.Provider.Limits(ctx) })
	if err != nil {
		return fail(err)
	}
	if limits.InputTokens <= 0 || limits.OutputTokens <= 0 {
		return fail(Internal("the provider reported no token limits for the model"))
	}
	req.MaxTokens = limits.OutputTokens
	res.InputLimit = limits.InputTokens

	tokens, err := retryOnce(ctx, r.RetryDelay, func() (int, error) { return r.Provider.CountTokens(ctx, req) })
	if err != nil {
		return fail(err)
	}
	res.InputTokens = tokens
	if tokens > limits.InputTokens {
		return fail(inputTooLarge(tokens, limits.InputTokens))
	}

	resp, err := retryOnce(ctx, r.RetryDelay, func() (Response, error) { return r.Provider.Complete(ctx, req) })
	if err != nil {
		return fail(err)
	}
	res.Response = resp
	res.Duration = time.Since(start)
	return res, nil
}

// normalize turns every failure into an *Error: an ended context becomes a
// timeout (our deadline) or a cancellation (the caller went away), and an
// error that is not an *Error is a bug.
func (r *Runner) normalize(parent, ctx context.Context, err error) error {
	switch {
	case parent.Err() != nil:
		return canceled()
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return timedOut(r.Timeout)
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return Internal(err.Error())
}

// retryOnce calls f, and once more after delay when it failed as
// unavailable and the context is still live.
func retryOnce[T any](ctx context.Context, delay time.Duration, f func() (T, error)) (T, error) {
	v, err := f()
	if KindOf(err) != KindUnavailable || ctx.Err() != nil {
		return v, err
	}
	if delay > 0 {
		t := time.NewTimer(delay)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return v, err
		case <-t.C:
		}
	}
	return f()
}
