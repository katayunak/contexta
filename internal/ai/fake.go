package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"contexta/internal/domain"
)

// Fake is a provider without a model, for tests and for trying the
// approval workflow locally (CONTEXTA_AI_PROVIDER=fake). By default it
// answers by repeating each item's summary, citing it, and says so (see
// Echo). Tests replace Answer to block, fail with any kind or return a fixed
// answer.
type Fake struct {
	Model        string
	InputLimit   int
	OutputLimit  int
	ModelVersion string
	// Tokens counts a request; by default about four characters per token.
	Tokens func(Request) int
	// Answer replaces the default answer.
	Answer func(ctx context.Context, req Request) (Response, error)
	// LimitsErr and CountErr make the size check fail.
	LimitsErr, CountErr error

	mu          sync.Mutex
	completions []Request
}

// NewFake returns a fake with generous limits.
func NewFake() *Fake {
	return &Fake{Model: "fake-echo", InputLimit: 1_000_000, OutputLimit: 65_536, ModelVersion: "fake-echo-1"}
}

func (f *Fake) Info() Info { return Info{Provider: "fake", Model: f.Model} }

func (f *Fake) Limits(ctx context.Context) (Limits, error) {
	if f.LimitsErr != nil {
		return Limits{}, f.LimitsErr
	}
	return Limits{InputTokens: f.InputLimit, OutputTokens: f.OutputLimit}, nil
}

func (f *Fake) CountTokens(ctx context.Context, req Request) (int, error) {
	if f.CountErr != nil {
		return 0, f.CountErr
	}
	if f.Tokens != nil {
		return f.Tokens(req), nil
	}
	return (len(req.System) + len(req.Prompt) + len(req.Schema)) / 4, nil
}

func (f *Fake) Complete(ctx context.Context, req Request) (Response, error) {
	f.mu.Lock()
	f.completions = append(f.completions, req)
	f.mu.Unlock()
	if f.Answer != nil {
		return f.Answer(ctx, req)
	}
	data, err := Echo(req)
	if err != nil {
		return Response{}, err
	}
	return Response{JSON: data, ModelVersion: f.ModelVersion, Usage: Usage{InputTokens: len(req.Prompt) / 4, OutputTokens: len(data) / 4}}, nil
}

// Completions returns the requests sent to Complete, in order.
func (f *Fake) Completions() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Request(nil), f.completions...)
}

// Script answers with the given steps in order, then echoes. A step with
// Err fails; a step with Wait blocks until the channel is closed or the
// request ends.
func Script(steps ...Step) func(ctx context.Context, req Request) (Response, error) {
	var mu sync.Mutex
	next := 0
	return func(ctx context.Context, req Request) (Response, error) {
		mu.Lock()
		var step *Step
		if next < len(steps) {
			step = &steps[next]
			next++
		}
		mu.Unlock()
		if step == nil {
			data, err := Echo(req)
			return Response{JSON: data, ModelVersion: "fake-echo-1"}, err
		}
		if step.Wait != nil {
			select {
			case <-step.Wait:
			case <-ctx.Done():
				return Response{}, ctx.Err()
			}
		}
		if step.Err != nil {
			return Response{}, step.Err
		}
		if step.JSON != "" {
			return Response{JSON: json.RawMessage(step.JSON), ModelVersion: "fake-echo-1"}, nil
		}
		data, err := Echo(req)
		return Response{JSON: data, ModelVersion: "fake-echo-1"}, err
	}
}

// Step is one scripted answer of the fake provider.
type Step struct {
	JSON string        // the answer; empty echoes
	Err  error         // fail instead
	Wait chan struct{} // block until closed
}

// Fail returns an error of the given kind, as a provider would.
func Fail(kind Kind) *Error {
	switch kind {
	case KindMisconfigured:
		return misconfigured(403, "PERMISSION_DENIED")
	case KindUnavailable:
		return unavailable(503, "UNAVAILABLE", "HTTP 503")
	case KindRateLimited:
		return rateLimited(0, 429, "RESOURCE_EXHAUSTED")
	case KindQuotaExhausted:
		return quotaExhausted(429, "RESOURCE_EXHAUSTED")
	case KindBlocked:
		return blocked("SAFETY")
	case KindTruncated:
		return truncated()
	case KindInvalidOutput:
		return InvalidOutput([]string{"The answer is not valid JSON."})
	case KindTimeout:
		return timedOut(DefaultTimeout)
	case KindCanceled:
		return Canceled()
	case KindInputTooLarge:
		return inputTooLarge(0, 0)
	case KindDisabled:
		return Disabled()
	}
	return Internal("scripted failure")
}

