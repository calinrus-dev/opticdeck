package desktop

import (
	"encoding/binary"
	"errors"
	"image"
	"math/bits"

	"github.com/jezek/xgb/xproto"
)

// FrameInto samples the private X11 framebuffer directly into one output tile.
func (d *Desktop) FrameInto(output *image.RGBA, tile, area image.Rectangle) error {
	setup := xproto.Setup(d.conn)
	screen := setup.DefaultScreen(d.conn)
	var depthOK bool
	for _, format := range setup.PixmapFormats {
		if format.Depth == screen.RootDepth && format.BitsPerPixel == 32 {
			depthOK = true
			break
		}
	}
	if !depthOK {
		return errors.New("the virtual display does not use 32-bit packed pixels")
	}
	var visual xproto.VisualInfo
	for _, depth := range screen.AllowedDepths {
		for _, candidate := range depth.Visuals {
			if candidate.VisualId == screen.RootVisual {
				visual = candidate
			}
		}
	}
	if visual.RedMask == 0 || visual.GreenMask == 0 || visual.BlueMask == 0 {
		return errors.New("the virtual display has no RGB pixel masks")
	}
	w, h := d.Size()
	if !area.In(image.Rect(0, 0, w, h)) || area.Empty() || area.Dx() > 8_000_000/area.Dy() {
		return errors.New("capture region must fit within the desktop and contain at most 8 million pixels")
	}
	frame, err := xproto.GetImage(d.conn, xproto.ImageFormatZPixmap, xproto.Drawable(d.root), int16(area.Min.X), int16(area.Min.Y), uint16(area.Dx()), uint16(area.Dy()), ^uint32(0)).Reply()
	if err != nil {
		return err
	}
	areaW, areaH := area.Dx(), area.Dy()
	if len(frame.Data) < areaW*areaH*4 {
		return errors.New("short X11 image reply")
	}
	tileW, tileH := tile.Dx(), tile.Dy()
	if tileW <= 0 || tileH <= 0 {
		return nil
	}
	// Precompute source offsets outside the inner loop to avoid per-pixel divisions.
	srcX := make([]int, tileW)
	for x := 0; x < tileW; x++ {
		srcX[x] = (x * areaW / tileW) * 4
	}
	r, g, b := visual.RedMask, visual.GreenMask, visual.BlueMask
	rs, gs, bs := bits.TrailingZeros32(r), bits.TrailingZeros32(g), bits.TrailingZeros32(b)
	rm, gm, bm := r>>rs, g>>gs, b>>bs
	msb := setup.ImageByteOrder == xproto.ImageOrderMSBFirst
	data := frame.Data

	// Fast path for standard 8-bit-per-channel truecolor (24/32-bit Xvnc).
	if !msb && rm == 0xff && gm == 0xff && bm == 0xff && rs%8 == 0 && gs%8 == 0 && bs%8 == 0 {
		rOff, gOff, bOff := rs/8, gs/8, bs/8
		for y := 0; y < tileH; y++ {
			rowBase := (y * areaH / tileH) * areaW * 4
			dest := output.PixOffset(tile.Min.X, tile.Min.Y+y)
			for x := 0; x < tileW; x++ {
				at := rowBase + srcX[x]
				output.Pix[dest] = data[at+rOff]
				output.Pix[dest+1] = data[at+gOff]
				output.Pix[dest+2] = data[at+bOff]
				output.Pix[dest+3] = 255
				dest += 4
			}
		}
		return nil
	}

	order := binary.ByteOrder(binary.LittleEndian)
	if msb {
		order = binary.BigEndian
	}
	for y := 0; y < tileH; y++ {
		rowBase := (y * areaH / tileH) * areaW * 4
		dest := output.PixOffset(tile.Min.X, tile.Min.Y+y)
		for x := 0; x < tileW; x++ {
			at := rowBase + srcX[x]
			pixel := order.Uint32(data[at : at+4])
			output.Pix[dest] = byte(((pixel & r) >> rs) * 255 / rm)
			output.Pix[dest+1] = byte(((pixel & g) >> gs) * 255 / gm)
			output.Pix[dest+2] = byte(((pixel & b) >> bs) * 255 / bm)
			output.Pix[dest+3] = 255
			dest += 4
		}
	}
	return nil
}
