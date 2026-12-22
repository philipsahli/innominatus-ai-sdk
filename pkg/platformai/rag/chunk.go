package rag

import (
	"strings"
	"unicode/utf8"
)

// ChunkConfig sets how ChunkDocument splits a document.
type ChunkConfig struct {
	MaxChunkSize int // most bytes per chunk
	Overlap      int // bytes the next chunk repeats from the end of the one before
}

// DefaultChunkConfig keeps chunks well inside an 8192-token embedding context
// (nomic-embed-text, text-embedding-3-*): 4000 bytes are about 1000 tokens of
// English, so code and other languages still fit.
func DefaultChunkConfig() ChunkConfig {
	return ChunkConfig{
		MaxChunkSize: 4000,
		Overlap:      200,
	}
}

// ChunkDocument splits content into chunks of at most config.MaxChunkSize
// bytes for embedding. It breaks at the last paragraph, sentence or line end
// in the back three quarters of a chunk, else at the size limit, and never
// inside a UTF-8 character. Chunks are trimmed; empty input gives nil.
func ChunkDocument(content string, config ChunkConfig) []string {
	content = strings.TrimSpace(content)
	if len(content) == 0 {
		return nil
	}
	if len(content) <= config.MaxChunkSize {
		return []string{content}
	}

	var chunks []string
	start := 0

	for start < len(content) {
		end := start + config.MaxChunkSize
		if end >= len(content) {
			if chunk := strings.TrimSpace(content[start:]); len(chunk) > 0 {
				chunks = append(chunks, chunk)
			}
			break
		}
		end = runeStartAtOrBefore(content, start, end)

		searchArea := content[start:end]
		breakIdx := -1
		if idx := strings.LastIndex(searchArea, "\n\n"); idx > config.MaxChunkSize/4 {
			breakIdx = idx + 2
		} else if idx := strings.LastIndex(searchArea, ". "); idx > config.MaxChunkSize/4 {
			breakIdx = idx + 2
		} else if idx := strings.LastIndex(searchArea, "\n"); idx > config.MaxChunkSize/4 {
			breakIdx = idx + 1
		}
		if breakIdx > 0 {
			end = start + breakIdx
		}

		if chunk := strings.TrimSpace(content[start:end]); len(chunk) > 0 {
			chunks = append(chunks, chunk)
		}

		newStart := runeStartAtOrAfter(content, end-config.Overlap)
		if newStart <= start {
			// Overlap as large as the chunk would never move forward.
			newStart = end
		}
		start = newStart
	}

	return chunks
}

// runeStartAtOrBefore moves i back to the first byte of a UTF-8 character.
// If that would leave the chunk empty (MaxChunkSize under one character), it
// keeps i.
func runeStartAtOrBefore(s string, start, i int) int {
	j := i
	for j > start && !utf8.RuneStart(s[j]) {
		j--
	}
	if j == start {
		return i
	}
	return j
}

// runeStartAtOrAfter moves i forward to the first byte of a UTF-8 character.
func runeStartAtOrAfter(s string, i int) int {
	if i < 0 {
		return 0
	}
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return i
}
