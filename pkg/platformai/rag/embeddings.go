package rag

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/philipsahli/innominatus-ai-sdk/pkg/model"
)

// Component is the model.InstrumentEmbedder component of every provider
// NewEmbeddingProvider builds: the metric label and the audit row's
// Component.
const Component = "rag"

const (
	voyageBaseURL = "https://api.voyageai.com"
	openAIBaseURL = "https://api.openai.com"

	defaultVoyageModel = "voyage-3"
	defaultOpenAIModel = "text-embedding-3-small"

	// defaultTimeout is shorter than model.CallTimeout; Config.Timeout
	// has promised 30s since before the model package existed.
	defaultTimeout = 30 * time.Second
)

// versionedBase turns a Config.BaseURL (host and optional prefix, without
// /v1/embeddings) into the base URL the model embedders take, which ends in
// the version path. A trailing slash is accepted.
func versionedBase(baseURL, public string) string {
	if baseURL == "" {
		baseURL = public
	}
	return strings.TrimRight(baseURL, "/") + "/v1"
}

// NewEmbeddingProvider builds the provider config names ("openai",
// "voyageai" or "voyage", "ollama") from a model.Embedder
// (model.NewOpenAIEmbedder, model.NewVoyageEmbedder,
// model.NewOllamaEmbedder) wrapped with model.InstrumentEmbedder under the
// component Component. Every call therefore:
//
//   - redacts each text with redact.Prompt before it is sent, documents
//     and queries alike;
//   - gets one OpenTelemetry span ("ai.model.embed");
//   - is counted by the metrics of model.WithMetrics, if given;
//   - writes an audit start and end row to model.WithAudit, if given;
//   - returns a *model.CallError on failure (see model.AsCallError).
//
// opts are model.InstrumentEmbedder options. No provider allowlist is
// applied; a caller who needs one builds the embedder with
// model.GuardEmbedder and passes it to FromEmbedder.
//
// Config.BaseURL is the host and optional prefix without /v1/embeddings
// (Ollama: without /api/embed). Config.Timeout 0 means 30s, for Ollama
// model.CallTimeout.
func NewEmbeddingProvider(config Config, opts ...model.Option) (EmbeddingProvider, error) {
	timeout := config.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	withTimeout := model.WithEmbedTimeout(timeout)

	var e model.Embedder
	switch config.EmbeddingProvider {
	case "voyageai", "voyage":
		name := config.Model
		if name == "" {
			name = defaultVoyageModel
		}
		e = model.NewVoyageEmbedder(config.APIKey, versionedBase(config.BaseURL, voyageBaseURL), name, withTimeout)
	case "openai":
		name := config.Model
		if name == "" {
			name = defaultOpenAIModel
		}
		e = model.NewOpenAIEmbedder(config.APIKey, versionedBase(config.BaseURL, openAIBaseURL), name, withTimeout)
	case "ollama":
		base := config.BaseURL
		if base == "" {
			base = model.DefaultOllamaBaseURL
		}
		// Ollama never had the 30s default (it used model.CallTimeout,
		// as a CPU-only server can be slow), so 0 keeps that.
		e = model.NewOllamaEmbedder(base, config.Model, model.WithEmbedTimeout(config.Timeout))
	default:
		return nil, fmt.Errorf("unsupported embedding provider: %s (supported: voyageai, openai, ollama)", config.EmbeddingProvider)
	}
	return FromEmbedder(model.InstrumentEmbedder(e, Component, opts...)), nil
}

// VoyageEmbeddingClient is an EmbeddingProvider for Voyage AI.
//
// Deprecated: use NewEmbeddingProvider with EmbeddingProvider "voyageai",
// or FromEmbedder(model.NewVoyageEmbedder(...)). It is now a thin wrapper
// over the same provider and will be removed in a later minor version.
type VoyageEmbeddingClient struct{ p EmbeddingProvider }

// NewVoyageEmbeddingClient returns a Voyage AI client on the public API;
// an empty model means voyage-3.
//
// Deprecated: use NewEmbeddingProvider with EmbeddingProvider "voyageai".
func NewVoyageEmbeddingClient(apiKey, model string) *VoyageEmbeddingClient {
	p, _ := NewEmbeddingProvider(Config{EmbeddingProvider: "voyageai", APIKey: apiKey, Model: model})
	return &VoyageEmbeddingClient{p: p}
}

// GenerateEmbedding embeds one text.
func (c *VoyageEmbeddingClient) GenerateEmbedding(ctx context.Context, text string) ([]float32, error) {
	return c.p.GenerateEmbedding(ctx, text)
}

// GenerateEmbeddings embeds texts, one vector per text in order.
func (c *VoyageEmbeddingClient) GenerateEmbeddings(ctx context.Context, texts []string) ([][]float32, error) {
	return c.p.GenerateEmbeddings(ctx, texts)
}

// OpenAIEmbeddingClient is an EmbeddingProvider for OpenAI.
//
// Deprecated: use NewEmbeddingProvider with EmbeddingProvider "openai",
// or FromEmbedder(model.NewOpenAIEmbedder(...)). It is now a thin wrapper
// over the same provider and will be removed in a later minor version.
type OpenAIEmbeddingClient struct{ p EmbeddingProvider }

// NewOpenAIEmbeddingClient returns an OpenAI client on the public API; an
// empty model means text-embedding-3-small.
//
// Deprecated: use NewEmbeddingProvider with EmbeddingProvider "openai".
func NewOpenAIEmbeddingClient(apiKey, model string) *OpenAIEmbeddingClient {
	p, _ := NewEmbeddingProvider(Config{EmbeddingProvider: "openai", APIKey: apiKey, Model: model})
	return &OpenAIEmbeddingClient{p: p}
}

// GenerateEmbedding embeds one text.
func (c *OpenAIEmbeddingClient) GenerateEmbedding(ctx context.Context, text string) ([]float32, error) {
	return c.p.GenerateEmbedding(ctx, text)
}

// GenerateEmbeddings embeds texts, one vector per text in order.
func (c *OpenAIEmbeddingClient) GenerateEmbeddings(ctx context.Context, texts []string) ([][]float32, error) {
	return c.p.GenerateEmbeddings(ctx, texts)
}
