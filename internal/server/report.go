package server

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/calinrus-dev/vassago/internal/model"
	"github.com/calinrus-dev/vassago/internal/notify"
)

const maxHistoryEntries = 500

// The source is a display hint only. It never grants control of the desktop.
func eventSource(r *http.Request) string {
	if r.Header.Get("X-Vassago-Source") == "viewer" {
		return "viewer"
	}
	return "api"
}

func (s *Server) recordEntryLocked(e model.ReportEntry) {
	if e.Time == "" {
		e.Time = time.Now().UTC().Format(time.RFC3339Nano)
	}
	s.eventSeq++
	e.Seq = s.eventSeq
	if len(s.history) < maxHistoryEntries {
		s.history = append(s.history, e)
	} else {
		s.history[(e.Seq-1)%maxHistoryEntries] = e
	}
	if len(s.clients) != 0 {
		s.broadcastLocked(struct {
			Type string `json:"type"`
			model.ReportEntry
			Summary model.ReportSummary `json:"summary"`
		}{"log", e, s.summaryLocked()})
	}
}

// Copy in sequence order so the caller can serialize the result after unlocking.
func (s *Server) recentLocked(limit int) []model.ReportEntry {
	n := min(limit, len(s.history))
	if n == 0 {
		return nil
	}
	start := (s.eventSeq - uint64(n)) % maxHistoryEntries
	out := make([]model.ReportEntry, n)
	copied := copy(out, s.history[start:])
	copy(out[copied:], s.history[:n-copied])
	return out
}

func (s *Server) summaryLocked() model.ReportSummary {
	uptime := time.Since(s.startedAt).Milliseconds()
	if uptime < 0 {
		uptime = 0
	}
	var avg int64
	if s.actionsTotal > 0 {
		avg = s.actionDurationMS / int64(s.actionsTotal)
	}
	sum := model.ReportSummary{
		StartedAt:     s.startedAt.UTC().Format(time.RFC3339),
		UptimeMS:      uptime,
		ActionsTotal:  s.actionsTotal,
		ActionsOK:     s.actionsOK,
		ActionsFailed: s.actionsFailed,
		StaleCount:    s.staleCount,
		CapturesTotal: s.capturesTotal,
		LaunchesTotal: s.launchesTotal,
		AvgActionMS:   avg,
	}
	if s.agentStatus != nil {
		sum.LastPhase = s.agentStatus.Phase
		sum.LastLabel = s.agentStatus.Label
	}
	return sum
}

func (s *Server) buildReport(limit int) model.SessionReport {
	wins := s.listWindows()
	s.mu.Lock()
	defer s.mu.Unlock()
	if limit <= 0 || limit > maxHistoryEntries {
		limit = 100
	}
	return model.SessionReport{
		Summary:     s.summaryLocked(),
		Revision:    s.snapshot.Revision,
		Nodes:       len(s.nodes),
		Control:     s.control,
		AgentStatus: s.agentStatus,
		Windows:     wins,
		Entries:     s.recentLocked(limit),
	}
}

