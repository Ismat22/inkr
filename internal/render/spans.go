package render

import (
	"strings"
	"unicode"

	"github.com/rivo/uniseg"

	"github.com/Ismat22/inkr/internal/style"
)

// Span is a run of text that shares one style.
type Span struct {
	Text  string
	Style style.Style
}

// Line is one rendered terminal row, before painting.
type Line []Span

// newline is a sentinel span that forces a hard line break while wrapping.
const newline = "\n"

func strWidth(s string) int { return uniseg.StringWidth(s) }

// Width is the display width of a line in terminal cells.
func (l Line) Width() int {
	w := 0
	for _, s := range l {
		w += strWidth(s.Text)
	}
	return w
}

// PlainText returns the line's text without styles.
func (l Line) PlainText() string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

func spansWidth(spans []Span) int { return Line(spans).Width() }

// pad extends the line to width cells using a span of st.
func pad(l Line, width int, st style.Style) Line {
	if w := l.Width(); w < width {
		l = append(l, Span{Text: strings.Repeat(" ", width-w), Style: st})
	}
	return l
}

// center prepends spaces so the line is centered in width cells.
func center(l Line, width int) Line {
	w := l.Width()
	if w >= width {
		return l
	}
	return append(Line{{Text: strings.Repeat(" ", (width-w)/2)}}, l...)
}

// alignRight prepends spaces so the line ends at width.
func alignRight(l Line, width int) Line {
	w := l.Width()
	if w >= width {
		return l
	}
	return append(Line{{Text: strings.Repeat(" ", width-w)}}, l...)
}

// prefix prepends first to the first line and rest to every other line.
func prefix(lines []Line, first, rest Line) []Line {
	out := make([]Line, len(lines))
	for i, l := range lines {
		p := rest
		if i == 0 {
			p = first
		}
		nl := make(Line, 0, len(p)+len(l))
		nl = append(nl, p...)
		nl = append(nl, l...)
		out[i] = nl
	}
	return out
}

// token is a unit for word wrapping: a word (possibly spanning several
// styles), a single collapsible space, or a hard break.
type token struct {
	kind  int // tokWord, tokSpace, tokBreak
	spans []Span
}

const (
	tokWord = iota
	tokSpace
	tokBreak
)

func tokenize(spans []Span) []token {
	var toks []token
	var word []Span
	flushWord := func() {
		if len(word) > 0 {
			toks = append(toks, token{kind: tokWord, spans: word})
			word = nil
		}
	}
	for _, sp := range spans {
		if sp.Text == newline {
			flushWord()
			toks = append(toks, token{kind: tokBreak})
			continue
		}
		var cur strings.Builder
		for _, r := range sp.Text {
			if r == '\n' || unicode.IsSpace(r) && r != ' ' {
				if cur.Len() > 0 {
					word = append(word, Span{Text: cur.String(), Style: sp.Style})
					cur.Reset()
				}
				flushWord()
				if r == '\n' {
					toks = append(toks, token{kind: tokBreak})
				} else {
					toks = append(toks, token{kind: tokSpace, spans: []Span{{Text: " ", Style: sp.Style}}})
				}
				continue
			}
			cur.WriteRune(r)
		}
		if cur.Len() > 0 {
			word = append(word, Span{Text: cur.String(), Style: sp.Style})
		}
	}
	flushWord()
	return toks
}

// wrap word-wraps spans into lines of at most width cells. Words longer
// than width are broken at grapheme boundaries.
func wrap(spans []Span, width int) []Line {
	if width < 1 {
		width = 1
	}
	var (
		lines        []Line
		cur          Line
		curW         int
		pendingSpace *Span
	)
	flush := func() {
		lines = append(lines, cur)
		cur, curW, pendingSpace = nil, 0, nil
	}
	for _, t := range tokenize(spans) {
		switch t.kind {
		case tokBreak:
			flush()
		case tokSpace:
			if curW > 0 {
				sp := t.spans[0]
				pendingSpace = &sp
			}
		case tokWord:
			w := spansWidth(t.spans)
			sp := 0
			if pendingSpace != nil {
				sp = 1
			}
			if curW > 0 && curW+sp+w > width {
				flush()
				sp = 0
			}
			if pendingSpace != nil {
				cur = append(cur, *pendingSpace)
				curW++
				pendingSpace = nil
			}
			if w <= width-curW {
				cur = append(cur, t.spans...)
				curW += w
				continue
			}
			// Hard-break an over-long word.
			for _, s := range t.spans {
				g := uniseg.NewGraphemes(s.Text)
				var chunk strings.Builder
				for g.Next() {
					gw := g.Width()
					if curW+gw > width && curW > 0 {
						if chunk.Len() > 0 {
							cur = append(cur, Span{Text: chunk.String(), Style: s.Style})
							chunk.Reset()
						}
						flush()
					}
					chunk.WriteString(g.Str())
					curW += gw
				}
				if chunk.Len() > 0 {
					cur = append(cur, Span{Text: chunk.String(), Style: s.Style})
				}
			}
		}
	}
	if len(cur) > 0 || len(lines) == 0 {
		flush()
	}
	return lines
}

// hardWrap breaks a line at exactly width cells without looking for word
// boundaries (used for code, where whitespace is significant).
func hardWrap(l Line, width int) []Line {
	if width < 1 || l.Width() <= width {
		return []Line{l}
	}
	var (
		lines []Line
		cur   Line
		curW  int
	)
	for _, s := range l {
		g := uniseg.NewGraphemes(s.Text)
		var chunk strings.Builder
		for g.Next() {
			gw := g.Width()
			if curW+gw > width {
				if chunk.Len() > 0 {
					cur = append(cur, Span{Text: chunk.String(), Style: s.Style})
					chunk.Reset()
				}
				lines = append(lines, cur)
				cur, curW = nil, 0
			}
			chunk.WriteString(g.Str())
			curW += gw
		}
		if chunk.Len() > 0 {
			cur = append(cur, Span{Text: chunk.String(), Style: s.Style})
		}
	}
	return append(lines, cur)
}

// trimLeft removes the first n runes of text from spans, then any leading
// whitespace or hard breaks.
func trimLeft(spans []Span, n int) []Span {
	out := append([]Span(nil), spans...)
	for n > 0 && len(out) > 0 {
		r := []rune(out[0].Text)
		if len(r) <= n {
			n -= len(r)
			out = out[1:]
			continue
		}
		out[0].Text = string(r[n:])
		n = 0
	}
	for len(out) > 0 {
		t := strings.TrimLeftFunc(out[0].Text, unicode.IsSpace)
		if t != "" {
			out[0].Text = t
			break
		}
		out = out[1:]
	}
	return out
}
