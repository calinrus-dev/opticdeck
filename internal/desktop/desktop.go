// Package desktop talks only to the explicitly selected virtual X11 server.
package desktop

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/calinrus-dev/vassago/internal/model"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

const maxClipboard = 1 << 20

type Window struct {
	ID     uint32
	PID    uint32
	Name   string
	Bounds model.Rect
	Frame  model.Rect
	Z      int
}

type Desktop struct {
	conn        *xgb.Conn
	root        xproto.Window
	owner       xproto.Window
	atoms       map[string]xproto.Atom
	events      chan struct{}
	done        chan struct{}
	once        sync.Once
	inputMu     sync.Mutex
	clipMu      sync.Mutex
	clip        string
	pending     map[xproto.Window]chan xproto.SelectionNotifyEvent
	keymapMu    sync.Mutex
	keymapCache map[uint32]mappedKey
}

// Open never consults DISPLAY: callers must provide a local virtual display.
func Open(display string) (*Desktop, error) {
	if !strings.HasPrefix(display, ":") || strings.ContainsAny(display, "/\\ \t\r\n") {
		return nil, errors.New("an explicit local X11 display such as :100 is required")
	}
	c, err := xgb.NewConnDisplay(display)
	if err != nil {
		return nil, fmt.Errorf("connect X11 %s: %w", display, err)
	}
	d := &Desktop{conn: c, root: xproto.Setup(c).DefaultScreen(c).Root, atoms: make(map[string]xproto.Atom), events: make(chan struct{}, 1), done: make(chan struct{}), pending: make(map[xproto.Window]chan xproto.SelectionNotifyEvent)}
	fail := func(err error) (*Desktop, error) { c.Close(); return nil, err }
	if err = xtest.Init(c); err != nil {
		return fail(fmt.Errorf("XTEST is required: %w", err))
	}
	for _, name := range []string{
		"_NET_CLIENT_LIST_STACKING", "_NET_FRAME_EXTENTS", "_NET_WM_PID", "_NET_WM_NAME",
		"_NET_ACTIVE_WINDOW", "_NET_CLOSE_WINDOW", "_NET_WM_STATE",
		"_NET_WM_STATE_MAXIMIZED_VERT", "_NET_WM_STATE_MAXIMIZED_HORZ",
		"_NET_MOVERESIZE_WINDOW", "WM_CHANGE_STATE", "WM_NAME",
		"UTF8_STRING", "CLIPBOARD", "TARGETS", "TEXT", "STRING", "INCR", "SEMADESK_CLIPBOARD",
	} {
		a, e := xproto.InternAtom(c, false, uint16(len(name)), name).Reply()
		if e != nil {
			return fail(e)
		}
		d.atoms[name] = a.Atom
	}
	d.owner, err = xproto.NewWindowId(c)
	if err != nil {
		return fail(err)
	}
	if err = xproto.CreateWindowChecked(c, 0, d.owner, d.root, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly, 0, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange}).Check(); err != nil {
		return fail(err)
	}
	if err = xproto.ChangeWindowAttributesChecked(c, d.root, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange | xproto.EventMaskSubstructureNotify | xproto.EventMaskStructureNotify}).Check(); err != nil {
		return fail(err)
	}
	go d.eventLoop()
	return d, nil
}

func (d *Desktop) Close() error {
	d.once.Do(func() { d.conn.Close(); <-d.done })
	return nil
}

func (d *Desktop) Events() <-chan struct{} { return d.events }

func (d *Desktop) changed() {
	select {
	case d.events <- struct{}{}:
	default:
	}
}

func (d *Desktop) eventLoop() {
	defer close(d.done)
	for {
		event, err := d.conn.WaitForEvent()
		if event == nil {
			if err != nil {
				d.changed()
				continue // An asynchronous BadWindow is not a lost connection.
			}
			return
		}
		switch e := event.(type) {
		case xproto.SelectionRequestEvent:
			d.selectionRequest(e)
		case xproto.SelectionNotifyEvent:
			d.clipMu.Lock()
			ch := d.pending[e.Requestor]
			d.clipMu.Unlock()
			if ch != nil {
				select {
				case ch <- e:
				default:
				}
			}
		case xproto.MappingNotifyEvent:
			d.keymapMu.Lock()
			d.keymapCache = nil
			d.keymapMu.Unlock()
		case xproto.ConfigureNotifyEvent, xproto.PropertyNotifyEvent, xproto.MapNotifyEvent, xproto.UnmapNotifyEvent, xproto.DestroyNotifyEvent, xproto.ReparentNotifyEvent, xproto.FocusInEvent, xproto.FocusOutEvent:
			d.changed()
		}
	}
}

