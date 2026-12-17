// Package kwin provides read-only KDE/KWin discovery and opt-in non-intrusive
// window rules so Vassago never steals focus from games or full-screen media.
package kwin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	kwinService  = "org.kde.KWin"
	kwinPath     = dbus.ObjectPath("/KWin")
	vdmPath      = dbus.ObjectPath("/VirtualDesktopManager")
	vdmInterface = "org.kde.KWin.VirtualDesktopManager"
	notifyDest   = "org.freedesktop.Notifications"
	notifyPath   = dbus.ObjectPath("/org/freedesktop/Notifications")
	RuleID       = "0f71cdec-0000-4000-8000-000000000001"
)

// HostEnv captures the host desktop session environment before an isolated
// virtual desktop overrides DBUS_SESSION_BUS_ADDRESS, HOME, or XDG_RUNTIME_DIR.
type HostEnv struct {
	BusAddress string
	RuntimeDir string
	Home       string
	Desktop    string
	ConfigHome string
}

// CurrentHostEnv snapshots the current process's host desktop environment.
func CurrentHostEnv() HostEnv {
	home, _ := os.UserHomeDir()
	return HostEnv{
		BusAddress: os.Getenv("DBUS_SESSION_BUS_ADDRESS"),
		RuntimeDir: os.Getenv("XDG_RUNTIME_DIR"),
		Home:       home,
		Desktop:    os.Getenv("XDG_CURRENT_DESKTOP"),
		ConfigHome: os.Getenv("XDG_CONFIG_HOME"),
	}
}

func (e HostEnv) configDir() string {
	if e.ConfigHome != "" {
		return e.ConfigHome
	}
	home := e.Home
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".config")
}

func (e HostEnv) rulesPath() string {
	return filepath.Join(e.configDir(), "kwinrulesrc")
}

func (e HostEnv) connectBus() (*dbus.Conn, error) {
	if e.BusAddress != "" {
		return dbus.Connect(e.BusAddress)
	}
	return dbus.ConnectSessionBus()
}

type VirtualDesktop struct {
	Position uint32 `json:"position"`
	ID       string `json:"id"`
	Name     string `json:"name"`
}

type Status struct {
	Available              bool             `json:"available"`
	ActiveOutput           string           `json:"active_output,omitempty"`
	MonitorScale           float64          `json:"monitor_scale,omitempty"`
	CurrentDesktopID       string           `json:"current_desktop_id,omitempty"`
	CurrentDesktopName     string           `json:"current_desktop_name,omitempty"`
	Desktops               []VirtualDesktop `json:"desktops,omitempty"`
	NotificationsInhibited bool             `json:"notifications_inhibited"`
	RulesInstalled         bool             `json:"rules_installed"`
	RulesDesktop           string           `json:"rules_desktop,omitempty"`
	RulesPath              string           `json:"rules_path,omitempty"`
}

// Query inspects the running KWin session and Vassago's KWin rule state.
func Query(ctx context.Context, env HostEnv) Status {
	st := Status{RulesPath: env.rulesPath()}
	st.RulesInstalled, st.RulesDesktop = readInstalledRule(st.RulesPath)
	st.NotificationsInhibited = IsNotificationsInhibited(ctx, env)

	bus, err := env.connectBus()
	if err != nil {
		return st
	}
	defer bus.Close()

	qctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	kwinObj := bus.Object(kwinService, kwinPath)
	var activeOut string
	if err := kwinObj.CallWithContext(qctx, kwinService+".activeOutputName", 0).Store(&activeOut); err == nil {
		st.Available = true
		st.ActiveOutput = activeOut
	}

	vdmObj := bus.Object(kwinService, vdmPath)
	var currentID dbus.Variant
	if err := vdmObj.CallWithContext(qctx, "org.freedesktop.DBus.Properties.Get", 0, vdmInterface, "current").Store(&currentID); err == nil {
		st.Available = true
		st.CurrentDesktopID, _ = currentID.Value().(string)
	}
	var rawDesktops dbus.Variant
	if err := vdmObj.CallWithContext(qctx, "org.freedesktop.DBus.Properties.Get", 0, vdmInterface, "desktops").Store(&rawDesktops); err == nil {
		st.Available = true
		st.Desktops = parseDesktopsVariant(rawDesktops.Value())
		for _, d := range st.Desktops {
			if d.ID == st.CurrentDesktopID {
				st.CurrentDesktopName = d.Name
				break
			}
		}
	}

	if scale := detectScaleWithOutput(qctx, env, st.ActiveOutput); scale > 0 {
		st.MonitorScale = scale
	}
	return st
}

