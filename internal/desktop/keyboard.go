package desktop

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jezek/xgb/xproto"
)

var namedKeys = map[string]uint32{
	"return": 0xff0d, "enter": 0xff0d, "escape": 0xff1b, "esc": 0xff1b,
	"tab": 0xff09, "backspace": 0xff08, "delete": 0xffff, "del": 0xffff,
	"insert": 0xff63, "home": 0xff50, "end": 0xff57, "pageup": 0xff55, "pagedown": 0xff56,
	"left": 0xff51, "up": 0xff52, "right": 0xff53, "down": 0xff54,
	"arrowleft": 0xff51, "arrowup": 0xff52, "arrowright": 0xff53, "arrowdown": 0xff54,
	"space": 0x20, "plus": 0x2b, "minus": 0x2d,
	"shift": 0xffe1, "shift_l": 0xffe1, "shift_r": 0xffe2,
	"ctrl": 0xffe3, "control": 0xffe3, "control_l": 0xffe3, "control_r": 0xffe4,
	"alt": 0xffe9, "alt_l": 0xffe9, "alt_r": 0xffea,
	"super": 0xffeb, "meta": 0xffeb, "super_l": 0xffeb, "super_r": 0xffec,
	"capslock": 0xffe5, "numlock": 0xff7f, "print": 0xff61, "pause": 0xff13, "menu": 0xff67,
}

func keysym(key string) (uint32, error) {
	if v, ok := namedKeys[strings.ToLower(key)]; ok {
		return v, nil
	}
	if len(key) >= 2 && (key[0] == 'F' || key[0] == 'f') {
		n, err := strconv.Atoi(key[1:])
		if err == nil && n >= 1 && n <= 35 {
			return uint32(0xffbd + n), nil
		}
	}
	if !utf8.ValidString(key) || utf8.RuneCountInString(key) != 1 {
		return 0, errors.New("unsupported key name; use one Unicode character or a supported named key")
	}
	r, _ := utf8.DecodeRuneInString(key)
	if r < 0x20 || r == 0x7f {
		return 0, errors.New("use a named key for control characters")
	}
	if r <= 0xff {
		return uint32(r), nil
	}
	return 0x01000000 | uint32(r), nil
}

type mappedKey struct {
	code  xproto.Keycode
	shift bool
}

func (d *Desktop) keymap() (map[uint32]mappedKey, error) {
	d.keymapMu.Lock()
	if d.keymapCache != nil {
		m := d.keymapCache
		d.keymapMu.Unlock()
		return m, nil
	}
	d.keymapMu.Unlock()
	s := xproto.Setup(d.conn)
	r, err := xproto.GetKeyboardMapping(d.conn, s.MinKeycode, byte(int(s.MaxKeycode)-int(s.MinKeycode)+1)).Reply()
	if err != nil {
		return nil, err
	}
	per := int(r.KeysymsPerKeycode)
	if per < 1 {
		return nil, errors.New("X11 keyboard mapping is empty")
	}
	result := make(map[uint32]mappedKey, len(r.Keysyms)/per*2)
	for i := 0; i < len(r.Keysyms); i += per {
		for column := 0; column < per && column < 2; column++ {
			v := uint32(r.Keysyms[i+column])
			if v == 0 {
				continue
			}
			if _, exists := result[v]; !exists {
				result[v] = mappedKey{xproto.Keycode(int(s.MinKeycode) + i/per), column == 1}
			}
		}
	}
	d.keymapMu.Lock()
	d.keymapCache = result
	d.keymapMu.Unlock()
	return result, nil
}

