package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"contexta/internal/ai"
	"contexta/internal/app"
	"contexta/internal/httpapi"
	"contexta/internal/store"
)

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// newAIAPI is newAPI with AI on. Both the service and the request log
// write to logs.
func newAIAPI(t *testing.T, p ai.Provider, logs io.Writer) (*apiClient, http.Handler) {
	t.Helper()
	st, err := store.Open(t.TempDir(), "../../seed")
	if err != nil {
		t.Fatal(err)
	}
	if logs == nil {
		logs = io.Discard
	}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	clock := time.Date(2026, 10, 14, 9, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	svc := app.NewService(st, app.WithClock(func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		clock = clock.Add(time.Minute)
		return clock
	}), app.WithAI(p, 5*time.Second), app.WithAIRetryDelay(0), app.WithLogger(logger))
	if err := svc.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := httpapi.New(svc, httpapi.Meta{Version: "test", Storage: httpapi.StorageMeta{Mode: "local"}}, logger)
	return &apiClient{t: t, handler: h, svc: svc}, h
}

type aiErrorResponse struct {
	Error struct {
		Code              string   `json:"code"`
		Message           string   `json:"message"`
		Checks            []string `json:"checks"`
		RetryAfterSeconds int      `json:"retryAfterSeconds"`
	} `json:"error"`
}

const generatePath = "/api/products/bill/main-context/drafts"

