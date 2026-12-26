# Getting Started

## Install
```bash
go get github.com/philipsahli/innominatus-ai-sdk
```

## Setup
```bash
export ANTHROPIC_API_KEY="your-key"
```

## Use
```go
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
fmt.Println(result.Analysis.PrimaryLanguage)
```

`LLM.Provider` is `anthropic`, `openai` or `ollama`. To call a model without the facade, use `pkg/model` directly; see the README.

See [README.md](../README.md) for the package list.
