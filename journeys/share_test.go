//go:build journeys

package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KyleyHarris/engineroom/internal/journey"
	"github.com/KyleyHarris/engineroom/internal/scenarios"
)

// shareProject is an engine with the root src/owner-a and the project widget in it, at
// src/owner-a/widget, and the folder drive made but not yet the share root.
func shareProject(t *testing.T) (m *journey.Machine, clone, drive string) {
	t.Helper()
	m = journey.NewMachine(t)
	clone = m.NewRepo("owner-a/widget")
	m.BeEngine("widget", clone)
	if out, err := m.Run("engineroom", "root", "add", filepath.Dir(clone), "--owner", "owner-a"); err != nil {
		t.Fatalf("engineroom root add: %v\n%s", err, out)
	}
	drive = filepath.Join(m.Home, "drive")
	if err := os.MkdirAll(drive, 0o755); err != nil {
		t.Fatal(err)
	}
	return m, clone, drive
}

// setShareRoot makes folder this machine's share root through the program, as the developer would.
func setShareRoot(t *testing.T, m *journey.Machine, folder string) {
	t.Helper()
	if out, err := m.Run("engineroom", "share", "root", folder); err != nil {
		t.Fatalf("engineroom share root: %v\n%s", err, out)
	}
}

// mySettings writes the developer's own engineroom.toml for project, in their settings folder.
func mySettings(t *testing.T, m *journey.Machine, project, text string) {
	t.Helper()
	dir := filepath.Join(m.Home, ".config", "engineroom", "settings", "projects", project)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "engineroom.toml"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// sharePath runs `engineroom share path` with args in dir, and returns its standard output (the
// folder, alone), its standard error and whether it succeeded.
func sharePath(t *testing.T, m *journey.Machine, dir string, args ...string) (string, string, bool) {
	t.Helper()
	cmd := m.Command("engineroom", append([]string{"share", "path"}, args...)...)
	cmd.Dir = dir
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	return strings.TrimSpace(out.String()), errOut.String(), err == nil
}

// shareActions counts the actions in the history that made a share folder.
func shareActions(t *testing.T, m *journey.Machine) int {
	t.Helper()
	out, err := m.Run("engineroom", "history")
	if err != nil {
		t.Fatalf("engineroom history: %v\n%s", err, out)
	}
	return strings.Count(out, "Make widget's share folder")
}

// isDir reports whether path is a folder.
func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// PROJ-SHARE-001: the share folder is the project's place under its root (the root's folder name,
// then the project's), under the share root, made with both areas, by an action in the history.
// Fails if the place uses the root's listed name or the project's name alone, an area is missing,
// or the folder is made without a record.
func TestProjShare001(t *testing.T) {
	m, clone, drive := shareProject(t)
	var got string

	scenarios.Run(t, scenarios.ProjShare001{
		GivenThisMachinesShareRootIsTheFolderDrive: func() { setShareRoot(t, m, drive) },
		AndWidgetIsInTheRootFolderOwnerAAndItsSettingsSayItHasAShareFolder: func() {
			mySettings(t, m, "widget", "share = true\n")
		},
		WhenTheDeveloperAsksForWidgetsShareFolder: func() {
			out, errOut, ok := sharePath(t, m, clone, "widget")
			if !ok {
				t.Fatalf("engineroom share path widget failed:\n%s", errOut)
			}
			got = out
		},
		ThenTheyAreAnsweredWithDriveOwnerAWidget: func() {
			if want := filepath.Join(drive, "owner-a", "widget"); got != want {
				t.Fatalf("share folder %q, want %q", got, want)
			}
		},
		AndThatFolderHasBeenMadeWithTheAreasPrivateAndPublic: func() {
			for _, a := range []string{"private", "public"} {
				if !isDir(filepath.Join(got, a)) {
					t.Fatalf("no %s area in %s", a, got)
				}
			}
		},
		AndTheCommandThatMadeThemIsInTheHistory: func() {
			if n := shareActions(t, m); n != 1 {
				t.Fatalf("%d actions in the history made the share folder, want 1", n)
			}
		},
	}, nil)
}

// PROJ-SHARE-002: from a second checkout, without naming the project, the share folder is the
// project's one folder, and --public is its public area. Fails if a worktree gets a folder of its
// own (its folder's name) or the command needs the project named.
func TestProjShare002(t *testing.T) {
	m, clone, drive := shareProject(t)
	setShareRoot(t, m, drive)
	mySettings(t, m, "widget", "share = true\n")
	second := filepath.Join(filepath.Dir(clone), "widget-feature")
	var fromSecond, fromMain string

	scenarios.Run(t, scenarios.ProjShare002{
		GivenWidgetHasAShareFolderAndASecondCheckout: func() {
			if out, err := m.Run("git", "-C", clone, "worktree", "add", "-q", "-b", "feature", second); err != nil {
				t.Fatalf("git worktree add: %v\n%s", err, out)
			}
		},
		WhenASessionInThatCheckoutAsksForTheShareFolderWithoutNamingAProject: func() {
			out, errOut, ok := sharePath(t, m, second)
			if !ok {
				t.Fatalf("engineroom share path in the second checkout failed:\n%s", errOut)
			}
			fromSecond = out
		},
		ThenItIsAnsweredWithWidgetsShareFolderTheSameAsFromItsMainClone: func() {
			out, errOut, ok := sharePath(t, m, clone)
			if !ok {
				t.Fatalf("engineroom share path in the main clone failed:\n%s", errOut)
			}
			fromMain = out
			if fromSecond != fromMain || fromMain != filepath.Join(drive, "owner-a", "widget") {
				t.Fatalf("from the second checkout %q, from the main clone %q", fromSecond, fromMain)
			}
		},
		AndAskedForThePublicAreaItIsAnsweredWithThatFoldersPublicArea: func() {
			out, errOut, ok := sharePath(t, m, second, "--public")
			if !ok || out != filepath.Join(fromMain, "public") {
				t.Fatalf("public area %q (ok %v), want %q:\n%s", out, ok, filepath.Join(fromMain, "public"), errOut)
			}
		},
	}, nil)
}

// PROJ-SHARE-003: asking again leaves a file in the folder as it was and records nothing more.
// Fails if the second ask runs an action (a mkdir every time fills the history), or touches the
// file.
func TestProjShare003(t *testing.T) {
	m, clone, drive := shareProject(t)
	setShareRoot(t, m, drive)
	mySettings(t, m, "widget", "share = true\n")
	file := filepath.Join(drive, "owner-a", "widget", "private", "notes.txt")
	var before int

	scenarios.Run(t, scenarios.ProjShare003{
		GivenWidgetsShareFolderHasBeenMadeAndAFileIsInItsPrivateArea: func() {
			if _, errOut, ok := sharePath(t, m, clone, "widget"); !ok {
				t.Fatalf("first share path failed:\n%s", errOut)
			}
			if err := os.WriteFile(file, []byte("kept\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			before = shareActions(t, m)
		},
		WhenTheDeveloperAsksForWidgetsShareFolderAgain: func() {
			if _, errOut, ok := sharePath(t, m, clone, "widget"); !ok {
				t.Fatalf("second share path failed:\n%s", errOut)
			}
		},
		ThenTheFileIsThereUnchanged: func() {
			if b, err := os.ReadFile(file); err != nil || string(b) != "kept\n" {
				t.Fatalf("the file is %q (%v)", b, err)
			}
		},
		AndNothingMoreIsInTheHistory: func() {
			if n := shareActions(t, m); n != before {
				t.Fatalf("%d share actions after asking again, %d before", n, before)
			}
		},
	}, nil)
}

// PROJ-SHARE-004: with no share root, the reason and the command that sets one, and nothing made.
// Fails if a folder is made anywhere (in the checkout, the home folder) or the fix is not given.
func TestProjShare004(t *testing.T) {
	m, clone, drive := shareProject(t)
	var errOut string
	var ok bool

	scenarios.Run(t, scenarios.ProjShare004{
		GivenNoShareRootIsSetOnThisMachine: func() {},
		AndWidgetsSettingsSayItHasAShareFolder: func() {
			mySettings(t, m, "widget", "share = true\n")
		},
		WhenTheDeveloperAsksForWidgetsShareFolder: func() {
			_, errOut, ok = sharePath(t, m, clone, "widget")
		},
		ThenTheyAreToldNoShareRootIsSetWithTheCommandThatSetsOne: func() {
			if ok || !strings.Contains(errOut, "no share root is set") || !strings.Contains(errOut, "engineroom share root <folder>") {
				t.Fatalf("ok %v, told:\n%s", ok, errOut)
			}
		},
		AndNoFolderIsMade: func() {
			assertNoShareFolder(t, m, clone, drive)
		},
	}, nil)
}

// assertNoShareFolder fails if a private or public area was made anywhere a wrong share folder
// could land: the share root, the checkout, or the home folder.
func assertNoShareFolder(t *testing.T, m *journey.Machine, clone, drive string) {
	t.Helper()
	for _, dir := range []string{drive, clone, m.Home} {
		_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() && (d.Name() == "private" || d.Name() == "public") && !strings.Contains(path, ".git") {
				t.Errorf("a share area was made at %s", path)
			}
			return nil
		})
	}
}

// PROJ-SHARE-005: a project whose settings do not ask for a share folder is refused, with the
// settings file to write share = true in. Fails if a folder is made, or the file is not named.
func TestProjShare005(t *testing.T) {
	m, clone, drive := shareProject(t)
	var errOut string
	var ok bool

	scenarios.Run(t, scenarios.ProjShare005{
		GivenThisMachineHasAShareRoot:              func() { setShareRoot(t, m, drive) },
		AndWidgetsSettingsSayNothingOfAShareFolder: func() {},
		WhenTheDeveloperAsksForWidgetsShareFolder: func() {
			_, errOut, ok = sharePath(t, m, clone, "widget")
		},
		ThenTheyAreToldWidgetHasNoShareFolderAndTheFileToWriteShareTrueIn: func() {
			file := filepath.Join(m.Home, ".config", "engineroom", "settings", "projects", "widget", "engineroom.toml")
			if ok || !strings.Contains(errOut, "widget has no share folder") || !strings.Contains(errOut, "share = true to "+file) {
				t.Fatalf("ok %v, told:\n%s", ok, errOut)
			}
		},
		AndNoFolderIsMade: func() { assertNoShareFolder(t, m, clone, drive) },
	}, nil)
}

// PROJ-SHARE-006: the developer's share = false wins over the repository's share = true. Fails if
// the repository's recommendation is followed over the developer's word.
func TestProjShare006(t *testing.T) {
	m, clone, drive := shareProject(t)
	var errOut string
	var ok bool

	scenarios.Run(t, scenarios.ProjShare006{
		GivenThisMachineHasAShareRoot: func() { setShareRoot(t, m, drive) },
		AndWidgetsRepositoryRecommendsAShareFolderAndTheDevelopersSettingsSayShareFalse: func() {
			if err := os.MkdirAll(filepath.Join(clone, ".engineroom"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(clone, ".engineroom", "engineroom.toml"), []byte("share = true\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			mySettings(t, m, "widget", "share = false\n")
		},
		WhenTheDeveloperAsksForWidgetsShareFolder: func() {
			_, errOut, ok = sharePath(t, m, clone, "widget")
		},
		ThenTheyAreToldWidgetHasNoShareFolder: func() {
			if ok || !strings.Contains(errOut, "widget has no share folder") {
				t.Fatalf("ok %v, told:\n%s", ok, errOut)
			}
		},
		AndNoFolderIsMade: func() { assertNoShareFolder(t, m, clone, drive) },
	}, nil)
}

// PROJ-SHARE-007: a share root that is not a folder is refused and the one set stays. Fails if
// the mistyped path is saved, or the root set before it is lost.
func TestProjShare007(t *testing.T) {
	m, _, drive := shareProject(t)
	setShareRoot(t, m, drive)
	missing := filepath.Join(m.Home, "no-such-folder")
	var out string
	var err error

	scenarios.Run(t, scenarios.ProjShare007{
		GivenThereIsNoFolderAtThePathTheDeveloperNames: func() {},
		WhenTheySetThatPathAsThisMachinesShareRoot: func() {
			out, err = m.Run("engineroom", "share", "root", missing)
		},
		ThenTheyAreToldTheFolderDoesNotExist: func() {
			if err == nil || !strings.Contains(out, "does not exist") {
				t.Fatalf("err %v, told:\n%s", err, out)
			}
		},
		AndTheShareRootIsUnchanged: func() {
			if got, err := m.Run("engineroom", "share", "root"); err != nil || strings.TrimSpace(got) != drive {
				t.Fatalf("share root now %q (%v), want %q", got, err, drive)
			}
		},
	}, nil)
}

// PROJ-SHARE-008: a client working through the engine puts the engine's place for the project
// under its own share root, and makes the folder on the client. Fails if the client's folder uses
// the engine's path, the client's project folder, or the folder is not made on the client.
func TestProjShare008(t *testing.T) {
	client := journey.NewMachine(t)
	engine := journey.NewEngine(t, client)
	client.BeClientOf(engine, "engine")
	drive := filepath.Join(client.Home, "drive")
	var got string

	scenarios.Run(t, scenarios.ProjShare008{
		GivenTheClientsShareRootIsTheFolderDrive: func() {
			if err := os.MkdirAll(drive, 0o755); err != nil {
				t.Fatal(err)
			}
			setShareRoot(t, client, drive)
		},
		AndWidgetIsOnTheEngineInItsRootFolderOwnerAAndItsSettingsThereSayItHasAShareFolder: func() {
			engine.BeEngine()
			engine.NewRepo("/home/dev/roots/owner-a/widget")
			engine.MustExec("mkdir -p /home/dev/roots/owner-a/widget/.engineroom && echo 'share = true' > /home/dev/roots/owner-a/widget/.engineroom/engineroom.toml" +
				" && engineroom root add /home/dev/roots/owner-a --owner owner-a && engineroom project add /home/dev/roots/owner-a/widget")
		},
		WhenTheDeveloperOnTheClientAsksForWidgetsShareFolder: func() {
			out, errOut, ok := sharePath(t, client, client.Home, "widget")
			if !ok {
				t.Fatalf("engineroom share path widget on the client failed:\n%s", errOut)
			}
			got = out
		},
		ThenTheyAreAnsweredWithDriveOwnerAWidgetOnTheClient: func() {
			if want := filepath.Join(drive, "owner-a", "widget"); got != want {
				t.Fatalf("share folder %q, want %q", got, want)
			}
		},
		AndThatFolderHasBeenMadeOnTheClientWithItsTwoAreas: func() {
			for _, a := range []string{"private", "public"} {
				if !isDir(filepath.Join(got, a)) {
					t.Fatalf("no %s area on the client in %s", a, got)
				}
			}
		},
	}, nil)
}