func (d *Desktop) Size() (int, int) {
	g, err := xproto.GetGeometry(d.conn, xproto.Drawable(d.root)).Reply()
	if err != nil || g == nil {
		return 0, 0
	}
	return int(g.Width), int(g.Height)
}

func (d *Desktop) queryProperty(w xproto.Window, name string, limit uint32) xproto.GetPropertyCookie {
	return xproto.GetProperty(d.conn, false, w, d.atoms[name], xproto.GetPropertyTypeAny, 0, limit)
}

func uints(p *xproto.GetPropertyReply) []uint32 {
	if p == nil || p.Format != 32 {
		return nil
	}
	r := make([]uint32, len(p.Value)/4)
	for i := range r {
		r[i] = xgb.Get32(p.Value[i*4:])
	}
	return r
}

func (d *Desktop) readWindow(w xproto.Window) (Window, bool) {
	// Pipeline independent reads for one mapped window. Drain every reply
	// even when the window disappears during the scan.
	geometry := xproto.GetGeometry(d.conn, xproto.Drawable(w))
	position := xproto.TranslateCoordinates(d.conn, w, d.root, 0, 0)
	pid := d.queryProperty(w, "_NET_WM_PID", 1)
	name := d.queryProperty(w, "_NET_WM_NAME", 1024)
	frame := d.queryProperty(w, "_NET_FRAME_EXTENTS", 4)
	g, geomErr := geometry.Reply()
	p, posErr := position.Reply()
	pidProp, _ := pid.Reply()
	nameProp, _ := name.Reply()
	frameProp, _ := frame.Reply()
	if geomErr != nil || posErr != nil || g == nil || p == nil || g.Width == 0 || g.Height == 0 {
		return Window{}, false
	}
	b := model.Rect{X: int(p.DstX), Y: int(p.DstY), Width: int(g.Width), Height: int(g.Height)}
	item := Window{ID: uint32(w), Bounds: b, Frame: b}
	if v := uints(pidProp); len(v) > 0 {
		item.PID = v[0]
	}
	if nameProp == nil || len(nameProp.Value) == 0 {
		nameProp, _ = d.queryProperty(w, "WM_NAME", 1024).Reply()
	}
	if nameProp != nil {
		item.Name = strings.ToValidUTF8(string(nameProp.Value), "�")
	}
	if v := uints(frameProp); len(v) == 4 && v[0] < 65536 && v[1] < 65536 && v[2] < 65536 && v[3] < 65536 {
		item.Frame = model.Rect{X: b.X - int(v[0]), Y: b.Y - int(v[2]), Width: b.Width + int(v[0]+v[1]), Height: b.Height + int(v[2]+v[3])}
	}
	return item, true
}

