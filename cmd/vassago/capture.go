package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
)

type captureInfo struct {
	Output      string `json:"output,omitempty"`
	Grid        string `json:"grid"`
	Tile        string `json:"tile"`
	Region      string `json:"region"`
	Frames      string `json:"times_ms"`
	ExpectFrame string `json:"expect_frame,omitempty"`
}

// CLI and MCP share the same response limits and native-coordinate metadata.
func readCapture(ctx context.Context, st state, in captureInput) ([]byte, captureInfo, error) {
	var meta captureInfo
	res, err := localRequest(ctx, st, "/api/capture", in)
	if err != nil {
		return nil, meta, err
	}
	defer res.Body.Close()
	const maxJPEG = 2 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, maxJPEG+1))
	if err != nil {
		return nil, meta, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, meta, fmt.Errorf("capture failed (HTTP %d): %.512s", res.StatusCode, b)
	}
	if len(b) > maxJPEG {
		return nil, meta, errors.New("capture exceeded JPEG size limit")
	}
	if res.Header.Get("Content-Type") != "image/jpeg" || len(b) < 4 || b[0] != 0xff || b[1] != 0xd8 || b[len(b)-2] != 0xff || b[len(b)-1] != 0xd9 {
		return nil, meta, errors.New("expected a complete JPEG capture")
	}
	meta.Grid = res.Header.Get("X-OpticDeck-Grid")
	meta.Tile = res.Header.Get("X-OpticDeck-Tile")
	meta.Region = res.Header.Get("X-OpticDeck-Region")
	meta.Frames = res.Header.Get("X-OpticDeck-Frames")
	meta.ExpectFrame = res.Header.Get("X-OpticDeck-Frame-Guard")
	return b, meta, nil
}

func captureCommand(args []string) error {
	fs := flag.NewFlagSet("capture", flag.ContinueOnError)
	dir := fs.String("state-dir", defaultDir(), "private state directory")
	output := fs.String("output", "", "new JPEG file (required)")
	var in captureInput
	fs.IntVar(&in.Frames, "frames", 1, "frames in one JPEG (1–9)")
	fs.IntVar(&in.Interval, "interval-ms", 220, "sample spacing in milliseconds (100–500)")
	fs.IntVar(&in.X, "x", 0, "crop origin X in desktop pixels")
	fs.IntVar(&in.Y, "y", 0, "crop origin Y in desktop pixels")
	fs.IntVar(&in.Width, "width", 0, "crop width in desktop pixels")
	fs.IntVar(&in.Height, "height", 0, "crop height in desktop pixels")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 0 || *output == "" {
		return errors.New("capture requires --output FILE.jpg and no positional arguments")
	}
	if in.Frames < 1 || in.Frames > 9 || in.Interval < 100 || in.Interval > 500 {
		return errors.New("use 1–9 frames and an interval of 100–500 milliseconds")
	}
	st, err := readState(*dir)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(*output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	b, meta, err := readCapture(context.Background(), st, in)
	if err == nil {
		_, err = f.Write(b)
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(*output)
		return err
	}
	meta.Output = *output
	return writeJSON(os.Stdout, meta)
}