func TestAIStatus(t *testing.T) {
	off := newAPI(t)
	rec := off.do("GET", "/api/ai", "", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"enabled":false,"provider":"off"}` {
		t.Fatalf("AI is off by default: %d %s", rec.Code, rec.Body.String())
	}
	expectError(t, off.do("POST", generatePath, "maya-chen", ""), http.StatusServiceUnavailable, "ai_disabled")

	on, _ := newAIAPI(t, ai.NewFake(), nil)
	rec = on.do("GET", "/api/ai", "", "")
	if strings.TrimSpace(rec.Body.String()) != `{"enabled":true,"provider":"fake","model":"fake-echo"}` {
		t.Fatalf("provider and model, never keys or URLs: %s", rec.Body.String())
	}
}

func TestEveryFailureKindHasItsStatus(t *testing.T) {
	f := ai.NewFake()
	api, _ := newAIAPI(t, f, nil)
	cases := []struct {
		name   string
		setup  func()
		status int
		code   string
	}{
		{"misconfigured", func() { f.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindMisconfigured)}) }, 503, "ai_misconfigured"},
		{"unavailable", func() {
			f.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindUnavailable)}, ai.Step{Err: ai.Fail(ai.KindUnavailable)})
		}, 503, "ai_unavailable"},
		{"rate limited", func() { f.Answer = ai.Script(ai.Step{Err: ai.RateLimitedAfter(20 * time.Second)}) }, 429, "ai_rate_limited"},
		{"quota", func() { f.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindQuotaExhausted)}) }, 429, "ai_quota_exhausted"},
		{"too large", func() { f.Answer = nil; f.Tokens = func(ai.Request) int { return f.InputLimit + 1 } }, 413, "ai_input_too_large"},
		{"timeout", func() { f.Tokens = nil; f.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindTimeout)}) }, 504, "ai_timeout"},
		{"blocked", func() { f.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindBlocked)}) }, 502, "ai_blocked"},
		{"truncated", func() { f.Answer = ai.Script(ai.Step{Err: ai.Fail(ai.KindTruncated)}) }, 502, "ai_output_truncated"},
		{"invalid output", func() { f.Answer = ai.Script(ai.Step{JSON: `{"summary":[],"sections":[]}`}) }, 502, "ai_output_invalid"},
		{"internal", func() {
			f.Answer = func(context.Context, ai.Request) (ai.Response, error) { return ai.Response{}, errors.New("bug") }
		}, 500, "internal"},
	}
	for _, tc := range cases {
		tc.setup()
		rec := api.do("POST", generatePath, "maya-chen", "")
		if rec.Code != tc.status {
			t.Fatalf("%s: expected %d, got %d: %s", tc.name, tc.status, rec.Code, rec.Body.String())
		}
		e := decode[aiErrorResponse](t, rec)
		if e.Error.Code != tc.code || e.Error.Message == "" {
			t.Fatalf("%s: expected code %s, got %+v", tc.name, tc.code, e.Error)
		}
		switch tc.code {
		case "ai_rate_limited":
			if rec.Header().Get("Retry-After") != "20" || e.Error.RetryAfterSeconds != 20 {
				t.Fatalf("rate limited: Retry-After %q, body %d", rec.Header().Get("Retry-After"), e.Error.RetryAfterSeconds)
			}
		case "ai_output_invalid":
			if len(e.Error.Checks) == 0 || !strings.Contains(strings.Join(e.Error.Checks, " "), "In short has no paragraphs.") {
				t.Fatalf("invalid output lists the failed checks: %+v", e.Error)
			}
		case "internal":
			if strings.Contains(e.Error.Message, "bug") {
				t.Fatalf("internal errors carry no detail: %s", e.Error.Message)
			}
		}
		if tc.code != "ai_rate_limited" && rec.Header().Get("Retry-After") != "" {
			t.Fatalf("%s: only rate limits have Retry-After", tc.name)
		}
	}
	list := decode[struct {
		Drafts []app.DraftSummary `json:"drafts"`
	}](t, api.do("GET", "/api/products/bill/generated", "lena-park", ""))
	if len(list.Drafts) != 0 {
		t.Fatalf("nothing is saved after a failure: %+v", list.Drafts)
	}
}

func TestDraftWorkflowOverHTTP(t *testing.T) {
	api, _ := newAIAPI(t, ai.NewFake(), nil)
	expectError(t, api.do("POST", generatePath, "", ""), http.StatusUnauthorized, "unauthenticated")
	expectError(t, api.do("POST", generatePath, "daniel-okafor", ""), http.StatusForbidden, "forbidden")

	rec := api.do("POST", generatePath, "maya-chen", "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate: %d %s", rec.Code, rec.Body.String())
	}
	d := decode[app.DraftView](t, rec)
	if d.ID != "MCD-001" || d.Label != "waiting_for_approval" || d.Identity != "simulated" || len(d.Sources) != 22 {
		t.Fatalf("draft: %+v", d.DraftSummary)
	}

	list := decode[struct {
		Drafts []app.DraftSummary `json:"drafts"`
	}](t, api.do("GET", "/api/products/bill/generated?kind=main_context", "lena-park", ""))
	if len(list.Drafts) != 1 || list.Drafts[0].ID != "MCD-001" {
		t.Fatalf("history: %+v", list.Drafts)
	}
	expectError(t, api.do("GET", "/api/products/bill/generated?kind=poem", "lena-park", ""), http.StatusUnprocessableEntity, "validation_failed")
	expectError(t, api.do("GET", "/api/products/bill/generated/MCD-001", "", ""), http.StatusUnauthorized, "unauthenticated")
	expectError(t, api.do("GET", "/api/products/bill/generated/MCD-999", "lena-park", ""), http.StatusNotFound, "not_found")
	if rec := api.do("GET", "/api/products/bill/generated/MCD-001", "lena-park", ""); rec.Code != http.StatusOK {
		t.Fatalf("members view drafts: %d", rec.Code)
	}
	ov := decode[app.Overview](t, api.do("GET", "/api/products/bill/overview", "marcus-lee", ""))
	if od := ov.MainContext.OpenDraft; od == nil || !od.Permissions.CanApprove || !od.Permissions.CanFix || od.Revision != 1 ||
		ov.MainContext.Generate == nil || ov.MainContext.Generate.Allowed {
		t.Fatalf("the Overview is computed for the acting person: %+v %+v", ov.MainContext.OpenDraft, ov.MainContext.Generate)
	}
	expectError(t, api.do("POST", generatePath, "maya-chen", ""), http.StatusConflict, "conflict") // one open draft

	expectError(t, api.do("POST", "/api/products/bill/generated/MCD-001/approve", "daniel-okafor", ""), http.StatusForbidden, "forbidden")
	expectError(t, api.do("POST", "/api/products/bill/generated/MCD-001/approve", "maya-chen", `{"revision": 2}`), http.StatusConflict, "conflict")
	expectError(t, api.do("POST", "/api/products/bill/generated/MCD-001/approve", "maya-chen", `{"revision": "one"}`), http.StatusBadRequest, "bad_request")
	if rec := api.do("POST", "/api/products/bill/generated/MCD-001/approve", "maya-chen", `{"revision": 1}`); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	expectError(t, api.do("POST", "/api/products/bill/generated/MCD-001/approve", "maya-chen", ""), http.StatusConflict, "conflict")
	expectError(t, api.do("POST", "/api/products/bill/generated/MCD-001/reject", "marcus-lee", `{"feedback": "No."}`), http.StatusNotFound, "not_found")

	// Fixes: 422 for a missing note or one naming a member, 409 for a
	// stale revision, 200 with the next revision.
	const fixes = "/api/products/bill/generated/MCD-001/fixes"
	expectError(t, api.do("POST", fixes, "daniel-okafor", `{"revision": 1, "entries": [{"ref": "summary.1", "action": "fix", "note": "Shorter."}]}`), http.StatusForbidden, "forbidden")
	expectError(t, api.do("POST", fixes, "marcus-lee", `{"revision": 1, "entries": [{"ref": "summary.1", "action": "fix"}]}`), http.StatusUnprocessableEntity, "validation_failed")
	expectError(t, api.do("POST", fixes, "marcus-lee", `{"revision": 1, "entries": [{"ref": "summary.1", "action": "fix", "note": "Ask Maya Chen."}]}`), http.StatusUnprocessableEntity, "validation_failed")
	expectError(t, api.do("POST", fixes, "marcus-lee", `{"revision": 3, "entries": [{"ref": "summary.1", "action": "fix", "note": "Shorter."}]}`), http.StatusConflict, "conflict")
	expectError(t, api.do("POST", fixes, "marcus-lee", `{"revision": 1, "entries": [{"ref": "summary.1", "action": "fix", "note": "Shorter."}], "extra": 1}`), http.StatusBadRequest, "bad_request")
	rec = api.do("POST", fixes, "marcus-lee", `{"revision": 1, "entries": [{"ref": "summary.1", "action": "fix", "note": "Shorter."}]}`)
	if d := decode[app.DraftView](t, rec); rec.Code != http.StatusOK || d.Revision != 2 || len(d.Approvals) != 0 || len(d.Revisions) != 2 {
		t.Fatalf("a fix answers with the next revision, whose approvals start over: %d %s", rec.Code, rec.Body.String())
	}
	expectError(t, api.do("POST", "/api/products/bill/generated/MCD-001/update", "maya-chen", ""), http.StatusConflict, "conflict") // current

	api.do("POST", "/api/products/bill/generated/MCD-001/approve", "maya-chen", `{"revision": 2}`)
	rec = api.do("POST", "/api/products/bill/generated/MCD-001/approve", "marcus-lee", `{"revision": 2}`)
	if d := decode[app.DraftView](t, rec); rec.Code != http.StatusOK || d.Status != "approved" || !d.Active {
		t.Fatalf("PM and supervisor approve: %d %+v", rec.Code, d.DraftSummary)
	}
	mc := decode[app.MainContextView](t, api.do("GET", "/api/products/bill/main-context", "maya-chen", ""))
	if mc.Active == nil || mc.Active.Draft != "MCD-001" || !mc.Active.Freshness.Current || mc.OpenDraft != nil || mc.Generate == nil || mc.Generate.Allowed {
		t.Fatalf("main context: %+v %+v %+v", mc.Active, mc.OpenDraft, mc.Generate)
	}
	rec = api.do("GET", "/api/products/bill/exports/main-context.md", "lena-park", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "format: 2\nproduct: bill\nsource: ai-approved\ndraft: MCD-001\nrevision: 2\nactive: true\nfreshness: current\n") {
		t.Fatalf("the approved version is exported: %d\n%s", rec.Code, rec.Body.String())
	}
	expectError(t, api.do("GET", "/api/products/bill/exports/main-context.md?draft=MCD-404", "lena-park", ""), http.StatusNotFound, "not_found")
}

func TestOneGenerationAtATimePerProduct(t *testing.T) {
	f := ai.NewFake()
	release := make(chan struct{})
	f.Answer = ai.Script(ai.Step{Wait: release})
	api, _ := newAIAPI(t, f, nil)

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- api.do("POST", generatePath, "maya-chen", "") }()
	deadline := time.Now().Add(5 * time.Second)
	for len(f.Completions()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the generation never reached the provider")
		}
		time.Sleep(2 * time.Millisecond)
	}
	expectError(t, api.do("POST", generatePath, "marcus-lee", ""), http.StatusConflict, "conflict")
	// Reading and merging still work while the provider is busy.
	if rec := api.do("GET", "/api/products/bill/overview", "", ""); rec.Code != http.StatusOK {
		t.Fatalf("overview during generation: %d", rec.Code)
	}
	close(release)
	if rec := <-done; rec.Code != http.StatusCreated {
		t.Fatalf("the first generation completes: %d %s", rec.Code, rec.Body.String())
	}
}

// fakeGemini answers like the Gemini API. generateContent echoes each
// item's summary (via ai.Echo) unless fail is set.
func fakeGemini(t *testing.T, fail func() (int, string)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet:
			w.Write([]byte(`{"inputTokenLimit":1000000,"outputTokenLimit":65536}`))
		case strings.HasSuffix(r.URL.Path, ":countTokens"):
			w.Write([]byte(`{"totalTokens":4321}`))
		default:
			if fail != nil {
				if status, body := fail(); status != 0 {
					w.WriteHeader(status)
					w.Write([]byte(body))
					return
				}
			}
			var req struct {
				Contents []struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"contents"`
			}
			json.NewDecoder(r.Body).Decode(&req)
			answer, err := ai.Echo(ai.Request{Task: ai.MainContextPrompt, Prompt: req.Contents[0].Parts[0].Text})
			if err != nil {
				t.Errorf("echo: %v", err)
			}
			json.NewEncoder(w).Encode(map[string]any{
				"candidates":    []any{map[string]any{"content": map[string]any{"parts": []any{map[string]any{"text": string(answer)}}}, "finishReason": "STOP"}},
				"usageMetadata": map[string]any{"promptTokenCount": 4321, "candidatesTokenCount": 900},
				"modelVersion":  "gemini-test-002",
			})
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestNoResponseOrLogContainsTheKeyOrPromptContent(t *testing.T) {
	const key = "AIza-test-secret-key"
	failures := []struct {
		status int
		body   string
	}{
		{429, `{"error":{"code":429,"message":"Quota exceeded for quota metric 'BillerHub' secret-provider-detail","status":"RESOURCE_EXHAUSTED","details":[{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"12s"}]}}`},
		{403, `{"error":{"code":403,"message":"Permission denied secret-provider-detail","status":"PERMISSION_DENIED"}}`},
	}
	next := 0
	srv := fakeGemini(t, func() (int, string) {
		if next < len(failures) {
			f := failures[next]
			next++
			return f.status, f.body
		}
		return 0, ""
	})
	g, err := ai.NewGemini(key, "gemini-test", ai.GeminiOptions{BaseURL: srv.URL, HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	logs := &lockedBuffer{}
	api, _ := newAIAPI(t, g, logs)

	var bodies []string
	rec := api.do("POST", generatePath, "maya-chen", "")
	bodies = append(bodies, rec.Body.String())
	if e := decode[aiErrorResponse](t, rec); rec.Code != 429 || e.Error.Code != "ai_rate_limited" || rec.Header().Get("Retry-After") != "12" {
		t.Fatalf("rate limited: %d %s", rec.Code, rec.Body.String())
	}
	rec = api.do("POST", generatePath, "maya-chen", "")
	bodies = append(bodies, rec.Body.String())
	expectError(t, rec, http.StatusServiceUnavailable, "ai_misconfigured")
	rec = api.do("POST", generatePath, "maya-chen", "")
	bodies = append(bodies, rec.Body.String())
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate: %d %s", rec.Code, rec.Body.String())
	}
	if d := decode[app.DraftView](t, rec); d.Generation.Provider != "gemini" || d.Generation.ModelVersion != "gemini-test-002" || d.Generation.Usage.Input != 4321 {
		t.Fatalf("the draft records the model version that answered: %+v", d.Generation)
	}
	bodies = append(bodies, api.do("GET", "/api/ai", "", "").Body.String())

	log := logs.String()
	for _, leak := range []string{key, "x-goog-api-key", "secret-provider-detail", "Quota exceeded", "BillerHub", "INPUT JSON", "You write the main context", srv.URL} {
		if strings.Contains(log, leak) {
			t.Errorf("the log contains %q", leak)
		}
	}
	for i, body := range bodies {
		for _, leak := range []string{key, "secret-provider-detail", "Quota exceeded", "Permission denied", "INPUT JSON", "You write the main context", srv.URL} {
			if strings.Contains(body, leak) {
				t.Errorf("response %d contains %q", i, leak)
			}
		}
	}
	for _, want := range []string{"kind=rate_limited", "http_status=429", "status=RESOURCE_EXHAUSTED", "kind=misconfigured", "http_status=403", "tokens=4321", "msg=\"ai generation\""} {
		if !strings.Contains(log, want) {
			t.Errorf("the log records %q", want)
		}
	}
}

func TestGenerationOutlivesTheServerTimeouts(t *testing.T) {
	f := ai.NewFake()
	release := make(chan struct{})
	f.Answer = ai.Script(ai.Step{Wait: release})
	_, h := newAIAPI(t, f, nil)
	srv := httptest.NewUnstartedServer(h)
	srv.Config.ReadTimeout = 100 * time.Millisecond
	srv.Config.WriteTimeout = 100 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)
	time.AfterFunc(400*time.Millisecond, func() { close(release) })

	req, _ := http.NewRequest("POST", srv.URL+generatePath, nil)
	req.Header.Set(httpapi.ActorHeader, "maya-chen")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("the generation route extends its deadlines: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("expected 201 after the server timeouts, got %d %s", resp.StatusCode, body)
	}
}

