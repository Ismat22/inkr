package render

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"golang.org/x/net/html"

	"github.com/Ismat22/inkr/internal/style"
)

// htmlElem is an open HTML element that affects styling or layout.
type htmlElem struct {
	tag     string
	style   style.Style
	align   string
	level   int // heading level for <h1>..<h6>
	listIdx int // counter for <ol>
}

var blockTags = map[string]bool{
	"p": true, "div": true, "center": true, "section": true, "header": true,
	"footer": true, "article": true, "main": true, "nav": true, "aside": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true,
	"table": true, "thead": true, "tbody": true, "tfoot": true, "tr": true,
	"details": true, "summary": true, "blockquote": true, "pre": true,
	"figure": true, "figcaption": true,
}

var wsRe = regexp.MustCompile(`\s+`)

// withHTML applies the styles of currently open inline HTML elements.
func (r *renderer) withHTML(s style.Style) style.Style {
	for _, e := range r.htmlTags {
		s = s.Merge(e.style)
	}
	return s
}

// applyScriptTransform converts text to Unicode superscript/subscript when
// inside an open <sup> or <sub> element.
func (r *renderer) applyScriptTransform(text string) string {
	for i := len(r.htmlTags) - 1; i >= 0; i-- {
		switch r.htmlTags[i].tag {
		case "sup":
			return toSuperscript(text, false)
		case "sub":
			return toSubscript(text, false)
		}
	}
	return text
}

func (r *renderer) tagStyle(tag string, attrs map[string]string) (style.Style, bool) {
	switch tag {
	case "b", "strong", "dt":
		return r.th.Strong, true
	case "i", "em", "cite", "var":
		return r.th.Emph, true
	case "code", "tt", "samp":
		return r.th.Code, true
	case "kbd":
		return r.th.Kbd, true
	case "s", "del", "strike":
		return r.th.Strike, true
	case "u", "ins":
		return style.Style{Underline: true}, true
	case "mark":
		return style.Style{Reverse: true}, true
	case "summary":
		return r.th.Summary, true
	case "blockquote":
		return r.th.Quote, true
	case "a":
		if href := attrs["href"]; href != "" {
			s := r.th.Link
			s.Link = href
			return s, true
		}
		return style.Style{}, true
	case "h1", "h2", "h3", "h4", "h5", "h6":
		return r.headingStyle(int(tag[1] - '0')), true
	case "sup", "sub", "small", "span", "font", "big", "abbr", "picture":
		return style.Style{}, true
	}
	return style.Style{}, false
}

func readTag(z *html.Tokenizer) (string, map[string]string) {
	name, more := z.TagName()
	attrs := map[string]string{}
	for more {
		var k, v []byte
		k, v, more = z.TagAttr()
		attrs[strings.ToLower(string(k))] = string(v)
	}
	return strings.ToLower(string(name)), attrs
}

// popTag closes the innermost open element named tag. It reports whether
// such an element was open.
func (r *renderer) popTag(tag string) bool {
	for i := len(r.htmlTags) - 1; i >= 0; i-- {
		if r.htmlTags[i].tag == tag {
			r.htmlTags = r.htmlTags[:i]
			return true
		}
	}
	return false
}

func (r *renderer) hasOpenTag(tag string) bool {
	for i := len(r.htmlTags) - 1; i >= 0; i-- {
		if r.htmlTags[i].tag == tag {
			return true
		}
	}
	return false
}

func (r *renderer) matchPictureSource(attrs map[string]string) string {
	media := strings.ToLower(attrs["media"])
	srcset := strings.TrimSpace(attrs["srcset"])
	if srcset == "" {
		return ""
	}
	// Take the first URL from srcset (before any space/width descriptor or comma).
	if idx := strings.IndexAny(srcset, " \t,"); idx > 0 {
		srcset = srcset[:idx]
	}
	wantDark := r.th.Name != "light"
	if strings.Contains(media, "prefers-color-scheme: dark") && wantDark {
		return srcset
	}
	if strings.Contains(media, "prefers-color-scheme: light") && !wantDark {
		return srcset
	}
	return ""
}

