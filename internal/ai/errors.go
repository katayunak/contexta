package ai

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Kind classifies a generation failure. Every failure is an *Error with a
// kind; the HTTP API maps kinds to status codes.
type Kind string

const (
	KindDisabled       Kind = "disabled"        // CONTEXTA_AI_PROVIDER=off
	KindMisconfigured  Kind = "misconfigured"   // key refused, model not found, region or project not allowed
	KindUnavailable    Kind = "unavailable"     // network error or provider 5xx, after the retries
	KindRateLimited    Kind = "rate_limited"    // per-minute quota
	KindQuotaExhausted Kind = "quota_exhausted" // daily or project quota
	KindInputTooLarge  Kind = "input_too_large" // the request is above the model's input limit
	KindTimeout        Kind = "timeout"         // no answer within CONTEXTA_AI_TIMEOUT
	KindBlocked        Kind = "blocked"         // the provider's safety filters blocked the prompt or answer
	KindTruncated      Kind = "truncated"       // the answer hit the output limit
	KindInvalidOutput  Kind = "invalid_output"  // bad JSON, schema mismatch or failed answer checks
	KindInternal       Kind = "internal"        // a Contexta bug
	KindCanceled       Kind = "canceled"        // a person canceled the run or the server stopped
)

// Code is the error code clients get for a failure kind, in an HTTP error
// and in a run's outcome.
func (k Kind) Code() string {
	switch k {
	case KindTruncated:
		return "ai_output_truncated"
	case KindInvalidOutput:
		return "ai_output_invalid"
	case KindInternal:
		return "internal"
	}
	return "ai_" + string(k)
}

// Error is a generation failure. Message and Checks are safe to show to
// clients: they never contain the key, request headers, URLs, provider
// response bodies or configuration values, and checks name only section and
// item IDs. The remaining fields are for the server log.
type Error struct {
	Kind       Kind
	Message    string
	RetryAfter time.Duration // rate_limited: the provider's suggested delay, if any
	Checks     []string      // invalid_output: the checks that failed

	HTTPStatus int    // the provider's HTTP status, if it answered
	Status     string // the provider's status text, e.g. RESOURCE_EXHAUSTED
	Detail     string // a sanitized cause, e.g. "dial tcp: i/o timeout"
	Tokens     int    // input_too_large: the request's token count
	InputLimit int    // input_too_large: the model's input limit
}

func (e *Error) Error() string { return "ai " + string(e.Kind) + ": " + e.Message }

// KindOf returns the kind of an AI error, or "" when err is not one.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return ""
}

func newError(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// Disabled is the error for generation while AI is off.
func Disabled() *Error {
	return newError(KindDisabled, "AI generation is off. An administrator can turn it on with CONTEXTA_AI_PROVIDER (see the README).")
}

// InvalidOutput is the error for an answer that failed Contexta's checks.
func InvalidOutput(checks []string) *Error {
	e := newError(KindInvalidOutput, "The AI answer failed Contexta's checks, so nothing was saved. Generating again may help.")
	e.Checks = checks
	return e
}

// Internal is the error for a Contexta bug during generation.
func Internal(detail string) *Error {
	e := newError(KindInternal, "Something went wrong in Contexta while generating. Check the server log for details.")
	e.Detail = detail
	return e
}

func misconfigured(status int, statusText string) *Error {
	e := newError(KindMisconfigured, "The AI provider refused Contexta's configuration (key, model, region or project). "+
		"An administrator needs to fix it and restart Contexta.")
	e.HTTPStatus, e.Status = status, statusText
	return e
}

func unavailable(status int, statusText, detail string) *Error {
	e := newError(KindUnavailable, "The AI provider is unavailable right now. Try again later.")
	e.HTTPStatus, e.Status, e.Detail = status, statusText, detail
	return e
}

func rateLimited(retryAfter time.Duration, status int, statusText string) *Error {
	msg := "The AI provider's per-minute limit was reached. Try again in a minute."
	if retryAfter > 0 {
		msg = fmt.Sprintf("The AI provider's per-minute limit was reached. Try again in %d seconds.", int((retryAfter+time.Second-1)/time.Second))
	}
	e := newError(KindRateLimited, "%s", msg)
	e.RetryAfter, e.HTTPStatus, e.Status = retryAfter, status, statusText
	return e
}

func quotaExhausted(status int, statusText string) *Error {
	e := newError(KindQuotaExhausted, "The AI provider's quota is used up. Try again after it resets, or ask an administrator to change the plan.")
	e.HTTPStatus, e.Status = status, statusText
	return e
}

func inputTooLarge(tokens, limit int) *Error {
	e := newError(KindInputTooLarge, "The approved context is too large for the model: %d tokens, the model accepts %d. "+
		"Nothing was sent for generation and nothing was cut.", tokens, limit)
	e.Tokens, e.InputLimit = tokens, limit
	return e
}

func timedOut(after time.Duration) *Error {
	return newError(KindTimeout, "The AI provider did not answer within %s. Try again.", after)
}

func blocked(reason string) *Error {
	e := newError(KindBlocked, "The AI provider's safety filters blocked the request or the answer. Trying again will likely give the same result.")
	e.Status = reason
	return e
}

func truncated() *Error {
	return newError(KindTruncated, "The answer was cut off at the model's output limit, so nothing was saved. Try again.")
}

// Canceled is the error for a run a person canceled, or the server stopped.
func Canceled() *Error {
	return newError(KindCanceled, "Generation was canceled, or the server stopped. Nothing was saved.")
}

// fromContext turns a context error into a timeout or cancellation.
func fromContext(ctx context.Context, timeout time.Duration) *Error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return timedOut(timeout)
	}
	return Canceled()
}
