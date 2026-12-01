package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/calinrus-dev/semadesk/internal/model"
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
	if !strings.Contains(string(buf[:n]), "# OpticDeck Session Report") {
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
