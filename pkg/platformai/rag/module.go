package rag

import (
	"context"
	"fmt"

	"github.com/philipsahli/innominatus-ai-sdk/pkg/model"
)

// Module provides RAG functionality
type Module struct {
	config    Config
	embedder  EmbeddingProvider
	store     VectorStore
	retriever *Retriever
	// indexer embeds documents; nil means retriever does (one embedder).
	indexer *Retriever
}

// adder is the retriever that embeds documents.
func (m *Module) adder() *Retriever {
	if m.indexer != nil {
		return m.indexer
	}
	return m.retriever
}

// NewModule creates a RAG module on an in-memory store. Its embedder comes
// from NewEmbeddingProvider(config, opts...), so documents and queries are
// redacted, traced, counted and audited as that function describes.
func NewModule(config Config, opts ...model.Option) (*Module, error) {
	embedder, err := NewEmbeddingProvider(config, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create embedding provider: %w", err)
	}

	// Create vector store
	store := NewInMemoryVectorStore()

	// Create retriever
	retriever := NewRetriever(embedder, store)

	return &Module{
		config:    config,
		embedder:  embedder,
		store:     store,
		retriever: retriever,
	}, nil
}

// AddDocument adds a single document to the knowledge base
func (m *Module) AddDocument(ctx context.Context, id, content string, metadata map[string]string) error {
	return m.adder().AddDocument(ctx, id, content, metadata)
}

// AddDocuments adds multiple documents to the knowledge base. Documents with
// a non-empty Embedding keep it; the rest are embedded in one batch call.
func (m *Module) AddDocuments(ctx context.Context, docs []Document) error {
	return m.adder().addDocuments(ctx, docs)
}

// Retrieve retrieves relevant documents for a query
func (m *Module) Retrieve(ctx context.Context, req RetrieveRequest) (*RetrieveResponse, error) {
	return m.retriever.Retrieve(ctx, req)
}

// Query retrieves documents and returns formatted context
func (m *Module) Query(ctx context.Context, query string, topK int) (string, error) {
	resp, err := m.Retrieve(ctx, RetrieveRequest{
		Query: query,
		TopK:  topK,
	})
	if err != nil {
		return "", err
	}
	return resp.Context, nil
}

// GetDocument retrieves a document by ID
func (m *Module) GetDocument(ctx context.Context, id string) (*Document, error) {
	return m.store.Get(ctx, id)
}

// DeleteDocument removes a document by ID
func (m *Module) DeleteDocument(ctx context.Context, id string) error {
	return m.store.Delete(ctx, id)
}

// Count returns the total number of documents in the knowledge base
func (m *Module) Count(ctx context.Context) (int, error) {
	return m.store.Count(ctx)
}
