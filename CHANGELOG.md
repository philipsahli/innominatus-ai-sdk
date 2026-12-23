# Changelog

All notable changes to this module. The layout follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are git tags. Entries marked **Breaking** need a code change in callers.

## [Unreleased]

## [v0.6.0] - 2026-12-22

### Added
- `rag.ChunkDocument` and `rag.ChunkConfig` (with `rag.DefaultChunkConfig`): split a document into chunks of at most `MaxChunkSize` bytes, breaking at a paragraph, sentence or line end, with `Overlap` bytes repeated. A limit that lands inside a UTF-8 character moves to the character's first byte.

### Fixed
- Verification scripts write their artifacts to `docs/verification/` under the repo root from any working directory inside the repo, instead of a fixed relative path that could point outside it.

## [v0.5.0] - 2026-12-02

### Added
- `model.Streamer`, an optional interface of a `Model`, and `model.CallStreaming`, which uses it when the model has it and otherwise calls `Call` and hands over the whole text once.
- The Anthropic backend streams over the Messages API, with its own HTTP client and `model.StreamTimeout` (10 minutes).
- `Instrument`, `Guard` and `Redacting` forward `Stream`, so a streamed call gets the same allowlist check, redaction, audit rows and metrics as `Call`.

## [v0.4.0] - 2026-12-02

### Removed
- **Breaking:** the package `pkg/platformai/llm` (the Anthropic-only client, `llm.Client`, `llm.NewClient`, `llm.Config`). Use `pkg/model` instead: `model.NewAnthropic`, `model.NewOpenAI` or `model.NewOllama` return a `model.Model`, and `model.Instrument` adds redaction, tracing and metrics.
- **Breaking:** `platformai.SDK.LLM()`. Use `SDK.Model()`, which returns a `model.Model` (nil when no provider is set).
- **Breaking:** `platformai.LLMConfig.Temperature` and `LLMConfig.Timeout`. `pkg/model` has neither; set deadlines with the context.

### Changed
- **Breaking:** `codemapping.NewModule` takes a `model.Model` instead of an `llm.Client`.
- `platformai.Config.LLM` is optional: a RAG-only configuration needs no model key. `LLMConfig.Provider` accepts `anthropic`, `openai` and `ollama`.
- `platformai.New` wraps the configured model with `model.Instrument`, so prompts are redacted before they are sent.
- The default Anthropic model is `claude-sonnet-5-5` (`platformai.DefaultAnthropicModel`), was `claude-sonnet-4-5-20250929`.

### Added
- `model.Embedder` with `model.NewOllamaEmbedder` and `model.NewOpenAIEmbedder`; `model.GuardEmbedder` and `model.InstrumentEmbedder` apply the allowlist, redaction, audit and metrics to embedding calls.
- `rag.FromEmbedder` adapts a `model.Embedder` to `rag.EmbeddingProvider`.
- `rag.NewModuleWithEmbedders` builds a module with separate embedders for documents and queries.
- `rag.NewEmbeddingProvider` accepts `ollama`.

## [v0.3.0] - 2026-12-02

### Added
- `pkg/model`: provider-neutral model calls. One `Model` interface with Anthropic, Bedrock, OpenAI-compatible, Ollama, GitHub Copilot, replay and recorder backends; `Loop` for tries with feedback and tool rounds; `Budget` and `Estimate`; `Classify` for failures; `Guard` for a provider allowlist with contract terms; `Instrument` for redaction, an OpenTelemetry span, metrics and an audit hook. `PromptHash` and `Loop.RetryTurns` are exported.
- `pkg/llmtest`: a scripted backend that records the requests a feature sends and compares them with golden files (`-update-ai-requests` regenerates them).

### Changed
- **Breaking:** `go.mod` requires Go 1.26.0, was 1.24.1 (needed by `anthropic-sdk-go` and the Copilot SDK).
- OpenTelemetry bumped to v1.47.0.

## [v0.2.0] - 2026-12-02

First tagged version.

### Added
- `pkg/redact`: removes known secret values and fixed credential patterns (tokens, keys, PEM blocks, URL passwords, JWTs, credential-named JSON fields) from log lines, plus prompt-only rules (credential assignments, Terraform variable defaults, "the password is ..." prose, high-entropy strings). `pkg/redact/redacttest` serves a corpus of fake secrets.
- Already present at this tag: `pkg/platformai` (facade and `Config`), `pkg/platformai/codemapping`, `pkg/platformai/rag` and `pkg/platformai/llm`.

[Unreleased]: https://github.com/philipsahli/innominatus-ai-sdk/compare/v0.6.0...HEAD
[v0.6.0]: https://github.com/philipsahli/innominatus-ai-sdk/compare/v0.5.0...v0.6.0
[v0.5.0]: https://github.com/philipsahli/innominatus-ai-sdk/compare/v0.4.0...v0.5.0
[v0.4.0]: https://github.com/philipsahli/innominatus-ai-sdk/compare/v0.3.0...v0.4.0
[v0.3.0]: https://github.com/philipsahli/innominatus-ai-sdk/compare/v0.2.0...v0.3.0
[v0.2.0]: https://github.com/philipsahli/innominatus-ai-sdk/releases/tag/v0.2.0
