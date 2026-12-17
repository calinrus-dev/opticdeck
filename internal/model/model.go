package model

type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type Node struct {
	ID             string   `json:"id"`
	Parent         string   `json:"parent,omitempty"`
	Role           string   `json:"role"`
	Name           string   `json:"name"`
	Value          string   `json:"value,omitempty"`
	States         []string `json:"states"`
	Actions        []string `json:"actions"`
	Shortcut       string   `json:"shortcut,omitempty"`
	Bounds         Rect     `json:"bounds"`
	Window         uint32   `json:"window"`
	Z              int      `json:"z"`
	Depth          int      `json:"depth"`
	VisionFallback bool     `json:"vision_fallback,omitempty"`
}

type Action struct {
	ID             string  `json:"id,omitempty"`
	Node           string  `json:"node,omitempty"`
	Action         string  `json:"action"`
	Text           string  `json:"text,omitempty"`
	Key            string  `json:"key,omitempty"`
	X              *int    `json:"x,omitempty"`
	Y              *int    `json:"y,omitempty"`
	ToX            *int    `json:"to_x,omitempty"`
	ToY            *int    `json:"to_y,omitempty"`
	ScrollX        int     `json:"scroll_x,omitempty"`
	ScrollY        int     `json:"scroll_y,omitempty"`
	Steps          int     `json:"steps,omitempty"`
	DurationMS     int     `json:"duration_ms,omitempty"`
	ExpectName     *string `json:"expect_name,omitempty"`
	ExpectRevision *uint64 `json:"expect_revision,omitempty"`
	ExpectFrame    string  `json:"expect_frame,omitempty"`
}

type Control struct {
	Paused bool   `json:"paused"`
	Owner  string `json:"owner,omitempty"`
}

type AgentStatus struct {
	Phase     string `json:"phase"`
	Label     string `json:"label,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

type WindowInfo struct {
	ID     uint32 `json:"id"`
	PID    uint32 `json:"pid,omitempty"`
	Name   string `json:"name"`
	Bounds Rect   `json:"bounds"`
	Z      int    `json:"z"`
	Active bool   `json:"active,omitempty"`
}

type WindowCommand struct {
	Window uint32 `json:"window"`
	Action string `json:"action"`
	X      *int   `json:"x,omitempty"`
	Y      *int   `json:"y,omitempty"`
	Width  *int   `json:"width,omitempty"`
	Height *int   `json:"height,omitempty"`
}

type ReportEntry struct {
	Seq        uint64 `json:"seq"`
	Source     string `json:"source"`
	TargetRole string `json:"target_role,omitempty"`
	Window     uint32 `json:"window,omitempty"`
	Bounds     *Rect  `json:"bounds,omitempty"`
	X          *int   `json:"x,omitempty"`
	Y          *int   `json:"y,omitempty"`
	Time       string `json:"time"`
	Kind       string `json:"kind"` // action, phase, launch, capture, window, notify, control
	Action     string `json:"action,omitempty"`
	Node       string `json:"node,omitempty"`
	TargetName string `json:"target_name,omitempty"`
	Detail     string `json:"detail,omitempty"`
	OK         bool   `json:"ok"`
	Code       string `json:"code,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
}

type ReportSummary struct {
	StartedAt     string `json:"started_at"`
	UptimeMS      int64  `json:"uptime_ms"`
	ActionsTotal  int    `json:"actions_total"`
	ActionsOK     int    `json:"actions_ok"`
	ActionsFailed int    `json:"actions_failed"`
	StaleCount    int    `json:"stale_count"`
	CapturesTotal int    `json:"captures_total"`
	LaunchesTotal int    `json:"launches_total"`
	AvgActionMS   int64  `json:"avg_action_ms,omitempty"`
	LastPhase     string `json:"last_phase,omitempty"`
	LastLabel     string `json:"last_label,omitempty"`
}

type SessionReport struct {
	Summary     ReportSummary `json:"summary"`
	Revision    uint64        `json:"revision"`
	Nodes       int           `json:"nodes"`
	Control     Control       `json:"control"`
	AgentStatus *AgentStatus  `json:"agent_status,omitempty"`
	Windows     []WindowInfo  `json:"windows,omitempty"`
	Entries     []ReportEntry `json:"entries"`
}

type Preferences struct {
	SoundEnabled      bool `json:"sound_enabled"`
	NotifyEnabled     bool `json:"notify_enabled"`
	DNDFullscreen     bool `json:"dnd_fullscreen"`
	SoundInFullscreen bool `json:"sound_in_fullscreen"`
}

type Snapshot struct {
	Type        string         `json:"type"`
	Revision    uint64         `json:"revision"`
	Width       int            `json:"width"`
	Height      int            `json:"height"`
	Nodes       []Node         `json:"nodes"`
	Control     Control        `json:"control"`
	AgentStatus *AgentStatus   `json:"agent_status,omitempty"`
	History     []ReportEntry  `json:"history,omitempty"`
	Summary     *ReportSummary `json:"summary,omitempty"`
	Preferences *Preferences   `json:"preferences,omitempty"`
}

// QtLaunchPrefix lets the Qt bridge discover the private session bus.
func QtLaunchPrefix() []string {
	return []string{"env", "-u", "AT_SPI_BUS_ADDRESS", "-u", "ATSPI_BUS_ADDRESS"}
}
