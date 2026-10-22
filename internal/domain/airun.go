package domain

import (
	"fmt"
	"strings"
	"time"
)

// An AI run is one generation a person asked for: Generate (the main
// context or one role's instructions), Fix with AI, or Update. It runs on
// the server, so the request that asked for it ends at once; the run
// records its progress and outcome. One run per product at a time, and the
// product keeps only its running or latest run. Nothing is saved unless the
// run is done, and a run never starts again on its own. See
// docs/05-one-draft-teams-role-scope.md, section 13.

// RunAction is what a run does.
type RunAction string

const (
	RunGenerate RunAction = "generate"
	RunFix      RunAction = "fix"
	RunUpdate   RunAction = "update"
)

// RunState is where a run is.
type RunState string

const (
	RunRunning     RunState = "running"
	RunDone        RunState = "done"        // a draft or a revision was saved
	RunFailed      RunState = "failed"      // the provider, the answer checks or a change meanwhile
	RunCanceled    RunState = "canceled"    // by a person
	RunInterrupted RunState = "interrupted" // the server stopped
)

// RunIDPrefix starts every run ID.
const RunIDPrefix = "RUN-"

// AIRun is a product's running or latest run.
type AIRun struct {
	ID        string
	ProductID string
	Document  DraftKind
	Action    RunAction
	Draft     string // the draft fixed or updated
	Role      string // role instructions: the role
	Revision  int    // the revision fixed or updated
	Provider  string
	Model     string
	By        string
	StartedAt time.Time
	State     RunState
	Tries     []RunTry   // the failed tries that were tried again
	NextTryAt *time.Time // while the run waits to try again
	EndedAt   *time.Time
	EndedBy   string // who canceled it
	Result    *RunResult
	Error     *RunError
}

// RunTry is a try that failed and was tried again.
type RunTry struct {
	At         time.Time
	Kind       string // unavailable or rate_limited
	HTTPStatus int    // the provider's, when it answered
}

// RunResult is what a done run saved.
type RunResult struct {
	Draft    string
	Revision int
}

// RunError is why a run failed, as clients are told: the error code and
// message an HTTP error would carry. Never a provider's message.
type RunError struct {
	Code              string
	Message           string
	Checks            []string
	RetryAfterSeconds int
}

func (r AIRun) Running() bool { return r.State == RunRunning }

// End records how a running run ended, at.
func (r AIRun) End(state RunState, at time.Time) AIRun {
	r.State, r.EndedAt, r.NextTryAt = state, &at, nil
	return r
}

// Validate checks a stored run.
func (r AIRun) Validate() error {
	var problems []string
	if !strings.HasPrefix(r.ID, RunIDPrefix) || len(r.ID) == len(RunIDPrefix) {
		problems = append(problems, "id must start with "+RunIDPrefix)
	}
	if !r.Document.Valid() {
		problems = append(problems, "document must be main_context or role_instructions")
	}
	switch r.Action {
	case RunGenerate:
	case RunFix, RunUpdate:
		if r.Draft == "" {
			problems = append(problems, "a fix or an update names its draft")
		}
	default:
		problems = append(problems, "action must be generate, fix or update")
	}
	if r.Document == DraftRoleInstructions && r.Role == "" {
		problems = append(problems, "role instructions name their role")
	}
	if r.By == "" || r.StartedAt.IsZero() {
		problems = append(problems, "by and startedAt are required")
	}
	switch r.State {
	case RunRunning:
	case RunDone:
		if r.Result == nil {
			problems = append(problems, "a done run names what it saved")
		}
	case RunFailed:
		if r.Error == nil {
			problems = append(problems, "a failed run says why")
		}
	case RunCanceled, RunInterrupted:
	default:
		problems = append(problems, "state must be running, done, failed, canceled or interrupted")
	}
	if r.State != RunRunning && r.EndedAt == nil {
		problems = append(problems, "an ended run has endedAt")
	}
	if len(problems) > 0 {
		return fmt.Errorf("run %s: %s", r.ID, strings.Join(problems, "; "))
	}
	return nil
}