// RateLimitedAfter returns a rate-limit error with the provider's delay.
func RateLimitedAfter(d time.Duration) *Error { return rateLimited(d, 429, "RESOURCE_EXHAUSTED") }

// Echo answers a request without a model. For the main context, "In short"
// says that no model wrote the draft, and each section to write repeats its
// items' titles and summaries, citing them; kept sections are not written.
// For role instructions, see echoRole. A fix repeats each entry to fix after
// "Fixed by Contexta's fake provider:", with the same citations. It reads
// the JSON document in the prompt.
func Echo(req Request) (json.RawMessage, error) {
	switch req.Task {
	case MainContextPrompt:
		return echoMainContext(req)
	case RoleInstructionsPrompt:
		return echoRole(req)
	case MainContextFixPrompt:
		return echoFix(req, maxParagraphChars)
	case RoleInstructionsFixPrompt:
		return echoFix(req, maxRoleEntryChars)
	}
	return nil, Internal("the fake provider has no answer for task " + req.Task)
}

func echoMainContext(req Request) (json.RawMessage, error) {
	_, doc, ok := strings.Cut(req.Prompt, inputMarker)
	if !ok {
		return nil, Internal("the prompt has no input document")
	}
	var in mcInput
	if err := json.NewDecoder(strings.NewReader(doc)).Decode(&in); err != nil {
		return nil, Internal("read the input document: " + err.Error())
	}
	type sectionJSON struct {
		ID         string          `json:"id"`
		Paragraphs []paragraphJSON `json:"paragraphs"`
	}
	var a struct {
		Summary  []paragraphJSON `json:"summary"`
		Sections []sectionJSON   `json:"sections,omitempty"`
	}
	for _, s := range in.Sections {
		if len(a.Summary) == 0 && len(s.Items) > 0 {
			a.Summary = append(a.Summary, paragraphJSON{
				Text:    "Written by Contexta's fake provider: each section repeats its items' titles and summaries. No model wrote this draft.",
				Sources: []string{s.Items[0].ID},
			})
		}
		if len(s.Keep) > 0 {
			continue // already written
		}
		sec := sectionJSON{ID: s.ID}
		for i, it := range s.Items {
			text := fmt.Sprintf("%s (%s): %s", it.Title, it.ID, it.Summary)
			if i < maxSectionParagraphs-1 || len(s.Items) <= maxSectionParagraphs {
				sec.Paragraphs = append(sec.Paragraphs, paragraphJSON{Text: strings.TrimSpace(text), Sources: []string{it.ID}})
				continue
			}
			// From the twelfth item on, items share the last paragraph.
			if len(sec.Paragraphs) < maxSectionParagraphs {
				sec.Paragraphs = append(sec.Paragraphs, paragraphJSON{Text: "Also covered:"})
			}
			last := &sec.Paragraphs[len(sec.Paragraphs)-1]
			if len(last.Sources) < maxParagraphSources && len(last.Text)+len(it.Title)+len(it.ID)+5 < maxParagraphChars {
				last.Text += fmt.Sprintf(" %s (%s).", it.Title, it.ID)
				last.Sources = append(last.Sources, it.ID)
			}
		}
		a.Sections = append(a.Sections, sec)
	}
	if len(a.Summary) == 0 {
		return nil, Internal("the input document has no items")
	}
	data, err := json.Marshal(a)
	if err != nil {
		return nil, Internal("encode the echo answer: " + err.Error())
	}
	return data, nil
}