// inlineHTML handles raw HTML tags that appear inside a paragraph.
func (r *renderer) inlineHTML(raw string, st style.Style, out *[]Span) {
	z := html.NewTokenizer(strings.NewReader(raw))
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return
		case html.TextToken:
			if t := wsRe.ReplaceAllString(string(z.Text()), " "); t != "" {
				t = r.applyScriptTransform(t)
				*out = append(*out, Span{Text: t, Style: r.withHTML(st)})
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, attrs := readTag(z)
			switch name {
			case "br":
				*out = append(*out, Span{Text: newline})
			case "picture":
				r.pictureSrc = ""
				if tt == html.StartTagToken {
					r.htmlTags = append(r.htmlTags, htmlElem{tag: name})
				}
			case "source":
				if r.hasOpenTag("picture") {
					if src := r.matchPictureSource(attrs); src != "" {
						r.pictureSrc = src
					}
				}
			case "img":
				src := attrs["src"]
				if r.pictureSrc != "" {
					src = r.pictureSrc
				}
				r.image(attrs["alt"], src, r.withHTML(st), out)
			default:
				if s, ok := r.tagStyle(name, attrs); ok && tt == html.StartTagToken {
					r.htmlTags = append(r.htmlTags, htmlElem{tag: name, style: s})
				}
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			n := strings.ToLower(string(name))
			if n == "picture" {
				r.pictureSrc = ""
			}
			r.popTag(n)
		}
	}
}

type htmlTableData struct {
	rows       [][][]Span
	alignments []east.Alignment
	headerRows int
}

type htmlPara struct {
	spans   []Span
	align   string
	level   int
	rule    bool
	quote   bool
	indent  int
	preCode string
	preLang string
	table   *htmlTableData
}

func htmlAlign(s string) east.Alignment {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "center":
		return east.AlignCenter
	case "right":
		return east.AlignRight
	case "left":
		return east.AlignLeft
	default:
		return east.AlignNone
	}
}

func extractCodeLang(class string) string {
	for _, f := range strings.Fields(class) {
		low := strings.ToLower(f)
		if strings.HasPrefix(low, "language-") {
			return f[len("language-"):]
		}
		if strings.HasPrefix(low, "lang-") {
			return f[len("lang-"):]
		}
	}
	return ""
}

