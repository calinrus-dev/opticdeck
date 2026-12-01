// Package notify delivers subtle host audio cues and non-intrusive desktop
// notifications while respecting Do Not Disturb / full-screen media and games.
package notify

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/calinrus-dev/semadesk/internal/kwin"
	"github.com/calinrus-dev/semadesk/internal/model"
	"github.com/godbus/dbus/v5"
)

type Notifier struct {
	env         kwin.HostEnv
	mu          sync.Mutex
	prefs       model.Preferences
	lastSoundAt time.Time
	lastKind    string
}

func New(env kwin.HostEnv, prefs model.Preferences) *Notifier {
	return &Notifier{env: env, prefs: prefs}
}

func (n *Notifier) Preferences() model.Preferences {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.prefs
}

func (n *Notifier) SetPreferences(p model.Preferences) {
	n.mu.Lock()
	n.prefs = p
	n.mu.Unlock()
}

type Event struct {
	Kind       string // done, waiting, error, info, paused
	Title      string
	Body       string
	ForceSound bool
	NoSound    bool
	NoPopup    bool
}

type Result struct {
	SoundPlayed bool   `json:"sound_played"`
	PopupSent   bool   `json:"popup_sent"`
	Suppressed  string `json:"suppressed,omitempty"`
}

// Dispatch delivers an audio cue and/or desktop notification according to
// preferences and the host desktop's Do Not Disturb / full-screen state.
func (n *Notifier) Dispatch(ctx context.Context, ev Event) Result {
	if n == nil {
		return Result{}
	}
	prefs := n.Preferences()
	inhibited := prefs.DNDFullscreen && kwin.IsNotificationsInhibited(ctx, n.env)

	var res Result
	wantSound := (prefs.SoundEnabled || ev.ForceSound) && !ev.NoSound
	if inhibited && !prefs.SoundInFullscreen && !ev.ForceSound {
		wantSound = false
		res.Suppressed = "dnd_or_fullscreen"
	}
	if wantSound && n.allowSound(ev.Kind) {
		res.SoundPlayed = true
		go n.playSound(ev.Kind)
	}

	wantPopup := prefs.NotifyEnabled && !ev.NoPopup && ev.Title != ""
	if inhibited {
		wantPopup = false
		res.Suppressed = "dnd_or_fullscreen"
	}
	if wantPopup {
		if err := n.sendDBusNotification(ctx, ev); err == nil {
			res.PopupSent = true
		}
	}
	return res
}

func (n *Notifier) allowSound(kind string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := time.Now()
	if kind == n.lastKind && now.Sub(n.lastSoundAt) < 400*time.Millisecond {
		return false
	}
	n.lastSoundAt = now
	n.lastKind = kind
	return true
}

func (n *Notifier) hostEnvSlice() []string {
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
	if n.env.BusAddress != "" {
		out = append(out, "DBUS_SESSION_BUS_ADDRESS="+n.env.BusAddress)
	}
	if n.env.RuntimeDir != "" {
		out = append(out, "XDG_RUNTIME_DIR="+n.env.RuntimeDir)
	}
	if n.env.Home != "" {
		out = append(out, "HOME="+n.env.Home)
	}
	if n.env.ConfigHome != "" {
		out = append(out, "XDG_CONFIG_HOME="+n.env.ConfigHome)
	}
	return out
}

func soundCandidates(kind string) []string {
	switch kind {
	case "done":
		return []string{
			"/usr/share/sounds/freedesktop/stereo/complete.oga",
			"/usr/share/sounds/ocean/stereo/complete.oga",
		}
	case "waiting", "attention":
		return []string{
			"/usr/share/sounds/freedesktop/stereo/message-new-instant.oga",
			"/usr/share/sounds/freedesktop/stereo/window-attention.oga",
		}
	case "error":
		return []string{
			"/usr/share/sounds/freedesktop/stereo/dialog-error.oga",
			"/usr/share/sounds/freedesktop/stereo/dialog-warning.oga",
		}
	default:
		return []string{
			"/usr/share/sounds/freedesktop/stereo/message.oga",
			"/usr/share/sounds/freedesktop/stereo/bell.oga",
		}
	}
}

