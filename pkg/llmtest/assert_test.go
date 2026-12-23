package llmtest_test

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/philipsahli/innominatus-ai-sdk/pkg/llmtest"
	"github.com/philipsahli/innominatus-ai-sdk/pkg/model"
)

// recorder is a testing.TB that keeps Assert's failures instead of
// failing the test. Fatal stops the goroutine like testing.T does, so
// Assert does not run past it.
type recorder struct {
	testing.TB
	mu    sync.Mutex
	fatal bool
	msgs  []string
}

func (r *recorder) Helper() {}

func (r *recorder) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}

func (r *recorder) Fatal(args ...any) {
	r.mu.Lock()
	r.msgs = append(r.msgs, fmt.Sprint(args...))
	r.fatal = true
	r.mu.Unlock()
	runtime.Goexit()
}

func (r *recorder) Fatalf(format string, args ...any) { r.Fatal(fmt.Sprintf(format, args...)) }

// assertInto runs b.Assert against a recorder and returns it once Assert
// has returned or called Fatal.
func assertInto(t *testing.T, b *llmtest.Backend, name string) *recorder {
	t.Helper()
	r := &recorder{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		b.Assert(r, name)
	}()
	<-done
	return r
}

// setUpdate sets -update-ai-requests for the rest of the test, so the
// tests behave the same whether or not the suite runs with the flag.
func setUpdate(t *testing.T, on bool) {
	t.Helper()
	f := flag.Lookup("update-ai-requests")
	if f == nil {
		t.Fatal("flag -update-ai-requests is not registered")
	}
	old := f.Value.String()
	if err := f.Value.Set(fmt.Sprint(on)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Value.Set(old) })
}

// backendWith returns a backend that got one instrumented call per text.
func backendWith(t *testing.T, texts ...string) *llmtest.Backend {
	t.Helper()
	replies := make([]model.Reply, len(texts))
	for i := range replies {
		replies[i] = model.Reply{Text: "{}", Stop: model.StopEnd}
	}
	b := llmtest.New(replies...)
	ctx := model.WithPromptVersion(context.Background(), "assert-v1")
	for _, text := range texts {
		if _, err := b.Model().Call(ctx, model.Request{
			System:    "You answer in JSON.",
			Turns:     []model.Turn{{Role: "user", Text: text}},
			MaxTokens: 32,
		}); err != nil {
			t.Fatal(err)
		}
	}
	return b
}

func goldenPath(name string) string {
	return filepath.Join("testdata", "ai-requests", name+".json")
}

type goldenFile struct {
	Calls []llmtest.Call `json:"calls"`
	Extra map[string]any `json:"extra"`
}

func readGolden(t *testing.T, name string) (string, goldenFile) {
	t.Helper()
	data, err := os.ReadFile(goldenPath(name)) // #nosec G304 -- path under the test's temp dir
	if err != nil {
		t.Fatal(err)
	}
	var f goldenFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatalf("golden file is not JSON: %v", err)
	}
	return string(data), f
}

func writeGolden(t *testing.T, b *llmtest.Backend, name string) {
	t.Helper()
	setUpdate(t, true)
	b.Assert(t, name)
	setUpdate(t, false)
}

// With -update-ai-requests, Assert writes the golden file, and the same
// calls then pass Assert without the flag.
func TestAssert_UpdateWritesFileThatAssertAccepts(t *testing.T) {
	t.Chdir(t.TempDir())
	writeGolden(t, backendWith(t, "first"), "upd")

	_, f := readGolden(t, "upd")
	if len(f.Calls) != 1 || f.Calls[0].PromptVersion != "assert-v1" || f.Calls[0].PromptHash == "" {
		t.Fatalf("written calls = %+v, want one with version assert-v1 and a hash", f.Calls)
	}
	if f.Calls[0].Request.Turns[0].Text != "first" || len(f.Calls[0].AnthropicBody) == 0 {
		t.Errorf("written call = %+v, want the request and its anthropic body", f.Calls[0])
	}

	if r := assertInto(t, backendWith(t, "first"), "upd"); len(r.msgs) != 0 {
		t.Errorf("Assert after update failed: %q", r.msgs)
	}
}

func TestAssert_MissingFileFailsWithRerunHint(t *testing.T) {
	t.Chdir(t.TempDir())
	setUpdate(t, false)
	r := assertInto(t, backendWith(t, "first"), "missing")
	if !r.fatal || len(r.msgs) != 1 {
		t.Fatalf("fatal = %v, msgs = %q; want one fatal message", r.fatal, r.msgs)
	}
	for _, want := range []string{goldenPath("missing"), "run with -update-ai-requests to create it"} {
		if !strings.Contains(r.msgs[0], want) {
			t.Errorf("message %q does not contain %q", r.msgs[0], want)
		}
	}
}

// A backend with no calls fails, also with -update-ai-requests, and
// writes no golden file.
func TestAssert_NoCallsFailsAndWritesNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	setUpdate(t, true)
	r := assertInto(t, llmtest.New(), "empty")
	if !r.fatal || len(r.msgs) != 1 || !strings.Contains(r.msgs[0], "received no call") {
		t.Fatalf("fatal = %v, msgs = %q; want fatal 'received no call'", r.fatal, r.msgs)
	}
	if _, err := os.Stat(goldenPath("empty")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("golden file was written (stat err = %v)", err)
	}
}

