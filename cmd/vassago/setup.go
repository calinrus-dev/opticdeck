package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/calinrus-dev/vassago/internal/kwin"
)

type setupClientStatus struct {
	Client     string `json:"client"`
	Detected   bool   `json:"detected"`
	ConfigPath string `json:"config_path"`
	Configured bool   `json:"configured"`
	SkillPath  string `json:"skill_path,omitempty"`
	SkillReady bool   `json:"skill_ready,omitempty"`
	Changed    bool   `json:"changed,omitempty"`
	Note       string `json:"note,omitempty"`
}

func setupCommand(args []string) error {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	listOnly := fs.Bool("list", false, "detect installed AI agent clients and report Vassago MCP/skill status")
	client := fs.String("client", "all", "target client: all, antigravity, claude, codex, cursor, opencode")
	printConfig := fs.Bool("print-config", false, "print a generic MCP client JSON snippet for other platforms")
	dryRun := fs.Bool("dry-run", false, "report planned changes without writing files")
	kwinRules := fs.Bool("kwin-rules", false, "also install KWin no-focus-stealing rules for the Vassago viewer")
	kwinDesktop := fs.String("desktop", "auto", "KWin virtual desktop when --kwin-rules is set")
	skillFile := fs.String("skill-file", "", "optional path to SKILL.md to install into agent skill directories")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("setup takes no positional arguments")
	}

	exe, err := resolveSetupBinary()
	if err != nil {
		return err
	}
	if *printConfig {
		snippet := map[string]any{
			"mcpServers": map[string]any{
				"vassago": map[string]any{
					"command": exe,
					"args":    []string{"mcp"},
				},
			},
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(snippet)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	skillContent, err := loadSkillContent(*skillFile, exe)
	if err != nil {
		return err
	}
	targets := []string{"antigravity", "claude", "codex", "cursor", "opencode"}
	if *client != "all" {
		if !slices.Contains(targets, *client) {
			return fmt.Errorf("unknown client %q (use all, antigravity, claude, codex, cursor, or opencode)", *client)
		}
		targets = []string{*client}
	}

	results := make([]setupClientStatus, 0, len(targets))
	for _, name := range targets {
		st, err := processSetupClient(home, name, exe, skillContent, *listOnly, *dryRun, *client != "all")
		if err != nil {
			st.Note = err.Error()
		}
		results = append(results, st)
	}

	out := map[string]any{
		"binary":  exe,
		"dry_run": *dryRun,
		"clients": results,
	}
	if *kwinRules && !*listOnly {
		if *dryRun {
			out["kwin_rules"] = "would install KWin no-focus-stealing rule"
		} else {
			desk, err := kwin.InstallRules(context.Background(), kwin.CurrentHostEnv(), *kwinDesktop)
			if err != nil {
				out["kwin_error"] = err.Error()
			} else {
				out["kwin_rules"] = map[string]any{"installed": true, "desktop_id": desk}
			}
		}
	}
	return writeJSON(os.Stdout, out)
}

func resolveSetupBinary() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		return real, nil
	}
	return exe, nil
}

func loadSkillContent(explicit, exe string) ([]byte, error) {
	// Prefer the file installed alongside this build. A working directory may
	// contain instructions for an unrelated project.
	bin := filepath.Dir(exe)
	candidates := []string{
		filepath.Join(bin, "..", "share", "vassago", "SKILL.md"),
		filepath.Join(bin, "SKILL.md"),
		filepath.Join(bin, "..", "SKILL.md"),
	}
	if explicit != "" {
		candidates = []string{explicit}
	}
	for _, p := range candidates {
		b, err := os.ReadFile(p)
		if explicit == "" && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if len(b) == 0 {
			return nil, fmt.Errorf("empty skill file: %s", p)
		}
		return b, nil
	}
	return nil, nil
}

// Preserve existing server definitions, including options such as env,
// state directory and enabled status. Both command aliases remain installed.
func readServers(path, key string) (map[string]any, map[string]any, bool, error) {
	data := map[string]any{}
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, nil, false, err
	}
	if len(strings.TrimSpace(string(b))) > 0 {
		if err := json.Unmarshal(b, &data); err != nil {
			return nil, nil, false, fmt.Errorf("parse %s: %w", path, err)
		}
		if data == nil {
			return nil, nil, false, fmt.Errorf("expected a JSON object in %s", path)
		}
	}
	value, exists := data[key]
	servers, ok := value.(map[string]any)
	if exists && !ok {
		return nil, nil, false, fmt.Errorf("expected an object for %s in %s", key, path)
	}
	if !exists {
		servers = map[string]any{}
		data[key] = servers
	}
	_, current := servers["vassago"]
	_, legacy := servers["opticdeck"]
	return data, servers, current || legacy, nil
}

