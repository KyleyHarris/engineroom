package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/KyleyHarris/engineroom/internal/config"
	"github.com/KyleyHarris/engineroom/internal/ops"
	"github.com/KyleyHarris/engineroom/internal/share"
	"github.com/KyleyHarris/engineroom/internal/source"
)

const shareUsage = `usage:
  engineroom share root [<folder>]                  show this machine's share root, or set it
  engineroom share path [<project>] [--private|--public]
                                                    print the project's share folder (default: the
                                                    project of the folder this runs in), or one of
                                                    its areas, making them first when missing`

// runShare is `engineroom share` (D-043): this machine's share root, and a project's share folder
// under it. The folder is printed alone on the standard output, so a session can write
// `cd "$(engineroom share path --public)"`; the commands that make a missing folder are shown on
// the standard error and kept in the history, as every action's are.
func runShare(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, shareUsage)
		return 2
	}
	cfg, ok := engineConfig(stderr)
	if !ok {
		return 1
	}
	switch args[0] {
	case "root":
		return shareRoot(cfg, args[1:], stdout, stderr)
	case "path":
		return sharePath(cfg, args[1:], stdout, stderr)
	}
	fmt.Fprintf(stderr, "engineroom share: unknown %q\n%s\n", args[0], shareUsage)
	return 2
}

func shareRoot(cfg *config.Config, args []string, stdout, stderr io.Writer) int {
	switch len(args) {
	case 0:
		if cfg.Share.Root == "" {
			fmt.Fprintln(stderr, "engineroom: no share root is set on this machine. Set one with: engineroom share root <folder>")
			return 1
		}
		fmt.Fprintln(stdout, cfg.Share.Root)
		return 0
	case 1:
		abs, err := share.SetRoot(cfg, args[0])
		if err != nil {
			fmt.Fprintf(stderr, "engineroom: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Share root: %s\n", abs)
		return 0
	}
	fmt.Fprintln(stderr, shareUsage)
	return 2
}

func sharePath(cfg *config.Config, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("share path", flag.ContinueOnError)
	fs.SetOutput(stderr)
	private := fs.Bool("private", false, "the private area: for the developer only")
	public := fs.Bool("public", false, "the public area: what may be handed to someone else, nothing confidential")
	// The project may come before or after the flags.
	var name string
	if len(args) > 0 && len(args[0]) > 0 && args[0][0] != '-' {
		name, args = args[0], args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if name == "" && fs.NArg() == 1 {
		name = fs.Arg(0)
	} else if fs.NArg() > 0 || (*private && *public) {
		fmt.Fprintln(stderr, shareUsage)
		return 2
	}
	area := ""
	if *private {
		area = share.Private
	} else if *public {
		area = share.Public
	}
	if name == "" {
		// A session runs in one of a project's checkouts, so it can ask without naming it.
		dir, _ := os.Getwd()
		p, _, ok := ops.ProjectOf(cfg, dir)
		if !ok {
			fmt.Fprintf(stderr, "engineroom: %s is in no registered project's checkout; name the project: engineroom share path <project>\n", dir)
			return 1
		}
		name = p.Name
	}
	in, err := shareInfo(context.Background(), cfg, name)
	if err == nil {
		err = in.Ready()
	}
	if err != nil {
		fmt.Fprintf(stderr, "engineroom: %v\n", err)
		return 1
	}
	if plan, needed := in.Make("this machine"); needed {
		if !runPlain(plan, stderr, stderr) {
			return 1
		}
	}
	fmt.Fprintln(stdout, in.Area(area))
	return 0
}

// shareInfo is where name's share folder is on this machine. A client working through the
// engine asks the engine where the project is placed and whether it has a share folder, since the
// project and its settings are there, and puts that place under its own share root.
func shareInfo(ctx context.Context, cfg *config.Config, name string) (share.Info, error) {
	r, remote := source.For(cfg).(source.Remote)
	if !remote {
		return share.Of(cfg, name)
	}
	out, code, err := r.Call(ctx, "api", "share", name)
	if err != nil {
		return share.Info{}, err
	}
	var reply struct {
		share.Info
		Error string `json:"error"`
	}
	if jerr := json.Unmarshal(out, &reply); jerr != nil {
		return share.Info{}, fmt.Errorf("the engine answered something that is not a share folder (exit %d): %s", code, out)
	}
	if code != 0 || reply.Error != "" {
		return share.Info{}, errors.New(reply.Error)
	}
	return reply.Info.On(cfg), nil
}
