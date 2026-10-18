package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GeminiBaseURL is the Gemini API's REST endpoint.
const GeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta"

const maxGeminiResponseBytes = 16 << 20

var geminiModelPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// Gemini calls the Gemini API with plain net/http. The key is sent only in
// the x-goog-api-key header; it is never logged, put in a URL or returned.
type Gemini struct {
	key    string
	model  string
	base   string
	client *http.Client

	mu     sync.Mutex
	limits *Limits // read once from the model's metadata
}

// GeminiOptions are for tests: another base URL and HTTP client.
type GeminiOptions struct {
	BaseURL    string
	HTTPClient *http.Client
}

// ValidGeminiModel reports whether a model name is safe to use in a URL
// path, e.g. gemini-2.5-flash. A leading "models/" is accepted.
func ValidGeminiModel(model string) bool {
	return geminiModelPattern.MatchString(strings.TrimPrefix(model, "models/"))
}

func NewGemini(key, model string, opts GeminiOptions) (*Gemini, error) {
	model = strings.TrimPrefix(strings.TrimSpace(model), "models/")
	switch {
	case strings.TrimSpace(key) == "":
		return nil, errors.New("GEMINI_API_KEY is required")
	case !ValidGeminiModel(model):
		return nil, errors.New("GEMINI_MODEL must be a model name such as gemini-2.5-flash")
	}
	g := &Gemini{key: key, model: model, base: GeminiBaseURL, client: &http.Client{}}
	if opts.BaseURL != "" {
		g.base = strings.TrimRight(opts.BaseURL, "/")
	}
	if opts.HTTPClient != nil {
		g.client = opts.HTTPClient
	}
	return g, nil
}

func (g *Gemini) Info() Info { return Info{Provider: "gemini", Model: g.model} }

func (g *Gemini) modelURL(method string) string {
	return g.base + "/models/" + url.PathEscape(g.model) + method
}

// Limits reads inputTokenLimit and outputTokenLimit from the model's
// metadata, once.
func (g *Gemini) Limits(ctx context.Context) (Limits, error) {
	g.mu.Lock()
	cached := g.limits
	g.mu.Unlock()
	if cached != nil {
		return *cached, nil
	}
	var out struct {
		InputTokenLimit  int `json:"inputTokenLimit"`
		OutputTokenLimit int `json:"outputTokenLimit"`
	}
	if err := g.call(ctx, http.MethodGet, g.modelURL(""), nil, &out); err != nil {
		return Limits{}, err
	}
	l := Limits{InputTokens: out.InputTokenLimit, OutputTokens: out.OutputTokenLimit}
	g.mu.Lock()
	g.limits = &l
	g.mu.Unlock()
	return l, nil
}

// CountTokens counts the complete generateContent request: system
// instruction, prompt and generation config.
func (g *Gemini) CountTokens(ctx context.Context, req Request) (int, error) {
	body := g.generateRequest(req)
	body.Model = "models/" + g.model
	var out struct {
		TotalTokens int `json:"totalTokens"`
	}
	if err := g.call(ctx, http.MethodPost, g.modelURL(":countTokens"), map[string]any{"generateContentRequest": body}, &out); err != nil {
		return 0, err
	}
	return out.TotalTokens, nil
}

func (g *Gemini) Complete(ctx context.Context, req Request) (Response, error) {
	var out geminiResponse
	if err := g.call(ctx, http.MethodPost, g.modelURL(":generateContent"), g.generateRequest(req), &out); err != nil {
		return Response{}, err
	}
	return out.answer(g.model)
}

type geminiPart struct {
	Text    string `json:"text"`
	Thought bool   `json:"thought,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiGenerationConfig struct {
	ResponseMimeType   string          `json:"responseMimeType"`
	ResponseJSONSchema json.RawMessage `json:"responseJsonSchema,omitempty"`
	MaxOutputTokens    int             `json:"maxOutputTokens,omitempty"`
}

type geminiGenerateRequest struct {
	Model             string                 `json:"model,omitempty"` // only inside countTokens
	Contents          []geminiContent        `json:"contents"`
	SystemInstruction *geminiContent         `json:"systemInstruction,omitempty"`
	GenerationConfig  geminiGenerationConfig `json:"generationConfig"`
}

// generateRequest asks for JSON matching the schema, with the output limit
// as the maximum because thinking tokens count toward it.
func (g *Gemini) generateRequest(req Request) geminiGenerateRequest {
	body := geminiGenerateRequest{
		Contents: []geminiContent{{Role: "user", Parts: []geminiPart{{Text: req.Prompt}}}},
		GenerationConfig: geminiGenerationConfig{
			ResponseMimeType:   "application/json",
			ResponseJSONSchema: req.Schema,
			MaxOutputTokens:    req.MaxTokens,
		},
	}
	if req.System != "" {
		body.SystemInstruction = &geminiContent{Parts: []geminiPart{{Text: req.System}}}
	}
	return body
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []geminiPart `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback *struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
	} `json:"usageMetadata"`
	ModelVersion string `json:"modelVersion"`
}