// Windows includes managed clients and mapped override-redirect popups. Root
// sibling ranks reconcile popup order with the EWMH client stacking list.
func (d *Desktop) Windows() ([]Window, error) {
	rootTree, err := xproto.QueryTree(d.conn, d.root).Reply()
	if err != nil {
		return nil, err
	}
	stack, err := d.queryProperty(d.root, "_NET_CLIENT_LIST_STACKING", 16384).Reply()
	if err != nil {
		return nil, err
	}
	clients := uints(stack)
	ranks := make(map[xproto.Window]int, len(rootTree.Children))
	for i, w := range rootTree.Children {
		ranks[w] = i
	}
	frames := make(map[xproto.Window]bool)
	type ranked struct {
		Window
		rank, order int
	}
	var result []ranked
	add := func(w xproto.Window, rank, order int) {
		if w == d.owner {
			return
		}
		a, e := xproto.GetWindowAttributes(d.conn, w).Reply()
		if e != nil || a == nil || a.MapState != xproto.MapStateViewable || a.Class != xproto.WindowClassInputOutput {
			return
		}
		item, ok := d.readWindow(w)
		if !ok {
			return
		}
		const events = xproto.EventMaskPropertyChange | xproto.EventMaskStructureNotify | xproto.EventMaskFocusChange
		if a.YourEventMask&events != events {
			_ = xproto.ChangeWindowAttributesChecked(d.conn, w, xproto.CwEventMask, []uint32{a.YourEventMask | events}).Check()
		}
		result = append(result, ranked{Window: item, rank: rank, order: order})
	}
	for i, id := range clients {
		w := xproto.Window(id)
		ancestor := w
		for depth := 0; depth < 32; depth++ {
			tree, e := xproto.QueryTree(d.conn, ancestor).Reply()
			if e != nil || tree.Parent == 0 || tree.Parent == d.root {
				break
			}
			ancestor = tree.Parent
		}
		frames[ancestor] = true
		rank, ok := ranks[ancestor]
		if !ok {
			rank = i
		}
		add(w, rank, i)
	}
	for i, w := range rootTree.Children {
		if !frames[w] {
			add(w, i, len(clients)+i)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].rank == result[j].rank {
			return result[i].order < result[j].order
		}
		return result[i].rank < result[j].rank
	})
	out := make([]Window, len(result))
	for i := range result {
		out[i] = result[i].Window
		out[i].Z = i
	}
	return out, nil
}

func (d *Desktop) fake(kind, detail byte, x, y int) error {
	return xtest.FakeInputChecked(d.conn, kind, detail, 0, d.root, int16(x), int16(y), 0).Check()
}

func (d *Desktop) Click(x, y, button, count int) error {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	w, h := d.Size()
	if x < 0 || y < 0 || x >= w || y >= h || x > 32767 || y > 32767 {
		return errors.New("click outside virtual framebuffer")
	}
	if (button != 1 && button != 2 && button != 3) || (count != 1 && count != 2) {
		return errors.New("unsupported mouse button or count")
	}
	if err := d.fake(xproto.MotionNotify, 0, x, y); err != nil {
		return err
	}
	for i := 0; i < count; i++ {
		if err := d.fake(xproto.ButtonPress, byte(button), 0, 0); err != nil {
			_ = d.fake(xproto.ButtonRelease, byte(button), 0, 0)
			return err
		}
		if err := d.fake(xproto.ButtonRelease, byte(button), 0, 0); err != nil {
			return err
		}
		if count == 2 && i == 0 {
			time.Sleep(70 * time.Millisecond)
		}
	}
	return nil
}

func (d *Desktop) Focus(window uint32) error {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	w := xproto.Window(window)
	a, err := xproto.GetWindowAttributes(d.conn, w).Reply()
	if err != nil {
		return err
	}
	if a.MapState != xproto.MapStateViewable {
		return errors.New("window is not viewable")
	}
	event := xproto.ClientMessageEvent{Format: 32, Window: w, Type: d.atoms["_NET_ACTIVE_WINDOW"], Data: xproto.ClientMessageDataUnionData32New([]uint32{2, 0, 0, 0, 0})}
	if err = xproto.SendEventChecked(d.conn, false, d.root, xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify, string(event.Bytes())).Check(); err != nil {
		return err
	}
	return xproto.SetInputFocusChecked(d.conn, xproto.InputFocusPointerRoot, w, xproto.TimeCurrentTime).Check()
}

func (d *Desktop) Move(x, y int) error {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	w, h := d.Size()
	if x < 0 || y < 0 || x >= w || y >= h || x > 32767 || y > 32767 {
		return errors.New("pointer coordinates outside virtual framebuffer")
	}
	return d.fake(xproto.MotionNotify, 0, x, y)
}

