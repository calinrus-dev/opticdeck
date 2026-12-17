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

	skill := []byte("# Vassago skill\n")
	exe := "/home/user/.local/bin/vassago"

	st, err := processSetupClient(home, "antigravity", exe, skill, false, false, false)
	if err != nil || !st.Configured || !st.Changed || !st.SkillReady {
		t.Fatalf("antigravity setup failed: %+v err=%v", st, err)
	}
	raw, _ := os.ReadFile(agCfg)
	var parsed map[string]map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["mcpServers"]["context7"] == nil || parsed["mcpServers"]["vassago"] == nil {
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
	if !strings.Contains(string(codexBody), "[mcp_servers.vassago]") || !strings.Contains(string(codexBody), `model = "gpt-6.1-sol"`) {
		t.Fatalf("codex config unexpected: %s", codexBody)
	}

	stOC, err := processSetupClient(home, "opencode", exe, nil, false, false, false)
	if err != nil || !stOC.Configured || !stOC.Changed {
		t.Fatalf("opencode setup failed: %+v err=%v", stOC, err)
	}
}

func TestSetupPreservesClientOptionsAndLegacyAlias(t *testing.T) {
	for _, tc := range []struct{ name, relative, body string }{
		{"codex", ".codex/config.toml", "[mcp_servers.opticdeck] # local\ncommand = \"opticdeck\"\nargs = [\"mcp\"]\n"},
		{"claude", ".claude.json", `{"mcpServers":{"opticdeck":{"command":"opticdeck","args":["mcp","--state-dir","custom"]}}}`},
		{"opencode", ".config/opencode/opencode.json", `{"mcp":{"vassago":{"command":["vassago","mcp"],"enabled":false}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, tc.relative)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			st, err := processSetupClient(home, tc.name, "vassago", nil, false, false, true)
			if err != nil || !st.Configured || st.Changed {
				t.Fatalf("existing config: %+v %v", st, err)
			}
			after, err := os.ReadFile(path)
			if err != nil || string(after) != tc.body {
				t.Fatal("existing server changed")
			}
		})
	}
}

func TestSetupOnlyUsesIntendedSkill(t *testing.T) {
	root := t.TempDir()
	t.Chdir(t.TempDir())
	if err := os.WriteFile("SKILL.md", []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(root, "bin", "vassago")
	if got, err := loadSkillContent("", exe); err != nil || got != nil {
		t.Fatalf("unexpected skill %q %v", got, err)
	}
	path := filepath.Join(root, "share", "vassago", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("installed"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := loadSkillContent("", exe); err != nil || string(got) != "installed" {
		t.Fatalf("installed skill %q %v", got, err)
	}
	if _, err := loadSkillContent("missing.md", exe); err == nil {
		t.Fatal("missing override silently ignored")
	}
}

func TestSetupRejectsInvalidConfigWithoutReplacingIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mcp.json")
	for _, body := range []string{"null", `{"mcpServers":[]}`, "{"} {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := configureJSONMCP("cursor", path, "mcpServers", true, "", nil, "vassago", false, false, true); err == nil {
			t.Fatal("unexpected success")
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != body {
			t.Fatal("invalid configuration overwritten")
		}
	}
}
