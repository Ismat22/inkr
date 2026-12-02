// Package mermaid parses Mermaid diagram definitions and renders them to a
// styled 2D Unicode character canvas suitable for terminal display.
package mermaid

import (
	"strings"

	"github.com/rivo/uniseg"
)

// Kind classifies the semantic role of a canvas cell so the terminal renderer
// can style it according to the active theme.
type Kind uint8

const (
	KindEmpty Kind = iota
	KindBox        // node / participant / entity border
	KindDecision   // diamond / decision node border
	KindText       // primary text inside nodes or labels
	KindHeader     // bold header text (class/entity name, participant, title)
	KindMuted      // secondary text (attributes, notes, markers)
	KindEdge       // connecting line
	KindArrow      // arrowhead or cardinality symbol
	KindLabel      // edge label or message text
	KindSubgraph   // subgraph / control-block frame and title
	KindNote       // note box border and text
	KindAccent0    // series / branch / highlight color 0
	KindAccent1    // series / branch / highlight color 1
	KindAccent2    // series / branch / highlight color 2
	KindAccent3    // series / branch / highlight color 3
	KindAccent4    // series / branch / highlight color 4
	KindAccent5    // series / branch / highlight color 5
)

// AccentKind returns one of the 6 rotating accent kinds.
func AccentKind(i int) Kind {
	if i < 0 {
		i = -i
	}
	return KindAccent0 + Kind(i%6)
}

// Cell is a single display column on the canvas.
// For wide graphemes (display width > 1), the leading cell stores the full
// grapheme in Text and trailing continuation cells have Continuation = true.
type Cell struct {
	Text         string
	Kind         Kind
	BgTint       string // optional "#rrggbb" source color for region tinting (e.g. sequence rect)
	FgTint       string // optional "#rrggbb" source color for border/label tinting
	Continuation bool
	mask         uint8 // bitmask of box-drawing directions for automatic junction merging
	lineStyle    uint8 // lineSolid, lineDotted, lineThick
}

const (
	dirN uint8 = 1 << iota
	dirS
	dirE
	dirW
)

const (
	lineNone uint8 = iota
	lineSolid
	lineDotted
	lineThick
)

// Canvas is a 2D grid of terminal cells.
type Canvas struct {
	Width  int
	Height int
	Cells  [][]Cell
}

// NewCanvas allocates a blank w x h canvas.
func NewCanvas(w, h int) *Canvas {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	cells := make([][]Cell, h)
	for y := range cells {
		cells[y] = make([]Cell, w)
	}
	return &Canvas{Width: w, Height: h, Cells: cells}
}

// Ensure grows the canvas if needed so (w-1, h-1) is in bounds.
func (c *Canvas) Ensure(w, h int) {
	if w > c.Width {
		for y := range c.Cells {
			row := make([]Cell, w)
			copy(row, c.Cells[y])
			c.Cells[y] = row
		}
		c.Width = w
	}
	if h > c.Height {
		for y := c.Height; y < h; y++ {
			c.Cells = append(c.Cells, make([]Cell, c.Width))
		}
		c.Height = h
	}
}

// InBounds reports whether (x, y) lies inside the canvas.
func (c *Canvas) InBounds(x, y int) bool {
	return x >= 0 && y >= 0 && x < c.Width && y < c.Height
}

// Set writes a single-width rune at (x, y).
func (c *Canvas) Set(x, y int, r rune, k Kind) {
	if x < 0 || y < 0 {
		return
	}
	c.Ensure(x+1, y+1)
	c.clearAt(x, y)
	c.Cells[y][x] = Cell{Text: string(r), Kind: k}
}

// clearAt cleans up any wide grapheme overlapping (x, y).
func (c *Canvas) clearAt(x, y int) {
	if !c.InBounds(x, y) {
		return
	}
	// If overwriting a continuation cell, clear its leading cell too.
	if c.Cells[y][x].Continuation {
		for lx := x - 1; lx >= 0; lx-- {
			if !c.Cells[y][lx].Continuation {
				c.Cells[y][lx] = Cell{}
				break
			}
			c.Cells[y][lx] = Cell{}
		}
	}
	// If overwriting a leading cell of a wide grapheme, clear its continuations.
	for rx := x + 1; rx < c.Width && c.Cells[y][rx].Continuation; rx++ {
		c.Cells[y][rx] = Cell{}
	}
	c.Cells[y][x] = Cell{}
}

