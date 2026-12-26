package rag_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/philipsahli/innominatus-ai-sdk/pkg/platformai/rag"
)

func TestChunkDocument(t *testing.T) {
	tests := []struct {
		name       string
		content    string
		config     rag.ChunkConfig
		wantChunks int
		wantMaxLen int
	}{
		{
			name:       "small document - no chunking",
			content:    "This is a small document.",
			config:     rag.ChunkConfig{MaxChunkSize: 100, Overlap: 10},
			wantChunks: 1,
			wantMaxLen: 100,
		},
		{
			name:       "exact boundary - no chunking",
			content:    "12345",
			config:     rag.ChunkConfig{MaxChunkSize: 5, Overlap: 1},
			wantChunks: 1,
			wantMaxLen: 5,
		},
		{
			name:       "needs chunking - simple split",
			content:    "This is first part. This is second part. This is third part here.",
			config:     rag.ChunkConfig{MaxChunkSize: 30, Overlap: 5},
			wantChunks: 3,
			wantMaxLen: 35,
		},
		{
			name:       "large document with default config",
			content:    generateLargeDocument(10000),
			config:     rag.DefaultChunkConfig(),
			wantChunks: 3, // ~10000 / 4000 with overlap
			wantMaxLen: 4200,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chunks := rag.ChunkDocument(tt.content, tt.config)

			if len(chunks) < tt.wantChunks-1 || len(chunks) > tt.wantChunks+2 {
				t.Errorf("rag.ChunkDocument() got %d chunks, want ~%d", len(chunks), tt.wantChunks)
			}

			for i, chunk := range chunks {
				if len(chunk) > tt.wantMaxLen {
					t.Errorf("Chunk %d exceeds max length: got %d, want <= %d", i, len(chunk), tt.wantMaxLen)
				}
			}
		})
	}
}

func generateLargeDocument(size int) string {
	sentences := []string{
		"This is a test sentence for chunking. ",
		"The quick brown fox jumps over the lazy dog. ",
		"Embedding models have token limits. ",
		"Documents need to be split into smaller chunks. ",
	}
	var result string
	for len(result) < size {
		result += sentences[len(result)%len(sentences)]
	}
	return result[:size]
}

func TestChunkDocument_EmptyInput(t *testing.T) {
	chunks := rag.ChunkDocument("", rag.DefaultChunkConfig())
	if len(chunks) != 0 {
		t.Errorf("rag.ChunkDocument() with empty input should return empty slice, got %d chunks", len(chunks))
	}
}

func TestChunkDocument_PreservesContent(t *testing.T) {
	content := "Line 1. Line 2. Line 3. Line 4. Line 5."
	config := rag.ChunkConfig{MaxChunkSize: 20, Overlap: 5}

	chunks := rag.ChunkDocument(content, config)

	// Verify no content is lost (accounting for overlap)
	combined := ""
	for i, chunk := range chunks {
		if i == 0 {
			combined = chunk
		} else {
			// Find overlap and append only new content
			combined = combined + chunk[config.Overlap:]
		}
	}

	// The combined content should contain all original content
	if len(combined) < len(content)-10 { // Allow small margin for boundary effects
		t.Errorf("Content may have been lost: original %d bytes, combined %d bytes", len(content), len(combined))
	}
}

func TestDefaultChunkConfig(t *testing.T) {
	config := rag.DefaultChunkConfig()

	if config.MaxChunkSize <= 0 {
		t.Error("rag.DefaultChunkConfig() MaxChunkSize should be positive")
	}

	if config.Overlap < 0 || config.Overlap >= config.MaxChunkSize {
		t.Errorf("rag.DefaultChunkConfig() Overlap should be >= 0 and < MaxChunkSize, got %d", config.Overlap)
	}

	// Verify it's suitable for nomic-embed-text (8192 tokens ~= 32K chars)
	if config.MaxChunkSize > 8000 {
		t.Errorf("rag.DefaultChunkConfig() MaxChunkSize too large for embedding models: %d", config.MaxChunkSize)
	}
}

func TestChunkDocument_MultiByteText_NeverSplitsACharacter(t *testing.T) {
	// "ü" and "€" are 2 and 3 bytes, so a byte limit lands inside them.
	content := strings.Repeat("Grüße kosten 5€ ", 200)
	for _, size := range []int{7, 10, 31, 100} {
		chunks := rag.ChunkDocument(content, rag.ChunkConfig{MaxChunkSize: size, Overlap: 3})
		if len(chunks) < 2 {
			t.Fatalf("size %d: got %d chunks, want several", size, len(chunks))
		}
		for i, c := range chunks {
			if !utf8.ValidString(c) {
				t.Errorf("size %d: chunk %d is not valid UTF-8: %q", size, i, c)
			}
			if len(c) > size {
				t.Errorf("size %d: chunk %d has %d bytes", size, i, len(c))
			}
		}
	}
}
