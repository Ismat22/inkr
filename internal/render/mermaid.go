package render

import (
	"strings"

	"github.com/Ismat22/inkr/internal/mermaid"
	"github.com/Ismat22/inkr/internal/style"
)

// mermaidBlock renders a ```mermaid fenced block as a styled Unicode diagram
// inside a shaded panel. Returns nil if the diagram is unsupported or cannot
// be parsed, allowing the caller to fall back to a normal code block.
func (r *renderer) mermaidBlock(code string, width int) []Line {
	padX := 2
	if width < 20 {
		padX = 0
	}
	inner := width - 2*padX
	if inner < 12 {
		return nil
	}

	canvas, err := mermaid.Render(code, inner)
	if err != nil || canvas == nil || canvas.Height == 0 || canvas.Width == 0 {
		return nil
	}
	// If the terminal is extremely narrow and the diagram cannot fit at all,
	// fall back to showing the readable source code.
	if canvas.Width > inner && inner < 18 {
		return nil
	}

	bg := r.th.Diagram.Bg
	if bg == "" {
		bg = r.th.CodeBg
	}
	base := style.Style{Bg: bg}
	padSpan := Span{Text: strings.Repeat(" ", padX), Style: base}

	// Top row with subtle right-aligned "mermaid" label, matching codeBlock.
	label := r.th.CodeLabel
	label.Bg = bg
	top := alignRight(Line{{Text: "mermaid  ", Style: label}}, width)
	if len(top) > 1 {
		top[0].Style = base
	}
	out := []Line{pad(top, width, base)}

	// Center narrow diagrams slightly? Left-aligned with padX reads cleanest
	// for flowcharts/git graphs, matching tables and code blocks.
	for y := 0; y < canvas.Height; y++ {
		row := Line{}
		if padX > 0 {
			row = append(row, padSpan)
		}
		row = append(row, r.canvasRowToSpans(canvas.Cells[y], inner, base)...)
		out = append(out, pad(row, width, base))
	}

	out = append(out, pad(Line{}, width, base))
	return out
}

// canvasRowToSpans converts a canvas row into styled spans, clipping cleanly
// at maxW terminal cells so no line ever exceeds the render width.
func (r *renderer) canvasRowToSpans(cells []mermaid.Cell, maxW int, base style.Style) Line {
	clipped := len(cells) > maxW
	limit := len(cells)
	if clipped {
		limit = max(maxW-1, 0)
	}

	var out Line
	col := 0
	for x := 0; x < len(cells) && col < limit; x++ {
		c := cells[x]
		if c.Continuation {
			continue
		}
		txt := c.Text
		if txt == "" {
			txt = " "
		}
		w := strWidth(txt)
		if w == 0 {
			continue
		}
		if col+w > limit {
			break
		}
		st := r.diagramStyle(c.Kind, base)
		if len(out) > 0 && out[len(out)-1].Style == st {
			out[len(out)-1].Text += txt
		} else {
			out = append(out, Span{Text: txt, Style: st})
		}
		col += w
	}

	if clipped && maxW > 0 {
		out = append(out, Span{Text: "…", Style: base.Merge(r.th.Diagram.Muted)})
	}
	return out
}

func (r *renderer) diagramStyle(k mermaid.Kind, base style.Style) style.Style {
	d := r.th.Diagram
	switch k {
	case mermaid.KindBox:
		return base.Merge(d.Box)
	case mermaid.KindDecision:
		return base.Merge(d.Decision)
	case mermaid.KindText:
		return base.Merge(d.Text)
	case mermaid.KindHeader:
		return base.Merge(d.Header)
	case mermaid.KindMuted:
		return base.Merge(d.Muted)
	case mermaid.KindEdge:
		return base.Merge(d.Edge)
	case mermaid.KindArrow:
		return base.Merge(d.Arrow)
	case mermaid.KindLabel:
		return base.Merge(d.Label)
	case mermaid.KindSubgraph:
		return base.Merge(d.Subgraph)
	case mermaid.KindNote:
		return base.Merge(d.Note)
	case mermaid.KindAccent0, mermaid.KindAccent1, mermaid.KindAccent2,
		mermaid.KindAccent3, mermaid.KindAccent4, mermaid.KindAccent5:
		return base.Merge(d.Accents[k-mermaid.KindAccent0])
	default:
		return base
	}
}