// A changed request fails without stopping the test, and the message
// names the file, the rerun flag and the first differing line with two
// lines of context before it.
func TestAssert_ChangedRequestShowsFirstDifference(t *testing.T) {
	t.Chdir(t.TempDir())
	writeGolden(t, backendWith(t, "first"), "changed")
	golden, _ := readGolden(t, "changed")

	r := assertInto(t, backendWith(t, "second"), "changed")
	if r.fatal || len(r.msgs) != 1 {
		t.Fatalf("fatal = %v, msgs = %q; want one non-fatal error", r.fatal, r.msgs)
	}
	msg := r.msgs[0]
	for _, want := range []string{goldenPath("changed"), "rerun with -update-ai-requests", "prompt_hash"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message does not contain %q:\n%s", want, msg)
		}
	}

	// The prompt hash depends on the turn text, so it is the first line
	// that differs.
	lines := strings.Split(golden, "\n")
	n := -1
	for i, l := range lines {
		if strings.Contains(l, `"prompt_hash"`) {
			n = i
			break
		}
	}
	if n < 2 {
		t.Fatalf("no prompt_hash line with two lines before it in:\n%s", golden)
	}
	if !strings.Contains(msg, fmt.Sprintf("first difference at line %d:\n", n+1)) {
		t.Errorf("message does not name line %d:\n%s", n+1, msg)
	}
	context := "  " + lines[n-2] + "\n  " + lines[n-1] + "\n- " + lines[n] + "\n"
	if !strings.Contains(msg, context) {
		t.Errorf("message does not show context and want line\n%s\nin:\n%s", context, msg)
	}
	if !hasLine(msg, "+ ", `"prompt_hash"`) {
		t.Errorf("message has no got line with the new prompt_hash:\n%s", msg)
	}
}

// When the golden file has fewer calls than the backend got, the extra
// call shows up as got lines; with more calls, the missing one shows up
// as want lines.
func TestAssert_DiffShowsAddedAndRemovedCall(t *testing.T) {
	t.Run("want shorter than got", func(t *testing.T) {
		t.Chdir(t.TempDir())
		writeGolden(t, backendWith(t, "first"), "calls")
		r := assertInto(t, backendWith(t, "first", "first"), "calls")
		if r.fatal || len(r.msgs) != 1 {
			t.Fatalf("fatal = %v, msgs = %q", r.fatal, r.msgs)
		}
		if !hasLine(r.msgs[0], "+ ", `"prompt_version"`) || hasLine(r.msgs[0], "- ", `"prompt_version"`) {
			t.Errorf("diff does not show the added call as got lines only:\n%s", r.msgs[0])
		}
	})
	t.Run("got shorter than want", func(t *testing.T) {
		t.Chdir(t.TempDir())
		writeGolden(t, backendWith(t, "first", "first"), "calls")
		r := assertInto(t, backendWith(t, "first"), "calls")
		if r.fatal || len(r.msgs) != 1 {
			t.Fatalf("fatal = %v, msgs = %q", r.fatal, r.msgs)
		}
		if !hasLine(r.msgs[0], "- ", `"prompt_version"`) || hasLine(r.msgs[0], "+ ", `"prompt_version"`) {
			t.Errorf("diff does not show the removed call as want lines only:\n%s", r.msgs[0])
		}
	})
}

func hasLine(msg, prefix, part string) bool {
	for _, l := range strings.Split(msg, "\n") {
		if strings.HasPrefix(l, prefix) && strings.Contains(l, part) {
			return true
		}
	}
	return false
}

// Raw records calls without Instrument: no prompt hash or version, no
// redaction, and the same script.
func TestRaw_RecordsCallWithoutHash(t *testing.T) {
	b := llmtest.New(model.Reply{Text: "raw reply", Stop: model.StopEnd})
	m := b.Raw()
	if p, n := m.Name(); p != "golden" || n != llmtest.ModelName {
		t.Errorf("Name() = %q, %q", p, n)
	}
	ctx := model.WithPromptVersion(context.Background(), "raw-v1")
	rep, err := m.Call(ctx, model.Request{Turns: []model.Turn{{Role: "user", Text: "password=hunter2-very-secret"}}, MaxTokens: 8})
	if err != nil || rep.Text != "raw reply" {
		t.Fatalf("Call = %q, %v", rep.Text, err)
	}
	var ce *model.CallError
	if _, err := m.Call(ctx, model.Request{}); !errors.As(err, &ce) || ce.Class != model.Bad {
		t.Errorf("call past the script: err = %v, want a Bad CallError", err)
	}

	t.Chdir(t.TempDir())
	writeGolden(t, b, "raw")
	_, f := readGolden(t, "raw")
	if len(f.Calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(f.Calls))
	}
	c := f.Calls[0]
	if c.PromptHash != "" || c.PromptVersion != "" || c.Caller != "" || c.Via != "" {
		t.Errorf("raw call = %+v, want no hash, version, caller or via", c)
	}
	if c.Request.Turns[0].Text != "password=hunter2-very-secret" {
		t.Errorf("raw call text = %q, want it unchanged", c.Request.Turns[0].Text)
	}
}

// Extra values appear in the golden file; a later value for the same key
// replaces the earlier one.
func TestExtra_WrittenToGoldenFile(t *testing.T) {
	b := backendWith(t, "first")
	b.Extra("stored_hash", "abc")
	b.Extra("count", 1)
	b.Extra("count", 2)

	t.Chdir(t.TempDir())
	writeGolden(t, b, "extra")
	_, f := readGolden(t, "extra")
	if f.Extra["stored_hash"] != "abc" || f.Extra["count"] != float64(2) || len(f.Extra) != 2 {
		t.Errorf("extra = %v, want stored_hash=abc count=2", f.Extra)
	}

	b2 := backendWith(t, "first")
	b2.Extra("stored_hash", "changed")
	b2.Extra("count", 2)
	r := assertInto(t, b2, "extra")
	if len(r.msgs) != 1 || !hasLine(r.msgs[0], "+ ", `"changed"`) {
		t.Errorf("changed extra value not reported: %q", r.msgs)
	}
}
