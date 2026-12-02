package render

import (
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
	"golang.org/x/net/html"

	"github.com/Ismat22/inkr/internal/style"
)

// htmlElem is an open HTML element that affects styling or layout.
type htmlElem struct {
	tag   string
	style style.Style
	align string
	level int // heading level for <h1>..<h6>
}

var blockTags = map[string]bool{
	"p": true, "div": true, "center": true, "section": true, "header": true,
	"footer": true, "article": true, "main": true, "nav": true, "aside": true,
	"h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true,
	"table": true, "thead": true, "tbody": true, "tr": true,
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

func (r *renderer) tagStyle(tag string, attrs map[string]string) (style.Style, bool) {
	switch tag {
	case "b", "strong":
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
				*out = append(*out, Span{Text: t, Style: r.withHTML(st)})
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, attrs := readTag(z)
			switch name {
			case "br":
				*out = append(*out, Span{Text: newline})
			case "img":
				r.image(attrs["alt"], attrs["src"], r.withHTML(st), out)
			default:
				if s, ok := r.tagStyle(name, attrs); ok && tt == html.StartTagToken {
					r.htmlTags = append(r.htmlTags, htmlElem{tag: name, style: s})
				}
			}
		case html.EndTagToken:
			name, _ := z.TagName()
			r.popTag(strings.ToLower(string(name)))
		}
	}
}

type htmlPara struct {
	spans []Span
	align string
	level int
	rule  bool
}

// htmlBlock renders a block of raw HTML: text, images, links and headings
// are kept, alignment is honoured, everything else is dropped.
func (r *renderer) htmlBlock(n *ast.HTMLBlock, width int, base style.Style) []Line {
	raw := r.rawLines(n)
	if n.HasClosure() {
		raw += string(n.ClosureLine.Value(r.src))
	}
	r.htmlTags = nil
	defer func() { r.htmlTags = nil }()

	var paras []htmlPara
	var cur []Span
	context := func() (align string, level int) {
		for i := len(r.htmlTags) - 1; i >= 0; i-- {
			e := r.htmlTags[i]
			if align == "" {
				align = e.align
			}
			if level == 0 {
				level = e.level
			}
		}
		if align == "" && r.center > 0 {
			align = "center"
		}
		return
	}
	flush := func() {
		if !isBlank(cur) {
			align, level := context()
			paras = append(paras, htmlPara{spans: trimLeft(cur, 0), align: align, level: level})
		}
		cur = nil
	}

	z := html.NewTokenizer(strings.NewReader(raw))
loop:
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			break loop
		case html.TextToken:
			if t := wsRe.ReplaceAllString(string(z.Text()), " "); t != "" {
				cur = append(cur, Span{Text: t, Style: r.withHTML(base)})
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, attrs := readTag(z)
			switch {
			case name == "br":
				cur = append(cur, Span{Text: newline})
			case name == "img":
				r.image(attrs["alt"], attrs["src"], r.withHTML(base), &cur)
			case name == "hr":
				flush()
				paras = append(paras, htmlPara{rule: true})
			case name == "td" || name == "th":
				if len(cur) > 0 {
					cur = append(cur, Span{Text: "   "})
				}
			case blockTags[name]:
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
					cur = append(cur, Span{Text: "• ", Style: r.th.Bullet})
				case "summary":
					cur = append(cur, Span{Text: "▸ ", Style: r.th.Summary})
				}
			default:
				if s, ok := r.tagStyle(name, attrs); ok && tt == html.StartTagToken {
					r.htmlTags = append(r.htmlTags, htmlElem{tag: name, style: s})
				}
			}
		case html.EndTagToken:
			nb, _ := z.TagName()
			name := strings.ToLower(string(nb))
			if blockTags[name] {
				flush()
			}
			if !r.popTag(name) && blockTags[name] && r.center > 0 {
				// Closes a centered block opened in an earlier HTML block.
				r.center--
			}
		}
	}
	flush()

	// Centered blocks left open wrap the Markdown that follows.
	for _, e := range r.htmlTags {
		if blockTags[e.tag] && e.align == "center" {
			r.center++
		}
	}

	var out []Line
	for _, p := range paras {
		var lines []Line
		switch {
		case p.rule:
			lines = []Line{{{Text: strings.Repeat("─", width), Style: r.th.Rule}}}
		case p.level > 0:
			lines = r.heading(p.spans, p.level, width)
		default:
			lines = wrap(p.spans, width)
		}
		for i := range lines {
			switch p.align {
			case "center":
				lines[i] = center(lines[i], width)
			case "right":
				lines[i] = alignRight(lines[i], width)
			}
		}
		if len(out) > 0 {
			out = append(out, Line{})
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
