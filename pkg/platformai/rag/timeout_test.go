package rag

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/philipsahli/innominatus-ai-sdk/pkg/model"
)

// slowServer answers every request after delay.
func slowServer(t *testing.T, delay time.Duration) *httptest.Server {
	t.Helper()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(delay):
		case <-release:
			return
		}
		if r.URL.Path == "/api/embed" {
			_, _ = io.WriteString(w, `{"embeddings":[[1,0]]}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"index":0,"embedding":[1,0]}]}`)
	}))
	t.Cleanup(srv.Close)
	// Cleanups run last first: the handler returns before Close waits.
	t.Cleanup(func() { close(release) })
	return srv
}

// A configured Config.Timeout ends a slow call as Busy; a zero one does
// not mean "no time at all" (the 30s default itself is too long to wait
// for in a test).
func TestNewEmbeddingProvider_Timeout(t *testing.T) {
	for _, provider := range []string{"voyageai", "openai", "ollama"} {
		t.Run(provider+"/configured value is used", func(t *testing.T) {
			srv := slowServer(t, 2*time.Second)
			p, err := NewEmbeddingProvider(Config{EmbeddingProvider: provider, APIKey: "k", BaseURL: srv.URL, Timeout: 50 * time.Millisecond})
			if err != nil {
				t.Fatal(err)
			}
			began := time.Now()
			_, err = p.GenerateEmbedding(context.Background(), "x")
			if ce := model.AsCallError(err); ce == nil || ce.Class != model.Busy {
				t.Fatalf("error = %v, want a Busy *model.CallError", err)
			}
			if d := time.Since(began); d > time.Second {
				t.Errorf("call took %v, want about 50ms", d)
			}
		})
		t.Run(provider+"/zero keeps a default", func(t *testing.T) {
			srv := slowServer(t, 100*time.Millisecond)
			p, err := NewEmbeddingProvider(Config{EmbeddingProvider: provider, APIKey: "k", BaseURL: srv.URL})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.GenerateEmbedding(context.Background(), "x"); err != nil {
				t.Fatalf("GenerateEmbedding: %v", err)
			}
		})
	}
}
