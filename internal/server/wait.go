package server

import (
	"net/http"
	"strings"
	"time"

	"github.com/calinrus-dev/vassago/internal/model"
)

func (s *Server) waitHTTP(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Match       string `json:"match"`
		Gone        string `json:"gone"`
		Window      string `json:"window"`
		MinRevision uint64 `json:"min_revision"`
		TimeoutMS   int    `json:"timeout_ms"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.TimeoutMS == 0 {
		req.TimeoutMS = 5000
	}
	if req.TimeoutMS < 50 || req.TimeoutMS > 30000 {
		writeError(w, http.StatusBadRequest, "timeout_ms must be between 50 and 30000")
		return
	}
	match := strings.ToLower(strings.TrimSpace(req.Match))
	gone := strings.ToLower(strings.TrimSpace(req.Gone))
	winQuery := strings.ToLower(strings.TrimSpace(req.Window))
	hasCondition := match != "" || gone != "" || winQuery != "" || req.MinRevision > 0

	start := time.Now()
	deadline := time.NewTimer(time.Duration(req.TimeoutMS) * time.Millisecond)
	defer deadline.Stop()

	if !hasCondition {
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			writeError(w, http.StatusServiceUnavailable, "session closing")
			return
		case <-deadline.C:
			s.refresh()
			s.mu.Lock()
			snap := s.snapshot
			snap.Control = s.control
			s.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":         true,
				"satisfied":  true,
				"elapsed_ms": time.Since(start).Milliseconds(),
				"revision":   snap.Revision,
				"nodes":      len(snap.Nodes),
			})
			return
		}
	}

	check := func() (bool, model.Snapshot, []model.WindowInfo) {
		s.mu.Lock()
		snap := s.snapshot
		snap.Control = s.control
		s.mu.Unlock()
		var wins []model.WindowInfo
		if winQuery != "" {
			wins = s.listWindows()
		}
		if req.MinRevision > 0 && snap.Revision < req.MinRevision {
			return false, snap, wins
		}
		if match != "" && !nodesContain(snap.Nodes, match) {
			return false, snap, wins
		}
		if gone != "" && nodesContain(snap.Nodes, gone) {
			return false, snap, wins
		}
		if winQuery != "" {
			found := false
			for _, win := range wins {
				if strings.Contains(strings.ToLower(win.Name), winQuery) {
					found = true
					break
				}
			}
			if !found {
				return false, snap, wins
			}
		}
		return true, snap, wins
	}

	s.refresh()
	if ok, snap, wins := check(); ok {
		writeJSON(w, http.StatusOK, waitResponse(true, start, snap, wins))
		return
	}

	poll := time.NewTicker(120 * time.Millisecond)
	defer poll.Stop()
	for {
		s.mu.Lock()
		revCh := s.revCh
		s.mu.Unlock()
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			writeError(w, http.StatusServiceUnavailable, "session closing")
			return
		case <-deadline.C:
			s.refresh()
			ok, snap, wins := check()
			writeJSON(w, http.StatusOK, waitResponse(ok, start, snap, wins))
			return
		case <-revCh:
			if ok, snap, wins := check(); ok {
				writeJSON(w, http.StatusOK, waitResponse(true, start, snap, wins))
				return
			}
		case <-poll.C:
			s.refresh()
			if ok, snap, wins := check(); ok {
				writeJSON(w, http.StatusOK, waitResponse(true, start, snap, wins))
				return
			}
		}
	}
}

func nodesContain(nodes []model.Node, q string) bool {
	for _, n := range nodes {
		if strings.Contains(strings.ToLower(n.Name), q) || strings.Contains(strings.ToLower(n.Role), q) {
			return true
		}
	}
	return false
}

func waitResponse(satisfied bool, start time.Time, snap model.Snapshot, wins []model.WindowInfo) map[string]any {
	res := map[string]any{
		"ok":         true,
		"satisfied":  satisfied,
		"elapsed_ms": time.Since(start).Milliseconds(),
		"revision":   snap.Revision,
		"nodes":      len(snap.Nodes),
		"paused":     snap.Control.Paused,
	}
	if len(wins) > 0 {
		res["windows"] = wins
	}
	return res
}
