package ai_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"contexta/internal/ai"
)

const testKey = "test-secret-key-123"

// geminiServer fakes the Gemini REST API: model metadata, countTokens and
// generateContent, with the request bodies it received.
type geminiServer struct {
	t        *testing.T
	generate func(w http.ResponseWriter, body map[string]any)
	bodies   map[string]map[string]any
	urls     []string
}

func (g *geminiServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.urls = append(g.urls, r.URL.String())
	if r.Header.Get("x-goog-api-key") != testKey {
		g.t.Errorf("%s: the key must be sent in x-goog-api-key", r.URL.Path)
	}
	var body map[string]any
	if r.Body != nil {
		data, _ := io.ReadAll(r.Body)
		if len(data) > 0 {
			if err := json.Unmarshal(data, &body); err != nil {
				g.t.Errorf("%s: body is not JSON: %v", r.URL.Path, err)
			}
		}
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v1beta/models/gemini-test":
		w.Write([]byte(`{"name":"models/gemini-test","inputTokenLimit":1000,"outputTokenLimit":8192}`))
	case r.Method == http.MethodPost && r.URL.Path == "/v1beta/models/gemini-test:countTokens":
		g.bodies["count"] = body
		w.Write([]byte(`{"totalTokens":321}`))
	case r.Method == http.MethodPost && r.URL.Path == "/v1beta/models/gemini-test:generateContent":
		g.bodies["generate"] = body
		g.generate(w, body)
	default:
		g.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func newGemini(t *testing.T, generate func(w http.ResponseWriter, body map[string]any)) (*ai.Gemini, *geminiServer) {
	t.Helper()
	gs := &geminiServer{t: t, generate: generate, bodies: map[string]map[string]any{}}
	srv := httptest.NewServer(gs)
	t.Cleanup(srv.Close)
	g, err := ai.NewGemini(testKey, "gemini-test", ai.GeminiOptions{BaseURL: srv.URL + "/v1beta", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	return g, gs
}

func answerWith(text, finish string) func(w http.ResponseWriter, body map[string]any) {
	return func(w http.ResponseWriter, body map[string]any) {
		resp := map[string]any{
			"candidates": []any{map[string]any{
				"content":      map[string]any{"role": "model", "parts": []any{map[string]any{"text": "thinking…", "thought": true}, map[string]any{"text": text}}},
				"finishReason": finish,
			}},
			"usageMetadata": map[string]any{"promptTokenCount": 300, "candidatesTokenCount": 40, "thoughtsTokenCount": 25},
			"modelVersion":  "gemini-test-001",
		}
		json.NewEncoder(w).Encode(resp)
	}
}

func testRequest() ai.Request {
	return ai.Request{Task: "test", System: "Be precise.", Prompt: "Describe BR-001.", Schema: json.RawMessage(`{"type":"object"}`)}
}

// runner is a runner that doesn't wait before retries.
func runner(p ai.Provider) *ai.Runner {
	r := ai.NewRunner(p, 5*time.Second)
	r.Sleep = func(ctx context.Context, d time.Duration) bool { return ctx.Err() == nil }
	return r
}

func TestGeminiSendsTheCompleteRequestAndReadsTheAnswer(t *testing.T) {
	g, gs := newGemini(t, answerWith(`{"ok":true}`, "STOP"))
	if info := g.Info(); info.Provider != "gemini" || info.Model != "gemini-test" {
		t.Fatalf("info: %+v", info)
	}
	res, err := runner(g).Generate(context.Background(), testRequest(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(res.JSON) != `{"ok":true}` || res.ModelVersion != "gemini-test-001" || res.InputTokens != 321 || res.InputLimit != 1000 {
		t.Fatalf("thought parts are skipped and the answer is read: %+v", res)
	}
	if res.Usage != (ai.Usage{InputTokens: 300, OutputTokens: 40, ThinkingTokens: 25}) {
		t.Fatalf("usage: %+v", res.Usage)
	}
	for _, u := range gs.urls {
		if strings.Contains(u, testKey) || strings.Contains(u, "key=") {
			t.Fatalf("the key must never be in a URL: %s", u)
		}
	}

	count := gs.bodies["count"]["generateContentRequest"].(map[string]any)
	if count["model"] != "models/gemini-test" || count["systemInstruction"] == nil || count["contents"] == nil {
		t.Fatalf("countTokens counts the complete generateContent request: %v", count)
	}
	gen := gs.bodies["generate"]
	if _, ok := gen["model"]; ok {
		t.Fatal("generateContent takes the model from the path only")
	}
	cfg := gen["generationConfig"].(map[string]any)
	if cfg["responseMimeType"] != "application/json" || cfg["responseJsonSchema"] == nil || cfg["maxOutputTokens"] != float64(8192) {
		t.Fatalf("JSON output with the schema and the model's output limit: %v", cfg)
	}
	contents := gen["contents"].([]any)[0].(map[string]any)
	if contents["role"] != "user" || contents["parts"].([]any)[0].(map[string]any)["text"] != "Describe BR-001." {
		t.Fatalf("the prompt is the user content: %v", contents)
	}
	if gen["systemInstruction"].(map[string]any)["parts"].([]any)[0].(map[string]any)["text"] != "Be precise." {
		t.Fatalf("the instructions are the system instruction: %v", gen["systemInstruction"])
	}
}

func TestGeminiRejectsUnsafeModelNamesAndMissingKeys(t *testing.T) {
	if _, err := ai.NewGemini("", "gemini-2.5-flash", ai.GeminiOptions{}); err == nil {
		t.Fatal("a key is required")
	}
	for _, m := range []string{"", "../models", "gemini 2", "a/b"} {
		if _, err := ai.NewGemini(testKey, m, ai.GeminiOptions{}); err == nil {
			t.Errorf("model %q must be refused", m)
		}
	}
	if g, err := ai.NewGemini(testKey, "models/gemini-2.5-flash", ai.GeminiOptions{}); err != nil || g.Info().Model != "gemini-2.5-flash" {
		t.Fatalf("a models/ prefix is accepted: %v", err)
	}
}

func geminiError(status int, body string, header ...string) func(w http.ResponseWriter, _ map[string]any) {
	return func(w http.ResponseWriter, _ map[string]any) {
		for i := 0; i+1 < len(header); i += 2 {
			w.Header().Set(header[i], header[i+1])
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}
}

func TestGeminiErrorKinds(t *testing.T) {
	const providerText = "API key not valid. Please pass a valid API key. internal-detail-xyz"
	cases := []struct {
		name       string
		respond    func(w http.ResponseWriter, _ map[string]any)
		kind       ai.Kind
		retryAfter time.Duration
		calls      int
	}{
		{"key not valid", geminiError(400, `{"error":{"code":400,"message":"`+providerText+`","status":"INVALID_ARGUMENT","details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"API_KEY_INVALID"}]}}`), ai.KindMisconfigured, 0, 1},
		{"location not supported", geminiError(400, `{"error":{"code":400,"message":"User location is not supported for the API use.","status":"FAILED_PRECONDITION"}}`), ai.KindMisconfigured, 0, 1},
		{"permission denied", geminiError(403, `{"error":{"code":403,"message":"`+providerText+`","status":"PERMISSION_DENIED"}}`), ai.KindMisconfigured, 0, 1},
		{"model not found", geminiError(404, `{"error":{"code":404,"message":"models/x is not found","status":"NOT_FOUND"}}`), ai.KindMisconfigured, 0, 1},
		{"per-minute quota", geminiError(429, `{"error":{"code":429,"message":"`+providerText+`","status":"RESOURCE_EXHAUSTED","details":[
			{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[{"quotaMetric":"generativelanguage.googleapis.com/generate_content_free_tier_requests","quotaId":"GenerateRequestsPerMinutePerProjectPerModel-FreeTier"}]},
			{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"17s"}]}}`), ai.KindRateLimited, 17 * time.Second, 4},
		{"daily quota", geminiError(429, `{"error":{"code":429,"message":"`+providerText+`","status":"RESOURCE_EXHAUSTED","details":[
			{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[{"quotaId":"GenerateRequestsPerDayPerProjectPerModel-FreeTier"}]},
			{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"3600s"}]}}`), ai.KindQuotaExhausted, 0, 1},
		{"429 with Retry-After", geminiError(429, `not json`, "Retry-After", "30"), ai.KindRateLimited, 30 * time.Second, 4},
		{"429 waiting too long", geminiError(429, `not json`, "Retry-After", "300"), ai.KindRateLimited, 300 * time.Second, 1},
		{"unavailable", geminiError(503, `{"error":{"code":503,"status":"UNAVAILABLE"}}`), ai.KindUnavailable, 0, 4},
		{"internal", geminiError(500, `{"error":{"code":500,"status":"INTERNAL"}}`), ai.KindUnavailable, 0, 4},
		{"gateway timeout", geminiError(504, ``), ai.KindUnavailable, 0, 4},
		{"prompt blocked", func(w http.ResponseWriter, _ map[string]any) {
			w.Write([]byte(`{"promptFeedback":{"blockReason":"SAFETY"}}`))
		}, ai.KindBlocked, 0, 1},
		{"answer blocked", answerWith(`{}`, "SAFETY"), ai.KindBlocked, 0, 1},
		{"recitation", answerWith(`{}`, "RECITATION"), ai.KindBlocked, 0, 1},
		{"truncated", answerWith(`{"summary":[`, "MAX_TOKENS"), ai.KindTruncated, 0, 1},
		{"not JSON", answerWith(`Here is your main context`, "STOP"), ai.KindInvalidOutput, 0, 1},
		{"no candidates", func(w http.ResponseWriter, _ map[string]any) { w.Write([]byte(`{"candidates":[]}`)) }, ai.KindInvalidOutput, 0, 1},
		{"other finish reason", answerWith(`{}`, "OTHER"), ai.KindInvalidOutput, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			g, _ := newGemini(t, func(w http.ResponseWriter, body map[string]any) {
				calls++
				tc.respond(w, body)
			})
			_, err := runner(g).Generate(context.Background(), testRequest(), nil)
			var e *ai.Error
			if !errors.As(err, &e) || e.Kind != tc.kind {
				t.Fatalf("expected %s, got %v", tc.kind, err)
			}
			if e.RetryAfter != tc.retryAfter {
				t.Fatalf("retry after: want %s, got %s", tc.retryAfter, e.RetryAfter)
			}
			if calls != tc.calls {
				t.Fatalf("only unavailable and short rate limits are retried, three times: %d calls", calls)
			}
			for _, leak := range []string{testKey, "internal-detail-xyz", "API key not valid", "http://", "location is not supported"} {
				if strings.Contains(e.Message, leak) || strings.Contains(strings.Join(e.Checks, " "), leak) {
					t.Fatalf("client message leaks %q: %s", leak, e.Message)
				}
			}
		})
	}
}

func TestGeminiNetworkErrorsAreUnavailableWithoutTheURL(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	g, err := ai.NewGemini(testKey, "gemini-test", ai.GeminiOptions{BaseURL: base})
	if err != nil {
		t.Fatal(err)
	}
	_, err = runner(g).Generate(context.Background(), testRequest(), nil)
	var e *ai.Error
	if !errors.As(err, &e) || e.Kind != ai.KindUnavailable {
		t.Fatalf("expected unavailable, got %v", err)
	}
	if strings.Contains(e.Detail, base) || strings.Contains(e.Message, base) {
		t.Fatalf("errors must not carry the URL: %q / %q", e.Detail, e.Message)
	}
}

func TestGeminiReadsLimitsOnce(t *testing.T) {
	g, gs := newGemini(t, answerWith(`{}`, "STOP"))
	for range 2 {
		if _, err := runner(g).Generate(context.Background(), testRequest(), nil); err != nil {
			t.Fatal(err)
		}
	}
	gets := 0
	for _, u := range gs.urls {
		if u == "/v1beta/models/gemini-test" {
			gets++
		}
	}
	if gets != 1 {
		t.Fatalf("model metadata is read once, got %d", gets)
	}
}