func formatReportMarkdown(r model.SessionReport) string {
	var b strings.Builder
	b.WriteString("# Vassago Session Report\n\n")
	fmt.Fprintf(&b, "- **Started:** %s\n", r.Summary.StartedAt)
	fmt.Fprintf(&b, "- **Uptime:** %.1fs\n", float64(r.Summary.UptimeMS)/1000.0)
	if r.AgentStatus != nil {
		if r.AgentStatus.Label != "" {
			fmt.Fprintf(&b, "- **Agent status:** %s — %s\n", r.AgentStatus.Phase, r.AgentStatus.Label)
		} else {
			fmt.Fprintf(&b, "- **Agent status:** %s\n", r.AgentStatus.Phase)
		}
	}
	fmt.Fprintf(&b, "- **Actions:** %d total (%d ok, %d failed, %d stale) · avg %d ms\n",
		r.Summary.ActionsTotal, r.Summary.ActionsOK, r.Summary.ActionsFailed, r.Summary.StaleCount, r.Summary.AvgActionMS)
	fmt.Fprintf(&b, "- **Launches:** %d · **Captures:** %d · **Desktop revision:** %d (%d nodes)\n",
		r.Summary.LaunchesTotal, r.Summary.CapturesTotal, r.Revision, r.Nodes)

	if len(r.Windows) > 0 {
		b.WriteString("\n## Open Windows\n\n")
		for _, w := range r.Windows {
			active := ""
			if w.Active {
				active = " (active)"
			}
			title := w.Name
			if title == "" {
				title = "(untitled)"
			}
			fmt.Fprintf(&b, "- `#%d` **%s**%s — %dx%d at (%d,%d)\n",
				w.ID, title, active, w.Bounds.Width, w.Bounds.Height, w.Bounds.X, w.Bounds.Y)
		}
	}

	b.WriteString("\n## Timeline\n\n")
	if len(r.Entries) == 0 {
		b.WriteString("_No events recorded yet._\n")
		return b.String()
	}
	for _, e := range r.Entries {
		ts := e.Time
		if parsed, err := time.Parse(time.RFC3339Nano, e.Time); err == nil {
			ts = parsed.Local().Format("15:04:05")
		}
		status := "ok"
		if !e.OK {
			status = "fail"
		}
		line := fmt.Sprintf("- `%s` #%d [%s/%s · %s]", ts, e.Seq, e.Kind, status, e.Source)
		if e.Action != "" {
			line += " **" + e.Action + "**"
		}
		if e.TargetName != "" {
			line += " → " + e.TargetName
		} else if e.TargetRole != "" {
			line += " → " + e.TargetRole
		}
		if e.Window != 0 {
			line += fmt.Sprintf(" · window #%d", e.Window)
		}
		if e.X != nil && e.Y != nil {
			line += fmt.Sprintf(" · (%d,%d)", *e.X, *e.Y)
		}
		if e.Detail != "" {
			line += " — " + e.Detail
		}
		if e.DurationMS > 0 {
			line += fmt.Sprintf(" (%dms)", e.DurationMS)
		}
		if e.Error != "" {
			line += " · error: " + e.Error
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

func (s *Server) reportHTTP(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodGet) {
		return
	}
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		var n int
		if _, err := fmt.Sscanf(raw, "%d", &n); err == nil && n >= 1 && n <= maxHistoryEntries {
			limit = n
		}
	}
	rep := s.buildReport(limit)
	if r.URL.Query().Get("format") == "md" || r.URL.Query().Get("format") == "markdown" {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(formatReportMarkdown(rep)))
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (s *Server) preferencesHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.currentPreferences())
	case http.MethodPost:
		var body struct {
			SoundEnabled      *bool `json:"sound_enabled"`
			NotifyEnabled     *bool `json:"notify_enabled"`
			DNDFullscreen     *bool `json:"dnd_fullscreen"`
			SoundInFullscreen *bool `json:"sound_in_fullscreen"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		prefs := s.currentPreferences()
		if body.SoundEnabled != nil {
			prefs.SoundEnabled = *body.SoundEnabled
		}
		if body.NotifyEnabled != nil {
			prefs.NotifyEnabled = *body.NotifyEnabled
		}
		if body.DNDFullscreen != nil {
			prefs.DNDFullscreen = *body.DNDFullscreen
		}
		if body.SoundInFullscreen != nil {
			prefs.SoundInFullscreen = *body.SoundInFullscreen
		}
		s.mu.Lock()
		s.prefs = prefs
		if s.notifier != nil {
			s.notifier.SetPreferences(prefs)
		}
		s.broadcastLocked(map[string]any{"type": "preferences", "preferences": prefs})
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, prefs)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeError(w, http.StatusMethodNotAllowed, "unsupported method")
	}
}

func (s *Server) currentPreferences() model.Preferences {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.notifier != nil {
		return s.notifier.Preferences()
	}
	return s.prefs
}

func (s *Server) notifyHTTP(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Kind  string `json:"kind"`
		Title string `json:"title"`
		Body  string `json:"body"`
		Sound *bool  `json:"sound"`
		Popup *bool  `json:"popup"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Kind == "" {
		body.Kind = "info"
	}
	switch body.Kind {
	case "done", "waiting", "attention", "error", "info", "paused":
	default:
		writeError(w, http.StatusBadRequest, "kind must be done, waiting, attention, error, info, or paused")
		return
	}
	title := strings.TrimSpace(body.Title)
	msg := strings.TrimSpace(body.Body)
	if utf8.RuneCountInString(title) > 120 || utf8.RuneCountInString(msg) > 240 ||
		strings.IndexFunc(title, unicode.IsControl) >= 0 || strings.IndexFunc(msg, unicode.IsControl) >= 0 {
		writeError(w, http.StatusBadRequest, "title (<=120) and body (<=240) must be single-line text")
		return
	}
	if title == "" {
		title = "Vassago: " + body.Kind
	}
	ev := notify.Event{
		Kind:       body.Kind,
		Title:      title,
		Body:       msg,
		ForceSound: body.Sound != nil && *body.Sound,
		NoSound:    body.Sound != nil && !*body.Sound,
		NoPopup:    body.Popup != nil && !*body.Popup,
	}
	var res notify.Result
	s.mu.Lock()
	n := s.notifier
	s.recordEntryLocked(model.ReportEntry{
		Kind:   "notify",
		Source: eventSource(r),
		Action: body.Kind,
		Detail: title,
		OK:     true,
	})
	s.broadcastLocked(map[string]any{
		"type":  "notify",
		"kind":  body.Kind,
		"title": title,
		"body":  msg,
		"time":  time.Now().UTC().Format(time.RFC3339),
	})
	s.mu.Unlock()
	if n != nil {
		res = n.Dispatch(r.Context(), ev)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"kind":         body.Kind,
		"title":        title,
		"sound_played": res.SoundPlayed,
		"popup_sent":   res.PopupSent,
		"suppressed":   res.Suppressed,
	})
}