// DetectMonitorScale returns the active monitor's scale factor under KDE/KWin,
// falling back to 1.0 when unavailable.
func DetectMonitorScale(ctx context.Context, env HostEnv) float64 {
	st := Query(ctx, env)
	if st.MonitorScale >= 1 && st.MonitorScale <= 8 {
		return st.MonitorScale
	}
	return 1
}

// IsNotificationsInhibited checks org.freedesktop.Notifications.Inhibited, which
// KDE Plasma sets during Do Not Disturb and full-screen games/video playback.
func IsNotificationsInhibited(ctx context.Context, env HostEnv) bool {
	bus, err := env.connectBus()
	if err != nil {
		return false
	}
	defer bus.Close()
	qctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	var v dbus.Variant
	if err := bus.Object(notifyDest, notifyPath).CallWithContext(qctx, "org.freedesktop.DBus.Properties.Get", 0, notifyDest, "Inhibited").Store(&v); err != nil {
		return false
	}
	inhibited, _ := v.Value().(bool)
	return inhibited
}

func parseDesktopsVariant(v any) []VirtualDesktop {
	rows, ok := v.([][]any)
	if !ok {
		return nil
	}
	out := make([]VirtualDesktop, 0, len(rows))
	for _, row := range rows {
		if len(row) < 3 {
			continue
		}
		pos, _ := row[0].(uint32)
		id, _ := row[1].(string)
		name, _ := row[2].(string)
		if id != "" {
			out = append(out, VirtualDesktop{Position: pos, ID: id, Name: name})
		}
	}
	return out
}

var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

func detectScaleWithOutput(ctx context.Context, env HostEnv, activeOutput string) float64 {
	bin, err := exec.LookPath("kscreen-doctor")
	if err != nil {
		return 0
	}
	cmd := exec.CommandContext(ctx, bin, "-o")
	if env.RuntimeDir != "" || env.BusAddress != "" {
		cmd.Env = hostCommandEnv(env)
	}
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	return parseKScreenScale(string(out), activeOutput)
}

func parseKScreenScale(raw, activeOutput string) float64 {
	clean := ansiEscape.ReplaceAllString(raw, "")
	var currentName string
	var fallbackScale float64
	for _, line := range strings.Split(clean, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Output:") {
			fields := strings.Fields(trimmed)
			if len(fields) >= 3 {
				currentName = fields[2]
			}
			continue
		}
		if strings.HasPrefix(trimmed, "Scale:") {
			valStr := strings.TrimSpace(strings.TrimPrefix(trimmed, "Scale:"))
			scale, err := strconv.ParseFloat(valStr, 64)
			if err != nil || scale < 1 || scale > 8 {
				continue
			}
			if activeOutput != "" && currentName == activeOutput {
				return scale
			}
			if fallbackScale == 0 {
				fallbackScale = scale
			}
		}
	}
	return fallbackScale
}

