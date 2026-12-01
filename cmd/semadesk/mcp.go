package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/calinrus-dev/semadesk/internal/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type sessionStartInput struct {
	Width   int   `json:"width,omitempty" jsonschema:"virtual desktop width in pixels (320-8192); default 1280"`
	Height  int   `json:"height,omitempty" jsonschema:"virtual desktop height in pixels (240-8192); default 800"`
	Sound   *bool `json:"sound,omitempty" jsonschema:"enable subtle host audio cues on done/waiting/error; default true"`
	Notify  *bool `json:"notify,omitempty" jsonschema:"enable non-intrusive host notifications (auto-suppressed during fullscreen); default true"`
}

type launchInput struct {
	Argv    []string `json:"argv" jsonschema:"executable and arguments to launch inside the isolated virtual desktop"`
	Toolkit string   `json:"toolkit,omitempty" jsonschema:"launch preset: auto (default), qt, or electron"`
	WaitMS  int      `json:"wait_ms,omitempty" jsonschema:"optional wait in milliseconds (0-10000) after launch for initial UI to appear"`
}

type windowsInput struct {
	Action string `json:"action,omitempty" jsonschema:"list (default), focus, close, maximize, minimize, restore, move, resize, or move_resize"`
	Window uint32 `json:"window,omitempty" jsonschema:"target virtual window ID (required for actions other than list)"`
	X      *int   `json:"x,omitempty" jsonschema:"window X position for move/move_resize"`
	Y      *int   `json:"y,omitempty" jsonschema:"window Y position for move/move_resize"`
	Width  *int   `json:"width,omitempty" jsonschema:"window width for resize/move_resize"`
	Height *int   `json:"height,omitempty" jsonschema:"window height for resize/move_resize"`
}

type observeInput struct {
	Match string `json:"match,omitempty" jsonschema:"filter compact controls by name or role"`
	Limit int    `json:"limit,omitempty" jsonschema:"maximum controls, from 1 to 100; default is 20"`
	Fresh bool   `json:"fresh,omitempty" jsonschema:"wait for a new semantic scan rather than use the latest published tree"`
}

type waitInput struct {
	Match       string `json:"match,omitempty" jsonschema:"wait until a control matching this name or role appears"`
	Gone        string `json:"gone,omitempty" jsonschema:"wait until no control matches this name or role"`
	Window      string `json:"window,omitempty" jsonschema:"wait until a virtual window title contains this substring"`
	MinRevision uint64 `json:"min_revision,omitempty" jsonschema:"wait until the semantic desktop revision reaches at least this value"`
	TimeoutMS   int    `json:"timeout_ms,omitempty" jsonschema:"maximum wait in milliseconds (50-30000); default 5000"`
}

type captureInput struct {
	Frames   int `json:"frames,omitempty" jsonschema:"frames in one JPEG grid, from 1 to 9; default is 6"`
	Interval int `json:"interval_ms,omitempty" jsonschema:"sample spacing, from 100 to 500 milliseconds; default is 220"`
	X        int `json:"x,omitempty" jsonschema:"crop origin in desktop pixels"`
	Y        int `json:"y,omitempty" jsonschema:"crop origin in desktop pixels"`
	Width    int `json:"width,omitempty" jsonschema:"crop width in desktop pixels; omit width and height for the full display"`
	Height   int `json:"height,omitempty" jsonschema:"crop height in desktop pixels"`
}

type progressInput struct {
	Phase  string `json:"phase" jsonschema:"one of idle, working, waiting, done, or error"`
	Label  string `json:"label,omitempty" jsonschema:"a short public-facing task update for the local viewer, at most 120 characters"`
	Notify *bool  `json:"notify,omitempty" jsonschema:"override whether this phase update emits a subtle sound/notification"`
}

type notifyInput struct {
	Kind  string `json:"kind,omitempty" jsonschema:"one of done, waiting, attention, error, info, or paused; default info"`
	Title string `json:"title" jsonschema:"short notification title (<=120 chars)"`
	Body  string `json:"body,omitempty" jsonschema:"optional single-line detail (<=240 chars)"`
	Sound *bool  `json:"sound,omitempty" jsonschema:"explicitly enable or disable the audio cue"`
	Popup *bool  `json:"popup,omitempty" jsonschema:"explicitly enable or disable desktop popup (always suppressed when host is in fullscreen/DND)"`
}

type reportInput struct {
	Format string `json:"format,omitempty" jsonschema:"json (default) or markdown"`
	Limit  int    `json:"limit,omitempty" jsonschema:"maximum timeline entries (1-500); default 100"`
}

