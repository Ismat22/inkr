// Package style turns abstract text styles into terminal escape sequences.
package style

import (
	"strings"

	"github.com/muesli/termenv"
)

// Style describes how a run of text should look. Colors are hex strings
// ("#rrggbb"); an empty string means "terminal default".
type Style struct {
	Fg, Bg    string
	Bold      bool
	Faint     bool
	Italic    bool
	Underline bool
	Strike    bool
	Reverse   bool
	Link      string // OSC 8 hyperlink target
}

// Merge layers child on top of s: colors and link set in child win,
// boolean attributes accumulate.
func (s Style) Merge(child Style) Style {
	out := s
	if child.Fg != "" {
		out.Fg = child.Fg
	}
	if child.Bg != "" {
		out.Bg = child.Bg
	}
	if child.Link != "" {
		out.Link = child.Link
	}
	out.Bold = s.Bold || child.Bold
	out.Faint = s.Faint || child.Faint
	out.Italic = s.Italic || child.Italic
	out.Underline = s.Underline || child.Underline
	out.Strike = s.Strike || child.Strike
	out.Reverse = s.Reverse || child.Reverse
	return out
}

// Painter renders styled text for a given terminal color profile.
type Painter struct {
	Profile    termenv.Profile
	Hyperlinks bool
}

// Plain reports whether the painter emits no escape sequences at all.
func (p Painter) Plain() bool { return p.Profile == termenv.Ascii }

// Paint wraps text in the escape sequences needed for s.
func (p Painter) Paint(s Style, text string) string {
	if text == "" || p.Plain() {
		return text
	}
	var codes []string
	if s.Fg != "" {
		if seq := p.Profile.Color(s.Fg).Sequence(false); seq != "" {
			codes = append(codes, seq)
		}
	}
	if s.Bg != "" {
		if seq := p.Profile.Color(s.Bg).Sequence(true); seq != "" {
			codes = append(codes, seq)
		}
	}
	if s.Bold {
		codes = append(codes, "1")
	}
	if s.Faint {
		codes = append(codes, "2")
	}
	if s.Italic {
		codes = append(codes, "3")
	}
	if s.Underline {
		codes = append(codes, "4")
	}
	if s.Reverse {
		codes = append(codes, "7")
	}
	if s.Strike {
		codes = append(codes, "9")
	}

	var b strings.Builder
	if s.Link != "" && p.Hyperlinks {
		b.WriteString("\x1b]8;;" + s.Link + "\x1b\\")
	}
	if len(codes) > 0 {
		b.WriteString("\x1b[" + strings.Join(codes, ";") + "m")
	}
	b.WriteString(text)
	if len(codes) > 0 {
		b.WriteString("\x1b[0m")
	}
	if s.Link != "" && p.Hyperlinks {
		b.WriteString("\x1b]8;;\x1b\\")
	}
	return b.String()
}
