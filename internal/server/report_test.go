package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/calinrus-dev/vassago/internal/model"
)

func TestReportAndPreferencesAndExtendedActions(t *testing.T) {
	s, e, ts := testServer(t)
	e.mu.Lock()
	e.nodes = []model.Node{
		{ID: "btn-1", Role: "button", Name: "Submit", Bounds: model.Rect{X: 20, Y: 20, Width: 100, Height: 40}, States: []string{"showing", "visible"}, Actions: []string{"click"}},
	}
	e.mu.Unlock()

	// Test scroll, move, drag, type_text actions.
	for _, payload := range []string{
		`{"action":"move","x":40,"y":30}`,
		`{"action":"scroll","x":40,"y":30,"scroll_y":3}`,
		`{"action":"drag","x":40,"y":30,"to_x":120,"to_y":80,"steps":4}`,
		`{"action":"type_text","text":"hello"}`,
	} {
		res := request(t, ts, "POST", "/api/act?token=test-secret", payload, "", "")
		if res.StatusCode != http.StatusOK {
			t.Fatalf("action %s failed with %d", payload, res.StatusCode)
		}
		closeResponse(res)
	}

	// Verify JSON report tracks all 4 actions.
	res := request(t, ts, "GET", "/api/report?token=test-secret", "", "", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("report JSON status %d", res.StatusCode)
	}
	var rep model.SessionReport
	if err := json.NewDecoder(res.Body).Decode(&rep); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if rep.Summary.ActionsTotal != 4 || rep.Summary.ActionsOK != 4 || len(rep.Entries) != 4 {
		t.Fatalf("unexpected report summary: %+v entries=%d", rep.Summary, len(rep.Entries))
	}

	// Verify Markdown report format.
	res = request(t, ts, "GET", "/api/report?format=md&token=test-secret", "", "", "")
	if res.StatusCode != http.StatusOK || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/markdown") {
		t.Fatalf("unexpected markdown response: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	buf := make([]byte, 4096)
	n, _ := res.Body.Read(buf)
	res.Body.Close()
	if !strings.Contains(string(buf[:n]), "# Vassago Session Report") {
		t.Fatalf("unexpected markdown body: %s", string(buf[:n]))
	}

	// Verify newly connected viewer receives history + summary in initial snapshot.
	ws := connectWS(t, ts, "late-observer")
	snap := readObject(t, ws)
	hist, ok := snap["history"].([]any)
	if !ok || len(hist) != 4 {
		t.Fatalf("expected 4 history entries in initial snapshot, got %v", snap["history"])
	}

	// Verify preferences toggle.
	res = request(t, ts, "POST", "/api/preferences?token=test-secret", `{"sound_enabled":false}`, "", "")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("preferences POST returned %d", res.StatusCode)
	}
	closeResponse(res)
	if s.currentPreferences().SoundEnabled {
		t.Fatal("sound_enabled was not updated")
	}
}

