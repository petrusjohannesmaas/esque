package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/petrusjohannesmaas/esque/internal/sqlitefile"
)

const folderBrowserHints = "\nup/down move • enter open • backspace parent • . hidden • s select • esc back\n"

// folderLoadedMsg carries the result of reading a folder.
type folderLoadedMsg struct {
	path  string
	dirs  []string
	found sqlitefile.Found
	err   error
}

// folderBrowser lists a folder's subfolders, says what Esque found in it, and
// returns the folder to the Add project form's Directory field.
type folderBrowser struct {
	form       *addProject
	path       string
	dirs       []string
	found      sqlitefile.Found
	showHidden bool
	cursor     int
	offset     int // first listed folder shown, so the cursor stays on screen
	status     string
	loading    string
}

func newFolderBrowser(form *addProject, start string) (*folderBrowser, tea.Cmd) {
	s := &folderBrowser{form: form, path: start}
	return s, s.load(start)
}

// load reads a folder in the background, so a large folder does not freeze
// the screen.
func (s *folderBrowser) load(path string) tea.Cmd {
	s.loading = path
	return func() tea.Msg {
		msg := folderLoadedMsg{path: path}
		entries, err := os.ReadDir(path)
		if err != nil {
			msg.err = err
			return msg
		}
		for _, entry := range entries {
			if entry.IsDir() {
				msg.dirs = append(msg.dirs, entry.Name())
				continue
			}
			if entry.Type()&os.ModeSymlink == 0 {
				continue
			}
			if info, err := os.Stat(filepath.Join(path, entry.Name())); err == nil && info.IsDir() {
				msg.dirs = append(msg.dirs, entry.Name())
			}
		}
		sort.Slice(msg.dirs, func(i, j int) bool {
			return strings.ToLower(msg.dirs[i]) < strings.ToLower(msg.dirs[j])
		})
		msg.found, msg.err = sqlitefile.Find(path)
		return msg
	}
}

func (s *folderBrowser) update(msg tea.Msg) (screen, tea.Cmd) {
	if loaded, ok := msg.(folderLoadedMsg); ok {
		if loaded.path != s.loading {
			return s, nil
		}
		s.loading = ""
		if loaded.err != nil {
			s.status = "Cannot open " + filepath.Base(loaded.path) + ": " + sqlitefile.ErrorText(loaded.err)
			return s, nil
		}
		s.path = loaded.path
		s.dirs = loaded.dirs
		s.found = loaded.found
		s.cursor = 0
		s.status = ""
		return s, nil
	}
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	dirs := s.visible()
	switch key.String() {
	case "esc":
		return s.form, nil
	case "up", "k":
		if s.cursor > 0 {
			s.cursor--
		}
	case "down", "j":
		if s.cursor < len(dirs)-1 {
			s.cursor++
		}
	case "enter":
		if len(dirs) == 0 {
			return s, nil
		}
		return s, s.load(filepath.Join(s.path, dirs[s.cursor]))
	case "backspace", "left", "h":
		return s, s.load(filepath.Dir(s.path))
	case ".":
		s.showHidden = !s.showHidden
		if s.cursor > len(s.visible())-1 {
			s.cursor = len(s.visible()) - 1
		}
		if s.cursor < 0 {
			s.cursor = 0
		}
	case "s":
		if len(s.found.Files) == 0 {
			s.status = "Choose a folder that holds a SQLite database"
			return s, nil
		}
		s.form.inputs[fieldDir].SetValue(s.path)
		return s.form, nil
	}
	return s, nil
}

// visible returns the folder names the browser lists, next to the hidden ones
// when they are shown.
func (s *folderBrowser) visible() []string {
	var dirs []string
	for _, name := range s.dirs {
		if !s.showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		dirs = append(dirs, name)
	}
	return dirs
}

func (s *folderBrowser) view() string {
	header := s.path + "\n\n"

	var footer strings.Builder
	footer.WriteString("\n")
	switch {
	case s.loading != "":
		footer.WriteString("Reading\n")
	case len(s.found.Files) > 0:
		fmt.Fprintf(&footer, "%s\n", strings.Join(s.found.Files, ", "))
	default:
		fmt.Fprintf(&footer, "%s\n", s.found.Reason())
	}
	if s.status != "" {
		fmt.Fprintf(&footer, "%s\n", s.status)
	}
	footer.WriteString(folderBrowserHints)

	// The renderer drops the top lines of a view taller than the terminal,
	// so list only the folders that fit between the header and the footer.
	dirs := s.visible()
	first, last := 0, len(dirs)
	if height := s.form.m.height; height > 0 {
		rows := max(height-1-strings.Count(header, "\n")-strings.Count(footer.String(), "\n"), 1)
		s.offset = min(s.offset, s.cursor)
		s.offset = max(s.offset, s.cursor-rows+1, 0)
		first, last = s.offset, min(s.offset+rows, len(dirs))
	}

	var b strings.Builder
	b.WriteString(header)
	for i := first; i < last; i++ {
		fmt.Fprintf(&b, "%s %s\n", cursorMark(i == s.cursor), dirs[i])
	}
	b.WriteString(footer.String())
	return b.String()
}
