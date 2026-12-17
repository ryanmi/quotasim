package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRootHelpSmoke(t *testing.T) {
	cmd := NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--help"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("quotasim --help failed: %v", err)
	}

	got := out.String()
	want := []string{
		"Simulate your AI plan before you pay for it.",
		"OpenCode Go",
		"OpenCode Go Plus",
		"OpenCode Console",
		"Ollama",
		"Annual",
		"payg overflow",
		"Go Teams",
		"Multi-source quality",
		"多源质量",
		"catalog-sync",
		"Artificial Analysis Coding Agent Index v2.1",
		"quality.yaml",
		"does not distribute",
		"--allow-unrated",
		"unrated",
	}
	for _, s := range want {
		if !strings.Contains(got, s) {
			t.Errorf("help output missing %q\n--- output ---\n%s", s, got)
		}
	}
}

func TestReleaseAssetsSmoke(t *testing.T) {
	root := filepath.Join("..", "..")
	checks := map[string][]string{
		"NOTICE":                    {"Apache License", "quality.yaml", "THIRD_PARTY_NOTICES"},
		"THIRD_PARTY_NOTICES":       {"github.com/spf13/cobra", "gopkg.in/yaml.v3"},
		".goreleaser.yaml":          {"project_name: quotasim", "checksums.txt", "THIRD_PARTY_NOTICES"},
		".github/workflows/ci.yml":  {"name: ci", "go-version-file: go.mod"},
		"docs/release-checklist.md": {"v0.1.0"},
		"README.md":                 {"--allow-unrated", "quality.yaml", "./NOTICE"},
	}
	for rel, want := range checks {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Errorf("release asset %s: %v", rel, err)
			continue
		}
		for _, s := range want {
			if !strings.Contains(string(data), s) {
				t.Errorf("%s missing %q", rel, s)
			}
		}
	}
	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err == nil && strings.Contains(string(readme), "ATTRIBUTION") {
		t.Errorf("README.md must not reference ATTRIBUTION")
	}
}