// blockedFinishReasons are the finish reasons of an answer the provider
// refused to give.
var blockedFinishReasons = map[string]bool{
	"SAFETY": true, "RECITATION": true, "BLOCKLIST": true, "PROHIBITED_CONTENT": true,
	"SPII": true, "IMAGE_SAFETY": true, "LANGUAGE": true,
}

func (r geminiResponse) answer(model string) (Response, error) {
	if r.PromptFeedback != nil && r.PromptFeedback.BlockReason != "" {
		return Response{}, blocked(r.PromptFeedback.BlockReason)
	}
	if len(r.Candidates) == 0 {
		return Response{}, InvalidOutput([]string{"The model returned no answer."})
	}
	c := r.Candidates[0]
	switch reason := c.FinishReason; {
	case reason == "MAX_TOKENS":
		return Response{}, truncated()
	case blockedFinishReasons[reason]:
		return Response{}, blocked(reason)
	case reason != "" && reason != "STOP":
		e := InvalidOutput([]string{"The model stopped without a complete answer."})
		e.Status = reason
		return Response{}, e
	}
	var text strings.Builder
	for _, p := range c.Content.Parts {
		if !p.Thought {
			text.WriteString(p.Text)
		}
	}
	answer := bytes.TrimSpace([]byte(text.String()))
	if !json.Valid(answer) {
		return Response{}, InvalidOutput([]string{"The answer is not valid JSON."})
	}
	version := r.ModelVersion
	if version == "" {
		version = model
	}
	return Response{
		JSON:         answer,
		ModelVersion: version,
		Usage: Usage{
			InputTokens:    r.UsageMetadata.PromptTokenCount,
			OutputTokens:   r.UsageMetadata.CandidatesTokenCount,
			ThinkingTokens: r.UsageMetadata.ThoughtsTokenCount,
		},
	}, nil
}

// call sends one request and decodes a successful JSON response into out.
func (g *Gemini) call(ctx context.Context, method, target string, in, out any) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return Internal("encode the Gemini request: " + err.Error())
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return Internal("build the Gemini request")
	}
	req.Header.Set("x-goog-api-key", g.key)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := g.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err() // the runner reports a timeout or cancellation
		}
		return unavailable(0, "", transportDetail(err))
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxGeminiResponseBytes))
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return unavailable(resp.StatusCode, "", transportDetail(err))
	}
	if resp.StatusCode != http.StatusOK {
		return classifyGeminiError(resp.StatusCode, resp.Header.Get("Retry-After"), data)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return unavailable(resp.StatusCode, "", "the provider's response is not valid JSON")
	}
	return nil
}

// transportDetail describes a transport error without the request URL.
func transportDetail(err error) string {
	var uerr *url.Error
	if errors.As(err, &uerr) {
		return uerr.Err.Error()
	}
	return err.Error()
}

type geminiErrorBody struct {
	Error struct {
		Code    int    `json:"code"`
		Status  string `json:"status"`
		Details []struct {
			Type       string `json:"@type"`
			Reason     string `json:"reason"`
			RetryDelay string `json:"retryDelay"`
			Violations []struct {
				QuotaMetric string `json:"quotaMetric"`
				QuotaID     string `json:"quotaId"`
			} `json:"violations"`
		} `json:"details"`
	} `json:"error"`
}

// classifyGeminiError maps an error response to a kind. The provider's
// message is never passed on; only its HTTP status and status text are kept
// for the server log.
func classifyGeminiError(status int, retryAfterHeader string, data []byte) error {
	var body geminiErrorBody
	_ = json.Unmarshal(data, &body) // an unreadable body still has a status code
	statusText := body.Error.Status
	switch {
	case status == http.StatusTooManyRequests:
		var delay time.Duration
		for _, d := range body.Error.Details {
			for _, v := range d.Violations {
				if strings.Contains(strings.ToLower(v.QuotaID), "perday") || strings.Contains(strings.ToLower(v.QuotaMetric), "per_day") {
					return quotaExhausted(status, statusText)
				}
			}
			if d.RetryDelay != "" {
				if parsed, err := time.ParseDuration(d.RetryDelay); err == nil && parsed > 0 {
					delay = parsed
				}
			}
		}
		if delay == 0 {
			if secs, err := strconv.Atoi(strings.TrimSpace(retryAfterHeader)); err == nil && secs > 0 {
				delay = time.Duration(secs) * time.Second
			}
		}
		return rateLimited(delay, status, statusText)
	case status == http.StatusRequestEntityTooLarge:
		e := inputTooLarge(0, 0)
		e.Message = "The approved context is too large for the model. Nothing was cut."
		e.HTTPStatus, e.Status = status, statusText
		return e
	case status >= 500 || status == http.StatusRequestTimeout:
		return unavailable(status, statusText, fmt.Sprintf("HTTP %d", status))
	default:
		// 400 (key not valid, location not supported, model without JSON
		// output), 401, 403 and 404 (model not found).
		return misconfigured(status, statusText)
	}
}
