package rag_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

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
