// Package share finds a project's share folder: the place for what work on a project produces
// that is not code (documents, reports, files to send), kept where every machine reaches it
// (docs/decisions.md D-043, acceptance/projects PROJ-SHARE).
//
// Each machine has one share root, its own setting. Under it, a project's share folder is the
// project's place under its root, mirrored: the root's own folder name, then the project's path
// inside it. The folder holds two areas, private (the developer's only) and public (what may be
// handed to someone else). This package reads where the folder is and plans the commands that
// make it; it never writes anything itself, and nothing in it moves or removes what is there.
package share

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/KyleyHarris/engineroom/internal/action"
	"github.com/KyleyHarris/engineroom/internal/config"
	"github.com/KyleyHarris/engineroom/internal/roots"
	"github.com/KyleyHarris/engineroom/internal/settings"
)

// The two areas of every share folder.
const (
	Private = "private"
	Public  = "public"
)

// Areas are the areas a share folder is made with, in the order they are listed.
var Areas = []string{Private, Public}

// Info is where one project's share folder is on this machine, and whether it has one.
type Info struct {
	Project string `json:"project"`
	// Share is whether the project's settings say share = true.
	Share bool `json:"share"`
	// Place is the folder's path under the share root: the project's root's folder name and its
	// path inside that root ("owner-a/project-a"), or the project's name when it is in no root.
	Place string `json:"place"`
	// Root is this machine's share root, empty when none is set; Folder is the share folder in
	// it, empty with it.
	Root   string `json:"root,omitempty"`
	Folder string `json:"folder,omitempty"`
	// Settings is the developer's settings file for the project, where share = true is written.
	Settings string `json:"settings"`
}

// Of reads where the registered project name's share folder is on this machine. The project's
// settings are read from its main clone, so every worktree of a project has the one folder.
func Of(cfg *config.Config, name string) (Info, error) {
	p, ok := cfg.Project(name)
	if !ok {
		return Info{}, fmt.Errorf("%q is not a registered project", name)
	}
	sp, err := settings.Load(p.Name, p.Path, p.Path)
	if err != nil {
		return Info{}, err
	}
	in := Info{Project: p.Name, Share: sp.Share, Place: Place(cfg, p), Settings: filepath.Join(settings.Dir(p.Name, p.Path), "engineroom.toml")}
	return in.On(cfg), nil
}

// On is in with this machine's share root: a client gets a project's place from the engine,
// where the project is, and puts it under its own share root, since the same synced folder is
// at a different path on each machine.
func (in Info) On(cfg *config.Config) Info {
	in.Root, in.Folder = cfg.Share.Root, ""
	if in.Root != "" {
		in.Folder = filepath.Join(in.Root, filepath.FromSlash(in.Place))
	}
	return in
}

// Place is where project p's share folder is under a share root: its main clone's path from the
// folder that holds its root, so the root's own folder name comes first ("owner-a/project-a" for
// a project at ~/src/owner-a/project-a under the root ~/src/owner-a), written with slashes. A
// project in no root is placed under its name.
func Place(cfg *config.Config, p config.Project) string {
	if r, ok := roots.Of(cfg, p.Path); ok {
		if rel, err := filepath.Rel(filepath.Dir(resolve(r.Path)), resolve(p.Path)); err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return p.Name
}

// resolve is path with its links followed, so a root and a project reached through a link (a
// macOS /var that is /private/var) compare as the folders they are.
func resolve(path string) string {
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return filepath.Clean(path)
}

// Ready says why in's share folder cannot be given, or nil: the project does not have one, or
// this machine has no share root, or its root is not a folder here. Each reason says how to put
// it right.
func (in Info) Ready() error {
	if !in.Share {
		return fmt.Errorf("%s has no share folder: its settings do not say share = true. To give it one, add share = true to %s", in.Project, in.Settings)
	}
	if in.Root == "" {
		return fmt.Errorf("no share root is set on this machine. Set one with: engineroom share root <folder>")
	}
	if st, err := os.Stat(in.Root); err != nil || !st.IsDir() {
		return fmt.Errorf("the share root %s is not a folder on this machine; if it is a synced folder, check its sync is running, or set another with: engineroom share root <folder>", in.Root)
	}
	return nil
}

// Make is the plan that makes in's share folder and its areas, and whether anything is missing:
// a folder that already has both areas needs nothing, so asking again runs nothing and adds
// nothing to the history. mkdir -p makes only what is missing and leaves what is there alone.
func (in Info) Make(machine string) (action.Plan, bool) {
	var missing []string
	for _, a := range Areas {
		dir := filepath.Join(in.Folder, a)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			missing = append(missing, dir)
		}
	}
	if len(missing) == 0 {
		return action.Plan{}, false
	}
	return action.Plan{
		Title:    "Make " + in.Project + "'s share folder",
		Machine:  machine,
		Commands: []action.Command{{Argv: append([]string{"mkdir", "-p"}, missing...), Why: "its private and public areas, under the share root"}},
	}, true
}

// Area is in's share folder, or one area of it when area is Private or Public.
func (in Info) Area(area string) string {
	if area == "" {
		return in.Folder
	}
	return filepath.Join(in.Folder, area)
}

// SetRoot makes folder this machine's share root. It must be a folder that exists: the root is
// where every project's share folder is made, so a mistyped path is refused now rather than at
// the first share (PROJ-SHARE-006). Only the program's configuration changes.
func SetRoot(cfg *config.Config, folder string) (string, error) {
	abs, err := filepath.Abs(folder)
	if err != nil {
		return "", err
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return "", fmt.Errorf("the folder %s does not exist; the share root must be a folder on this machine", abs)
	}
	cfg.Share.Root = abs
	return abs, cfg.Save()
}
