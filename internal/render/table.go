package render

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"

	"github.com/Ismat22/inkr/internal/style"
)

// table renders a GFM table with box-drawing borders, shrinking and
// wrapping columns to fit the available width.
func (r *renderer) table(t *east.Table, width int, base style.Style) []Line {
	var rows [][][]Span
	header := 0
	for row := t.FirstChild(); row != nil; row = row.NextSibling() {
		st := base
		if _, ok := row.(*east.TableHeader); ok {
			st = base.Merge(r.th.TableHdr)
			header++
		}
		var cells [][]Span
		for c := row.FirstChild(); c != nil; c = c.NextSibling() {
			cells = append(cells, r.inlines(c, st))
		}
		rows = append(rows, cells)
	}
	return r.renderTableGrid(rows, t.Alignments, header, width)
}

// renderTableGrid lays out and draws a box-drawing table from pre-rendered cell spans.
func (r *renderer) renderTableGrid(rows [][][]Span, alignments []east.Alignment, header, width int) []Line {
	ncol := len(alignments)
	for _, row := range rows {
		ncol = max(ncol, len(row))
	}
	if ncol == 0 {
		return nil
	}

	natural := make([]int, ncol)
	for _, row := range rows {
		for i, cell := range row {
			for _, l := range wrap(cell, 1<<30) {
				natural[i] = max(natural[i], l.Width())
			}
		}
	}
	for i := range natural {
		natural[i] = max(natural[i], 1)
	}

	avail := width - (3*ncol + 1) // "│ " ... " " per column + closing "│"
	widths := allocate(natural, max(avail, ncol))

	border := r.th.Table
	rule := func(l, m, rr string) Line {
		var b strings.Builder
		b.WriteString(l)
		for i, w := range widths {
			b.WriteString(strings.Repeat("─", w+2))
			if i < ncol-1 {
				b.WriteString(m)
			}
		}
		b.WriteString(rr)
		return Line{{Text: b.String(), Style: border}}
	}

	out := []Line{rule("┌", "┬", "┐")}
	for ri, row := range rows {
		wrapped := make([][]Line, ncol)
		height := 1
		for i := 0; i < ncol; i++ {
			var cell []Span
			if i < len(row) {
				cell = row[i]
			}
			wrapped[i] = wrap(cell, widths[i])
			height = max(height, len(wrapped[i]))
		}
		for h := 0; h < height; h++ {
			line := Line{{Text: "│ ", Style: border}}
			for i := 0; i < ncol; i++ {
				var cl Line
				if h < len(wrapped[i]) {
					cl = wrapped[i][h]
				}
				align := east.AlignNone
				if i < len(alignments) {
					align = alignments[i]
				}
				switch align {
				case east.AlignCenter:
					cl = center(cl, widths[i])
				case east.AlignRight:
					cl = alignRight(cl, widths[i])
				}
				line = append(line, pad(cl, widths[i], style.Style{})...)
				sep := " │ "
				if i == ncol-1 {
					sep = " │"
				}
				line = append(line, Span{Text: sep, Style: border})
			}
			out = append(out, line)
		}
		if ri == header-1 && ri < len(rows)-1 {
			out = append(out, rule("├", "┼", "┤"))
		}
	}
	out = append(out, rule("└", "┴", "┘"))
	return out
}

// allocate distributes avail cells across columns: columns that fit in a
// fair share keep their natural width, the rest split what remains.
func allocate(natural []int, avail int) []int {
	total := 0
	for _, n := range natural {
		total += n
	}
	widths := append([]int(nil), natural...)
	if total <= avail {
		return widths
	}
	fixed := make([]bool, len(natural))
	remaining, open := avail, len(natural)
	for changed := true; changed && open > 0; {
		changed = false
		share := remaining / open
		for i, n := range natural {
			if !fixed[i] && n <= share {
				fixed[i] = true
				remaining -= n
				open--
				changed = true
			}
		}
	}
	if open == 0 {
		return widths
	}
	share, extra := remaining/open, remaining%open
	for i := range natural {
		if fixed[i] {
			continue
		}
		widths[i] = max(share, 1)
		if extra > 0 {
			widths[i]++
			extra--
		}
	}
	return widths
}

var _ ast.Node = (*east.Table)(nil)
