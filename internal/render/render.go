// Package render converts Markdown into styled terminal lines.
package render

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	emoji "github.com/yuin/goldmark-emoji"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"

	"github.com/Ismat22/inkr/internal/style"
	"github.com/Ismat22/inkr/internal/theme"
)

// Options controls rendering.
type Options struct {
	Width     int // total width in cells, including margins
	Margin    int // blank cells on the left (and reserved on the right)
	Theme     theme.Theme
	Painter   style.Painter
	ShowURLs  bool // print link targets after link text
	NoMermaid bool // render mermaid fences as raw code instead of diagrams
}

// Heading is a rendered heading and the output line it starts on.
type Heading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	Line  int    `json:"line"` // 0-based output line
}

// Doc is the rendered document.
type Doc struct {
	Lines    []string // painted lines, ready to print
	Plain    []string // the same lines without escape sequences
	Headings []Heading
}

// String returns the whole document as one string.
func (d *Doc) String() string { return strings.Join(d.Lines, "\n") + "\n" }

type renderer struct {
	opt             Options
	th              theme.Theme
	src             []byte
	depth           int // list nesting depth
	center          int // open <div align="center"> blocks spanning Markdown
	details         int // open <details> blocks spanning Markdown
	htmlTags        []htmlElem
	pictureSrc      string
	headings        []Heading
	pendingHeadings []Heading
}

var frontMatter = regexp.MustCompile(`(?s)\A---\r?\n.*?\r?\n(---|\.\.\.)\r?\n`)

func newParser() goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			extension.GFM, // tables, strikethrough, autolinks, task lists
			extension.Footnote,
			emoji.Emoji,
		),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	)
}

// Render renders Markdown source.
func Render(src []byte, opt Options) *Doc {
	if opt.Width < 20 {
		opt.Width = 20
	}
	if opt.Margin < 0 {
		opt.Margin = 0
	}
	src = bytes.TrimPrefix(src, []byte{0xEF, 0xBB, 0xBF})
	src = frontMatter.ReplaceAll(src, nil)
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))

	r := &renderer{opt: opt, th: opt.Theme, src: src}
	root := newParser().Parser().Parse(text.NewReader(src))

	width := opt.Width - 2*opt.Margin
	if width < 10 {
		width = 10
	}
	body := r.document(root, width)

	// One blank row above and below reads better in a terminal.
	lines := append([]Line{{}}, body...)
	lines = append(lines, Line{})

	doc := &Doc{}
	margin := strings.Repeat(" ", opt.Margin)
	for _, l := range lines {
		painted := margin + r.paint(l)
		plain := strings.TrimRight(margin+l.PlainText(), " ")
		if opt.Painter.Plain() {
			painted = plain
		}
		doc.Lines = append(doc.Lines, painted)
		doc.Plain = append(doc.Plain, plain)
	}
	for _, h := range r.headings {
		h.Line++ // leading blank row
		doc.Headings = append(doc.Headings, h)
	}
	return doc
}

// paint turns a line into a string with escape sequences, merging
// adjacent spans that share a style.
func (r *renderer) paint(l Line) string {
	var b strings.Builder
	for i := 0; i < len(l); {
		st := l[i].Style
		var run strings.Builder
		for i < len(l) && l[i].Style == st {
			run.WriteString(l[i].Text)
			i++
		}
		b.WriteString(r.opt.Painter.Paint(st, run.String()))
	}
	return b.String()
}

func (r *renderer) document(root ast.Node, width int) []Line {
	var out []Line
	for c := root.FirstChild(); c != nil; c = c.NextSibling() {
		centered := r.center > 0
		inDetails := r.details > 0
		blockW := width
		if inDetails && width > 12 {
			blockW = width - 2
		}
		r.pendingHeadings = nil
		lines := r.block(c, blockW, style.Style{})
		if len(lines) == 0 {
			continue
		}
		if centered {
			switch c.(type) {
			case *ast.Paragraph, *ast.Heading:
				for i := range lines {
					lines[i] = center(lines[i], blockW)
				}
			}
		}
		if inDetails {
			bar := Line{{Text: "┆ ", Style: r.th.Details}}
			lines = prefix(lines, bar, bar)
		}
		if len(out) > 0 {
			out = append(out, Line{})
		}
		baseLine := len(out)
		if h, ok := c.(*ast.Heading); ok {
			r.headings = append(r.headings, Heading{Level: h.Level, Text: r.plainText(h), Line: baseLine})
		}
		for _, ph := range r.pendingHeadings {
			ph.Line += baseLine
			r.headings = append(r.headings, ph)
		}
		out = append(out, lines...)
	}
	return out
}

