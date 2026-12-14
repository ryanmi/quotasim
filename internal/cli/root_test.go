package cli

import (
	"bytes"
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
	}
	for _, s := range want {
		if !strings.Contains(got, s) {
			t.Errorf("help output missing %q\n--- output ---\n%s", s, got)
		}
	}
}