// echoFix answers a fix without a model: each entry to fix repeated after
// "Fixed by Contexta's fake provider:", shortened to max, citing what it
// cited. The reviewer's notes are not repeated.
func echoFix(req Request, max int) (json.RawMessage, error) {
	_, doc, ok := strings.Cut(req.Prompt, inputMarker)
	if !ok {
		return nil, Internal("the prompt has no input document")
	}
	var in struct {
		Document fixDocument  `json:"document"`
		Fix      []fixRequest `json:"fix"`
	}
	if err := json.NewDecoder(strings.NewReader(doc)).Decode(&in); err != nil {
		return nil, Internal("read the input document: " + err.Error())
	}
	entries := map[string]fixEntry{}
	for _, e := range in.Document.Summary {
		entries[e.Ref] = e
	}
	for _, s := range in.Document.Sections {
		for _, e := range s.Entries {
			entries[e.Ref] = e
		}
	}
	type entryJSON struct {
		Ref     string   `json:"ref"`
		Text    string   `json:"text"`
		Sources []string `json:"sources"`
	}
	a := struct {
		Entries []entryJSON `json:"entries"`
	}{Entries: []entryJSON{}}
	for _, f := range in.Fix {
		e, ok := entries[f.Ref]
		if !ok {
			return nil, Internal("the document has no entry " + f.Ref)
		}
		a.Entries = append(a.Entries, entryJSON{Ref: f.Ref, Text: shorten("Fixed by Contexta's fake provider: "+e.Text, max), Sources: e.Sources})
	}
	data, err := json.Marshal(a)
	if err != nil {
		return nil, Internal("encode the echo answer: " + err.Error())
	}
	return data, nil
}

// echoRole answers a role-instructions request without a model: "Role and
// scope" says that no model wrote the instructions, each item of the role's
// context and each item it reads becomes an entry repeating its title and
// summary in the section its category suggests, and each dependency becomes
// an entry under "Dependencies and contracts".
func echoRole(req Request) (json.RawMessage, error) {
	_, doc, ok := strings.Cut(req.Prompt, inputMarker)
	if !ok {
		return nil, Internal("the prompt has no input document")
	}
	var in roleInput
	if err := json.NewDecoder(strings.NewReader(doc)).Decode(&in); err != nil {
		return nil, Internal("read the input document: " + err.Error())
	}
	if len(in.RoleContext) == 0 {
		return nil, Internal("the input document has no role context")
	}
	entries := map[domain.SectionID][]paragraphJSON{}
	add := func(section domain.SectionID, verb, id, title, summary string) {
		if len(entries[section]) >= maxRoleEntries {
			return
		}
		text := shorten(fmt.Sprintf("%s %s (%s): %s", verb, title, id, summary), maxRoleEntryChars)
		entries[section] = append(entries[section], paragraphJSON{Text: strings.TrimSpace(text), Sources: []string{id}})
	}
	entries[domain.RoleSectionScope] = []paragraphJSON{{
		Text: fmt.Sprintf("Written by Contexta's fake provider for the %s role: each entry repeats an approved item's title and summary. No model wrote these instructions.",
			inlineText(in.Role.Name)),
		Sources: []string{in.RoleContext[0].ID},
	}}
	for _, it := range in.RoleContext {
		add(echoSection(it.Category), "Follow", it.ID, it.Title, it.Summary)
	}
	for _, it := range in.Reads {
		add(echoSection(it.Category), "Know", it.ID, it.Title, it.Summary)
	}
	for _, d := range in.Dependencies {
		add(domain.RoleSectionDependencies, "Check", d.ID, d.Title, d.Summary)
	}
	a := roleAnswerJSON{}
	for _, s := range in.Write {
		a.Sections = append(a.Sections, roleSectionJSON{ID: s.ID, Entries: orEmptyEntries(entries[domain.SectionID(s.ID)])})
	}
	data, err := json.Marshal(a)
	if err != nil {
		return nil, Internal("encode the echo answer: " + err.Error())
	}
	return data, nil
}

// echoSection picks a role-instructions section for an item by its
// category's label.
func echoSection(label string) domain.SectionID {
	for _, c := range domain.Categories {
		info := c.Info()
		if info.Label != label {
			continue
		}
		switch {
		case info.Section == domain.SectionQA || c == domain.CategoryTestingStrategy:
			return domain.RoleSectionTests
		case info.Group == domain.GroupProduct:
			return domain.RoleSectionRequirements
		case info.Group == domain.GroupEngineering:
			return domain.RoleSectionConstraints
		}
		return domain.RoleSectionResponsibilities
	}
	return domain.RoleSectionRequirements
}

func orEmptyEntries(ps []paragraphJSON) []paragraphJSON {
	if ps == nil {
		return []paragraphJSON{}
	}
	return ps
}

// shorten cuts text to at most max bytes at a rune boundary, ending in "…".
func shorten(text string, max int) string {
	if len(text) <= max {
		return text
	}
	const ellipsis = "…"
	cut := 0
	for i := range text {
		if i+len(ellipsis) > max {
			break
		}
		cut = i
	}
	return text[:cut] + ellipsis
}
