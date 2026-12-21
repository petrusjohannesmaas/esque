package tui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/petrusjohannesmaas/esque/internal/sqlitefile"
)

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
	width      int
	height     int // room for content, so only the folders that fit are listed
	status     string
	loading    string
}

func newFolderBrowser(form *addProject, start string) *folderBrowser {
	return &folderBrowser{form: form, path: start}
}

func (s *folderBrowser) init() tea.Cmd { return s.load(s.path) }

func (s *folderBrowser) setSize(width, height int) {
	s.width, s.height = width, height
	s.clampOffset()
}

func (s *folderBrowser) crumbs() []string { return []string{"Projects", "Add project", "Folder"} }

func (s *folderBrowser) typing() bool { return false }

func (s *folderBrowser) keys() keyMap {
	return keyMap{rows: [][]key.Binding{
		{keyMove, browserKeys.Open, browserKeys.Parent},
		{browserKeys.Hidden, browserKeys.Select, keyBack},
	}}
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
	k, ok := msg.(tea.KeyMsg)
	if !ok {
		return s, nil
	}
	dirs := s.visible()
	switch {
	case key.Matches(k, keyBack):
		return s.form, nil
	case key.Matches(k, keyUp):
		if s.cursor > 0 {
			s.cursor--
		}
	case key.Matches(k, keyDown):
		if s.cursor < len(dirs)-1 {
			s.cursor++
		}
	case key.Matches(k, browserKeys.Open):
		if len(dirs) == 0 {
			return s, nil
		}
		cmd := s.load(filepath.Join(s.path, dirs[s.cursor]))
		s.clampOffset()
		return s, cmd
	case key.Matches(k, browserKeys.Parent):
		cmd := s.load(filepath.Dir(s.path))
		s.clampOffset()
		return s, cmd
	case key.Matches(k, browserKeys.Hidden):
		s.showHidden = !s.showHidden
		if s.cursor > len(s.visible())-1 {
			s.cursor = len(s.visible()) - 1
		}
		if s.cursor < 0 {
			s.cursor = 0
		}
	case key.Matches(k, browserKeys.Select):
		if len(s.found.Files) == 0 {
			s.status = "Choose a folder that holds a SQLite database"
			s.clampOffset()
			return s, nil
		}
		dir := &s.form.form.fields[fieldDir]
		dir.input.SetValue(s.path)
		dir.err = ""
		s.form.status = ""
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
	dirs := s.visible()
	first, last := 0, len(dirs)
	if rows := s.rows(); rows > 0 {
		first = min(s.offset, len(dirs))
		last = min(s.offset+rows, len(dirs))
	}

	lines := []string{s.header(), ""}
	for i := first; i < last; i++ {
		name := dirs[i]
		if i == s.cursor {
			name = selectedStyle.Render(name)
		}
		lines = append(lines, truncate(marker(i == s.cursor)+name, s.width))
	}
	lines = append(lines, "", s.details())
	return strings.Join(lines, "\n")
}

// header is the path of the folder shown, wrapped to the screen.
func (s *folderBrowser) header() string { return titleStyle.Render(wrap(s.path, s.width)) }

// details says what is in the folder, with the last refusal under it.
func (s *folderBrowser) details() string {
	var out string
	switch {
	case s.loading != "":
		out = mutedStyle.Render("Reading")
	case len(s.found.Files) > 0:
		out = okStyle.Render(wrap(strings.Join(s.found.Files, ", "), s.width))
	default:
		out = mutedStyle.Render(wrap(s.found.Reason(), s.width))
	}
	if s.status != "" {
		out += "\n" + statusText(flashErr, s.status, s.width)
	}
	return out
}

// rows returns how many folders fit between the path at the top and the
// details below the list, or 0 before the size is known.
func (s *folderBrowser) rows() int {
	if s.height <= 0 {
		return 0
	}
	// The two 1s are the blank lines above and below the list.
	used := lipgloss.Height(s.header()) + 1 + 1 + lipgloss.Height(s.details())
	return max(s.height-used, 1)
}

// clampOffset keeps the cursor on screen after the cursor, the folder or the
// size changes.
func (s *folderBrowser) clampOffset() {
	rows := s.rows()
	if rows == 0 {
		return
	}
	s.offset = min(s.offset, s.cursor)
	s.offset = max(s.offset, s.cursor-rows+1, 0)
}