func hostCommandEnv(env HostEnv) []string {
	base := os.Environ()
	out := make([]string, 0, len(base)+4)
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "DBUS_SESSION_BUS_ADDRESS", "XDG_RUNTIME_DIR", "HOME", "XDG_CONFIG_HOME":
			continue
		}
		out = append(out, kv)
	}
	if env.BusAddress != "" {
		out = append(out, "DBUS_SESSION_BUS_ADDRESS="+env.BusAddress)
	}
	if env.RuntimeDir != "" {
		out = append(out, "XDG_RUNTIME_DIR="+env.RuntimeDir)
	}
	if env.Home != "" {
		out = append(out, "HOME="+env.Home)
	}
	if env.ConfigHome != "" {
		out = append(out, "XDG_CONFIG_HOME="+env.ConfigHome)
	}
	return out
}

// InstallRules installs or updates Vassago's focus-stealing-prevention rule
// in ~/.config/kwinrulesrc without modifying any other KWin rules, then reloads KWin.
// desktopTarget may be empty, "auto" (prefers a desktop named Dev/Work), a desktop
// name, a 1-based desktop number, or a desktop UUID.
func InstallRules(ctx context.Context, env HostEnv, desktopTarget string) (string, error) {
	resolvedDesktop := ""
	if desktopTarget != "" {
		st := Query(ctx, env)
		resolvedDesktop = resolveDesktopID(desktopTarget, st.Desktops)
		if resolvedDesktop == "" && !strings.EqualFold(desktopTarget, "auto") {
			return "", fmt.Errorf("virtual desktop %q not found in KWin", desktopTarget)
		}
	}
	path := env.rulesPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	existing := ""
	if b, err := os.ReadFile(path); err == nil {
		existing = string(b)
		backup := path + ".vassago.bak"
		if _, statErr := os.Stat(backup); errors.Is(statErr, os.ErrNotExist) {
			_ = os.WriteFile(backup, b, 0600)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	updated := upsertRuleContent(existing, resolvedDesktop)
	tmp, err := os.CreateTemp(filepath.Dir(path), "kwinrulesrc-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err = tmp.WriteString(updated); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err = tmp.Close(); err != nil {
		return "", err
	}
	if err = os.Rename(tmpName, path); err != nil {
		return "", err
	}
	_ = reconfigureKWin(ctx, env)
	return resolvedDesktop, nil
}

// UninstallRules removes only Vassago's KWin rule and reloads KWin.
func UninstallRules(ctx context.Context, env HostEnv) error {
	path := env.rulesPath()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	updated := removeRuleContent(string(b))
	tmp, err := os.CreateTemp(filepath.Dir(path), "kwinrulesrc-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err = tmp.WriteString(updated); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Rename(tmpName, path); err != nil {
		return err
	}
	_ = reconfigureKWin(ctx, env)
	return nil
}

func reconfigureKWin(ctx context.Context, env HostEnv) error {
	bus, err := env.connectBus()
	if err != nil {
		return err
	}
	defer bus.Close()
	rctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return bus.Object(kwinService, kwinPath).CallWithContext(rctx, kwinService+".reconfigure", 0).Err
}

func resolveDesktopID(target string, desktops []VirtualDesktop) string {
	t := strings.TrimSpace(target)
	if t == "" {
		return ""
	}
	if strings.EqualFold(t, "auto") {
		for _, want := range []string{"dev", "work", "code"} {
			for _, d := range desktops {
				if strings.EqualFold(strings.TrimSpace(d.Name), want) {
					return d.ID
				}
			}
		}
		return ""
	}
	for _, d := range desktops {
		if strings.EqualFold(d.ID, t) || strings.EqualFold(strings.TrimSpace(d.Name), t) {
			return d.ID
		}
	}
	if n, err := strconv.Atoi(t); err == nil && n >= 1 && n <= len(desktops) {
		return desktops[n-1].ID
	}
	return ""
}

func readInstalledRule(path string) (installed bool, desktop string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return false, ""
	}
	inSection := false
	header := "[" + RuleID + "]"
	for _, line := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			inSection = t == header
			if inSection {
				installed = true
			}
			continue
		}
		if inSection && strings.HasPrefix(t, "desktops=") {
			desktop = strings.TrimPrefix(t, "desktops=")
		}
	}
	return installed, desktop
}

