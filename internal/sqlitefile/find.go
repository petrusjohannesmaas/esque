package sqlitefile

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var header = []byte("SQLite format 3\x00")

var sqliteExts = map[string]bool{".sqlite": true, ".sqlite3": true, ".db": true, ".db3": true}

// Found is what Find saw in a folder.
type Found struct {
	Files      []string
	Empty      []string
	Unreadable []Unreadable
}

// Unreadable is a file Find could not open.
type Unreadable struct {
	Name string
	Err  error
}

// Reason says why a folder has no usable database.
func (f Found) Reason() string {
	if len(f.Files) > 0 {
		return ""
	}
	if len(f.Unreadable) > 0 {
		items := make([]string, len(f.Unreadable))
		for i, u := range f.Unreadable {
			items[i] = fmt.Sprintf("%s (%s)", u.Name, innerError(u.Err))
		}
		return "Cannot read " + listUpToThree(items)
	}
	if len(f.Empty) == 1 {
		return f.Empty[0] + " is empty, so there is nothing to back up yet"
	}
	if len(f.Empty) > 1 {
		return listUpToThree(f.Empty) + " are empty, so there is nothing to back up yet"
	}
	return "No SQLite database here"
}

// listUpToThree joins the first three items with ", " and adds "and N more".
func listUpToThree(items []string) string {
	if len(items) <= 3 {
		return strings.Join(items, ", ")
	}
	return strings.Join(items[:3], ", ") + fmt.Sprintf(" and %d more", len(items)-3)
}

// innerError is the text inside a path error, such as "permission denied".
func innerError(err error) string {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err.Error()
	}
	return err.Error()
}

// Find returns the SQLite files in dir, sorted by name.
func Find(dir string) (Found, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Found{}, err
	}
	var found Found
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		file, err := os.Open(path)
		if err != nil {
			found.Unreadable = append(found.Unreadable, Unreadable{Name: entry.Name(), Err: err})
			continue
		}
		if info, err := file.Stat(); err == nil && info.Size() == 0 && sqliteExts[strings.ToLower(filepath.Ext(entry.Name()))] {
			file.Close()
			found.Empty = append(found.Empty, entry.Name())
			continue
		}
		head := make([]byte, len(header))
		n, err := file.Read(head)
		file.Close()
		if err != nil && n < len(header) {
			continue
		}
		if bytes.Equal(head, header) {
			found.Files = append(found.Files, entry.Name())
		}
	}
	sort.Strings(found.Files)
	sort.Strings(found.Empty)
	sort.Slice(found.Unreadable, func(i, j int) bool { return found.Unreadable[i].Name < found.Unreadable[j].Name })
	return found, nil
}
