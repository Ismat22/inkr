package render

import (
	"fmt"
	"math"
	"strconv"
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
		if c.BgTint != "" {
			st.Bg = tintDiagramBg(base.Bg, c.BgTint)
		}
		if c.FgTint != "" {
			st.Fg = tintDiagramFg(base.Bg, c.FgTint)
		}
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

// tintDiagramBg adapts an arbitrary Mermaid `rect` hex color (often a light-mode
// pastel such as rgb(238, 250, 240)) into a subtle background tint that preserves
// the hue while keeping foreground text readable on both dark and light themes.
func tintDiagramBg(baseBg, tintHex string) string {
	tr, tg, tb, ok := parseHexRGB(tintHex)
	if !ok {
		return baseBg
	}
	br, bg, bb, baseOK := parseHexRGB(baseBg)
	dark := true
	baseL := 0.12
	if baseOK {
		_, _, baseL = rgbToHSL(br, bg, bb)
		dark = baseL < 0.5
	}

	h, s, _ := rgbToHSL(tr, tg, tb)
	if dark {
		if s > 0.35 {
			s = 0.35
		}
		l := math.Max(baseL+0.05, 0.16)
		if l > 0.20 {
			l = 0.20
		}
		r, g, b := hslToRGB(h, s, l)
		return fmt.Sprintf("#%02x%02x%02x", r, g, b)
	}

	if s > 0.50 {
		s = 0.50
	}
	r, g, b := hslToRGB(h, s, 0.88)
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

// tintDiagramFg derives a readable border/frame foreground color from a Mermaid
// `rect` hex color for the active dark or light diagram background.
func tintDiagramFg(baseBg, tintHex string) string {
	tr, tg, tb, ok := parseHexRGB(tintHex)
	if !ok {
		return ""
	}
	dark := true
	if br, bg, bb, baseOK := parseHexRGB(baseBg); baseOK {
		_, _, baseL := rgbToHSL(br, bg, bb)
		dark = baseL < 0.5
	}

	h, s, _ := rgbToHSL(tr, tg, tb)
	if dark {
		if s > 0.45 {
			s = 0.45
		}
		r, g, b := hslToRGB(h, s, 0.55)
		return fmt.Sprintf("#%02x%02x%02x", r, g, b)
	}

	if s > 0.50 {
		s = 0.50
	}
	r, g, b := hslToRGB(h, s, 0.42)
	return fmt.Sprintf("#%02x%02x%02x", r, g, b)
}

func parseHexRGB(hex string) (uint8, uint8, uint8, bool) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return uint8(v >> 16), uint8((v >> 8) & 0xff), uint8(v & 0xff), true
}

func rgbToHSL(r, g, b uint8) (h, s, l float64) {
	rf := float64(r) / 255
	gf := float64(g) / 255
	bf := float64(b) / 255
	maxV := math.Max(rf, math.Max(gf, bf))
	minV := math.Min(rf, math.Min(gf, bf))
	l = (maxV + minV) / 2
	d := maxV - minV
	if d == 0 {
		return 0, 0, l
	}
	if l > 0.5 {
		s = d / (2 - maxV - minV)
	} else {
		s = d / (maxV + minV)
	}
	switch maxV {
	case rf:
		h = (gf - bf) / d
		if gf < bf {
			h += 6
		}
	case gf:
		h = (bf-rf)/d + 2
	default:
		h = (rf-gf)/d + 4
	}
	h /= 6
	return h, s, l
}

func hslToRGB(h, s, l float64) (uint8, uint8, uint8) {
	if s == 0 {
		v := uint8(math.Round(l * 255))
		return v, v, v
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	hue := func(t float64) float64 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		switch {
		case t < 1.0/6.0:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3.0:
			return p + (q-p)*(2.0/3.0-t)*6
		default:
			return p
		}
	}
	r := uint8(math.Round(hue(h+1.0/3.0) * 255))
	g := uint8(math.Round(hue(h) * 255))
	b := uint8(math.Round(hue(h-1.0/3.0) * 255))
	return r, g, b
}
