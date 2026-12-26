# innominatus AI SDK

Go packages for calling language models from platform tooling: one interface over several model providers, credential redaction for prompts, and test helpers that pin the requests a feature sends.

## Packages

| Package | What it does |
|---|---|
| [`pkg/model`](pkg/model/) | One `Model` interface with Anthropic, Bedrock, OpenAI-compatible, Ollama, GitHub Copilot and replay backends. `Loop` for retries and tool rounds, `Budget` for token limits, `Guard` for a provider allowlist, `Instrument` for redaction, tracing, metrics and an audit hook. `Embedder` with Ollama, OpenAI and Voyage AI backends |
| [`pkg/redact`](pkg/redact/) | Removes credentials from prompts and log lines: known values, token and key patterns, credential-named fields, Terraform defaults. `pkg/redact/redacttest` has a corpus of fake secrets to test your own prompt path |
| [`pkg/llmtest`](pkg/llmtest/) | Golden-request tests: a scripted backend records every request a feature sends and compares it with a file under `testdata/ai-requests` |
| [`pkg/platformai`](pkg/platformai/) | Facade over two modules: `codemapping` (detects languages, frameworks and dependencies in a repo and asks the model for a platform config) and `rag` (embeddings, in-memory vector store, retriever, `ChunkDocument`) |

## Installation

```bash
go get github.com/philipsahli/innominatus-ai-sdk
```

## Call a model

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/philipsahli/innominatus-ai-sdk/pkg/model"
)

func main() {
	ctx := context.Background()

	// Instrument redacts the prompt before it leaves the process.
	m := model.Instrument(
		model.NewAnthropic(os.Getenv("ANTHROPIC_API_KEY"), model.DefaultAnthropicBaseURL, "claude-sonnet-5-5"),
		"my-tool",
	)

	reply, err := m.Call(ctx, model.Request{
		System:    "You size Kubernetes workloads.",
		Turns:     []model.Turn{{Role: "user", Text: "How many replicas for a small web shop?"}},
		MaxTokens: 256,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(reply.Text)
}
```

`ExampleNewAnthropic` in `pkg/model/example_test.go` runs the same code against a test server.

## Analyze a repository

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/philipsahli/innominatus-ai-sdk/pkg/platformai"
	"github.com/philipsahli/innominatus-ai-sdk/pkg/platformai/codemapping"
)

func main() {
	ctx := context.Background()

	sdk, err := platformai.New(ctx, &platformai.Config{
		LLM: platformai.LLMConfig{
			Provider: "anthropic",
			APIKey:   os.Getenv("ANTHROPIC_API_KEY"),
			Model:    "claude-sonnet-5-5",
		},
	})
	if err != nil {
		log.Fatal(err)
	}

	result, err := sdk.CodeMapping().Analyze(ctx, codemapping.AnalyzeRequest{
		RepoPath: "/path/to/repo",
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Language: %s, Framework: %s\n",
		result.Analysis.PrimaryLanguage,
		result.Analysis.DetectedFramework)
}
```

## Documentation

- [Getting started](docs/getting-started.md)
- [Development](docs/development.md)
- [Examples](examples/)
- [Changelog](CHANGELOG.md)