// Scroll emits X11 wheel events (4=up, 5=down, 6=left, 7=right). Positive dy
// scrolls down and positive dx scrolls right, matching standard UI conventions.
func (d *Desktop) Scroll(x, y, dx, dy int) error {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	w, h := d.Size()
	if x < 0 || y < 0 || x >= w || y >= h || x > 32767 || y > 32767 {
		return errors.New("scroll coordinates outside virtual framebuffer")
	}
	if dx == 0 && dy == 0 {
		return errors.New("scroll requires non-zero scroll_x or scroll_y")
	}
	if dx < -20 || dx > 20 || dy < -20 || dy > 20 {
		return errors.New("scroll steps must be between -20 and 20")
	}
	if err := d.fake(xproto.MotionNotify, 0, x, y); err != nil {
		return err
	}
	emit := func(button byte, count int) error {
		for i := 0; i < count; i++ {
			if err := d.fake(xproto.ButtonPress, button, 0, 0); err != nil {
				_ = d.fake(xproto.ButtonRelease, button, 0, 0)
				return err
			}
			if err := d.fake(xproto.ButtonRelease, button, 0, 0); err != nil {
				return err
			}
		}
		return nil
	}
	if dy > 0 {
		if err := emit(5, dy); err != nil {
			return err
		}
	} else if dy < 0 {
		if err := emit(4, -dy); err != nil {
			return err
		}
	}
	if dx > 0 {
		if err := emit(7, dx); err != nil {
			return err
		}
	} else if dx < 0 {
		if err := emit(6, -dx); err != nil {
			return err
		}
	}
	return nil
}

// Drag presses left mouse button at (x1,y1), interpolates smoothly to (x2,y2),
// and releases. Deferred release guarantees no stuck button on cancellation.
func (d *Desktop) Drag(ctx context.Context, x1, y1, x2, y2, steps int) error {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	w, h := d.Size()
	if x1 < 0 || y1 < 0 || x1 >= w || y1 >= h || x2 < 0 || y2 < 0 || x2 >= w || y2 >= h ||
		x1 > 32767 || y1 > 32767 || x2 > 32767 || y2 > 32767 {
		return errors.New("drag coordinates outside virtual framebuffer")
	}
	if steps <= 0 {
		steps = 10
	}
	if steps > 60 {
		steps = 60
	}
	if err := d.fake(xproto.MotionNotify, 0, x1, y1); err != nil {
		return err
	}
	if err := d.fake(xproto.ButtonPress, 1, 0, 0); err != nil {
		return err
	}
	released := false
	defer func() {
		if !released {
			_ = d.fake(xproto.ButtonRelease, 1, 0, 0)
		}
	}()
	for i := 1; i <= steps; i++ {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(12 * time.Millisecond):
		}
		cx := x1 + (x2-x1)*i/steps
		cy := y1 + (y2-y1)*i/steps
		if err := d.fake(xproto.MotionNotify, 0, cx, cy); err != nil {
			return err
		}
	}
	if err := d.fake(xproto.ButtonRelease, 1, 0, 0); err != nil {
		return err
	}
	released = true
	return nil
}

func (d *Desktop) ActiveWindow() uint32 {
	p, err := d.queryProperty(d.root, "_NET_ACTIVE_WINDOW", 1).Reply()
	if err != nil {
		return 0
	}
	if v := uints(p); len(v) > 0 {
		return v[0]
	}
	return 0
}

func (d *Desktop) CloseWindow(window uint32) error {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	w := xproto.Window(window)
	event := xproto.ClientMessageEvent{
		Format: 32,
		Window: w,
		Type:   d.atoms["_NET_CLOSE_WINDOW"],
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{0, 2, 0, 0, 0}),
	}
	return xproto.SendEventChecked(d.conn, false, d.root, xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify, string(event.Bytes())).Check()
}

