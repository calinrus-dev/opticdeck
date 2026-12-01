package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/calinrus-dev/semadesk/internal/desktop"
	"github.com/calinrus-dev/semadesk/internal/model"
)

type windowManager interface {
	Windows() ([]desktop.Window, error)
	ActiveWindow() uint32
	Focus(uint32) error
	CloseWindow(uint32) error
	SetWindowState(uint32, string) error
	MoveResizeWindow(uint32, *int, *int, *int, *int) error
}

func (s *Server) listWindows() []model.WindowInfo {
	wm, ok := s.desktop.(windowManager)
	if !ok {
		return []model.WindowInfo{}
	}
	raw, err := wm.Windows()
	if err != nil {
		return []model.WindowInfo{}
	}
	active := wm.ActiveWindow()
	sw, sh := s.desktop.Size()
	out := make([]model.WindowInfo, 0, len(raw))
	for _, w := range raw {
		// Skip WM sentinel/offscreen 1x1 helper windows (e.g., Openbox at -100,-100).
		if w.Bounds.Width <= 1 && w.Bounds.Height <= 1 {
			continue
		}
		if sw > 0 && sh > 0 && (w.Bounds.X+w.Bounds.Width <= 0 || w.Bounds.Y+w.Bounds.Height <= 0 || w.Bounds.X >= sw || w.Bounds.Y >= sh) {
			continue
		}
		out = append(out, model.WindowInfo{
			ID:     w.ID,
			PID:    w.PID,
			Name:   w.Name,
			Bounds: w.Bounds,
			Z:      w.Z,
			Active: active != 0 && w.ID == active,
		})
	}
	return out
}

func (s *Server) windowsHTTP(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodGet) {
		return
	}
	wins := s.listWindows()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "windows": wins})
}

func (s *Server) windowHTTP(w http.ResponseWriter, r *http.Request) {
	if !method(w, r, http.MethodPost) {
		return
	}
	var cmd model.WindowCommand
	if !readJSON(w, r, &cmd) {
		return
	}
	if cmd.Window == 0 {
		writeError(w, http.StatusBadRequest, "window ID is required")
		return
	}
	wm, ok := s.desktop.(windowManager)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "window management unavailable")
		return
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	s.mu.Lock()
	paused := s.control.Paused
	s.mu.Unlock()
	if paused {
		writeError(w, http.StatusConflict, "agent actions are paused")
		return
	}

	start := time.Now()
	var err error
	switch cmd.Action {
	case "focus":
		err = wm.Focus(cmd.Window)
	case "close":
		err = wm.CloseWindow(cmd.Window)
	case "maximize", "minimize", "restore":
		err = wm.SetWindowState(cmd.Window, cmd.Action)
	case "move", "resize", "move_resize":
		err = wm.MoveResizeWindow(cmd.Window, cmd.X, cmd.Y, cmd.Width, cmd.Height)
	default:
		err = errors.New("action must be focus, close, maximize, minimize, restore, move, resize, or move_resize")
	}
	dur := time.Since(start).Milliseconds()
	s.mu.Lock()
	s.recordEntryLocked(model.ReportEntry{
		Kind:       "window",
		Action:     cmd.Action,
		OK:         err == nil,
		DurationMS: dur,
		Error:      safeWindowErr(err),
	})
	s.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	select {
	case s.refreshes <- struct{}{}:
	default:
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "window": cmd.Window, "action": cmd.Action})
}

func safeWindowErr(err error) string {
	if err == nil {
		return ""
	}
	return "window operation failed"
}