// blocks renders the children of a container, separated by blank lines
// unless tight.
func (r *renderer) blocks(parent ast.Node, width int, base style.Style, tight bool) []Line {
	var out []Line
	for c := parent.FirstChild(); c != nil; c = c.NextSibling() {
		lines := r.block(c, width, base)
		if len(lines) == 0 {
			continue
		}
		if len(out) > 0 && !tight {
			out = append(out, Line{})
		}
		out = append(out, lines...)
	}
	return out
}

func (r *renderer) block(n ast.Node, width int, base style.Style) []Line {
	switch n := n.(type) {
	case *ast.Heading:
		return r.heading(r.inlines(n, base.Merge(r.headingStyle(n.Level))), n.Level, width)

	case *ast.Paragraph, *ast.TextBlock:
		if p, ok := n.(*ast.Paragraph); ok {
			if rawMath, isMath := extractDisplayMath(r.rawLines(p)); isMath {
				if lines := r.mathBlock(rawMath, width); len(lines) > 0 {
					return lines
				}
			}
		}
		spans := r.inlines(n, base)
		if len(spans) == 0 {
			return nil
		}
		return wrap(spans, width)

	case *ast.ThematicBreak:
		return []Line{{{Text: strings.Repeat("─", width), Style: r.th.Rule}}}

	case *ast.FencedCodeBlock:
		lang := ""
		if n.Info != nil {
			if f := strings.Fields(string(n.Info.Segment.Value(r.src))); len(f) > 0 {
				lang = strings.Trim(f[0], "{}.")
			}
		}
		raw := r.rawLines(n)
		if strings.EqualFold(lang, "mermaid") && !r.opt.NoMermaid {
			if lines := r.mermaidBlock(raw, width); len(lines) > 0 {
				return lines
			}
		}
		if strings.EqualFold(lang, "math") {
			if lines := r.mathBlock(raw, width); len(lines) > 0 {
				return lines
			}
		}
		return r.codeBlock(lang, raw, width)

	case *ast.CodeBlock:
		return r.codeBlock("", r.rawLines(n), width)

	case *ast.Blockquote:
		return r.blockquote(n, width, base)

	case *ast.List:
		return r.list(n, width, base)

	case *ast.HTMLBlock:
		return r.htmlBlock(n, width, base)

	case *east.Table:
		return r.table(n, width, base)

	case *east.FootnoteList:
		return r.footnotes(n, width, base)

	default:
		if n.HasChildren() {
			return r.blocks(n, width, base, false)
		}
		return nil
	}
}

func (r *renderer) rawLines(n ast.Node) string {
	var b strings.Builder
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		b.Write(seg.Value(r.src))
	}
	return b.String()
}

func (r *renderer) headingStyle(level int) style.Style {
	switch level {
	case 1:
		return r.th.H1
	case 2:
		return r.th.H2
	case 3:
		return r.th.H3
	case 4:
		return r.th.H4
	case 5:
		return r.th.H5
	default:
		return r.th.H6
	}
}

func (r *renderer) heading(spans []Span, level, width int) []Line {
	st := r.headingStyle(level)
	switch level {
	case 1:
		// A solid "chip" with one cell of padding on each side.
		lines := wrap(spans, width-2)
		max := 0
		for _, l := range lines {
			if w := l.Width(); w > max {
				max = w
			}
		}
		for i, l := range lines {
			l = append(Line{{Text: " ", Style: st}}, l...)
			lines[i] = pad(l, max+2, st)
		}
		return lines
	case 2:
		lines := wrap(spans, width)
		return append(lines, Line{{Text: strings.Repeat("─", width), Style: r.th.HeadingRule}})
	default:
		marker := Span{Text: strings.Repeat("#", level) + " ", Style: st.Merge(style.Style{Faint: true})}
		return prefix(wrap(spans, width-level-1), Line{marker}, Line{{Text: strings.Repeat(" ", level+1)}})
	}
}

var alertRe = regexp.MustCompile(`(?i)^\s*\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\]`)

