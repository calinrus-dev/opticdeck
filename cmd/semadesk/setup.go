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

	"github.com/calinrus-dev/semadesk/internal/kwin"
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
	listOnly := fs.Bool("list", false, "detect installed AI agent clients and report OpticDeck MCP/skill status")
	client := fs.String("client", "all", "target client: all, antigravity, claude, codex, cursor, opencode")
	printConfig := fs.Bool("print-config", false, "print a generic MCP client JSON snippet for other platforms")
	dryRun := fs.Bool("dry-run", false, "report planned changes without writing files")
	kwinRules := fs.Bool("kwin-rules", false, "also install KWin no-focus-stealing rules for the OpticDeck viewer")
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
				"opticdeck": map[string]any{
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
	skillContent := loadSkillContent(*skillFile, exe)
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
	home, _ := os.UserHomeDir()
	if home != "" {
		preferred := filepath.Join(home, ".local", "bin", "opticdeck")
		if info, err := os.Stat(preferred); err == nil && !info.IsDir() {
			return preferred, nil
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		return real, nil
	}
	return exe, nil
}

func loadSkillContent(explicit, exe string) []byte {
	candidates := []string{}
	if explicit != "" {
		candidates = append(candidates, explicit)
	}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(cwd, "SKILL.md"))
	}
	candidates = append(candidates,
		filepath.Join(filepath.Dir(exe), "SKILL.md"),
		filepath.Join(filepath.Dir(exe), "..", "SKILL.md"),
	)
	for _, p := range candidates {
		if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
			return b
		}
	}
	return nil
}

func processSetupClient(home, name, exe string, skill []byte, listOnly, dryRun, explicit bool) (setupClientStatus, error) {
	switch name {
	case "antigravity":
		cfgPath := filepath.Join(home, ".gemini", "config", "mcp_config.json")
		dirExists := dirExists(filepath.Join(home, ".gemini", "config")) || dirExists(filepath.Join(home, ".gemini", "antigravity"))
		skillPath := filepath.Join(home, ".gemini", "config", "skills", "opticdeck", "SKILL.md")
		return configureJSONMCP(name, cfgPath, "mcpServers", dirExists, skillPath, skill, exe, listOnly, dryRun, explicit)
	case "claude":
		cfgPath := filepath.Join(home, ".claude.json")
		detected := fileExists(cfgPath) || dirExists(filepath.Join(home, ".claude"))
		skillPath := filepath.Join(home, ".claude", "skills", "opticdeck", "SKILL.md")
		return configureJSONMCP(name, cfgPath, "mcpServers", detected, skillPath, skill, exe, listOnly, dryRun, explicit)
	case "codex":
		cfgPath := filepath.Join(home, ".codex", "config.toml")
		detected := fileExists(cfgPath) || dirExists(filepath.Join(home, ".codex"))
		skillPath := filepath.Join(home, ".codex", "skills", "opticdeck", "SKILL.md")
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
	data := map[string]any{}
	if b, err := os.ReadFile(cfgPath); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		if err := json.Unmarshal(b, &data); err != nil {
			return st, fmt.Errorf("parse %s: %w", cfgPath, err)
		}
	}
	servers, _ := data[rootKey].(map[string]any)
	if servers != nil {
		if _, ok := servers["opticdeck"]; ok {
			st.Configured = true
		}
	}
	if listOnly || (!detected && !explicit) {
		return st, nil
	}
	if servers == nil {
		servers = map[string]any{}
		data[rootKey] = servers
	}
	desired := map[string]any{
		"command": exe,
		"args":    []any{"mcp"},
	}
	existingBytes, _ := json.Marshal(servers["opticdeck"])
	desiredBytes, _ := json.Marshal(desired)
	needWrite := string(existingBytes) != string(desiredBytes)
	if needWrite {
		servers["opticdeck"] = desired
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
	data := map[string]any{}
	if b, err := os.ReadFile(cfgPath); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		if err := json.Unmarshal(b, &data); err != nil {
			return st, fmt.Errorf("parse %s: %w", cfgPath, err)
		}
	}
	mcpMap, _ := data["mcp"].(map[string]any)
	if mcpMap != nil {
		if _, ok := mcpMap["opticdeck"]; ok {
			st.Configured = true
		}
	}
	if listOnly || (!detected && !explicit) {
		return st, nil
	}
	if mcpMap == nil {
		mcpMap = map[string]any{}
		data["mcp"] = mcpMap
	}
	desired := map[string]any{
		"type":    "local",
		"command": []any{exe, "mcp"},
		"enabled": true,
	}
	existingBytes, _ := json.Marshal(mcpMap["opticdeck"])
	desiredBytes, _ := json.Marshal(desired)
	if string(existingBytes) != string(desiredBytes) {
		mcpMap["opticdeck"] = desired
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
	}
	st.Configured = strings.Contains(content, "[mcp_servers.opticdeck]")
	if listOnly || (!detected && !explicit) {
		return st, nil
	}
	if !st.Configured {
		block := fmt.Sprintf("\n[mcp_servers.opticdeck]\ncommand = %q\nargs = [\"mcp\"]\n", exe)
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
		bak := path + ".opticdeck.bak"
		if _, statErr := os.Stat(bak); errors.Is(statErr, os.ErrNotExist) {
			_ = os.WriteFile(bak, orig, 0600)
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".opticdeck-tmp-*")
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
