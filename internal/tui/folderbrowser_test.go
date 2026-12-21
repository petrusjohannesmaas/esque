package tui_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/exp/teatest"

	"github.com/petrusjohannesmaas/esque/internal/tui"
)

// capture waits for output that matches cond and returns that output.
func capture(t *testing.T, tm *teatest.TestModel, seen *bytes.Buffer, cond func([]byte) bool) []byte {
	t.Helper()
	var got []byte
	waitFor(t, tm, seen, func(b []byte) bool {
		if cond(b) {
			got = append([]byte(nil), b...)
			return true
		}
		return false
	})
	return got
}

// openBrowser opens the Add project form from the menu and presses ctrl+o.
func openBrowser(t *testing.T, tm *teatest.TestModel, seen *bytes.Buffer) {
	t.Helper()
	tm.Send(key('a'))
	waitFor(t, tm, seen, contains("Add project"))
	tm.Send(special(tea.KeyCtrlO))
}

// stop quits the app and waits for it to finish.
func stop(t *testing.T, tm *teatest.TestModel) {
	t.Helper()
	if err := tm.Quit(); err != nil {
		t.Fatalf("Quit: %v", err)
	}
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))
}

func assertShows(t *testing.T, frame []byte, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !has(frame, text) {
			t.Errorf("screen does not show %q in:\n%s", text, frame)
		}
	}
}

// pathOnTop reports whether the frame shows path between the header and the
// first folder row.
func pathOnTop(view, path string) bool {
	screen := flat([]byte(view))
	crumb := bytes.Index(screen, []byte("›Folder"))
	at := bytes.Index(screen, flat([]byte(path)))
	row := bytes.Index(screen, []byte("▸"))
	return crumb >= 0 && crumb < at && (row < 0 || at < row)
}

func TestBrowserOpensInTypedFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "project")
	if err := os.MkdirAll(filepath.Join(dir, "alpha"), 0o700); err != nil {
		t.Fatal(err)
	}
	tm, _ := newApp(t)
	var seen bytes.Buffer

	tm.Send(key('a'))
	waitFor(t, tm, &seen, contains("[ctrl+o] browse"))
	tm.Send(special(tea.KeyTab))
	tm.Type(dir)
	tm.Send(special(tea.KeyCtrlO))
	frame := capture(t, tm, &seen, contains("alpha"))
	assertShows(t, frame, dir, "[enter] open", "[backspace] parent", "[.] hidden", "[s] select", "[esc] back")

	stop(t, tm)
}

func TestBrowserOpensInHomeWhenTypedIsNotAFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "Code"), 0o700); err != nil {
		t.Fatal(err)
	}
	tm, _ := newApp(t)
	var seen bytes.Buffer

	tm.Send(key('a'))
	waitFor(t, tm, &seen, contains("Add project"))
	tm.Send(special(tea.KeyTab))
	tm.Type("/does/not/exist")
	tm.Send(special(tea.KeyShiftTab))
	tm.Send(special(tea.KeyCtrlO))
	frame := capture(t, tm, &seen, contains("Code"))
	assertShows(t, frame, home)

	stop(t, tm)
}

func TestBrowserEntersAndLeavesFolders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	code := filepath.Join(home, "Code")
	if err := os.MkdirAll(filepath.Join(code, "Testeroo"), 0o700); err != nil {
		t.Fatal(err)
	}
	tm, _ := newApp(t)
	var seen bytes.Buffer

	openBrowser(t, tm, &seen)
	waitFor(t, tm, &seen, contains("▸ Code"))
	tm.Send(special(tea.KeyEnter))
	frame := capture(t, tm, &seen, contains("Testeroo"))
	assertShows(t, frame, code)

	backToHome := func() []byte {
		t.Helper()
		return capture(t, tm, &seen, func(b []byte) bool {
			return has(b, home) && !has(b, "Testeroo")
		})
	}

	tm.Send(special(tea.KeyBackspace))
	assertShows(t, backToHome(), home)

	tm.Send(special(tea.KeyEnter))
	waitFor(t, tm, &seen, contains("Testeroo"))

	tm.Send(special(tea.KeyLeft))
	assertShows(t, backToHome(), home)

	tm.Send(special(tea.KeyEnter))
	waitFor(t, tm, &seen, contains("Testeroo"))

	tm.Send(key('h'))
	assertShows(t, backToHome(), home)

	stop(t, tm)
}

