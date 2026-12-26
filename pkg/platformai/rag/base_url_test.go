package rag

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// answerLocally records each request and answers it, so the default
// public endpoints can be asserted without network access.
type answerLocally struct {
	seen func(*http.Request)
}

func (rt answerLocally) RoundTrip(r *http.Request) (*http.Response, error) {
	rt.seen(r)
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"data":[{"index":0,"embedding":[1,0]}]}`)),
		Request:    r,
	}, nil
}

// swapDefaultTransport answers every request of an http.Client without its
// own Transport (the model embedders') locally for the rest of the test.
// Tests that call it must not run in parallel.
func swapDefaultTransport(t *testing.T, seen func(*http.Request)) {
	t.Helper()
	orig := http.DefaultTransport
	http.DefaultTransport = answerLocally{seen: seen}
	t.Cleanup(func() { http.DefaultTransport = orig })
}

func TestNewEmbeddingProvider_BaseURL(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		baseURL  string
		wantURL  string
	}{
		{"voyage empty uses public API", "voyageai", "", "https://api.voyageai.com/v1/embeddings"},
		{"voyage without trailing slash", "voyageai", "http://proxy.local/voyage", "http://proxy.local/voyage/v1/embeddings"},
		{"voyage with trailing slash", "voyageai", "http://proxy.local/voyage/", "http://proxy.local/voyage/v1/embeddings"},
		{"openai empty uses public API", "openai", "", "https://api.openai.com/v1/embeddings"},
		{"openai without trailing slash", "openai", "http://proxy.local:9000", "http://proxy.local:9000/v1/embeddings"},
		{"openai with trailing slash", "openai", "http://proxy.local:9000/", "http://proxy.local:9000/v1/embeddings"},
	}
	var gotURL string
	swapDefaultTransport(t, func(r *http.Request) { gotURL = r.URL.String() })
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotURL = ""
			p, err := NewEmbeddingProvider(Config{EmbeddingProvider: tt.provider, APIKey: "k", BaseURL: tt.baseURL})
			if err != nil {
				t.Fatalf("NewEmbeddingProvider: %v", err)
			}
			if _, err := p.GenerateEmbedding(context.Background(), "hello"); err != nil {
				t.Fatalf("GenerateEmbedding: %v", err)
			}
			if gotURL != tt.wantURL {
				t.Errorf("request URL = %q, want %q", gotURL, tt.wantURL)
			}
		})
	}
}