func serveMCP(args []string) error {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	dir := fs.String("state-dir", defaultDir(), "private state directory for a virtual desktop")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("mcp takes no positional arguments")
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "opticdeck", Version: version}, &mcp.ServerOptions{
		Instructions: "Operate an isolated background virtual Linux desktop without stealing focus from the user's real desktop. Call status or session_start first. Launch apps with launch, inspect controls with observe (role/name first), wait for UI changes with wait, act with act (passing expect_name/expect_revision or expect_frame), and use capture when pixels matter. Keep the user informed via update_progress/notify (done/waiting/error emit subtle non-intrusive cues) and summarize work with report.",
	})
	read := func() (state, error) {
		st, err := readState(*dir)
		if err == nil && st.Token == "" {
			err = errors.New("MCP requires an authenticated virtual session")
		}
		if err != nil {
			return st, fmt.Errorf("virtual session not running (call session_start first): %w", err)
		}
		return st, nil
	}
	query := func(ctx context.Context, path string, body any) (*mcp.CallToolResult, any, error) {
		st, err := read()
		if err != nil {
			return nil, nil, err
		}
		raw, err := requestContext(ctx, st, path, body)
		if err != nil {
			return nil, nil, err
		}
		return textResult(string(raw)), nil, nil
	}

	mcp.AddTool(s, &mcp.Tool{Name: "status", Description: "Get virtual desktop status, active control/pause state, summary metrics, and notification preferences. Returns running=false if no session is active. Never returns session credentials."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			st, err := readState(*dir)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return textResult(`{"running":false,"hint":"Call session_start to start an isolated background desktop."}`), nil, nil
				}
				return nil, nil, err
			}
			if st.Token == "" {
				return nil, nil, errors.New("MCP requires an authenticated virtual session")
			}
			raw, err := requestContext(ctx, st, "/api/status", nil)
			if err != nil {
				return textResult(`{"running":false,"hint":"Previous session is unreachable; call session_start to start a fresh background desktop."}`), nil, nil
			}
			return textResult(string(raw)), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "session_start", Description: "Start (or reuse) an isolated background Linux desktop (Xvnc + Openbox + AT-SPI2). Runs completely off-screen without opening windows or stealing focus on the user's real desktop."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in sessionStartInput) (*mcp.CallToolResult, any, error) {
			if st, err := readState(*dir); err == nil && st.Token != "" {
				if raw, rerr := requestContext(ctx, st, "/api/status", nil); rerr == nil {
					return textResult(string(raw)), nil, nil
				}
			}
			startArgs := []string{"--state-dir", *dir}
			if in.Width > 0 {
				startArgs = append(startArgs, "--width", strconv.Itoa(in.Width))
			}
			if in.Height > 0 {
				startArgs = append(startArgs, "--height", strconv.Itoa(in.Height))
			}
			if in.Sound != nil && !*in.Sound {
				startArgs = append(startArgs, "--no-sound")
			}
			if in.Notify != nil && !*in.Notify {
				startArgs = append(startArgs, "--no-notify")
			}
			if err := start(startArgs, io.Discard); err != nil {
				return nil, nil, err
			}
			st, err := read()
			if err != nil {
				return nil, nil, err
			}
			raw, err := requestContext(ctx, st, "/api/status", nil)
			if err != nil {
				return nil, nil, err
			}
			return textResult(string(raw)), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "session_stop", Description: "Stop the running virtual desktop session and return its final summary report."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
			st, err := read()
			if err != nil {
				return textResult(`{"ok":true,"already_stopped":true}`), nil, nil
			}
			reportRaw, _ := requestContext(ctx, st, "/api/report?limit=50", nil)
			if _, err := requestContext(ctx, st, "/api/stop", struct{}{}); err != nil {
				return nil, nil, err
			}
			if len(reportRaw) > 0 {
				return textResult(string(reportRaw)), nil, nil
			}
			return textResult(`{"ok":true,"stopped":true}`), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "launch", Description: "Launch a GUI application inside the isolated virtual desktop (never opens on the user's real screen). Supports auto, qt, and electron toolkit presets."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in launchInput) (*mcp.CallToolResult, any, error) {
			if len(in.Argv) == 0 {
				return nil, nil, errors.New("argv must contain at least the executable")
			}
			tk := in.Toolkit
			if tk == "" {
				tk = "auto"
			}
			argv, err := launchArguments(tk, in.Argv)
			if err != nil {
				return nil, nil, err
			}
			st, err := read()
			if err != nil {
				return nil, nil, err
			}
			raw, err := requestContext(ctx, st, "/api/launch", map[string]any{"argv": argv})
			if err != nil {
				return nil, nil, err
			}
			if in.WaitMS > 0 {
				waitDur := min(in.WaitMS, 10000)
				select {
				case <-ctx.Done():
					return nil, nil, ctx.Err()
				case <-time.After(time.Duration(waitDur) * time.Millisecond):
				}
				_, _ = requestContext(ctx, st, "/api/tree?fresh=1", nil)
			}
			return textResult(string(raw)), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "windows", Description: "List open windows inside the virtual desktop or manage a virtual window (focus, close, maximize, minimize, restore, move, resize)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in windowsInput) (*mcp.CallToolResult, any, error) {
			if in.Action == "" || in.Action == "list" {
				return query(ctx, "/api/windows", nil)
			}
			return query(ctx, "/api/window", model.WindowCommand{
				Window: in.Window,
				Action: in.Action,
				X:      in.X,
				Y:      in.Y,
				Width:  in.Width,
				Height: in.Height,
			})
		})

	mcp.AddTool(s, &mcp.Tool{Name: "observe", Description: "Read a compact list of actionable semantic controls and visual fallback regions. Query by role or name, optionally refresh."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in observeInput) (*mcp.CallToolResult, any, error) {
			if in.Limit == 0 {
				in.Limit = 20
			}
			if in.Limit < 1 || in.Limit > 100 {
				return nil, nil, errors.New("limit must be between 1 and 100")
			}
			st, err := read()
			if err != nil {
				return nil, nil, err
			}
			path := "/api/tree"
			if in.Fresh {
				path += "?fresh=1"
			}
			raw, err := requestContext(ctx, st, path, nil)
			if err != nil {
				return nil, nil, err
			}
			var result bytes.Buffer
			if err = writeCompactTree(&result, raw, in.Match, in.Limit); err != nil {
				return nil, nil, err
			}
			return textResult(result.String()), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "wait", Description: "Wait on the server until a control appears (match), disappears (gone), a window title appears (window), the desktop revision advances (min_revision), or timeout_ms elapses."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in waitInput) (*mcp.CallToolResult, any, error) {
			return query(ctx, "/api/wait", in)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "act", Description: "Send one virtual desktop action: click, double_click, right_click, move/hover, drag (to_x, to_y, steps), scroll (scroll_x, scroll_y), set_text, type_text, press_key, hold_key (duration_ms 100-2000), shortcut, or focus. Send expect_name for a named target or expect_revision for an observed semantic revision. For opaque pixel clicks, pass expect_frame from a single crop."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in model.Action) (*mcp.CallToolResult, any, error) {
			return query(ctx, "/api/act", in)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "update_progress", Description: "Update the agent phase (idle, working, waiting, done, error) and label. Transitions to done, waiting, or error emit subtle host cues when enabled (respecting fullscreen/DND)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in progressInput) (*mcp.CallToolResult, any, error) {
			return query(ctx, "/api/agent-status", in)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "notify", Description: "Emit a subtle host audio cue and/or non-intrusive desktop notification (e.g., when needing human login/2FA, finishing a long job, or hitting an error). Popups are automatically suppressed during fullscreen video or gaming."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in notifyInput) (*mcp.CallToolResult, any, error) {
			return query(ctx, "/api/notify", in)
		})

	mcp.AddTool(s, &mcp.Tool{Name: "report", Description: "Get a structured session report (summary metrics, open windows, sanitized action/phase timeline) in json or markdown format."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in reportInput) (*mcp.CallToolResult, any, error) {
			st, err := read()
			if err != nil {
				return nil, nil, err
			}
			path := "/api/report"
			sep := "?"
			if in.Format == "markdown" || in.Format == "md" {
				path += sep + "format=md"
				sep = "&"
			}
			if in.Limit > 0 {
				path += sep + "limit=" + strconv.Itoa(in.Limit)
			}
			res, err := localRequest(ctx, st, path, nil)
			if err != nil {
				return nil, nil, err
			}
			defer res.Body.Close()
			b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
			if err != nil {
				return nil, nil, err
			}
			if res.StatusCode >= 300 {
				return nil, nil, fmt.Errorf("report failed (HTTP %d): %s", res.StatusCode, string(b))
			}
			return textResult(string(b)), nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "capture", Description: "Read one JPEG from the virtual desktop. Full framebuffer or optional crop. A multi-frame capture returns one contact sheet in left-to-right, top-to-bottom order."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in captureInput) (*mcp.CallToolResult, any, error) {
			st, err := read()
			if err != nil {
				return nil, nil, err
			}
			res, err := localRequest(ctx, st, "/api/capture", in)
			if err != nil {
				return nil, nil, err
			}
			defer res.Body.Close()
			b, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
			if err != nil {
				return nil, nil, err
			}
			if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "image/jpeg" {
				return nil, nil, fmt.Errorf("capture failed (HTTP %d): %s", res.StatusCode, b)
			}
			if len(b) > 2<<20 {
				return nil, nil, errors.New("capture exceeded JPEG size limit")
			}
			caption := fmt.Sprintf("Grid %s, tile %s image pixels, native region %s. Actual capture times in milliseconds: %s. Read left to right, then down. For coordinates use the position inside the latest tile, scale to the native region, then add its origin.",
				res.Header.Get("X-OpticDeck-Grid"), res.Header.Get("X-OpticDeck-Tile"), res.Header.Get("X-OpticDeck-Region"), res.Header.Get("X-OpticDeck-Frames"))
			if guard := res.Header.Get("X-OpticDeck-Frame-Guard"); guard != "" {
				caption += "\nexpect_frame: " + guard
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: caption}, &mcp.ImageContent{Data: b, MIMEType: "image/jpeg"}}}, nil, nil
		})

	// Suppress unused json import if needed.
	_ = json.Valid
	return s.Run(context.Background(), &mcp.StdioTransport{})
}

func textResult(value string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: value}}}
}
