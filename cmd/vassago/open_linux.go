package main

import (
	"errors"
	"flag"
	"io"
	"net/url"
	"os"
	"os/exec"
)

func openViewer(args []string) error {
	fs := flag.NewFlagSet("open", flag.ContinueOnError)
	dir := fs.String("state-dir", defaultDir(), "private state directory")
	background := fs.Bool("background", false, "avoid stealing window focus when launching the viewer (uses kstart if available)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	opener, err := exec.LookPath("xdg-open")
	if err != nil {
		return errors.New("xdg-open is required to open the viewer; install xdg-utils or use vassago start")
	}
	s, err := readState(*dir)
	if err == nil {
		_, err = request(s, "/api/status", nil)
	}
	if err != nil {
		if err = start([]string{"--state-dir", *dir}, io.Discard); err != nil {
			return err
		}
		s, err = readState(*dir)
		if err != nil {
			return err
		}
	}
	viewer := s.viewerURL()
	if *background {
		if kstart, kerr := exec.LookPath("kstart"); kerr == nil {
			cmd := exec.Command(kstart, "--iconify", "--", opener, viewer)
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err == nil {
				return nil
			}
		}
	}
	cmd := exec.Command(opener, viewer)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (s state) viewerURL() string {
	if s.Token == "" {
		return s.URL + "/"
	}
	return s.URL + "/?" + url.Values{"token": {s.Token}}.Encode()
}
