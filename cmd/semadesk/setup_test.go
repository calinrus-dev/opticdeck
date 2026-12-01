package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupConfiguresAllJSONAndTOMLClientsSafely(t *testing.T) {
	home := t.TempDir()
	// Pre-populate Antigravity config with another MCP server to verify preservation.
	agDir := filepath.Join(home, ".gemini", "config")
	if err := os.MkdirAll(agDir, 0700); err != nil {
		t.Fatal(err)
	}
	agCfg := filepath.Join(agDir, "mcp_config.json")
	if err := os.WriteFile(agCfg, []byte(`{"mcpServers":{"context7":{"command":"npx"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	// Pre-populate Codex config.toml.
	codexDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(codexDir, 0700); err != nil {
		t.Fatal(err)
	}
	codexCfg := filepath.Join(codexDir, "config.toml")
	if err := os.WriteFile(codexCfg, []byte("model = \"gpt-6.1-sol\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// Pre-populate OpenCode dir.
	ocDir := filepath.Join(home, ".config", "opencode")
	if err := os.MkdirAll(ocDir, 0700); err != nil {
		t.Fatal(err)
	}

	skill := []byte("# OpticDeck skill\n")
	exe := "/home/user/.local/bin/opticdeck"

	st, err := processSetupClient(home, "antigravity", exe, skill, false, false, false)
	if err != nil || !st.Configured || !st.Changed || !st.SkillReady {
		t.Fatalf("antigravity setup failed: %+v err=%v", st, err)
	}
	raw, _ := os.ReadFile(agCfg)
	var parsed map[string]map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["mcpServers"]["context7"] == nil || parsed["mcpServers"]["opticdeck"] == nil {
		t.Fatalf("antigravity config lost servers: %s", raw)
	}
	// Second run is idempotent.
	st2, err := processSetupClient(home, "antigravity", exe, skill, false, false, false)
	if err != nil || st2.Changed {
		t.Fatalf("antigravity setup not idempotent: %+v err=%v", st2, err)
	}

	stCodex, err := processSetupClient(home, "codex", exe, skill, false, false, false)
	if err != nil || !stCodex.Configured || !stCodex.Changed {
		t.Fatalf("codex setup failed: %+v err=%v", stCodex, err)
	}
	codexBody, _ := os.ReadFile(codexCfg)
	if !strings.Contains(string(codexBody), "[mcp_servers.opticdeck]") || !strings.Contains(string(codexBody), `model = "gpt-6.1-sol"`) {
		t.Fatalf("codex config unexpected: %s", codexBody)
	}

	stOC, err := processSetupClient(home, "opencode", exe, nil, false, false, false)
	if err != nil || !stOC.Configured || !stOC.Changed {
		t.Fatalf("opencode setup failed: %+v err=%v", stOC, err)
	}
}
