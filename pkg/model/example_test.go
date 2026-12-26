package model_test

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"

	"github.com/philipsahli/innominatus-ai-sdk/pkg/model"
)

// The README's pkg/model example. A test server stands in for the
// Anthropic API so the example runs without a key or network; real code
// passes model.DefaultAnthropicBaseURL.
func ExampleNewAnthropic() {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5",
			"content":[{"type":"text","text":"Use 2 replicas."}],
			"stop_reason":"end_turn","usage":{"input_tokens":12,"output_tokens":5}}`)
	}))
	defer srv.Close()

	ctx := context.Background()
	m := model.Instrument(model.NewAnthropic("your-api-key", srv.URL, "claude-sonnet-5-5"), "example")

	reply, err := m.Call(ctx, model.Request{
		System:    "You size Kubernetes workloads.",
		Turns:     []model.Turn{{Role: "user", Text: "How many replicas for a small web shop?"}},
		MaxTokens: 256,
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(reply.Text)
	// Output: Use 2 replicas.
}
