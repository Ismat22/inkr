package render

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"

	"github.com/Ismat22/inkr/internal/style"
)

const tabWidth = 4

func expandTabs(s string) string {
	if !strings.Contains(s, "\t") {
		return s
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		switch r {
		case '\t':
			n := tabWidth - col%tabWidth
			b.WriteString(strings.Repeat(" ", n))
			col += n
		case '\n':
			b.WriteRune(r)
			col = 0
		default:
			b.WriteRune(r)
			col++
		}
	}
	return b.String()
}

// codeBlock renders a fenced or indented code block as a shaded panel with
// syntax highlighting. No side borders, so copy/paste stays clean.
func (r *renderer) codeBlock(lang, code string, width int) []Line {
	code = strings.TrimRight(expandTabs(code), "\n")

	cs := styles.Get(r.th.CodeTheme)
	bgEntry := cs.Get(chroma.Background)
	// The theme's panel color wins so the block stands out even when the
	// terminal background matches the chroma style's background.
	bg := r.th.CodeBg
	if bg == "" && bgEntry.Background.IsSet() {
		bg = bgEntry.Background.String()
	}
	base := style.Style{Bg: bg}
	if bgEntry.Colour.IsSet() {
		base.Fg = bgEntry.Colour.String()
	}

	var tokens []chroma.Token
	if lang != "" {
		if lx := lexers.Get(lang); lx != nil {
			if it, err := chroma.Coalesce(lx).Tokenise(nil, code); err == nil {
				tokens = it.Tokens()
			}
		}
	}
	if tokens == nil {
		tokens = []chroma.Token{{Type: chroma.Text, Value: code}}
	}

	// Split the token stream into source lines.
	src := []Line{{}}
	for _, t := range tokens {
		e := cs.Get(t.Type)
		s := base
		if e.Colour.IsSet() {
			s.Fg = e.Colour.String()
		}
		s.Bold = e.Bold == chroma.Yes
		s.Italic = e.Italic == chroma.Yes
		s.Underline = e.Underline == chroma.Yes
		parts := strings.Split(t.Value, "\n")
		for i, p := range parts {
			if i > 0 {
				src = append(src, Line{})
			}
			if p != "" {
				src[len(src)-1] = append(src[len(src)-1], Span{Text: p, Style: s})
			}
		}
	}
	// Chroma usually leaves a trailing newline token.
	for len(src) > 1 && len(src[len(src)-1]) == 0 {
		src = src[:len(src)-1]
	}

	const padX = 2
	inner := width - 2*padX
	padSpan := Span{Text: strings.Repeat(" ", padX), Style: base}

	// Top row doubles as the language label.
	top := Line{}
	if lang != "" {
		label := r.th.CodeLabel
		label.Bg = bg
		top = alignRight(Line{{Text: lang + "  ", Style: label}}, width)
		top[0].Style = base
	}
	out := []Line{pad(top, width, base)}
	for _, l := range src {
		for _, wl := range hardWrap(l, inner) {
			row := append(Line{padSpan}, wl...)
			out = append(out, pad(row, width, base))
		}
	}
	out = append(out, pad(Line{}, width, base))
	return out
}
