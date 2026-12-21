package sqlitefile_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/petrusjohannesmaas/esque/internal/sqlitefile"
)

func createSQLite(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	if _, err := db.Exec("CREATE TABLE sample (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatalf("create table in %s: %v", path, err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
}

func TestFindListsOnlySQLiteFiles(t *testing.T) {
	dir := t.TempDir()
	createSQLite(t, filepath.Join(dir, "a.sqlite"))
	createSQLite(t, filepath.Join(dir, "b.db"))
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("just notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fake.sqlite"), []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := sqlitefile.Find(dir)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	want := []string{"a.sqlite", "b.db"}
	if !reflect.DeepEqual(got.Files, want) {
		t.Errorf("Find returned %v, want %v", got.Files, want)
	}
}

func TestFindReportsEmptySQLiteNamedFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "data.sqlite"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("just notes"), 0o600); err != nil {
		t.Fatal(err)
	}

	found, err := sqlitefile.Find(dir)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(found.Files) != 0 {
		t.Errorf("Find returned %v, want no files", found.Files)
	}
	want := "data.sqlite is empty, so there is nothing to back up yet"
	if got := found.Reason(); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestFindNamesUnreadableFiles(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read a file whatever its mode")
	}
	dir := t.TempDir()
	for _, name := range []string{"a.db", "b.db", "c.db", "d.db", "e.db"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("not a database"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o000); err != nil {
			t.Fatal(err)
		}
	}

	found, err := sqlitefile.Find(dir)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if len(found.Files) != 0 {
		t.Errorf("Find returned %v, want no files", found.Files)
	}
	want := "Cannot read a.db (permission denied), b.db (permission denied), c.db (permission denied) and 2 more"
	if got := found.Reason(); got != want {
		t.Errorf("Reason() = %q, want %q", got, want)
	}
}

func TestFindSkipsUnreadableBesideDatabase(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read a file whatever its mode")
	}
	dir := t.TempDir()
	createSQLite(t, filepath.Join(dir, "app.db"))
	secret := filepath.Join(dir, "secret.db")
	if err := os.WriteFile(secret, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(secret, 0o000); err != nil {
		t.Fatal(err)
	}

	found, err := sqlitefile.Find(dir)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	if want := []string{"app.db"}; !reflect.DeepEqual(found.Files, want) {
		t.Errorf("Find returned %v, want %v", found.Files, want)
	}
	if len(found.Unreadable) != 1 || found.Unreadable[0].Name != "secret.db" {
		t.Errorf("Unreadable = %v, want secret.db", found.Unreadable)
	}
	if got := found.Reason(); got != "" {
		t.Errorf("Reason() = %q, want no reason", got)
	}
}
