// Package common holds the output and artifact helpers shared by the
// verification scripts under verification/<feature>/.
package common

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// modulePath identifies the repo root: the nearest go.mod above the working
// directory that declares it. examples/* have go.mod files of their own, so
// the first go.mod found is not enough.
const modulePath = "github.com/philipsahli/innominatus-ai-sdk"

// artifactDir is docs/verification under the repo root. A fixed relative path
// wrote outside the repo when a script was started from the root
// (go run ./verification/llm).
func artifactDir() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("failed to get working directory: %w", err)
	}
	for {
		if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil && declaresModule(data) {
			return filepath.Join(dir, "docs", "verification"), nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod for %s above the working directory; run the script inside the SDK repo", modulePath)
		}
		dir = parent
	}
}

func declaresModule(goMod []byte) bool {
	for _, line := range strings.Split(string(goMod), "\n") {
		if fields := strings.Fields(line); len(fields) == 2 && fields[0] == "module" {
			return fields[1] == modulePath
		}
	}
	return false
}

// Fail prints a failure message to stderr and exits with status 1.
func Fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "❌ FAIL: "+format+"\n", args...)
	os.Exit(1)
}

// Pass prints a passed check to stdout.
func Pass(format string, args ...any) {
	fmt.Printf("✓ "+format+"\n", args...)
}

// PrintHeader prints title and an underline with one '=' per rune.
func PrintHeader(title string) {
	fmt.Println(title)
	fmt.Println(strings.Repeat("=", utf8.RuneCountInString(title)))
}

// SaveJSON writes v as indented JSON to
// docs/verification/<name>-<YYYYMMDD-HHMMSS>.json under the repo root and
// returns the absolute path.
// Artifacts hold LLM output and request data, so only the owner can read them.
func SaveJSON(name string, v any) (string, error) {
	artifactDir, err := artifactDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(artifactDir, 0o750); err != nil {
		return "", fmt.Errorf("failed to create %s: %w", artifactDir, err)
	}

	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal artifact: %w", err)
	}

	path := filepath.Join(artifactDir, fmt.Sprintf("%s-%s.json", name, time.Now().Format("20060102-150405")))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("failed to write %s: %w", path, err)
	}
	return path, nil
}
