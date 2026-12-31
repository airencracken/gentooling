//go:build tui

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"
)

type screen struct {
	report                      report
	page, offset, width, height int
}

func (s *screen) Init() tea.Cmd { return nil }
func (s *screen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch key := msg.(type) {
	case tea.WindowSizeMsg:
		s.width, s.height = key.Width, key.Height
	case tea.KeyPressMsg:
		switch key.String() {
		case "q", "esc", "ctrl+c":
			return s, tea.Quit
		case "tab", "right", "l":
			s.page, s.offset = (s.page+1)%4, 0
		case "shift+tab", "left", "h":
			s.page, s.offset = (s.page+3)%4, 0
		case "down", "j":
			s.offset++
		case "up", "k":
			s.offset = max(0, s.offset-1)
		case "g", "home":
			s.offset = 0
		case "G", "end":
			s.offset = 1 << 30
		}
	}
	s.offset = min(s.offset, max(0, len(s.lines())-s.rows()))
	return s, nil
}

func (s *screen) rows() int { return max(1, s.height-4) }
func (s *screen) lines() []string {
	text := render(s.report, s.page)
	return strings.Split(ansi.Hardwrap(strings.TrimSpace(text), max(1, s.width-2), true), "\n")
}
func (s *screen) View() tea.View {
	accent := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#69daca"))
	danger := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ff9279"))
	items := []string{"Overview", "Archive", "Storage", "Actions"}
	items[s.page] = accent.Render("[" + items[s.page] + "]")
	lines := s.lines()
	i := min(s.offset, max(0, len(lines)-s.rows()))
	j := min(len(lines), i+s.rows())
	clip := func(str string) string { return ansi.Truncate(str, max(1, s.width-1), "") }
	body := []string{clip(" STAGEPLAN  " + strings.Join(items, "  ")), ""}
	for _, line := range lines[i:j] {
		if strings.HasPrefix(line, "  BLOCK") || strings.HasPrefix(line, "Restore blocked") {
			line = danger.Render(line)
		}
		body = append(body, " "+line)
	}
	body = append(body, "", clip(fmt.Sprintf(" Tab views   j/k scroll   q quit     %d/%d", j, len(lines))))
	v := tea.NewView(strings.Join(body, "\n"))
	v.AltScreen = true
	return v
}
func interactive(r report, out io.Writer) error {
	f, ok := out.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) || !term.IsTerminal(int(os.Stdin.Fd())) {
		return errors.New("--tui requires a terminal")
	}
	_, err := tea.NewProgram(&screen{report: r}, tea.WithOutput(out)).Run()
	return err
}
