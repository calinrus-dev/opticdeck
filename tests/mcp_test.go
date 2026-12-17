package tests

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/calinrus-dev/vassago/internal/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Exercise the actual stdio client boundary. In particular a successful tool
// call is not enough to prove a change in the application.
func TestMCPDesktopWorkflow(t *testing.T) {
	if os.Getenv("SEMADESK_E2E") != "1" {
		t.Skip("run with make smoke")
	}
	bin := os.Getenv("SEMADESK_BIN")
	if bin == "" {
		bin = "../bin/vassago"
	}
	dir := filepath.Join(t.TempDir(), "state")
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "desktop-test", Version: "1"}, nil)
	transport := &mcp.CommandTransport{Command: exec.CommandContext(ctx, bin, "mcp", "--state-dir", dir)}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	defer func() {
		if _, err := os.Stat(filepath.Join(dir, "state.json")); err == nil {
			cleanup, stop := context.WithTimeout(context.Background(), 12*time.Second)
			defer stop()
			_ = exec.CommandContext(cleanup, bin, "stop", "--state-dir", dir).Run()
		}
	}()
	available, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if session.InitializeResult().ServerInfo.Name != "vassago" || len(available.Tools) != 12 {
		t.Fatal("unexpected MCP identity or tool count")
	}

	type args = map[string]any
	call := func(name string, in args, out any) []mcp.Content {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: in})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if res.IsError || len(res.Content) == 0 {
			t.Fatalf("tool %s failed or returned no content", name)
		}
		if out != nil {
			text, ok := res.Content[0].(*mcp.TextContent)
			if !ok || json.Unmarshal([]byte(text.Text), out) != nil {
				t.Fatalf("%s returned unexpected content", name)
			}
		}
		return res.Content
	}
	var status struct {
		Running    bool
		Token, URL string
	}
	call("status", args{}, &status)
	if status.Running {
		t.Fatal("private session already running")
	}
	call("session_start", args{"sound": false, "notify": false}, &status)
	if !status.Running || status.Token != "" || status.URL != "" {
		t.Fatal("expected running session without credentials")
	}
	fixture, err := filepath.Abs("fixture.ui")
	if err != nil {
		t.Fatal(err)
	}
	call("launch", args{"argv": []string{"gtk-builder-tool", "preview", fixture}}, nil)
	const name = "Comprobación"
	var wait struct{ Satisfied bool }
	call("wait", args{"match": name, "timeout_ms": 10000}, &wait)
	if !wait.Satisfied {
		t.Fatal("GTK checkbox did not appear")
	}
	var windows struct{ Windows []model.WindowInfo }
	call("windows", args{}, &windows)
	if len(windows.Windows) == 0 {
		t.Fatal("missing GTK window")
	}
	call("update_progress", args{"phase": "working", "label": "Testing GTK", "notify": false}, nil)
	observe := func() model.Node {
		t.Helper()
		var tree struct{ Controls []model.Node }
		call("observe", args{"match": name, "fresh": true}, &tree)
		for _, n := range tree.Controls {
			if n.Name == name && n.Role == "checkbox" {
				return n
			}
		}
		t.Fatal("missing checkbox")
		return model.Node{}
	}
	checkbox := observe()
	if slices.Contains(checkbox.States, "checked") {
		t.Fatal("unexpected initial state")
	}
	call("act", args{"action": "click", "node": checkbox.ID, "expect_name": name}, nil)
	if !slices.Contains(observe().States, "checked") {
		t.Fatal("GTK did not reflect the click")
	}
	shot := call("capture", args{"frames": 1, "width": 200, "height": 120}, nil)
	if len(shot) != 2 {
		t.Fatal("expected caption and image")
	}
	caption, ok := shot[0].(*mcp.TextContent)
	img, isImage := shot[1].(*mcp.ImageContent)
	if !ok || !strings.Contains(caption.Text, "expect_frame:") || !isImage || img.MIMEType != "image/jpeg" || len(img.Data) == 0 {
		t.Fatal("missing frame guard or JPEG")
	}
	call("notify", args{"kind": "info", "title": "Test", "popup": false, "sound": false}, nil)
	for _, tool := range []string{"report", "session_stop"} {
		var report model.SessionReport
		call(tool, args{}, &report)
		if report.Summary.ActionsOK != 1 || report.Summary.CapturesTotal != 1 || report.Summary.LaunchesTotal != 1 || len(report.Entries) != 5 {
			t.Fatalf("unexpected %s counters", tool)
		}
	}
}