func (n *Notifier) playSound(kind string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	env := n.hostEnvSlice()

	for _, file := range soundCandidates(kind) {
		if _, err := os.Stat(file); err != nil {
			continue
		}
		if p, err := exec.LookPath("pw-play"); err == nil {
			cmd := exec.CommandContext(ctx, p, "--media-role", "Notification", "--volume", "0.50", file)
			cmd.Env = env
			if cmd.Run() == nil {
				return
			}
		}
		if p, err := exec.LookPath("paplay"); err == nil {
			cmd := exec.CommandContext(ctx, p, "--volume=32768", file)
			cmd.Env = env
			if cmd.Run() == nil {
				return
			}
		}
	}

	// Fallback: synthesize a soft harmonic chime WAV in memory (no external theme needed).
	wav := SynthesizeChimeWAV(kind)
	if p, err := exec.LookPath("pw-play"); err == nil {
		cmd := exec.CommandContext(ctx, p, "--media-role", "Notification", "--volume", "0.45", "-")
		cmd.Env = env
		cmd.Stdin = bytes.NewReader(wav)
		if cmd.Run() == nil {
			return
		}
	}
	if p, err := exec.LookPath("aplay"); err == nil {
		cmd := exec.CommandContext(ctx, p, "-q", "-")
		cmd.Env = env
		cmd.Stdin = bytes.NewReader(wav)
		_ = cmd.Run()
	}
}

func (n *Notifier) sendDBusNotification(ctx context.Context, ev Event) error {
	var bus *dbus.Conn
	var err error
	if n.env.BusAddress != "" {
		bus, err = dbus.Connect(n.env.BusAddress)
	} else {
		bus, err = dbus.ConnectSessionBus()
	}
	if err != nil {
		return err
	}
	defer bus.Close()

	nctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	urgency := byte(1) // normal
	if ev.Kind == "info" || ev.Kind == "paused" {
		urgency = 0 // low
	}
	hints := map[string]dbus.Variant{
		"desktop-entry":  dbus.MakeVariant("opticdeck"),
		"transient":      dbus.MakeVariant(true),
		"suppress-sound": dbus.MakeVariant(true),
		"urgency":        dbus.MakeVariant(urgency),
	}
	var id uint32
	return bus.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications").
		CallWithContext(nctx, "org.freedesktop.Notifications.Notify", 0,
			"OpticDeck", uint32(0), "opticdeck", ev.Title, ev.Body, []string{}, hints, int32(4500)).
		Store(&id)
}

type tone struct {
	freq float64
	ms   int
	gap  int
}

// SynthesizeChimeWAV builds a clean 16-bit mono PCM WAV chime for each event kind.
func SynthesizeChimeWAV(kind string) []byte {
	const sampleRate = 22050
	var seq []tone
	switch kind {
	case "done":
		seq = []tone{{523.25, 110, 20}, {783.99, 170, 0}} // C5 -> G5
	case "waiting", "attention":
		seq = []tone{{659.25, 95, 55}, {659.25, 120, 0}} // E5 -> E5
	case "error":
		seq = []tone{{329.63, 120, 25}, {220.00, 180, 0}} // E4 -> A3
	default:
		seq = []tone{{587.33, 95, 0}} // D5
	}
	totalSamples := 0
	for _, t := range seq {
		totalSamples += (t.ms + t.gap) * sampleRate / 1000
	}
	pcm := make([]int16, 0, totalSamples)
	for _, t := range seq {
		n := t.ms * sampleRate / 1000
		for i := 0; i < n; i++ {
			pos := float64(i) / float64(sampleRate)
			env := 0.5 * (1 - math.Cos(2*math.Pi*float64(i)/float64(max(1, n-1)))) // Hann window
			val := (0.75*math.Sin(2*math.Pi*t.freq*pos) + 0.25*math.Sin(4*math.Pi*t.freq*pos)) * env * 0.28
			pcm = append(pcm, int16(val*32767))
		}
		gapN := t.gap * sampleRate / 1000
		for i := 0; i < gapN; i++ {
			pcm = append(pcm, 0)
		}
	}
	dataSize := len(pcm) * 2
	var buf bytes.Buffer
	buf.Grow(44 + dataSize)
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVEfmt ")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(&buf, binary.LittleEndian, uint32(sampleRate*2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(dataSize))
	_ = binary.Write(&buf, binary.LittleEndian, pcm)
	return buf.Bytes()
}