func extractDisplayMath(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) >= 4 && strings.HasPrefix(s, "$$") && strings.HasSuffix(s, "$$") {
		inner := strings.TrimSpace(s[2 : len(s)-2])
		if inner != "" && !strings.Contains(inner, "$$") {
			return inner, true
		}
	}
	return "", false
}

func (r *renderer) blockquote(n *ast.Blockquote, width int, base style.Style) []Line {
	var alert *theme.Alert
	var marker string
	if p, ok := n.FirstChild().(*ast.Paragraph); ok && p.Lines().Len() > 0 {
		seg := p.Lines().At(0)
		first := seg.Value(r.src)
		if m := alertRe.FindSubmatch(first); m != nil {
			a := r.th.Alerts[strings.ToUpper(string(m[1]))]
			alert, marker = &a, string(bytes.TrimSpace(m[0]))
		}
	}

	inner := width - 2
	if alert == nil {
		content := r.blocks(n, inner, base.Merge(r.th.Quote), false)
		bar := Line{{Text: "│ ", Style: r.th.QuoteBar}}
		return prefix(content, bar, bar)
	}

	color := style.Style{Fg: alert.Color}
	content := []Line{{{Text: alert.Icon + " " + alert.Title, Style: color.Merge(style.Style{Bold: true})}}}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		var lines []Line
		if c == n.FirstChild() {
			if spans := trimLeft(r.inlines(c, base), len([]rune(marker))); len(spans) > 0 {
				lines = wrap(spans, inner)
			}
		} else {
			lines = r.block(c, inner, base)
		}
		if len(lines) == 0 {
			continue
		}
		if len(content) > 1 {
			content = append(content, Line{})
		}
		content = append(content, lines...)
	}
	bar := Line{{Text: "┃ ", Style: color}}
	return prefix(content, bar, bar)
}

var bullets = []string{"•", "◦", "▪", "‣"}

func (r *renderer) list(n *ast.List, width int, base style.Style) []Line {
	r.depth++
	defer func() { r.depth-- }()

	count := 0
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		count++
	}
	markerW := 2
	digits := 0
	if n.IsOrdered() {
		digits = len(fmt.Sprint(n.Start + count - 1))
		markerW = digits + 2
	}

	var out []Line
	num := n.Start
	for item := n.FirstChild(); item != nil; item = item.NextSibling() {
		var marker Span
		switch {
		case taskBox(item) != nil:
			if taskBox(item).IsChecked {
				marker = Span{Text: "✔", Style: r.th.TaskDone}
			} else {
				marker = Span{Text: "☐", Style: r.th.TaskTodo}
			}
		case n.IsOrdered():
			marker = Span{Text: fmt.Sprintf("%*d.", digits, num), Style: r.th.Number}
		default:
			marker = Span{Text: bullets[(r.depth-1)%len(bullets)], Style: r.th.Bullet}
		}
		num++

		first := pad(Line{marker}, markerW, style.Style{})
		rest := Line{{Text: strings.Repeat(" ", markerW)}}
		content := r.blocks(item, width-markerW, base, n.IsTight)
		if len(content) == 0 {
			content = []Line{{}}
		}
		if len(out) > 0 && !n.IsTight {
			out = append(out, Line{})
		}
		out = append(out, prefix(content, first, rest)...)
	}
	return out
}

func taskBox(item ast.Node) *east.TaskCheckBox {
	if b := item.FirstChild(); b != nil {
		if cb, ok := b.FirstChild().(*east.TaskCheckBox); ok {
			return cb
		}
	}
	return nil
}

func (r *renderer) footnotes(n *east.FootnoteList, width int, base style.Style) []Line {
	out := []Line{{{Text: strings.Repeat("─", min(width, 20)), Style: r.th.Rule}}}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		fn, ok := c.(*east.Footnote)
		if !ok {
			continue
		}
		label := fmt.Sprintf("[%d]", fn.Index)
		w := strWidth(label) + 1
		content := r.blocks(fn, width-w, base.Merge(r.th.Muted), true)
		if len(content) == 0 {
			content = []Line{{}}
		}
		out = append(out, prefix(content,
			Line{{Text: label + " ", Style: r.th.Footnote}},
			Line{{Text: strings.Repeat(" ", w)}})...)
	}
	return out
}
