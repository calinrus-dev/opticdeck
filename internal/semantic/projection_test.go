package semantic

import (
	"testing"

	"github.com/calinrus-dev/vassago/internal/desktop"
	"github.com/calinrus-dev/vassago/internal/model"
)

func TestVisibleBoundsPreservesFragmentOrderAndLimit(t *testing.T) {
	// Each vertical strip splits one fragment. At the limit all 128
	// remaining strips tie, so the first (leftmost) must win.
	control := model.Rect{Width: 255, Height: 20}
	var windows []desktop.Window
	for x := 1; x < control.Width; x += 2 {
		windows = append(windows, desktop.Window{
			ID: uint32(x + 1), Z: x, Bounds: model.Rect{X: x, Width: 1, Height: 20},
		})
	}
	if got := visibleBounds(control, 1, 0, windows); got != (model.Rect{Width: 1, Height: 20}) {
		t.Fatalf("first visible strip at the limit: %+v", got)
	}
	// A horizontal strip splits each remaining fragment in two.
	windows = append(windows, desktop.Window{ID: 256, Z: 256, Frame: model.Rect{Y: 10, Width: 255, Height: 1}})
	if got := visibleBounds(control, 1, 0, windows); got != (model.Rect{}) {
		t.Fatalf("fragmented control exceeded the limit: %+v", got)
	}
}

func TestWindowRoleAliases(t *testing.T) {
	for _, role := range []string{" popup_menu ", "Tool-Tip", "INPUT_METHOD-WINDOW"} {
		if !ownsWindow(role) {
			t.Errorf("missing window boundary for %q", role)
		}
	}
	if ownsWindow("menu-item") {
		t.Fatal("ordinary menu item became its own window boundary")
	}
}

// Measure the CPU work for one AT-SPI control after receiving its geometry.
// Neither the D-Bus round trips nor X11 window discovery are included.
func BenchmarkControlGeometry(b *testing.B) {
	windows := []desktop.Window{
		{ID: 1, PID: 42, Z: 0, Bounds: model.Rect{Width: 1280, Height: 800}},
		{ID: 2, Z: 1, Frame: model.Rect{X: 800, Width: 400, Height: 600}},
		{ID: 3, Z: 2, Bounds: model.Rect{X: 150, Y: 96, Width: 20, Height: 16}},
	}
	control := model.Rect{X: 100, Y: 90, Width: 140, Height: 32}
	for b.Loop() {
		w, ok := windowFor(control, "push button", "panel", 42, 1, windows)
		if !ok {
			b.Fatal("lost the parent window")
		}
		visibleBounds(intersect(control, w.Bounds), w.ID, w.Z, windows)
	}
}

func BenchmarkKeyBinding(b *testing.B) {
	for b.Loop() {
		keyBinding("s;Alt+F:S;<Control><Shift>s")
	}
}
