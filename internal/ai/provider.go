// Package ai is Contexta's connection to a large language model: a small,
// provider-agnostic interface, the Gemini REST client, a fake provider for
// tests and local use, and the generation tasks (prompt, answer schema and
// answer checks) for the documents Contexta drafts.
//
// AI drafts, people approve: nothing the model returns changes an item or
// becomes a document until people approve it. The model has no tools; it
// reads what Contexta sends and returns JSON, which Contexta checks.
package ai

import (
	"context"
	"encoding/json"
)

// Provider is what Contexta needs from an LLM.
type Provider interface {
	Info() Info                                                // provider and model, recorded with every draft
	Limits(ctx context.Context) (Limits, error)                // the model's input and output token limits
	CountTokens(ctx context.Context, req Request) (int, error) // tokens of the complete request
	Complete(ctx context.Context, req Request) (Response, error)
}

// Info names the provider and the configured model. It never contains keys
// or URLs.
type Info struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type Limits struct {
	InputTokens  int
	OutputTokens int
}

type Request struct {
	Task      string          // e.g. main-context-v1; for logs and the fake provider
	System    string          // instructions
	Prompt    string          // product data and source items
	Schema    json.RawMessage // JSON Schema the answer must match
	MaxTokens int
}

type Response struct {
	JSON         json.RawMessage
	ModelVersion string // the model version that answered
	Usage        Usage
}

type Usage struct {
	InputTokens    int
	OutputTokens   int
	ThinkingTokens int
}
