package tui_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/charmbracelet/x/exp/teatest"

	"github.com/petrusjohannesmaas/esque/internal/tui"
)

// newWideApp opens the app on a terminal wide enough for the Add project
// form's status line. The renderer cuts a line at the window width, and the
// directory plus a reason can pass 100 columns.
func newWideApp(t *testing.T) (*teatest.TestModel, string) {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "esque", "config.json")
	model, err := tui.New(cfgPath, tui.Deps{})
	if err != nil {
		t.Fatalf("tui.New: %v", err)
	}
	return teatest.NewTestModel(t, model, teatest.WithInitialTermSize(250, 40)), cfgPath
}

func TestAddProjectWithEmptyDatabase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.sqlite"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	tm, cfgPath := newWideApp(t)
	var seen bytes.Buffer

	waitFor(t, tm, &seen, contains("Add project"))
	addProject(t, tm, &seen, dir, "s3cret")
	want := dir + ": data.sqlite is empty, so there is nothing to back up yet"
	waitFor(t, tm, &seen, contains(want))

	if err := tm.Quit(); err != nil {
		t.Fatalf("Quit: %v", err)
	}
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	cfg := readConfig(t, cfgPath)
	if len(cfg.Projects) != 0 {
		t.Errorf("config has %d projects, want none", len(cfg.Projects))
	}
	if !bytes.Contains(seen.Bytes(), []byte(want)) {
		t.Errorf("output does not show %q", want)
	}
}

func TestAddProjectExpandsHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	dir := filepath.Join(home, "blog")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	createSQLite(t, dir, "app.db")
	tm, cfgPath := newWideApp(t)
	var seen bytes.Buffer

	waitFor(t, tm, &seen, contains("Add project"))
	addProject(t, tm, &seen, "~/blog", "s3cret")
	// The form returns to the menu when it saves, or shows the folder and the
	// reason when it finds nothing there. Wait for either.
	waitFor(t, tm, &seen, func(b []byte) bool {
		return bytes.Contains(b, []byte("> blog")) || bytes.Contains(b, []byte("~/blog: "))
	})

	if err := tm.Quit(); err != nil {
		t.Fatalf("Quit: %v", err)
	}
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	cfg := readConfig(t, cfgPath)
	if len(cfg.Projects) != 1 {
		t.Fatalf("config has %d projects, want 1", len(cfg.Projects))
	}
	if got := cfg.Projects[0].Dir; got != dir {
		t.Errorf("saved dir = %q, want %q", got, dir)
	}
}

func TestAddProjectResolvesRelativePath(t *testing.T) {
	tmp := t.TempDir()
	t.Chdir(tmp)
	dir := filepath.Join(tmp, "blog")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	createSQLite(t, dir, "app.db")
	tm, cfgPath := newWideApp(t)
	var seen bytes.Buffer

	waitFor(t, tm, &seen, contains("Add project"))
	addProject(t, tm, &seen, "./blog/../blog", "s3cret")
	waitFor(t, tm, &seen, contains("> blog"))

	if err := tm.Quit(); err != nil {
		t.Fatalf("Quit: %v", err)
	}
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	cfg := readConfig(t, cfgPath)
	if len(cfg.Projects) != 1 {
		t.Fatalf("config has %d projects, want 1", len(cfg.Projects))
	}
	if got := cfg.Projects[0].Dir; got != dir {
		t.Errorf("saved dir = %q, want %q", got, dir)
	}
}

func TestAddProjectSkipsUnreadableFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read a file whatever its mode")
	}
	dir := t.TempDir()
	createSQLite(t, dir, "app.db")
	secret := filepath.Join(dir, "secret.db")
	if err := os.WriteFile(secret, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(secret, 0o000); err != nil {
		t.Fatal(err)
	}
	tm, cfgPath := newWideApp(t)
	var seen bytes.Buffer

	waitFor(t, tm, &seen, contains("Add project"))
	addProject(t, tm, &seen, dir, "s3cret")
	waitFor(t, tm, &seen, contains("> blog"))

	if err := tm.Quit(); err != nil {
		t.Fatalf("Quit: %v", err)
	}
	tm.WaitFinished(t, teatest.WithFinalTimeout(2*time.Second))

	cfg := readConfig(t, cfgPath)
	if len(cfg.Projects) != 1 {
		t.Fatalf("config has %d projects, want 1", len(cfg.Projects))
	}
	if got := cfg.Projects[0].DB; got != "app.db" {
		t.Errorf("saved db = %q, want app.db", got)
	}
}
