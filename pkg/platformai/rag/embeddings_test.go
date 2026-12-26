package rag

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/philipsahli/innominatus-ai-sdk/pkg/model"
)

type embeddingClientCase struct {
	name         string
	provider     string
	defaultModel string
}

var embeddingClientCases = []embeddingClientCase{
	{name: "voyage", provider: "voyageai", defaultModel: "voyage-3"},
	{name: "openai", provider: "openai", defaultModel: "text-embedding-3-small"},
}

// startProvider builds the provider of cc against handler.
func startProvider(t *testing.T, cc embeddingClientCase, modelName string, handler http.HandlerFunc) EmbeddingProvider {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	p, err := NewEmbeddingProvider(Config{EmbeddingProvider: cc.provider, APIKey: "test-key", Model: modelName, BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestEmbeddingClientsSendRequest(t *testing.T) {
	for _, cc := range embeddingClientCases {
		for _, modelName := range []string{"", "custom-model"} {
			t.Run(cc.name+"/model="+modelName, func(t *testing.T) {
				wantModel := modelName
				if wantModel == "" {
					wantModel = cc.defaultModel
				}
				var gotBody struct {
					Input []string `json:"input"`
					Model string   `json:"model"`
				}
				p := startProvider(t, cc, modelName, func(w http.ResponseWriter, r *http.Request) {
					if r.Method != http.MethodPost {
						t.Errorf("method = %s, want POST", r.Method)
					}
					if r.URL.Path != "/v1/embeddings" {
						t.Errorf("path = %s, want /v1/embeddings", r.URL.Path)
					}
					if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
						t.Errorf("Authorization = %q, want Bearer test-key", got)
					}
					if got := r.Header.Get("Content-Type"); got != "application/json" {
						t.Errorf("Content-Type = %q, want application/json", got)
					}
					if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
						t.Errorf("decode body: %v", err)
					}
					_, _ = io.WriteString(w, `{"data":[{"index":0,"embedding":[0.1,0.2]},{"index":1,"embedding":[0.3,0.4]}]}`)
				})

				got, err := p.GenerateEmbeddings(context.Background(), []string{"one", "two"})
				if err != nil {
					t.Fatalf("GenerateEmbeddings() error = %v", err)
				}
				if len(got) != 2 || got[0][0] != 0.1 || got[0][1] != 0.2 || got[1][0] != 0.3 || got[1][1] != 0.4 {
					t.Errorf("GenerateEmbeddings() = %v", got)
				}
				if strings.Join(gotBody.Input, ",") != "one,two" || gotBody.Model != wantModel {
					t.Errorf("body = %+v, want input [one two] model %s", gotBody, wantModel)
				}
			})
		}
	}
}

// Failures are model.CallError values, so a caller tells a busy provider
// from a bad request as for model calls.
func TestEmbeddingClientsResponses(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		cancelCtx  bool
		wantClass  model.Class
		wantErr    string
		wantSingle []float32
	}{
		{name: "success", status: 200, body: `{"data":[{"index":0,"embedding":[1,2]}]}`, wantSingle: []float32{1, 2}},
		{name: "rate limited", status: 429, body: `{"error":{"message":"slow down"}}`, wantClass: model.Busy, wantErr: "slow down"},
		{name: "voyage error detail", status: 400, body: `{"detail":"bad input"}`, wantClass: model.Bad, wantErr: "bad input"},
		{name: "malformed JSON", status: 200, body: `{"data":`, wantClass: model.Bad, wantErr: "decode answer"},
		{name: "empty data", status: 200, body: `{"data":[]}`, wantClass: model.Bad, wantErr: "0 vectors for 1 texts"},
		{name: "cancelled context", status: 200, body: `{"data":[]}`, cancelCtx: true, wantClass: model.Busy},
	}

	for _, cc := range embeddingClientCases {
		for _, tt := range tests {
			t.Run(cc.name+"/"+tt.name, func(t *testing.T) {
				p := startProvider(t, cc, "", func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(tt.status)
					_, _ = io.WriteString(w, tt.body)
				})
				ctx := context.Background()
				if tt.cancelCtx {
					var cancel context.CancelFunc
					ctx, cancel = context.WithCancel(ctx)
					cancel()
				}

				single, err := p.GenerateEmbedding(ctx, "text")
				if tt.wantSingle != nil {
					if err != nil || len(single) != len(tt.wantSingle) || single[0] != tt.wantSingle[0] {
						t.Errorf("GenerateEmbedding() = %v, %v, want %v", single, err, tt.wantSingle)
					}
					return
				}
				ce := model.AsCallError(err)
				if ce == nil {
					t.Fatalf("GenerateEmbedding() error = %v, want a *model.CallError", err)
				}
				if ce.Class != tt.wantClass {
					t.Errorf("class = %v, want %v (%v)", ce.Class, tt.wantClass, err)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("GenerateEmbedding() error = %v, want containing %q", err, tt.wantErr)
				}
				if _, err := p.GenerateEmbeddings(ctx, []string{"text"}); err == nil {
					t.Errorf("GenerateEmbeddings() error = nil, want error")
				}
			})
		}
	}
}