func processSetupClient(home, name, exe string, skill []byte, listOnly, dryRun, explicit bool) (setupClientStatus, error) {
	switch name {
	case "antigravity":
		cfgPath := filepath.Join(home, ".gemini", "config", "mcp_config.json")
		dirExists := dirExists(filepath.Join(home, ".gemini", "config")) || dirExists(filepath.Join(home, ".gemini", "antigravity"))
		skillPath := filepath.Join(home, ".gemini", "config", "skills", "vassago", "SKILL.md")
		return configureJSONMCP(name, cfgPath, "mcpServers", dirExists, skillPath, skill, exe, listOnly, dryRun, explicit)
	case "claude":
		cfgPath := filepath.Join(home, ".claude.json")
		detected := fileExists(cfgPath) || dirExists(filepath.Join(home, ".claude"))
		skillPath := filepath.Join(home, ".claude", "skills", "vassago", "SKILL.md")
		return configureJSONMCP(name, cfgPath, "mcpServers", detected, skillPath, skill, exe, listOnly, dryRun, explicit)
	case "codex":
		cfgPath := filepath.Join(home, ".codex", "config.toml")
		detected := fileExists(cfgPath) || dirExists(filepath.Join(home, ".codex"))
		skillPath := filepath.Join(home, ".codex", "skills", "vassago", "SKILL.md")
		return configureCodexTOML(name, cfgPath, detected, skillPath, skill, exe, listOnly, dryRun, explicit)
	case "cursor":
		cfgPath := filepath.Join(home, ".cursor", "mcp.json")
		detected := dirExists(filepath.Join(home, ".cursor"))
		return configureJSONMCP(name, cfgPath, "mcpServers", detected, "", nil, exe, listOnly, dryRun, explicit)
	case "opencode":
		cfgPath := filepath.Join(home, ".config", "opencode", "opencode.json")
		detected := dirExists(filepath.Join(home, ".config", "opencode"))
		return configureOpenCodeJSON(name, cfgPath, detected, exe, listOnly, dryRun, explicit)
	default:
		return setupClientStatus{Client: name}, fmt.Errorf("unsupported client %q", name)
	}
}

func configureJSONMCP(name, cfgPath, rootKey string, detected bool, skillPath string, skill []byte, exe string, listOnly, dryRun, explicit bool) (setupClientStatus, error) {
	st := setupClientStatus{
		Client:     name,
		Detected:   detected,
		ConfigPath: cfgPath,
		SkillPath:  skillPath,
		SkillReady: skillPath != "" && fileExists(skillPath),
	}
	data, servers, configured, err := readServers(cfgPath, rootKey)
	if err != nil {
		return st, err
	}
	st.Configured = configured
	if listOnly || (!detected && !explicit) {
		return st, nil
	}
	if !configured {
		servers["vassago"] = map[string]any{"command": exe, "args": []string{"mcp"}}
		if !dryRun {
			if err := writeJSONAtomic(cfgPath, data); err != nil {
				return st, err
			}
		}
		st.Changed = true
		st.Configured = true
	}
	if skillPath != "" && len(skill) > 0 {
		changed, err := installSkillFile(skillPath, skill, dryRun)
		if err != nil {
			return st, err
		}
		if changed {
			st.Changed = true
		}
		st.SkillReady = true
	}
	return st, nil
}

func configureOpenCodeJSON(name, cfgPath string, detected bool, exe string, listOnly, dryRun, explicit bool) (setupClientStatus, error) {
	st := setupClientStatus{Client: name, Detected: detected, ConfigPath: cfgPath}
	data, servers, configured, err := readServers(cfgPath, "mcp")
	if err != nil {
		return st, err
	}
	st.Configured = configured
	if listOnly || (!detected && !explicit) {
		return st, nil
	}
	if !configured {
		servers["vassago"] = map[string]any{"type": "local", "command": []string{exe, "mcp"}, "enabled": true}
		if !dryRun {
			if err := writeJSONAtomic(cfgPath, data); err != nil {
				return st, err
			}
		}
		st.Changed = true
		st.Configured = true
	}
	return st, nil
}

func configureCodexTOML(name, cfgPath string, detected bool, skillPath string, skill []byte, exe string, listOnly, dryRun, explicit bool) (setupClientStatus, error) {
	st := setupClientStatus{
		Client:     name,
		Detected:   detected,
		ConfigPath: cfgPath,
		SkillPath:  skillPath,
		SkillReady: skillPath != "" && fileExists(skillPath),
	}
	content := ""
	if b, err := os.ReadFile(cfgPath); err == nil {
		content = string(b)
	} else if !errors.Is(err, os.ErrNotExist) {
		return st, err
	}
	for line := range strings.SplitSeq(content, "\n") {
		header, _, _ := strings.Cut(line, "#")
		switch strings.TrimSpace(header) {
		case "[mcp_servers.vassago]", "[mcp_servers.opticdeck]", `[mcp_servers."vassago"]`, `[mcp_servers."opticdeck"]`:
			st.Configured = true
		}
	}
	if listOnly || (!detected && !explicit) {
		return st, nil
	}
	if !st.Configured {
		block := fmt.Sprintf("\n[mcp_servers.vassago]\ncommand = %q\nargs = [\"mcp\"]\n", exe)
		updated := strings.TrimRight(content, "\n") + "\n" + block
		if strings.TrimSpace(content) == "" {
			updated = strings.TrimLeft(block, "\n")
		}
		if !dryRun {
			if err := writeTextAtomic(cfgPath, updated); err != nil {
				return st, err
			}
		}
		st.Changed = true
		st.Configured = true
	}
	if skillPath != "" && len(skill) > 0 {
		changed, err := installSkillFile(skillPath, skill, dryRun)
		if err != nil {
			return st, err
		}
		if changed {
			st.Changed = true
		}
		st.SkillReady = true
	}
	return st, nil
}

func installSkillFile(path string, content []byte, dryRun bool) (bool, error) {
	if existing, err := os.ReadFile(path); err == nil && string(existing) == string(content) {
		return false, nil
	}
	if dryRun {
		return true, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return false, err
	}
	return true, os.WriteFile(path, content, 0644)
}

func writeJSONAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeTextAtomic(path, string(b)+"\n")
}

func writeTextAtomic(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if orig, err := os.ReadFile(path); err == nil {
		bak := path + ".vassago.bak"
		if _, statErr := os.Stat(bak); errors.Is(statErr, os.ErrNotExist) {
			_ = os.WriteFile(bak, orig, 0600)
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".vassago-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(text); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