func (d *Desktop) SetWindowState(window uint32, action string) error {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	w := xproto.Window(window)
	switch action {
	case "maximize", "restore":
		op := uint32(1) // _NET_WM_STATE_ADD
		if action == "restore" {
			op = 0 // _NET_WM_STATE_REMOVE
		}
		event := xproto.ClientMessageEvent{
			Format: 32,
			Window: w,
			Type:   d.atoms["_NET_WM_STATE"],
			Data: xproto.ClientMessageDataUnionData32New([]uint32{
				op,
				uint32(d.atoms["_NET_WM_STATE_MAXIMIZED_VERT"]),
				uint32(d.atoms["_NET_WM_STATE_MAXIMIZED_HORZ"]),
				2, 0,
			}),
		}
		return xproto.SendEventChecked(d.conn, false, d.root, xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify, string(event.Bytes())).Check()
	case "minimize":
		// ICCCM IconicState = 3
		event := xproto.ClientMessageEvent{
			Format: 32,
			Window: w,
			Type:   d.atoms["WM_CHANGE_STATE"],
			Data:   xproto.ClientMessageDataUnionData32New([]uint32{3, 0, 0, 0, 0}),
		}
		return xproto.SendEventChecked(d.conn, false, d.root, xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify, string(event.Bytes())).Check()
	default:
		return fmt.Errorf("unsupported window state action %q", action)
	}
}

func (d *Desktop) MoveResizeWindow(window uint32, x, y, width, height *int) error {
	d.inputMu.Lock()
	defer d.inputMu.Unlock()
	dw, dh := d.Size()
	var flags uint32 = 2 << 12 // source indication = pager/tool
	var vx, vy, vw, vh uint32
	if x != nil {
		if *x < 0 || *x >= dw {
			return errors.New("window x outside virtual framebuffer")
		}
		flags |= 1 << 8
		vx = uint32(*x)
	}
	if y != nil {
		if *y < 0 || *y >= dh {
			return errors.New("window y outside virtual framebuffer")
		}
		flags |= 1 << 9
		vy = uint32(*y)
	}
	if width != nil {
		if *width < 64 || *width > dw {
			return errors.New("window width out of range")
		}
		flags |= 1 << 10
		vw = uint32(*width)
	}
	if height != nil {
		if *height < 64 || *height > dh {
			return errors.New("window height out of range")
		}
		flags |= 1 << 11
		vh = uint32(*height)
	}
	if flags == (2 << 12) {
		return errors.New("move/resize requires at least one of x, y, width, height")
	}
	event := xproto.ClientMessageEvent{
		Format: 32,
		Window: xproto.Window(window),
		Type:   d.atoms["_NET_MOVERESIZE_WINDOW"],
		Data:   xproto.ClientMessageDataUnionData32New([]uint32{flags, vx, vy, vw, vh}),
	}
	return xproto.SendEventChecked(d.conn, false, d.root, xproto.EventMaskSubstructureRedirect|xproto.EventMaskSubstructureNotify, string(event.Bytes())).Check()
}

// SetClipboard owns CLIPBOARD and responds to UTF-8 ICCCM selection requests.
func (d *Desktop) SetClipboard(text string) error {
	if !utf8.ValidString(text) || len(text) > maxClipboard {
		return errors.New("clipboard must be valid UTF-8 and at most 1 MiB")
	}
	d.clipMu.Lock()
	d.clip = text
	d.clipMu.Unlock()
	return xproto.SetSelectionOwnerChecked(d.conn, d.owner, d.atoms["CLIPBOARD"], xproto.TimeCurrentTime).Check()
}

func (d *Desktop) selectionRequest(e xproto.SelectionRequestEvent) {
	property := e.Property
	if property == 0 {
		property = e.Target
	}
	d.clipMu.Lock()
	text := d.clip
	d.clipMu.Unlock()
	var data []byte
	format := byte(8)
	kind := d.atoms["UTF8_STRING"]
	ok := e.Selection == d.atoms["CLIPBOARD"]
	switch e.Target {
	case d.atoms["TARGETS"]:
		kind, format = xproto.AtomAtom, 32
		data = make([]byte, 16)
		for i, a := range []xproto.Atom{d.atoms["TARGETS"], d.atoms["UTF8_STRING"], d.atoms["TEXT"], d.atoms["STRING"]} {
			xgb.Put32(data[i*4:], uint32(a))
		}
	case d.atoms["UTF8_STRING"], d.atoms["TEXT"]:
		data = []byte(text)
	case d.atoms["STRING"]:
		kind = d.atoms["STRING"]
		for _, r := range text {
			if r > 255 {
				data = append(data, '?')
			} else {
				data = append(data, byte(r))
			}
		}
	default:
		ok = false
	}
	if ok {
		// Chunks stay below even the minimum core X11 request-size limit.
		if len(data) == 0 {
			ok = xproto.ChangePropertyChecked(d.conn, xproto.PropModeReplace, e.Requestor, property, kind, format, 0, nil).Check() == nil
		}
		for offset := 0; offset < len(data) && ok; {
			n := len(data) - offset
			if n > 60000 {
				n = 60000
			}
			mode := byte(xproto.PropModeAppend)
			if offset == 0 {
				mode = xproto.PropModeReplace
			}
			ok = xproto.ChangePropertyChecked(d.conn, mode, e.Requestor, property, kind, format, uint32(n)/uint32(format/8), data[offset:offset+n]).Check() == nil
			offset += n
		}
	}
	if !ok {
		property = 0
	}
	notification := xproto.SelectionNotifyEvent{Time: e.Time, Requestor: e.Requestor, Selection: e.Selection, Target: e.Target, Property: property}
	_ = xproto.SendEventChecked(d.conn, false, e.Requestor, 0, string(notification.Bytes())).Check()
}