func TestEmbeddingClientsPlaceByIndex(t *testing.T) {
	for _, cc := range embeddingClientCases {
		t.Run(cc.name, func(t *testing.T) {
			p := startProvider(t, cc, "", func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, `{"data":[{"index":2,"embedding":[3]},{"index":1,"embedding":[2]},{"index":0,"embedding":[1]}]}`)
			})
			got, err := p.GenerateEmbeddings(context.Background(), []string{"first", "second", "third"})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 3 || got[0][0] != 1 || got[1][0] != 2 || got[2][0] != 3 {
				t.Errorf("GenerateEmbeddings() = %v, want [[1] [2] [3]] (by index)", got)
			}
		})
	}
}

func TestEmbeddingClientsRejectMalformedIndexes(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{name: "missing index", body: `{"data":[{"index":0,"embedding":[1]},{"embedding":[2]}]}`, wantErr: "without an index"},
		{name: "duplicate index", body: `{"data":[{"index":0,"embedding":[1]},{"index":0,"embedding":[2]}]}`, wantErr: "index 0 twice"},
		{name: "index out of range", body: `{"data":[{"index":0,"embedding":[1]},{"index":2,"embedding":[2]}]}`, wantErr: "index 2 for 2 texts"},
		{name: "negative index", body: `{"data":[{"index":-1,"embedding":[1]},{"index":0,"embedding":[2]}]}`, wantErr: "index -1 for 2 texts"},
		{name: "null vector", body: `{"data":[{"index":0,"embedding":[1]},{"index":1,"embedding":null}]}`, wantErr: "no vector for text 1"},
		{name: "fewer than inputs", body: `{"data":[{"index":0,"embedding":[1]}]}`, wantErr: "1 vectors for 2 texts"},
		{name: "more than inputs", body: `{"data":[{"index":0,"embedding":[1]},{"index":1,"embedding":[2]},{"index":2,"embedding":[3]}]}`, wantErr: "3 vectors for 2 texts"},
	}
	for _, cc := range embeddingClientCases {
		for _, tt := range tests {
			t.Run(cc.name+"/"+tt.name, func(t *testing.T) {
				p := startProvider(t, cc, "", func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.WriteString(w, tt.body)
				})
				got, err := p.GenerateEmbeddings(context.Background(), []string{"first", "second"})
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("GenerateEmbeddings() = %v, %v, want error containing %q", got, err, tt.wantErr)
				}
				if ce := model.AsCallError(err); ce == nil || ce.Class != model.Bad {
					t.Errorf("error = %v, want a Bad *model.CallError", err)
				}
			})
		}
	}
}

func TestNewEmbeddingProvider(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		wantErr  bool
	}{
		{name: "voyageai", provider: "voyageai"},
		{name: "voyage alias", provider: "voyage"},
		{name: "openai", provider: "openai"},
		{name: "ollama", provider: "ollama"},
		{name: "unknown", provider: "cohere", wantErr: true},
		{name: "empty", provider: "", wantErr: true},
		// Anthropic has no embeddings API.
		{name: "anthropic", provider: "anthropic", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewEmbeddingProvider(Config{EmbeddingProvider: tt.provider, APIKey: "test-key", Model: "m"})
			if tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), "unsupported embedding provider: "+tt.provider) {
					t.Fatalf("NewEmbeddingProvider() error = %v, want unsupported provider", err)
				}
				return
			}
			if err != nil || p == nil {
				t.Fatalf("NewEmbeddingProvider() = %v, %v", p, err)
			}
		})
	}
}

// An ollama Config embeds through model.NewOllamaEmbedder, batch first.
func TestNewEmbeddingProvider_Ollama(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/embed" {
			t.Errorf("path = %s, want /api/embed", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"embeddings":[[1,0],[0,1]],"prompt_eval_count":4}`))
	}))
	defer srv.Close()
	p, err := NewEmbeddingProvider(Config{EmbeddingProvider: "ollama", Model: "nomic-embed-text", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	vecs, err := p.GenerateEmbeddings(context.Background(), []string{"a", "b"})
	if err != nil || len(vecs) != 2 || vecs[1][1] != 1 {
		t.Fatalf("vecs=%v err=%v", vecs, err)
	}
}

// The deprecated constructors still embed, through the same provider as
// NewEmbeddingProvider: on the public API with the old default models.
func TestDeprecatedClients(t *testing.T) {
	var gotURL, gotModel string
	swapDefaultTransport(t, func(r *http.Request) {
		gotURL = r.URL.String()
		var body struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel = body.Model
	})
	clients := map[string]struct {
		p                  EmbeddingProvider
		wantURL, wantModel string
	}{
		"voyage": {NewVoyageEmbeddingClient("k", ""), "https://api.voyageai.com/v1/embeddings", "voyage-3"},
		"openai": {NewOpenAIEmbeddingClient("k", ""), "https://api.openai.com/v1/embeddings", "text-embedding-3-small"},
	}
	for name, c := range clients {
		t.Run(name, func(t *testing.T) {
			if _, err := c.p.GenerateEmbedding(context.Background(), "hello"); err != nil {
				t.Fatal(err)
			}
			if _, err := c.p.GenerateEmbeddings(context.Background(), []string{"hello"}); err != nil {
				t.Fatal(err)
			}
			if gotURL != c.wantURL || gotModel != c.wantModel {
				t.Errorf("sent %s with model %s, want %s with %s", gotURL, gotModel, c.wantURL, c.wantModel)
			}
		})
	}
}