type iniSection struct {
	name  string
	lines []string
}

func parseINI(content string) []iniSection {
	var sections []iniSection
	var current *iniSection
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			sections = append(sections, iniSection{name: trimmed[1 : len(trimmed)-1]})
			current = &sections[len(sections)-1]
			continue
		}
		if current == nil {
			if trimmed == "" {
				continue
			}
			sections = append(sections, iniSection{name: ""})
			current = &sections[len(sections)-1]
		}
		current.lines = append(current.lines, line)
	}
	for i := range sections {
		for len(sections[i].lines) > 0 && strings.TrimSpace(sections[i].lines[len(sections[i].lines)-1]) == "" {
			sections[i].lines = sections[i].lines[:len(sections[i].lines)-1]
		}
	}
	return sections
}

func renderINI(sections []iniSection) string {
	var b strings.Builder
	for i, sec := range sections {
		if i > 0 {
			b.WriteString("\n")
		}
		if sec.name != "" {
			b.WriteString("[")
			b.WriteString(sec.name)
			b.WriteString("]\n")
		}
		for _, line := range sec.lines {
			b.WriteString(line)
			b.WriteString("\n")
		}
	}
	return b.String()
}

func upsertRuleContent(content, desktopID string) string {
	sections := parseINI(content)
	generalIdx := -1
	ruleIdx := -1
	for i := range sections {
		if sections[i].name == "General" {
			generalIdx = i
		}
		if sections[i].name == RuleID {
			ruleIdx = i
		}
	}
	if generalIdx < 0 {
		sections = append([]iniSection{{name: "General", lines: []string{"Order=" + RuleID}}}, sections...)
		if ruleIdx >= 0 {
			ruleIdx++
		}
	} else {
		foundOrder := false
		for i, line := range sections[generalIdx].lines {
			if strings.HasPrefix(line, "Order=") {
				foundOrder = true
				val := strings.TrimPrefix(line, "Order=")
				items := splitCSV(val)
				if !containsString(items, RuleID) {
					items = append(items, RuleID)
				}
				sections[generalIdx].lines[i] = "Order=" + strings.Join(items, ",")
			}
		}
		if !foundOrder {
			sections[generalIdx].lines = append(sections[generalIdx].lines, "Order="+RuleID)
		}
	}
	ruleLines := []string{
		"Description=Vassago · Background viewer (no focus stealing)",
		"fsplevel=4",
		"fsplevelrule=2",
		`title=^(Vassago|OpticDeck)(\b| ·| Host View)`,
		"titlematch=3",
		"types=1",
	}
	if desktopID != "" {
		ruleLines = append(ruleLines, "desktops="+desktopID, "desktopsrule=3")
	}
	if ruleIdx >= 0 {
		sections[ruleIdx].lines = ruleLines
	} else {
		sections = append(sections, iniSection{name: RuleID, lines: ruleLines})
	}
	return renderINI(sections)
}

func removeRuleContent(content string) string {
	sections := parseINI(content)
	out := make([]iniSection, 0, len(sections))
	for _, sec := range sections {
		if sec.name == RuleID {
			continue
		}
		if sec.name == "General" {
			for i, line := range sec.lines {
				if strings.HasPrefix(line, "Order=") {
					items := splitCSV(strings.TrimPrefix(line, "Order="))
					kept := make([]string, 0, len(items))
					for _, item := range items {
						if item != RuleID {
							kept = append(kept, item)
						}
					}
					sec.lines[i] = "Order=" + strings.Join(kept, ",")
				}
			}
		}
		out = append(out, sec)
	}
	return renderINI(out)
}

func splitCSV(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func containsString(items []string, target string) bool {
	for _, s := range items {
		if s == target {
			return true
		}
	}
	return false
}
