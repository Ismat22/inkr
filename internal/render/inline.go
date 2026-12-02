package render

import (
	"fmt"
	"path"
	"strings"

	emojiast "github.com/yuin/goldmark-emoji/ast"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"

	"github.com/Ismat22/inkr/internal/style"
)

const nbsp = " "

// inlines renders the inline children of a block into spans.
func (r *renderer) inlines(parent ast.Node, base style.Style) []Span {
	r.htmlTags = nil // inline HTML styles never leak across blocks
	var out []Span
	for c := parent.FirstChild(); c != nil; c = c.NextSibling() {
		r.inline(c, base, &out)
	}
	// Drop trailing hard breaks.
	for len(out) > 0 && out[len(out)-1].Text == newline {
		out = out[:len(out)-1]
	}
	return out
}

func (r *renderer) inline(n ast.Node, st style.Style, out *[]Span) {
	add := func(text string, s style.Style) {
		if text != "" {
			text = r.applyScriptTransform(text)
			*out = append(*out, Span{Text: text, Style: r.withHTML(s)})
		}
	}
	children := func(s style.Style) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			r.inline(c, s, out)
		}
	}

	switch n := n.(type) {
	case *ast.Text:
		raw := string(n.Segment.Value(r.src))
		for _, part := range splitInlineMath(raw) {
			if part.isMath {
				add(part.text, st.Merge(r.th.Math))
			} else {
				add(part.text, st)
			}
		}
		switch {
		case n.HardLineBreak():
			*out = append(*out, Span{Text: newline})
		case n.SoftLineBreak():
			add(" ", st)
		}

	case *ast.String:
		add(string(n.Value), st)

	case *ast.CodeSpan:
		add(r.plainText(n), st.Merge(r.th.Code))

	case *ast.Emphasis:
		if n.Level >= 2 {
			children(st.Merge(r.th.Strong))
		} else {
			children(st.Merge(r.th.Emph))
		}

	case *east.Strikethrough:
		children(st.Merge(r.th.Strike))

	case *ast.Link:
		dest := string(n.Destination)
		ls := st.Merge(r.th.Link)
		ls.Link = dest
		children(ls)
		label := r.plainText(n)
		if r.opt.ShowURLs && dest != "" && !strings.HasPrefix(dest, "#") &&
			label != dest && !r.onlyImages(n) {
			add(" ("+dest+")", st.Merge(r.th.LinkURL))
		}

	case *ast.AutoLink:
		url := string(n.URL(r.src))
		ls := st.Merge(r.th.Link)
		ls.Link = url
		add(string(n.Label(r.src)), ls)

	case *ast.Image:
		r.image(r.plainText(n), string(n.Destination), st, out)

	case *ast.RawHTML:
		var raw strings.Builder
		for i := 0; i < n.Segments.Len(); i++ {
			seg := n.Segments.At(i)
			raw.Write(seg.Value(r.src))
		}
		r.inlineHTML(raw.String(), st, out)

	case *east.TaskCheckBox, *east.FootnoteBacklink:
		// Rendered by the list / footnote code.

	case *east.FootnoteLink:
		add(fmt.Sprintf("[%d]", n.Index), st.Merge(r.th.Footnote))

	case *emojiast.Emoji:
		if n.Value != nil && len(n.Value.Unicode) > 0 {
			add(string(n.Value.Unicode), st)
		} else {
			add(":"+string(n.ShortName)+":", st)
		}

	default:
		children(st)
	}
}

// image renders an image as a small labelled chip, or as a two-tone colored
// badge for shields.io / badgen.net URLs. Inside a link it inherits the link target.
func (r *renderer) image(alt, src string, st style.Style, out *[]Span) {
	if r.shouldSkipThemeImage(src) {
		return
	}
	if r.renderBadge(alt, src, st, out) {
		return
	}
	if alt == "" {
		alt = path.Base(src)
	}
	s := st.Merge(r.th.Image)
	s.Underline = false
	label := nbsp + alt + nbsp
	if st.Link == "" {
		s.Link = src
		label = nbsp + "🖼" + nbsp + alt + nbsp
	}
	*out = append(*out, Span{Text: label, Style: r.withHTML(s)})
}

func (r *renderer) onlyImages(n ast.Node) bool {
	found := false
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Image:
			found = true
		case *ast.Text:
			if strings.TrimSpace(string(c.Segment.Value(r.src))) != "" {
				return false
			}
		default:
			return false
		}
	}
	return found
}

// plainText collects the visible text of a node's descendants.
func (r *renderer) plainText(n ast.Node) string {
	var b strings.Builder
	var walk func(ast.Node)
	walk = func(n ast.Node) {
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			switch c := c.(type) {
			case *ast.Text:
				b.Write(c.Segment.Value(r.src))
				if c.SoftLineBreak() || c.HardLineBreak() {
					b.WriteByte(' ')
				}
			case *ast.String:
				b.Write(c.Value)
			case *emojiast.Emoji:
				if c.Value != nil {
					b.WriteString(string(c.Value.Unicode))
				}
			default:
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}