func TestRoleInstructionsOverHTTP(t *testing.T) {
	api, _ := newAIAPI(t, ai.NewFake(), nil)
	const path = "/api/products/bill/role-instructions"
	expectError(t, api.do("POST", path+"/backend-developer/drafts", "daniel-okafor", ""), http.StatusConflict, "conflict") // no main context yet
	if rec := api.do("POST", generatePath, "maya-chen", ""); rec.Code != http.StatusCreated {
		t.Fatalf("generate: %d %s", rec.Code, rec.Body.String())
	}
	api.do("POST", "/api/products/bill/generated/MCD-001/approve", "maya-chen", "")
	rec := api.do("POST", "/api/products/bill/generated/MCD-001/approve", "marcus-lee", "")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "roleInstructions") {
		t.Fatalf("the activation starts nothing: %d %s", rec.Code, rec.Body.String())
	}
	expectError(t, api.do("POST", path+"/retry", "maya-chen", ""), http.StatusNotFound, "not_found")

	expectError(t, api.do("GET", path, "", ""), http.StatusUnauthorized, "unauthenticated")
	expectError(t, api.do("GET", path, "noah-kim", ""), http.StatusForbidden, "forbidden")
	rec = api.do("GET", path, "lena-park", "")
	if v := decode[app.RoleInstructionsView](t, rec); rec.Code != http.StatusOK || len(v.Roles) != 1 || v.Roles[0].Role != "designer" || v.Visibility == "" {
		t.Fatalf("a designer is shown only their own role's instructions: %d %+v", rec.Code, v.Roles)
	}
	rec = api.do("GET", path, "marcus-lee", "")
	v := decode[app.RoleInstructionsView](t, rec)
	if rec.Code != http.StatusOK || v.MainContext == nil || v.MainContext.Draft != "MCD-001" || v.Identity != "simulated" || len(v.Roles) != 7 {
		t.Fatalf("the EM is shown every tech-team role: %d %+v", rec.Code, v)
	}
	var backend app.RoleInstructionsRow
	for _, r := range v.Roles {
		if r.Role == "designer" || r.Role == "product-manager" {
			t.Fatalf("the EM isn't shown product-team roles: %+v", v.Roles)
		}
		if r.Role == "backend-developer" {
			backend = r
		}
	}
	if backend.Status != "new_main_context" || backend.Draft != "" || !backend.Generate.Allowed || backend.Notice == "" {
		t.Fatalf("the backend developer can generate instructions for MCD-001: %+v", backend)
	}

	expectError(t, api.do("POST", path+"/backend-developer/drafts", "lena-park", ""), http.StatusForbidden, "forbidden")
	expectError(t, api.do("POST", path+"/poet/drafts", "daniel-okafor", ""), http.StatusNotFound, "not_found")
	rec = api.do("POST", path+"/backend-developer/drafts", "daniel-okafor", "")
	d := decode[app.DraftView](t, rec)
	if rec.Code != http.StatusCreated || d.Kind != "role_instructions" || d.Status != "ready" || d.Label != "waiting_for_approval" || d.Revision != 1 {
		t.Fatalf("a member generates the role's instructions: %d %s", rec.Code, rec.Body.String())
	}
	expectError(t, api.do("POST", path+"/backend-developer/drafts", "marcus-lee", ""), http.StatusConflict, "conflict")
	expectError(t, api.do("GET", "/api/products/bill/generated/"+d.ID, "lena-park", ""), http.StatusForbidden, "forbidden")
	expectError(t, api.do("POST", "/api/products/bill/generated/"+d.ID+"/update", "marcus-lee", ""), http.StatusConflict, "conflict")
	expectError(t, api.do("POST", "/api/products/bill/generated/"+d.ID+"/fixes", "daniel-okafor", `{"revision": 1, "entries": [{"ref": "role_scope.1", "action": "remove"}]}`), http.StatusForbidden, "forbidden")
	expectError(t, api.do("POST", "/api/products/bill/generated/"+d.ID+"/approve", "maya-chen", ""), http.StatusForbidden, "forbidden")
	if rec := api.do("GET", "/api/products/bill/exports/roles/backend-developer.md", "daniel-okafor", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), "source: rules-engine") || !strings.Contains(rec.Body.String(), d.ID+" (revision 1) waits for the Engineering Manager's approval.") {
		t.Fatalf("until approved, the rules-engine view: %d\n%s", rec.Code, rec.Body.String())
	}
	expectError(t, api.do("GET", "/api/products/bill/exports/roles/backend-developer.md?draft="+d.ID, "daniel-okafor", ""), http.StatusConflict, "conflict")

	rec = api.do("POST", "/api/products/bill/generated/"+d.ID+"/approve", "marcus-lee", `{"revision": 1}`)
	if a := decode[app.DraftView](t, rec); rec.Code != http.StatusOK || a.Status != "approved" || !strings.Contains(a.RoleNote, "approved by Marcus Lee (Engineering Manager)") {
		t.Fatalf("the EM approves: %d %s", rec.Code, rec.Body.String())
	}
	expectError(t, api.do("GET", "/api/products/bill/exports/roles/backend-developer.md", "lena-park", ""), http.StatusForbidden, "forbidden")
	rec = api.do("GET", "/api/products/bill/exports/roles/backend-developer.md", "daniel-okafor", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "format: 2\nproduct: bill\nrole: backend-developer\nsource: ai-approved\ndraft: "+d.ID+"\nrevision: 1\ngenerated_from: MCD-001\n") ||
		!strings.Contains(rec.Body.String(), "approved_by: {person: marcus-lee, as: engineering_manager, at: ") {
		t.Fatalf("the role export: %d\n%s", rec.Code, rec.Body.String())
	}
	if rec := api.do("GET", "/api/products/bill/exports/roles/backend-developer.md?draft="+d.ID, "daniel-okafor", ""); rec.Code != http.StatusOK {
		t.Fatalf("a specific version: %d", rec.Code)
	}
	expectError(t, api.do("GET", "/api/products/bill/exports/roles/backend-developer.md?draft=MCD-001", "daniel-okafor", ""), http.StatusNotFound, "not_found")
}

func TestRoleInstructionsWithAIOffOverHTTP(t *testing.T) {
	api := newAPI(t)
	expectError(t, api.do("POST", "/api/products/bill/role-instructions/backend-developer/drafts", "daniel-okafor", ""), http.StatusServiceUnavailable, "ai_disabled")
	expectError(t, api.do("POST", "/api/products/bill/role-instructions/backend-developer/drafts", "lena-park", ""), http.StatusForbidden, "forbidden")
	rec := api.do("GET", "/api/products/bill/role-instructions", "daniel-okafor", "")
	v := decode[app.RoleInstructionsView](t, rec)
	if rec.Code != http.StatusOK || v.AI.Enabled || v.MainContext != nil {
		t.Fatalf("with AI off every role shows its rules-engine view: %d %+v", rec.Code, v)
	}
	for _, r := range v.Roles {
		if (r.Status != "none" && r.Status != "no_context") || r.Generate.Allowed {
			t.Fatalf("no role has instructions: %+v", r)
		}
	}
}
