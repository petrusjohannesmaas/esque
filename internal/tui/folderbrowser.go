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
	height     int // terminal height, so only the folders that fit are listed
	status     string
	loading    string
}

func newFolderBrowser(form *addProject, start string) (*folderBrowser, tea.Cmd) {
	s := &folderBrowser{form: form, path: start, height: form.m.height}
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
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		s.height = size.Height
		s.clampOffset()
		return s, nil
	}
	if loaded, ok := msg.(folderLoadedMsg); ok {
		if loaded.path != s.loading {
			return s, nil
		}
		s.loading = ""
		if loaded.err != nil {
			s.status = "Cannot open " + filepath.Base(loaded.path) + ": " + sqlitefile.ErrorText(loaded.err)
			s.clampOffset()
			return s, nil
		}
		s.path = loaded.path
		s.dirs = loaded.dirs
		s.found = loaded.found
		s.cursor = 0
		s.status = ""
		s.clampOffset()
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
		cmd := s.load(filepath.Join(s.path, dirs[s.cursor]))
		s.clampOffset()
		return s, cmd
	case "backspace", "left", "h":
		cmd := s.load(filepath.Dir(s.path))
		s.clampOffset()
		return s, cmd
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
			s.clampOffset()
			return s, nil
		}
		s.form.inputs[fieldDir].SetValue(s.path)
		return s.form, nil
	}
	s.clampOffset()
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
	footer := s.footer()

	// The renderer drops the top lines of a view taller than the terminal,
	// so list only the folders that fit between the header and the footer.
	dirs := s.visible()
	first, last := 0, len(dirs)
	if rows := s.rows(); rows > 0 {
		first = min(s.offset, len(dirs))
		last = min(s.offset+rows, len(dirs))
	}

	var b strings.Builder
	b.WriteString(header)
	for i := first; i < last; i++ {
		fmt.Fprintf(&b, "%s %s\n", cursorMark(i == s.cursor), dirs[i])
	}
	b.WriteString(footer)
	return b.String()
}

func (s *folderBrowser) footer() string {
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
	return footer.String()
}

// rows returns how many folders fit between the path at the top and the
// details below the list, or 0 before the terminal size is known.
func (s *folderBrowser) rows() int {
	if s.height <= 0 {
		return 0
	}
	return max(s.height-1-strings.Count(s.path+"\n\n", "\n")-strings.Count(s.footer(), "\n"), 1)
}

// clampOffset keeps the cursor on screen after the cursor, the folder or the
// terminal size changes.
func (s *folderBrowser) clampOffset() {
	rows := s.rows()
	if rows == 0 {
		return
	}
	s.offset = min(s.offset, s.cursor)
	s.offset = max(s.offset, s.cursor-rows+1, 0)
}