func TestWaitEndpointDetectsAppearingControl(t *testing.T) {
	_, e, ts := testServer(t)
	go func() {
		time.Sleep(150 * time.Millisecond)
		e.mu.Lock()
		e.nodes = []model.Node{{ID: "ready-btn", Role: "button", Name: "Export complete", Bounds: model.Rect{X: 10, Y: 10, Width: 80, Height: 30}}}
		e.mu.Unlock()
	}()
	res := request(t, ts, "POST", "/api/wait?token=test-secret", `{"match":"export complete","timeout_ms":2000}`, "", "")
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("wait returned %d", res.StatusCode)
	}
	var out struct {
		OK        bool `json:"ok"`
		Satisfied bool `json:"satisfied"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || !out.Satisfied {
		t.Fatalf("expected wait to succeed, got %+v", out)
	}
}

func TestTimelineRetentionAndSnapshotIsolation(t *testing.T) {
	s, _, ts := testServer(t)
	for range maxHistoryEntries*2 + 37 {
		s.recordEntryLocked(model.ReportEntry{Kind: "phase", Source: "api", Action: "idle", OK: true})
	}
	for _, limit := range []int{1, 37, 38, 100, 500} {
		entries := s.buildReport(limit).Entries
		if len(entries) != limit {
			t.Fatalf("limit %d got %d entries", limit, len(entries))
		}
		for i, e := range entries {
			if e.Seq != s.eventSeq-uint64(limit-i-1) {
				t.Fatalf("unexpected sequence for limit %d at %d: %d", limit, i, e.Seq)
			}
		}
	}
	snap := s.snapshotLocked(true)
	for range maxHistoryEntries {
		s.recordEntryLocked(model.ReportEntry{Kind: "capture"})
	}
	if len(snap.History) != 100 || snap.History[0].Seq != 938 || snap.History[99].Seq != 1037 {
		t.Fatal("snapshot retained mutable storage or wrong range")
	}
	res := request(t, ts, "GET", "/api/tree?history=0&token=test-secret", "", "", "")
	defer res.Body.Close()
	var light model.Snapshot
	if err := json.NewDecoder(res.Body).Decode(&light); err != nil || len(light.History) != 0 || light.Summary == nil {
		t.Fatal("light tree carried history or lost summary")
	}
}

func TestTimelineMirrorsActionsAndRejectionsWithoutArguments(t *testing.T) {
	s, e, ts := testServer(t)
	e.nodes = []model.Node{{ID: "field", Role: "textbox", Window: 42, Name: "private-label", States: []string{"protected"}, Bounds: model.Rect{Width: 20, Height: 30}}}
	s.refresh()
	ws := connectWS(t, ts, "activity-viewer")
	readObject(t, ws)
	sendObject(t, ws, map[string]any{"type": "action", "action": "set_text", "node": "field", "text": "private-text"})
	first := readObject(t, ws)
	if first["type"] != "log" || first["seq"] != float64(1) || first["source"] != "viewer" || first["target_role"] != "protected" || first["target_name"] != nil || first["window"] != float64(42) || first["bounds"] == nil {
		t.Fatal("wrong protected target metadata")
	}
	if ack := readObject(t, ws); ack["type"] != "result" || ack["ok"] != true {
		t.Fatal("expected one log then acknowledgment")
	}
	for i, tc := range []struct {
		path, body, kind, code string
		status                 int
	}{
		{"act", `{"action":"click","node":"field","expect_name":"private-guard"}`, "action", "stale_observation", 409},
		{"act", `{"action":"move","x":0,"y":0}`, "action", "", 200},
		{"act", `{"action":"click","node":"private-unknown"}`, "action", "invalid_target", 409},
		{"control", `{"paused":true}`, "control", "", 200},
		{"act", `{"action":"press_key","key":"private-key"}`, "action", "paused", 409},
		{"launch", `{"argv":["env","-u","AT_SPI_BUS_ADDRESS","-u","ATSPI_BUS_ADDRESS","/private-path/qt-editor","private-argument"]}`, "launch", "paused", 409},
		{"window", `{"window":42,"action":"close"}`, "window", "paused", 409},
	} {
		res := request(t, ts, "POST", "/api/"+tc.path+"?token=test-secret", tc.body, "", "")
		closeResponse(res)
		if res.StatusCode != tc.status {
			t.Fatalf("step %d: %d", i, res.StatusCode)
		}
		if tc.kind == "control" {
			if readObject(t, ws)["type"] != "control" {
				t.Fatal("missing control event")
			}
		}
		msg := readObject(t, ws)
		code, _ := msg["code"].(string)
		if msg["kind"] != tc.kind || msg["source"] != "api" || code != tc.code || msg["seq"] != float64(i+2) || msg["summary"] == nil {
			t.Fatalf("step %d: inconsistent activity", i)
		}
		if tc.kind == "launch" && msg["detail"] != "qt-editor" {
			t.Fatal("wrong Qt launch name")
		}
		if msg["action"] == "move" && (msg["x"] != float64(0) || msg["y"] != float64(0)) {
			t.Fatal("lost coordinate origin")
		}
	}
	rep := s.buildReport(100)
	raw, err := json.Marshal(rep.Entries)
	if err != nil || strings.Contains(string(raw), "private-") || strings.Contains(formatReportMarkdown(rep), "private-") {
		t.Fatal("unexpected argument or protected name")
	}
	sum := rep.Summary
	if len(rep.Entries) != 8 || sum.ActionsTotal != 5 || sum.ActionsOK != 2 || sum.ActionsFailed != 3 || sum.StaleCount != 1 || sum.LaunchesTotal != 0 {
		t.Fatal("wrong counts", sum)
	}
}