// WriteText writes s starting at (x, y) respecting Unicode grapheme widths.
func (c *Canvas) WriteText(x, y int, s string, k Kind) {
	if y < 0 || s == "" {
		return
	}
	col := x
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		w := g.Width()
		if w == 0 {
			continue
		}
		if col >= 0 {
			c.Ensure(col+w, y+1)
			for dx := 0; dx < w; dx++ {
				c.clearAt(col+dx, y)
			}
			c.Cells[y][col] = Cell{Text: g.Str(), Kind: k}
			for dx := 1; dx < w; dx++ {
				c.Cells[y][col+dx] = Cell{Kind: k, Continuation: true}
			}
		}
		col += w
	}
}

// WriteCentered writes s horizontally centered in [x, x+w).
func (c *Canvas) WriteCentered(x, y, w int, s string, k Kind) {
	sw := displayWidth(s)
	if sw > w {
		s = truncateText(s, w)
		sw = displayWidth(s)
	}
	pad := (w - sw) / 2
	c.WriteText(x+pad, y, s, k)
}

// DrawEdgeCell merges a directional line segment mask into cell (x, y).
// Existing non-edge content (like node boxes or text) is not overwritten unless
// force is true.
func (c *Canvas) DrawEdgeCell(x, y int, mask uint8, lstyle uint8, k Kind, force bool) {
	if x < 0 || y < 0 {
		return
	}
	c.Ensure(x+1, y+1)
	cur := c.Cells[y][x]
	if cur.Text != "" && cur.mask == 0 && !force {
		return
	}
	newMask := cur.mask | mask
	effStyle := lstyle
	if cur.lineStyle == lineSolid && lstyle == lineDotted {
		effStyle = lineSolid
	}
	if cur.lineStyle == lineThick || lstyle == lineThick {
		effStyle = lineThick
	}
	r := boxRuneForMask(newMask, effStyle)
	c.Cells[y][x] = Cell{
		Text:      string(r),
		Kind:      k,
		mask:      newMask,
		lineStyle: effStyle,
	}
}

// DrawHLine draws a horizontal edge segment from x1 to x2 at row y.
func (c *Canvas) DrawHLine(x1, x2, y int, lstyle uint8, k Kind) {
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	for x := x1; x <= x2; x++ {
		var m uint8
		if x > x1 {
			m |= dirW
		}
		if x < x2 {
			m |= dirE
		}
		if x1 == x2 {
			m = dirE | dirW
		}
		c.DrawEdgeCell(x, y, m, lstyle, k, false)
	}
}

// DrawVLine draws a vertical edge segment from y1 to y2 at column x.
func (c *Canvas) DrawVLine(x, y1, y2 int, lstyle uint8, k Kind) {
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	for y := y1; y <= y2; y++ {
		var m uint8
		if y > y1 {
			m |= dirN
		}
		if y < y2 {
			m |= dirS
		}
		if y1 == y2 {
			m = dirN | dirS
		}
		c.DrawEdgeCell(x, y, m, lstyle, k, false)
	}
}

// DrawPolyline draws a sequence of axis-aligned points, automatically joining corners.
func (c *Canvas) DrawPolyline(pts [][2]int, lstyle uint8, k Kind) {
	if len(pts) < 2 {
		return
	}
	for i := 0; i < len(pts)-1; i++ {
		x1, y1 := pts[i][0], pts[i][1]
		x2, y2 := pts[i+1][0], pts[i+1][1]
		if x1 == x2 && y1 == y2 {
			continue
		}
		if y1 == y2 {
			c.DrawHLine(x1, x2, y1, lstyle, k)
		} else if x1 == x2 {
			c.DrawVLine(x1, y1, y2, lstyle, k)
		} else {
			// L-bend fallback if diagonal
			c.DrawHLine(x1, x2, y1, lstyle, k)
			c.DrawVLine(x2, y1, y2, lstyle, k)
		}
	}
}

