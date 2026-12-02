// Package pager is a small full-screen viewer for rendered documents.
package pager

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/mattn/go-runewidth"

	"github.com/Ismat22/inkr/internal/render"
)

// RenderFunc renders the document for a given total width.
type RenderFunc func(width int) *render.Doc

// Run shows the document until the user quits.
func Run(title string, maxWidth int, accent string, fn RenderFunc) error {
	m := &model{title: title, maxWidth: maxWidth, render: fn, accent: accent}
	_, err := tea.NewProgram(m, tea.WithAltScreen()).Run()
	return err
}

type model struct {
	title    string
	maxWidth int
	accent   string
	render   RenderFunc

	doc           *render.Doc
	docWidth      int
	width, height int
	offset        int

	searching bool
	input     string
	query     string
	matches   []int
	match     int
	showHelp  bool
	status    string
}

func (m *model) Init() tea.Cmd { return nil }

func (m *model) bodyHeight() int { return max(m.height-1, 1) }

func (m *model) maxOffset() int {
	if m.doc == nil {
		return 0
	}
	return max(len(m.doc.Lines)-m.bodyHeight(), 0)
}

func (m *model) scrollTo(off int) {
	m.offset = min(max(off, 0), m.maxOffset())
}

func (m *model) rerender() {
	w := min(m.maxWidth, m.width)
	if m.doc != nil && w == m.docWidth {
		return
	}
	// Keep roughly the same position in the document across re-wraps.
	ratio := 0.0
	if m.doc != nil && len(m.doc.Lines) > 0 {
		ratio = float64(m.offset) / float64(len(m.doc.Lines))
	}
	m.doc = m.render(w)
	m.docWidth = w
	m.scrollTo(int(ratio * float64(len(m.doc.Lines))))
	m.findMatches()
}

func (m *model) findMatches() {
	m.matches = nil
	if m.query == "" || m.doc == nil {
		return
	}
	q := strings.ToLower(m.query)
	for i, l := range m.doc.Plain {
		if strings.Contains(strings.ToLower(l), q) {
			m.matches = append(m.matches, i)
		}
	}
}

// jumpMatch moves to the next (dir=1) or previous (dir=-1) match relative
// to the top of the screen.
func (m *model) jumpMatch(dir int) {
	if len(m.matches) == 0 {
		if m.query != "" {
			m.status = "Pattern not found: " + m.query
		}
		return
	}
	idx := -1
	if dir > 0 {
		for i, l := range m.matches {
			if l > m.offset || (l == m.offset && m.matchLine() != l) {
				idx = i
				break
			}
		}
		if idx < 0 {
			idx = 0
			m.status = "search wrapped"
		}
	} else {
		for i := len(m.matches) - 1; i >= 0; i-- {
			if m.matches[i] < m.offset {
				idx = i
				break
			}
		}
		if idx < 0 {
			idx = len(m.matches) - 1
			m.status = "search wrapped"
		}
	}
	m.match = idx
	m.scrollTo(m.matches[idx])
}

func (m *model) matchLine() int {
	if m.match >= 0 && m.match < len(m.matches) {
		return m.matches[m.match]
	}
	return -1
}

func (m *model) jumpHeading(dir int) {
	if m.doc == nil {
		return
	}
	hs := m.doc.Headings
	if dir > 0 {
		for _, h := range hs {
			if h.Line > m.offset {
				m.scrollTo(h.Line)
				return
			}
		}
	} else {
		for i := len(hs) - 1; i >= 0; i-- {
			if hs[i].Line < m.offset {
				m.scrollTo(hs[i].Line)
				return
			}
		}
	}
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.rerender()
		m.scrollTo(m.offset)

	case tea.KeyMsg:
		if m.searching {
			return m, m.searchKey(msg)
		}
		m.status = ""
		page := m.bodyHeight()
		switch msg.String() {
		case "q", "esc", "ctrl+c":
			return m, tea.Quit
		case "j", "down", "enter", "ctrl+e", "ctrl+n":
			m.scrollTo(m.offset + 1)
		case "k", "up", "ctrl+y", "ctrl+p":
			m.scrollTo(m.offset - 1)
		case "d", "ctrl+d":
			m.scrollTo(m.offset + page/2)
		case "u", "ctrl+u":
			m.scrollTo(m.offset - page/2)
		case "f", " ", "pgdown", "ctrl+f":
			m.scrollTo(m.offset + page)
		case "b", "pgup", "ctrl+b":
			m.scrollTo(m.offset - page)
		case "g", "home":
			m.scrollTo(0)
		case "G", "end":
			m.scrollTo(m.maxOffset())
		case "]", "}", "tab":
			m.jumpHeading(1)
		case "[", "{", "shift+tab":
			m.jumpHeading(-1)
		case "/":
			m.searching, m.input = true, ""
		case "n":
			m.jumpMatch(1)
		case "N":
			m.jumpMatch(-1)
		case "?":
			m.showHelp = !m.showHelp
		}
	}
	return m, nil
}

func (m *model) searchKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.Type {
	case tea.KeyEnter:
		m.searching = false
		m.query = m.input
		m.findMatches()
		m.match = -1
		m.jumpMatch(1)
	case tea.KeyEsc, tea.KeyCtrlC:
		m.searching = false
	case tea.KeyBackspace:
		if r := []rune(m.input); len(r) > 0 {
			m.input = string(r[:len(r)-1])
		} else {
			m.searching = false
		}
	case tea.KeySpace:
		m.input += " "
	case tea.KeyRunes:
		m.input += string(msg.Runes)
	}
	return nil
}

func (m *model) View() string {
	if m.doc == nil || m.width == 0 {
		return ""
	}
	var b strings.Builder
	h := m.bodyHeight()
	cur := m.matchLine()
	marker := "\x1b[1;7m \x1b[0m"
	if m.accent != "" {
		marker = "\x1b[1m" + hexBg(m.accent) + " \x1b[0m"
	}
	for i := 0; i < h; i++ {
		idx := m.offset + i
		if idx < len(m.doc.Lines) {
			line := m.doc.Lines[idx]
			if idx == cur && strings.HasPrefix(line, " ") {
				line = marker + line[1:]
			}
			b.WriteString(line)
		}
		b.WriteString("\n")
	}
	b.WriteString(m.statusBar())
	return b.String()
}

func (m *model) statusBar() string {
	var left, right string
	switch {
	case m.searching:
		left = "/" + m.input + "█"
	case m.showHelp:
		left = "j/k scroll  d/u half  f/b page  g/G top/end  [/] heading  / search  n/N next/prev  q quit"
	case m.status != "":
		left = m.status
	default:
		left = m.title
	}
	if !m.searching {
		total := len(m.doc.Lines)
		pct := 100
		if m.maxOffset() > 0 {
			pct = m.offset * 100 / m.maxOffset()
		}
		right = fmt.Sprintf(" %d/%d  %3d%% ", min(m.offset+m.bodyHeight(), total), total, pct)
		if !m.showHelp {
			right = " ? help " + right
		}
	}
	avail := m.width - runewidth.StringWidth(right)
	left = runewidth.Truncate(" "+left, max(avail, 0), "…")
	gap := max(m.width-runewidth.StringWidth(left)-runewidth.StringWidth(right), 0)
	return "\x1b[7m" + left + strings.Repeat(" ", gap) + right + "\x1b[0m"
}

func hexBg(hex string) string {
	var r, g, b int
	if _, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &b); err != nil {
		return "\x1b[7m"
	}
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r, g, b)
}