// TypeText sends individual X11 key events for ASCII/basic text, useful for
// terminals, games, and canvases that ignore clipboard paste.
func (d *Desktop) TypeText(ctx context.Context, text string) error {
	if !utf8.ValidString(text) || len(text) > 4096 {
		return errors.New("type_text requires valid UTF-8 and at most 4096 bytes")
	}
	if text == "" {
		return nil
	}
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	mapping, err := d.keymap()
	if err != nil {
		return err
	}
	shift, hasShift := mapping[0xffe1]
	for _, r := range text {
		if err := ctx.Err(); err != nil {
			return err
		}
		var sym uint32
		switch r {
		case '\n':
			sym = 0xff0d
		case '\t':
			sym = 0xff09
		case '\r':
			continue
		default:
			if r < 0x20 || r == 0x7f {
				return errors.New("type_text does not accept control characters other than newline and tab")
			}
			if r <= 0xff {
				sym = uint32(r)
			} else {
				sym = 0x01000000 | uint32(r)
			}
		}
		m, ok := mapping[sym]
		if !ok {
			return errors.New("character is not in the virtual X11 keyboard map; use set_text for Unicode")
		}
		if m.shift {
			if !hasShift {
				return errors.New("virtual keyboard has no Shift key")
			}
			if err := d.fake(xproto.KeyPress, byte(shift.code), 0, 0); err != nil {
				return err
			}
		}
		pressErr := d.fake(xproto.KeyPress, byte(m.code), 0, 0)
		relErr := d.fake(xproto.KeyRelease, byte(m.code), 0, 0)
		var shiftErr error
		if m.shift {
			shiftErr = d.fake(xproto.KeyRelease, byte(shift.code), 0, 0)
		}
		if pressErr != nil {
			return pressErr
		}
		if relErr != nil {
			return relErr
		}
		if shiftErr != nil {
			return shiftErr
		}
	}
	return nil
}

func (d *Desktop) PressKey(key string) error {
	return d.shortcut(context.Background(), []string{key}, 0)
}

func (d *Desktop) HoldKey(ctx context.Context, key string, duration time.Duration) error {
	return d.shortcut(ctx, []string{key}, duration)
}

func (d *Desktop) Shortcut(chord string) error {
	if len(chord) > 256 {
		return errors.New("shortcut is too long")
	}
	parts := strings.Split(chord, "+")
	if len(parts) > 8 {
		return errors.New("too many shortcut modifiers")
	}
	return d.shortcut(context.Background(), parts, 0)
}

func (d *Desktop) shortcut(ctx context.Context, parts []string, duration time.Duration) error {
	if len(parts) == 0 {
		return errors.New("empty shortcut")
	}
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	mapping, err := d.keymap()
	if err != nil {
		return err
	}
	var codes []xproto.Keycode
	seen := make(map[xproto.Keycode]bool)
	appendCode := func(c xproto.Keycode) {
		if !seen[c] {
			codes = append(codes, c)
			seen[c] = true
		}
	}
	for i, part := range parts {
		key := strings.TrimSpace(part)
		if part == " " {
			key = "Space"
		}
		if key == "" {
			return errors.New("empty shortcut component; use Plus for the plus key")
		}
		v, err := keysym(key)
		if err != nil {
			return err
		}
		if i < len(parts)-1 && v != 0xffe1 && v != 0xffe2 && v != 0xffe3 && v != 0xffe4 && v != 0xffe9 && v != 0xffea && v != 0xffeb && v != 0xffec {
			return errors.New("shortcut components before the final key must be modifiers")
		}
		m, ok := mapping[v]
		if !ok {
			return errors.New("key is not in the virtual X11 keyboard map; use set_text/clipboard for text")
		}
		if m.shift {
			shift, ok := mapping[0xffe1]
			if !ok {
				return errors.New("virtual keyboard has no Shift key")
			}
			appendCode(shift.code)
		}
		appendCode(m.code)
	}
	var pressed []xproto.Keycode
	defer func() {
		for i := len(pressed) - 1; i >= 0; i-- {
			_ = d.fake(xproto.KeyRelease, byte(pressed[i]), 0, 0)
		}
	}()
	for _, code := range codes {
		pressed = append(pressed, code)
		if err := d.fake(xproto.KeyPress, byte(code), 0, 0); err != nil {
			return err
		}
	}
	if duration > 0 {
		timer := time.NewTimer(duration)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err() // The deferred releases keep the key from sticking.
		case <-timer.C:
		}
	}
	for len(pressed) > 0 {
		i := len(pressed) - 1
		if err := d.fake(xproto.KeyRelease, byte(pressed[i]), 0, 0); err != nil {
			return err
		}
		pressed = pressed[:i]
	}
	return nil
}