// boxRuneForMask maps a directional connection bitmask + line style to a Unicode box rune.
func boxRuneForMask(m uint8, lstyle uint8) rune {
	if lstyle == lineThick {
		switch m {
		case dirE | dirW, dirE, dirW:
			return '━'
		case dirN | dirS, dirN, dirS:
			return '┃'
		case dirS | dirE:
			return '┏'
		case dirS | dirW:
			return '┓'
		case dirN | dirE:
			return '┗'
		case dirN | dirW:
			return '┛'
		case dirN | dirS | dirE:
			return '┣'
		case dirN | dirS | dirW:
			return '┫'
		case dirE | dirW | dirS:
			return '┳'
		case dirE | dirW | dirN:
			return '┻'
		case dirN | dirS | dirE | dirW:
			return '╋'
		}
	}
	if lstyle == lineDotted {
		switch m {
		case dirE | dirW, dirE, dirW:
			return '┄'
		case dirN | dirS, dirN, dirS:
			return '┆'
		}
	}
	switch m {
	case dirE | dirW, dirE, dirW:
		return '─'
	case dirN | dirS, dirN, dirS:
		return '│'
	case dirS | dirE:
		return '┌'
	case dirS | dirW:
		return '┐'
	case dirN | dirE:
		return '└'
	case dirN | dirW:
		return '┘'
	case dirN | dirS | dirE:
		return '├'
	case dirN | dirS | dirW:
		return '┤'
	case dirE | dirW | dirS:
		return '┬'
	case dirE | dirW | dirN:
		return '┴'
	case dirN | dirS | dirE | dirW:
		return '┼'
	default:
		return '─'
	}
}

// DrawBox draws a rectangular frame with the given border runes and fills the
// interior with blank cells so background lines don't bleed through.
type boxChars struct {
	tl, t, tr rune
	l, r      rune
	bl, b, br rune
}

var (
	boxRect    = boxChars{'┌', '─', '┐', '│', '│', '└', '─', '┘'}
	boxRounded = boxChars{'╭', '─', '╮', '│', '│', '╰', '─', '╯'}
	boxDouble  = boxChars{'╔', '═', '╗', '║', '║', '╚', '═', '╝'}
	boxDashed  = boxChars{'┌', '┄', '┐', '┆', '┆', '└', '┄', '┘'}
	boxHeavy   = boxChars{'┏', '━', '┓', '┃', '┃', '┗', '━', '┛'}
)

// DrawBox draws a box at (x, y) with total size w x h (w >= 2, h >= 2).
func (c *Canvas) DrawBox(x, y, w, h int, bc boxChars, k Kind, clearInterior bool) {
	if w < 2 || h < 2 {
		return
	}
	c.Ensure(x+w, y+h)
	c.Set(x, y, bc.tl, k)
	c.Set(x+w-1, y, bc.tr, k)
	c.Set(x, y+h-1, bc.bl, k)
	c.Set(x+w-1, y+h-1, bc.br, k)
	for dx := 1; dx < w-1; dx++ {
		c.Set(x+dx, y, bc.t, k)
		c.Set(x+dx, y+h-1, bc.b, k)
	}
	for dy := 1; dy < h-1; dy++ {
		c.Set(x, y+dy, bc.l, k)
		c.Set(x+w-1, y+dy, bc.r, k)
		if clearInterior {
			for dx := 1; dx < w-1; dx++ {
				c.Cells[y+dy][x+dx] = Cell{}
			}
		}
	}
}

// TintRect applies a background tint color across [x, x+w) x [y, y+h) without
// disturbing existing cell text or semantic kinds.
func (c *Canvas) TintRect(x, y, w, h int, hex string) {
	if w <= 0 || h <= 0 || hex == "" {
		return
	}
	c.Ensure(x+w, y+h)
	for dy := 0; dy < h; dy++ {
		ry := y + dy
		if ry < 0 {
			continue
		}
		for dx := 0; dx < w; dx++ {
			rx := x + dx
			if rx < 0 {
				continue
			}
			c.Cells[ry][rx].BgTint = hex
		}
	}
}

// TintBoxBorder applies a foreground tint color to the perimeter of [x, x+w) x [y, y+h).
func (c *Canvas) TintBoxBorder(x, y, w, h int, hex string) {
	if w < 2 || h < 2 || hex == "" {
		return
	}
	c.Ensure(x+w, y+h)
	for dx := 0; dx < w; dx++ {
		if x+dx >= 0 {
			if y >= 0 {
				c.Cells[y][x+dx].FgTint = hex
			}
			if y+h-1 >= 0 {
				c.Cells[y+h-1][x+dx].FgTint = hex
			}
		}
	}
	for dy := 1; dy < h-1; dy++ {
		ry := y + dy
		if ry < 0 {
			continue
		}
		if x >= 0 {
			c.Cells[ry][x].FgTint = hex
		}
		if x+w-1 >= 0 {
			c.Cells[ry][x+w-1].FgTint = hex
		}
	}
}

