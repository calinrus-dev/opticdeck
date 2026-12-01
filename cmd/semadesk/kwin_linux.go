package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/calinrus-dev/semadesk/internal/kwin"
)

func kwinCommand(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Println(`opticdeck kwin status
opticdeck kwin install-rules [--desktop auto|NAME|NUMBER|UUID]
opticdeck kwin uninstall-rules`)
		return nil
	}
	env := kwin.CurrentHostEnv()
	ctx := context.Background()
	switch args[0] {
	case "status":
		if len(args) > 1 {
			return errors.New("kwin status takes no arguments")
		}
		st := kwin.Query(ctx, env)
		return writeJSON(os.Stdout, st)
	case "install-rules":
		fs := flag.NewFlagSet("kwin install-rules", flag.ContinueOnError)
		desktop := fs.String("desktop", "auto", "virtual desktop for OpticDeck viewer: auto (prefers Dev/Work), desktop name, 1-based number, UUID, or empty")
		if err := fs.Parse(args[1:]); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil
			}
			return err
		}
		if fs.NArg() != 0 {
			return errors.New("kwin install-rules takes no positional arguments")
		}
		resolved, err := kwin.InstallRules(ctx, env, *desktop)
		if err != nil {
			return err
		}
		return writeJSON(os.Stdout, map[string]any{
			"ok":          true,
			"rule_id":     kwin.RuleID,
			"desktop_id":  resolved,
			"fsplevel":    "extreme (never steals focus)",
			"reconfigured": true,
		})
	case "uninstall-rules":
		if len(args) > 1 {
			return errors.New("kwin uninstall-rules takes no arguments")
		}
		if err := kwin.UninstallRules(ctx, env); err != nil {
			return err
		}
		return writeJSON(os.Stdout, map[string]any{"ok": true, "removed": true})
	default:
		return fmt.Errorf("unknown kwin subcommand %q (use status, install-rules, or uninstall-rules)", args[0])
	}
}