// Clipboard requests a separate hidden requestor window per call, so late
// SelectionNotify events after a timeout cannot satisfy a later request.
func (d *Desktop) Clipboard() (string, error) {
	owner, err := xproto.GetSelectionOwner(d.conn, d.atoms["CLIPBOARD"]).Reply()
	if err != nil {
		return "", err
	}
	if owner.Owner == 0 {
		return "", nil
	}
	if owner.Owner == d.owner {
		d.clipMu.Lock()
		defer d.clipMu.Unlock()
		return d.clip, nil
	}
	w, err := xproto.NewWindowId(d.conn)
	if err != nil {
		return "", err
	}
	if err = xproto.CreateWindowChecked(d.conn, 0, w, d.root, 0, 0, 1, 1, 0, xproto.WindowClassInputOnly, 0, 0, nil).Check(); err != nil {
		return "", err
	}
	defer xproto.DestroyWindow(d.conn, w)
	ch := make(chan xproto.SelectionNotifyEvent, 2)
	d.clipMu.Lock()
	d.pending[w] = ch
	d.clipMu.Unlock()
	defer func() { d.clipMu.Lock(); delete(d.pending, w); d.clipMu.Unlock() }()
	for _, target := range []xproto.Atom{d.atoms["UTF8_STRING"], d.atoms["STRING"]} {
		if err = xproto.ConvertSelectionChecked(d.conn, w, d.atoms["CLIPBOARD"], target, d.atoms["SEMADESK_CLIPBOARD"], xproto.TimeCurrentTime).Check(); err != nil {
			return "", err
		}
		var e xproto.SelectionNotifyEvent
		select {
		case e = <-ch:
		case <-time.After(2 * time.Second):
			return "", errors.New("clipboard owner did not respond")
		case <-d.done:
			return "", errors.New("X11 connection closed")
		}
		if e.Property == 0 {
			continue
		}
		p, err := xproto.GetProperty(d.conn, true, w, e.Property, xproto.GetPropertyTypeAny, 0, maxClipboard/4+1).Reply()
		if err != nil {
			return "", err
		}
		if p.Type == d.atoms["INCR"] {
			return "", errors.New("incremental INCR clipboard transfer is unsupported")
		}
		if p.BytesAfter > 0 || len(p.Value) > maxClipboard {
			return "", errors.New("clipboard exceeds 1 MiB")
		}
		if p.Format != 8 {
			return "", errors.New("clipboard does not contain 8-bit text")
		}
		if p.Type == d.atoms["STRING"] {
			r := make([]rune, len(p.Value))
			for i, b := range p.Value {
				r[i] = rune(b)
			}
			return string(r), nil
		}
		if !utf8.Valid(p.Value) {
			return "", errors.New("clipboard text is not UTF-8")
		}
		return string(p.Value), nil
	}
	return "", errors.New("clipboard owner supports neither UTF8_STRING nor STRING")
}

func (d *Desktop) Paste(text string) error {
	if err := d.SetClipboard(text); err != nil {
		return err
	}
	return d.Shortcut("Ctrl+v")
}
