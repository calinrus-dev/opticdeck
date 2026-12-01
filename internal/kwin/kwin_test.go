package kwin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseKScreenScalePrefersActiveOutput(t *testing.T) {
	sample := "\x1b[01;32mOutput: \x1b[0;0m1 eDP-1 uuid-1\n\tGeometry: 0,0 1280x720\n\tScale: 3\nOutput: 2 HDMI-A-1 uuid-2\n\tGeometry: 1280,0 1920x1080\n\tScale: 1.5\n"
	if got := parseKScreenScale(sample, "eDP-1"); got != 3 {
		t.Fatalf("got scale %v for eDP-1, want 3", got)
	}
	if got := parseKScreenScale(sample, "HDMI-A-1"); got != 1.5 {
		t.Fatalf("got scale %v for HDMI-A-1, want 1.5", got)
	}
	if got := parseKScreenScale(sample, ""); got != 3 {
		t.Fatalf("got fallback scale %v, want 3", got)
	}
}

func TestResolveDesktopID(t *testing.T) {
	desktops := []VirtualDesktop{
		{Position: 0, ID: "desk-1", Name: "Escritorio"},
		{Position: 1, ID: "desk-2", Name: "Dev"},
		{Position: 2, ID: "desk-3", Name: "Juegos"},
	}
	if got := resolveDesktopID("auto", desktops); got != "desk-2" {
		t.Fatalf("auto resolved %q, want desk-2", got)
	}
	if got := resolveDesktopID("juegos", desktops); got != "desk-3" {
		t.Fatalf("name resolved %q, want desk-3", got)
	}
	if got := resolveDesktopID("1", desktops); got != "desk-1" {
		t.Fatalf("number resolved %q, want desk-1", got)
	}
	if got := resolveDesktopID("desk-2", desktops); got != "desk-2" {
		t.Fatalf("uuid resolved %q, want desk-2", got)
	}
}

func TestUpsertAndRemoveRulePreservesExistingRules(t *testing.T) {
	initial := `[General]
Order=existing-1,existing-2

[existing-1]
Description=Games
desktops=desk-games
desktopsrule=3

[existing-2]
Description=Dev
desktops=desk-dev
desktopsrule=3
`
	withRule := upsertRuleContent(initial, "desk-dev")
	if !strings.Contains(withRule, "Order=existing-1,existing-2,"+RuleID) {
		t.Fatalf("Order did not preserve existing rules:\n%s", withRule)
	}
	if !strings.Contains(withRule, "fsplevel=4") || !strings.Contains(withRule, "desktops=desk-dev") {
		t.Fatalf("missing rule fields:\n%s", withRule)
	}
	// Idempotent second upsert must not duplicate RuleID in Order.
	again := upsertRuleContent(withRule, "desk-dev")
	if strings.Count(again, RuleID) != 2 { // once in Order=, once as [section]
		t.Fatalf("duplicate rule entries after second upsert:\n%s", again)
	}

	removed := removeRuleContent(again)
	if strings.Contains(removed, RuleID) {
		t.Fatalf("rule not removed:\n%s", removed)
	}
	if !strings.Contains(removed, "Order=existing-1,existing-2") || !strings.Contains(removed, "Description=Games") {
		t.Fatalf("existing rules damaged on remove:\n%s", removed)
	}
}

func TestInstallAndUninstallRulesOnTempConfig(t *testing.T) {
	cfg := t.TempDir()
	path := filepath.Join(cfg, "kwinrulesrc")
	if err := os.WriteFile(path, []byte("[General]\nOrder=a\n\n[a]\nDescription=Keep\n"), 0600); err != nil {
		t.Fatal(err)
	}
	env := HostEnv{ConfigHome: cfg, BusAddress: "unix:path=/nonexistent/bus"}
	if _, err := InstallRules(t.Context(), env, ""); err != nil {
		t.Fatal(err)
	}
	installed, _ := readInstalledRule(path)
	if !installed {
		t.Fatal("expected rule to be installed")
	}
	if _, err := os.Stat(path + ".opticdeck.bak"); err != nil {
		t.Fatalf("expected backup file: %v", err)
	}
	if err := UninstallRules(t.Context(), env); err != nil {
		t.Fatal(err)
	}
	installed, _ = readInstalledRule(path)
	if installed {
		t.Fatal("expected rule to be removed")
	}
}