// htmlBlock renders a block of raw HTML: text, images, badges, tables, code
// panels, quotes, lists, details, links and headings are preserved, alignment
// is honoured, everything else is dropped.
func (r *renderer) htmlBlock(n *ast.HTMLBlock, width int, base style.Style) []Line {
	raw := r.rawLines(n)
	if n.HasClosure() {
		raw += string(n.ClosureLine.Value(r.src))
	}
	r.htmlTags = nil
	r.pictureSrc = ""
	r.pendingHeadings = nil
	defer func() {
		r.htmlTags = nil
		r.pictureSrc = ""
	}()

	var paras []htmlPara
	var cur []Span

	// Active <pre> capture state.
	inPre := false
	preLang := ""
	var preBuf strings.Builder

	// Active <table> capture state.
	var tbl *htmlTableData
	var curRow [][]Span
	var curCell []Span
	inCell := false
	inThead := false
	rowAllHeader := false
	cellIsHeader := false

	context := func() (align string, level int, quote bool, indent int) {
		for i := len(r.htmlTags) - 1; i >= 0; i-- {
			e := r.htmlTags[i]
			if align == "" {
				align = e.align
			}
			if level == 0 {
				level = e.level
			}
			if e.tag == "blockquote" {
				quote = true
			}
			if e.tag == "dd" {
				indent = 2
			}
		}
		if align == "" && r.center > 0 {
			align = "center"
		}
		return
	}
	flush := func() {
		if !isBlank(cur) {
			align, level, quote, indent := context()
			paras = append(paras, htmlPara{
				spans:  trimLeft(cur, 0),
				align:  align,
				level:  level,
				quote:  quote,
				indent: indent,
			})
		}
		cur = nil
	}
	flushCell := func() {
		if inCell && tbl != nil {
			cellSpans := trimLeft(curCell, 0)
			if cellIsHeader {
				for i := range cellSpans {
					cellSpans[i].Style = cellSpans[i].Style.Merge(r.th.TableHdr)
				}
			}
			curRow = append(curRow, cellSpans)
			curCell = nil
			inCell = false
			cellIsHeader = false
		}
	}
	flushRow := func() {
		flushCell()
		if tbl != nil && len(curRow) > 0 {
			if (inThead || rowAllHeader) && len(tbl.rows) == tbl.headerRows {
				tbl.headerRows++
			}
			tbl.rows = append(tbl.rows, curRow)
			curRow = nil
			rowAllHeader = true
		}
	}
	flushTable := func() {
		flushRow()
		if tbl != nil && len(tbl.rows) > 0 {
			paras = append(paras, htmlPara{table: tbl})
		}
		tbl = nil
		inThead = false
	}

	nextListNumber := func() (int, bool) {
		for i := len(r.htmlTags) - 1; i >= 0; i-- {
			switch r.htmlTags[i].tag {
			case "ol":
				r.htmlTags[i].listIdx++
				return r.htmlTags[i].listIdx, true
			case "ul":
				return 0, false
			}
		}
		return 0, false
	}

	z := html.NewTokenizer(strings.NewReader(raw))
loop:
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			break loop

		case html.TextToken:
			if inPre {
				preBuf.Write(z.Text())
				continue
			}
			if t := wsRe.ReplaceAllString(string(z.Text()), " "); t != "" {
				t = r.applyScriptTransform(t)
				sp := Span{Text: t, Style: r.withHTML(base)}
				if inCell {
					curCell = append(curCell, sp)
				} else {
					cur = append(cur, sp)
				}
			}

		case html.StartTagToken, html.SelfClosingTagToken:
			name, attrs := readTag(z)

			if inPre {
				if name == "code" && preLang == "" {
					preLang = extractCodeLang(attrs["class"])
				}
				continue
			}

			switch {
			case name == "br":
				if inCell {
					curCell = append(curCell, Span{Text: newline})
				} else {
					cur = append(cur, Span{Text: newline})
				}

			case name == "picture":
				r.pictureSrc = ""
				if tt == html.StartTagToken {
					r.htmlTags = append(r.htmlTags, htmlElem{tag: name})
				}

			case name == "source":
				if r.hasOpenTag("picture") {
					if src := r.matchPictureSource(attrs); src != "" {
						r.pictureSrc = src
					}
				}

			case name == "img":
				src := attrs["src"]
				if r.pictureSrc != "" {
					src = r.pictureSrc
				}
				target := &cur
				if inCell {
					target = &curCell
				}
				r.image(attrs["alt"], src, r.withHTML(base), target)

			case name == "hr":
				if tbl == nil {
					flush()
					paras = append(paras, htmlPara{rule: true})
				}

			case name == "pre" && tt == html.StartTagToken:
				flush()
				inPre = true
				preLang = extractCodeLang(attrs["class"])
				preBuf.Reset()

			case name == "table" && tt == html.StartTagToken:
				flush()
				tbl = &htmlTableData{}
				rowAllHeader = true

			case name == "thead" && tbl != nil:
				inThead = true

			case (name == "tbody" || name == "tfoot") && tbl != nil:
				inThead = false

			case name == "tr" && tbl != nil:
				flushRow()
				rowAllHeader = true

			case (name == "td" || name == "th") && tbl != nil:
				flushCell()
				inCell = true
				cellIsHeader = name == "th"
				if !cellIsHeader {
					rowAllHeader = false
				}
				colIdx := len(curRow)
				if al := htmlAlign(attrs["align"]); al != east.AlignNone {
					for len(tbl.alignments) <= colIdx {
						tbl.alignments = append(tbl.alignments, east.AlignNone)
					}
					if tbl.alignments[colIdx] == east.AlignNone {
						tbl.alignments[colIdx] = al
					}
				}

			case blockTags[name]:
				if inCell {
					if len(curCell) > 0 && curCell[len(curCell)-1].Text != newline {
						curCell = append(curCell, Span{Text: newline})
					}
					continue
				}
				flush()
				if tt == html.SelfClosingTagToken {
					continue
				}
				e := htmlElem{tag: name, align: strings.ToLower(attrs["align"])}
				if name == "center" {
					e.align = "center"
				}
				if len(name) == 2 && name[0] == 'h' && name[1] >= '1' && name[1] <= '6' {
					e.level = int(name[1] - '0')
				}
				e.style, _ = r.tagStyle(name, attrs)
				r.htmlTags = append(r.htmlTags, e)
				switch name {
				case "li":
					if num, ordered := nextListNumber(); ordered {
						cur = append(cur, Span{Text: fmt.Sprintf("%d. ", num), Style: r.th.Number})
					} else {
						cur = append(cur, Span{Text: "• ", Style: r.th.Bullet})
					}
				case "summary":
					cur = append(cur, Span{Text: "▾ ", Style: r.th.Summary})
				}

			default:
				if s, ok := r.tagStyle(name, attrs); ok && tt == html.StartTagToken {
					r.htmlTags = append(r.htmlTags, htmlElem{tag: name, style: s})
				}
			}

		case html.EndTagToken:
			nb, _ := z.TagName()
			name := strings.ToLower(string(nb))

			if inPre {
				if name == "pre" {
					paras = append(paras, htmlPara{preCode: preBuf.String(), preLang: preLang})
					inPre = false
					preLang = ""
					preBuf.Reset()
				}
				continue
			}

			switch name {
			case "picture":
				r.pictureSrc = ""
				r.popTag(name)
				continue
			case "td", "th":
				flushCell()
				continue
			case "tr":
				flushRow()
				continue
			case "thead":
				inThead = false
				continue
			case "table":
				flushTable()
				continue
			}

			if inCell {
				r.popTag(name)
				continue
			}

			if blockTags[name] {
				flush()
			}
			if !r.popTag(name) && blockTags[name] {
				if name == "details" && r.details > 0 {
					r.details--
				} else if r.center > 0 {
					// Closes a centered block opened in an earlier HTML block.
					r.center--
				}
			}
		}
	}
	if inPre && preBuf.Len() > 0 {
		paras = append(paras, htmlPara{preCode: preBuf.String(), preLang: preLang})
	}
	if tbl != nil {
		flushTable()
	}
	flush()

	// Centered and <details> blocks left open wrap the Markdown that follows.
	for _, e := range r.htmlTags {
		if blockTags[e.tag] && e.align == "center" {
			r.center++
		}
		if e.tag == "details" {
			r.details++
		}
	}

	var out []Line
	for _, p := range paras {
		var lines []Line
		switch {
		case p.table != nil:
			lines = r.renderTableGrid(p.table.rows, p.table.alignments, p.table.headerRows, width)
		case p.preCode != "":
			lines = r.codeBlock(p.preLang, p.preCode, width)
		case p.rule:
			lines = []Line{{{Text: strings.Repeat("─", width), Style: r.th.Rule}}}
		case p.level > 0:
			lines = r.heading(p.spans, p.level, width)
		case p.quote:
			inner := max(width-2, 4)
			bar := Line{{Text: "│ ", Style: r.th.QuoteBar}}
			lines = prefix(wrap(p.spans, inner), bar, bar)
		case p.indent > 0:
			pad := Line{{Text: strings.Repeat(" ", p.indent)}}
			lines = prefix(wrap(p.spans, max(width-p.indent, 4)), pad, pad)
		default:
			lines = wrap(p.spans, width)
		}
		if len(lines) == 0 {
			continue
		}
		if p.table == nil && p.preCode == "" {
			for i := range lines {
				switch p.align {
				case "center":
					lines[i] = center(lines[i], width)
				case "right":
					lines[i] = alignRight(lines[i], width)
				}
			}
		}
		if len(out) > 0 {
			out = append(out, Line{})
		}
		if p.level > 0 {
			text := strings.TrimSpace(Line(p.spans).PlainText())
			if text != "" {
				r.pendingHeadings = append(r.pendingHeadings, Heading{Level: p.level, Text: text, Line: len(out)})
			}
		}
		out = append(out, lines...)
	}
	return out
}

func isBlank(spans []Span) bool {
	for _, s := range spans {
		if strings.TrimSpace(s.Text) != "" {
			return false
		}
	}
	return true
}