// Trim removes empty outer margins (blank rows and blank left/right columns).
func (c *Canvas) Trim() *Canvas {
	if c.Height == 0 || c.Width == 0 {
		return NewCanvas(0, 0)
	}
	minY, maxY := c.Height, -1
	minX, maxX := c.Width, -1
	for y := 0; y < c.Height; y++ {
		for x := 0; x < c.Width; x++ {
			cell := c.Cells[y][x]
			if cell.Continuation || (cell.Text != "" && cell.Text != " ") || cell.BgTint != "" {
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
			}
		}
	}
	if maxY < minY || maxX < minX {
		return NewCanvas(0, 0)
	}
	nw := maxX - minX + 1
	nh := maxY - minY + 1
	out := NewCanvas(nw, nh)
	for y := 0; y < nh; y++ {
		copy(out.Cells[y], c.Cells[minY+y][minX:maxX+1])
	}
	return out
}

// PlainLines returns the canvas as plain text lines with trailing spaces trimmed.
func (c *Canvas) PlainLines() []string {
	lines := make([]string, c.Height)
	for y := 0; y < c.Height; y++ {
		var b strings.Builder
		for x := 0; x < c.Width; x++ {
			cell := c.Cells[y][x]
			if cell.Continuation {
				continue
			}
			if cell.Text == "" {
				b.WriteByte(' ')
			} else {
				b.WriteString(cell.Text)
			}
		}
		lines[y] = strings.TrimRight(b.String(), " ")
	}
	return lines
}

// String renders the canvas as plain text.
func (c *Canvas) String() string {
	return strings.Join(c.PlainLines(), "\n")
}

// displayWidth returns the terminal cell width of s.
func displayWidth(s string) int {
	return uniseg.StringWidth(s)
}

// truncateText truncates s to fit in maxW terminal cells, appending "…" if cut.
func truncateText(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if displayWidth(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	var b strings.Builder
	w := 0
	g := uniseg.NewGraphemes(s)
	for g.Next() {
		gw := g.Width()
		if w+gw > maxW-1 {
			break
		}
		b.WriteString(g.Str())
		w += gw
	}
	b.WriteRune('…')
	return b.String()
}

// wrapLabel wraps a label string (honoring explicit \n or <br>) into lines
// each at most maxW cells wide.
func wrapLabel(s string, maxW int) []string {
	if maxW < 1 {
		maxW = 1
	}
	s = replaceHTMLBreaks(s)
	rawLines := strings.Split(s, "\n")
	var out []string
	for _, rl := range rawLines {
		rl = strings.TrimSpace(rl)
		if rl == "" {
			continue
		}
		if displayWidth(rl) <= maxW {
			out = append(out, rl)
			continue
		}
		words := strings.Fields(rl)
		var cur strings.Builder
		curW := 0
		for _, word := range words {
			ww := displayWidth(word)
			if curW > 0 && curW+1+ww > maxW {
				out = append(out, cur.String())
				cur.Reset()
				curW = 0
			}
			if curW > 0 {
				cur.WriteByte(' ')
				curW++
			}
			if ww <= maxW-curW {
				cur.WriteString(word)
				curW += ww
			} else {
				// Hard-split an over-long word.
				g := uniseg.NewGraphemes(word)
				for g.Next() {
					gw := g.Width()
					if curW > 0 && curW+gw > maxW {
						out = append(out, cur.String())
						cur.Reset()
						curW = 0
					}
					cur.WriteString(g.Str())
					curW += gw
				}
			}
		}
		if curW > 0 {
			out = append(out, cur.String())
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func replaceHTMLBreaks(s string) string {
	r := strings.NewReplacer(
		"<br/>", "\n",
		"<br />", "\n",
		"<br>", "\n",
		"<BR/>", "\n",
		"<BR />", "\n",
		"<BR>", "\n",
		`\n`, "\n",
	)
	return r.Replace(s)
}
