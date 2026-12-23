package rag_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/philipsahli/innominatus-ai-sdk/pkg/model"
	"github.com/philipsahli/innominatus-ai-sdk/pkg/platformai/rag"
	"github.com/philipsahli/innominatus-ai-sdk/pkg/redact/redacttest"
)

// fakeEmbedAPI answers like the OpenAI and Voyage /v1/embeddings and the
// Ollama /api/embed endpoints, and keeps every text it received.
func fakeEmbedAPI(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		mu.Lock()
		got = append(got, body.Input...)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/embeddings":
			type item struct {
				Index     int       `json:"index"`
				Embedding []float32 `json:"embedding"`
			}
			data := make([]item, len(body.Input))
			for i := range body.Input {
				data[i] = item{i, []float32{1, 0}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": data, "usage": map[string]any{"prompt_tokens": len(body.Input), "total_tokens": len(body.Input)}})
		case "/api/embed":
			vecs := make([][]float32, len(body.Input))
			for i := range vecs {
				vecs[i] = []float32{1, 0}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"embeddings": vecs, "prompt_eval_count": len(body.Input)})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), got...)
	}
}

var configProviders = []string{"openai", "voyageai", "ollama"}

// A provider built from a Config redacts documents and queries before they
// leave the process: no secret of the corpus reaches the server.
func TestNewEmbeddingProvider_RedactsBeforeSending(t *testing.T) {
	corpus, err := redacttest.Corpus()
	if err != nil {
		t.Fatal(err)
	}
	docs := make([]string, len(corpus))
	for i, e := range corpus {
		docs[i] = e.Text
	}
	for _, provider := range configProviders {
		t.Run(provider, func(t *testing.T) {
			srv, received := fakeEmbedAPI(t)
			p, err := rag.NewEmbeddingProvider(rag.Config{EmbeddingProvider: provider, APIKey: "k", Model: "m", BaseURL: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.GenerateEmbeddings(context.Background(), docs); err != nil {
				t.Fatalf("GenerateEmbeddings: %v", err)
			}
			if _, err := p.GenerateEmbedding(context.Background(), "query with "+corpus[0].Text); err != nil {
				t.Fatalf("GenerateEmbedding: %v", err)
			}
			sent := strings.Join(received(), "\n")
			for _, e := range corpus {
				for _, s := range e.Secrets {
					if strings.Contains(sent, s) {
						t.Errorf("%s: secret %q reached the provider", e.Kind, s)
					}
				}
			}
		})
	}
}

type countingMetrics struct {
	mu         sync.Mutex
	calls      []string // component/provider/outcome
	redactions int
}

func (m *countingMetrics) RecordAIModelCall(component, provider, outcome string, _, _ int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, component+"/"+provider+"/"+outcome)
}

func (m *countingMetrics) RecordAIPromptRedactions(_ string, n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.redactions += n
}

type recordingAudit struct {
	mu             sync.Mutex
	started, ended []model.AuditedCall
}

func (a *recordingAudit) CallStarted(_ context.Context, c *model.AuditedCall) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.started = append(a.started, *c)
	return nil
}

func (a *recordingAudit) CallEnded(_ context.Context, c *model.AuditedCall) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ended = append(a.ended, *c)
	return nil
}

// The model.Option values given to NewEmbeddingProvider and NewModule reach
// the instrument wrapper: one counted call with its redactions, and an
// audit start and end row, under the component "rag".
func TestNewEmbeddingProvider_MetricsAndAudit(t *testing.T) {
	corpus, err := redacttest.Corpus()
	if err != nil {
		t.Fatal(err)
	}
	wantProvider := map[string]string{"openai": model.ProviderOpenAI, "voyageai": model.ProviderVoyage, "ollama": model.ProviderOllama}
	build := map[string]func(rag.Config, ...model.Option) (rag.EmbeddingProvider, error){
		"NewEmbeddingProvider": rag.NewEmbeddingProvider,
		"NewModule": func(c rag.Config, opts ...model.Option) (rag.EmbeddingProvider, error) {
			m, err := rag.NewModule(c, opts...)
			if err != nil {
				return nil, err
			}
			return moduleEmbedder{m}, nil
		},
	}
	for via, newProvider := range build {
		for _, provider := range configProviders {
			t.Run(via+"/"+provider, func(t *testing.T) {
				srv, _ := fakeEmbedAPI(t)
				metrics, audit := &countingMetrics{}, &recordingAudit{}
				p, err := newProvider(rag.Config{EmbeddingProvider: provider, APIKey: "k", Model: "m", BaseURL: srv.URL},
					model.WithMetrics(metrics), model.WithAudit(audit))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := p.GenerateEmbedding(context.Background(), corpus[0].Text); err != nil {
					t.Fatalf("embed: %v", err)
				}
				want := rag.Component + "/" + wantProvider[provider] + "/ok"
				if len(metrics.calls) != 1 || metrics.calls[0] != want {
					t.Errorf("metrics calls = %v, want [%s]", metrics.calls, want)
				}
				if metrics.redactions < 1 {
					t.Errorf("metrics redactions = %d, want at least 1", metrics.redactions)
				}
				if len(audit.started) != 1 || len(audit.ended) != 1 {
					t.Fatalf("audit rows: %d started, %d ended, want 1 and 1", len(audit.started), len(audit.ended))
				}
				end := audit.ended[0]
				if end.Component != rag.Component || end.Provider != wantProvider[provider] || end.Model != "m" || end.Outcome != "ok" || end.RedactionCount < 1 || end.TokensIn != 1 {
					t.Errorf("audit end row = %+v", end)
				}
			})
		}
	}
}

// moduleEmbedder embeds through a Module: AddDocument for one text.
type moduleEmbedder struct{ m *rag.Module }

func (e moduleEmbedder) GenerateEmbedding(ctx context.Context, text string) ([]float32, error) {
	return nil, e.m.AddDocument(ctx, "doc", text, nil)
}

func (e moduleEmbedder) GenerateEmbeddings(ctx context.Context, texts []string) ([][]float32, error) {
	panic("not used")
}
