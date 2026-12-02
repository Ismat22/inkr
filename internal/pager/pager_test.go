package pager

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Ismat22/inkr/internal/render"
)

func testDoc(width int) *render.Doc {
	d := &render.Doc{}
	for i := 0; i < 100; i++ {
		l := fmt.Sprintf("  line %d", i)
		if i%25 == 0 {
			l = fmt.Sprintf("  heading %d", i)
			d.Headings = append(d.Headings, render.Heading{Level: 2, Text: l, Line: i})
		}
		if i == 70 {
			l = "  needle here"
		}
		d.Lines = append(d.Lines, l)
		d.Plain = append(d.Plain, l)
	}
	return d
}

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	}
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestPagerNavigation(t *testing.T) {
	m := &model{title: "t", maxWidth: 80, render: testDoc}
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 21}) // 20 body rows

	steps := []struct {
		keys string
		want int
	}{
		{"j", 1}, {"k", 0}, {"d", 10}, {"G", 80}, {"g", 0},
		{"]", 25}, {"]", 50}, {"[", 25}, {"f", 45},
	}
	for _, s := range steps {
		m.Update(key(s.keys))
		if m.offset != s.want {
			t.Fatalf("after %q offset = %d, want %d", s.keys, m.offset, s.want)
		}
	}

	m.Update(key("g"))
	m.Update(key("/"))
	for _, r := range "needle" {
		m.Update(key(string(r)))
	}
	m.Update(key("enter"))
	if m.offset != 70 {
		t.Fatalf("search jumped to %d, want 70", m.offset)
	}
	if !strings.Contains(m.View(), "needle") {
		t.Fatal("match not visible")
	}

	if _, cmd := m.Update(key("q")); cmd == nil {
		t.Fatal("q should quit")
	}
}

func TestPagerResizeRerenders(t *testing.T) {
	widths := []int{}
	m := &model{maxWidth: 100, render: func(w int) *render.Doc {
		widths = append(widths, w)
		return testDoc(w)
	}}
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 30}) // same width: no re-render
	m.Update(tea.WindowSizeMsg{Width: 140, Height: 30})
	if fmt.Sprint(widths) != "[60 100]" {
		t.Fatalf("render widths = %v", widths)
	}
}