func TestBrowserShowsWhatItFound(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	full := filepath.Join(home, "full")
	none := filepath.Join(home, "none")
	empty := filepath.Join(home, "empty")
	locked := filepath.Join(home, "locked")
	for _, dir := range []string{full, none, empty, locked} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	createSQLite(t, full, "app.db")
	if err := os.WriteFile(filepath.Join(none, "notes.txt"), []byte("just notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(empty, "data.sqlite"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(locked, "a.db")
	if err := os.WriteFile(secret, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(secret, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(secret, 0o600) })

	tm, _ := newApp(t)
	var seen bytes.Buffer

	openBrowser(t, tm, &seen)
	waitFor(t, tm, &seen, contains("▸ empty"))

	// full holds a readable database.
	tm.Send(special(tea.KeyDown))
	waitFor(t, tm, &seen, contains("▸ full"))
	tm.Send(special(tea.KeyEnter))
	frame := capture(t, tm, &seen, contains("app.db"))
	assertShows(t, frame, full)

	tm.Send(special(tea.KeyBackspace))
	waitFor(t, tm, &seen, contains("▸ empty"))

	// none holds only a text file.
	for range 3 {
		tm.Send(special(tea.KeyDown))
	}
	waitFor(t, tm, &seen, contains("▸ none"))
	tm.Send(special(tea.KeyEnter))
	frame = capture(t, tm, &seen, contains(none))
	assertShows(t, frame, "No SQLite database here")

	tm.Send(special(tea.KeyBackspace))
	waitFor(t, tm, &seen, contains("▸ empty"))

	// empty holds a 0-byte SQLite file.
	tm.Send(special(tea.KeyEnter))
	frame = capture(t, tm, &seen, contains(empty))
	assertShows(t, frame, "data.sqlite is empty, so there is nothing to back up yet")

	if os.Geteuid() == 0 {
		stop(t, tm)
		return
	}

	tm.Send(special(tea.KeyBackspace))
	waitFor(t, tm, &seen, contains("▸ empty"))

	// locked holds a database Esque cannot read.
	for range 2 {
		tm.Send(special(tea.KeyDown))
	}
	waitFor(t, tm, &seen, contains("▸ locked"))
	tm.Send(special(tea.KeyEnter))
	frame = capture(t, tm, &seen, contains(locked))
	assertShows(t, frame, "Cannot read a.db (permission denied)")

	stop(t, tm)
}

func TestBrowserSelectsFolderWithDatabase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, "blog")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	createSQLite(t, dir, "app.db")
	tm, cfgPath := newApp(t)
	var seen bytes.Buffer

	tm.Send(key('a'))
	waitFor(t, tm, &seen, contains("Passphrase"))
	tm.Type("blog")
	tm.Send(special(tea.KeyTab))
	tm.Send(special(tea.KeyTab))
	tm.Type("s3cret")
	tm.Send(special(tea.KeyCtrlO))
	waitFor(t, tm, &seen, contains("▸ blog"))
	tm.Send(special(tea.KeyEnter))
	waitFor(t, tm, &seen, contains("app.db"))
	tm.Send(key('s'))
	frame := capture(t, tm, &seen, contains(dir))
	assertShows(t, frame, "Passphrase")
	tm.Send(special(tea.KeyEnter))
	waitFor(t, tm, &seen, contains("▸ blog"))

	stop(t, tm)

	cfg := readConfig(t, cfgPath)
	if len(cfg.Projects) != 1 {
		t.Fatalf("config has %d projects, want 1", len(cfg.Projects))
	}
	if got := cfg.Projects[0].Dir; got != dir {
		t.Errorf("saved dir = %q, want %q", got, dir)
	}
}

func TestBrowserRefusesFolderWithoutDatabase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	tm, _ := newApp(t)
	var seen bytes.Buffer

	openBrowser(t, tm, &seen)
	waitFor(t, tm, &seen, contains("▸ work"))
	tm.Send(key('s'))
	waitFor(t, tm, &seen, contains("Choose a folder that holds a SQLite database"))

	stop(t, tm)

	// The renderer only redraws changed lines, so the hints are read from the
	// whole frame.
	assertShows(t, []byte(tm.FinalModel(t).View()),
		"Choose a folder that holds a SQLite database", "[s] select", "[esc] back")
}

func TestBrowserEscKeepsDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.MkdirAll(filepath.Join(home, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	tm, _ := newApp(t)
	var seen bytes.Buffer

	tm.Send(key('a'))
	waitFor(t, tm, &seen, contains("Add project"))
	tm.Send(special(tea.KeyTab))
	tm.Type("/srv/typed")
	tm.Send(special(tea.KeyCtrlO))
	waitFor(t, tm, &seen, contains("▸ sub"))
	tm.Send(special(tea.KeyEnter))
	waitFor(t, tm, &seen, contains(filepath.Join(home, "sub")))

	tm.Send(special(tea.KeyEsc))
	frame := capture(t, tm, &seen, contains("/srv/typed"))
	assertShows(t, frame, "Directory")

	tm.Send(special(tea.KeyEnter))
	frame = capture(t, tm, &seen, contains("open /srv/typed"))
	assertShows(t, frame, "/srv/typed")
	if has(frame, filepath.Join(home, "sub")) {
		t.Errorf("form saved the browsed folder instead of the typed one in:\n%s", frame)
	}

	stop(t, tm)
}

func TestBrowserTogglesHiddenFolders(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{".local", "Code"} {
		if err := os.MkdirAll(filepath.Join(home, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	tm, _ := newApp(t)
	var seen bytes.Buffer

	openBrowser(t, tm, &seen)
	frame := capture(t, tm, &seen, contains("Code"))
	assertShows(t, frame, home)
	if has(frame, ".local") {
		t.Errorf("hidden folder is listed before . was pressed in:\n%s", frame)
	}

	tm.Send(key('.'))
	waitFor(t, tm, &seen, contains(".local"))

	tm.Send(key('.'))
	capture(t, tm, &seen, func(b []byte) bool {
		return has(b, "▸ Code") && !has(b, ".local")
	})

	stop(t, tm)

	final := tm.FinalModel(t).View()
	if has([]byte(final), ".local") {
		t.Errorf("hidden folder is listed after . was pressed twice in:\n%s", final)
	}
}

func TestBrowserScrollsLargeFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for i := range 100 {
		if err := os.Mkdir(filepath.Join(home, fmt.Sprintf("d%03d", i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cfgPath := filepath.Join(t.TempDir(), "esque", "config.json")
	model, err := tui.New(cfgPath, tui.Deps{})
	if err != nil {
		t.Fatalf("tui.New: %v", err)
	}
	const height = 20
	tm := teatest.NewTestModel(t, model, teatest.WithInitialTermSize(100, height))
	var seen bytes.Buffer

	openBrowser(t, tm, &seen)
	waitFor(t, tm, &seen, contains("▸ d000"))
	for range 30 {
		tm.Send(key('j'))
	}
	waitFor(t, tm, &seen, contains("▸ d030"))

	stop(t, tm)

	final := tm.FinalModel(t).View()
	if lines := strings.Count(final, "\n") + 1; lines > height {
		t.Errorf("browser view is %d lines, want at most %d in:\n%s", lines, height, final)
	}
	if !pathOnTop(final, home) {
		t.Errorf("browser does not show the path %q at the top in:\n%s", home, final)
	}
	assertShows(t, []byte(final), "▸ d030", "No SQLite database here")
}

func TestBrowserStaysWhenFolderCannotOpen(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read a folder whatever its mode")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	locked := filepath.Join(home, "locked")
	if err := os.MkdirAll(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o700) })

	tm, _ := newApp(t)
	var seen bytes.Buffer

	openBrowser(t, tm, &seen)
	waitFor(t, tm, &seen, contains("▸ locked"))
	tm.Send(special(tea.KeyEnter))
	waitFor(t, tm, &seen, contains("Cannot open locked: permission denied"))

	stop(t, tm)

	final := tm.FinalModel(t).View()
	if !pathOnTop(final, home) {
		t.Errorf("browser left %q, want the path at the top to stay %q in:\n%s", home, home, final)
	}
	if !has([]byte(final), "Cannot open locked: permission denied") {
		t.Errorf("browser does not show why the folder cannot be opened in:\n%s", final)
	}
}

func TestBrowserKeepsCursorVisibleAfterRefusal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for i := range 100 {
		if err := os.Mkdir(filepath.Join(home, fmt.Sprintf("d%03d", i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cfgPath := filepath.Join(t.TempDir(), "esque", "config.json")
	model, err := tui.New(cfgPath, tui.Deps{})
	if err != nil {
		t.Fatalf("tui.New: %v", err)
	}
	const height = 20
	tm := teatest.NewTestModel(t, model, teatest.WithInitialTermSize(100, height))
	var seen bytes.Buffer

	openBrowser(t, tm, &seen)
	waitFor(t, tm, &seen, contains("▸ d000"))
	for range 12 {
		tm.Send(key('j'))
	}
	waitFor(t, tm, &seen, contains("▸ d012"))

	tm.Send(key('s'))
	waitFor(t, tm, &seen, contains("Choose a folder that holds a SQLite database"))

	stop(t, tm)

	final := tm.FinalModel(t).View()
	if lines := strings.Count(final, "\n") + 1; lines > height {
		t.Errorf("browser view is %d lines, want at most %d in:\n%s", lines, height, final)
	}
	assertShows(t, []byte(final), "▸ d012")
}
