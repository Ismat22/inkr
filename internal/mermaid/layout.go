package mermaid

import (
	"math"
	"sort"
	"strings"
)

// Direction controls graph layout orientation.
type Direction uint8

const (
	DirTD Direction = iota // top to bottom (also TB)
	DirBT                  // bottom to top
	DirLR                  // left to right
	DirRL                  // right to left
)

// NodeShape selects the box drawing style for a node.
type NodeShape uint8

const (
	ShapeRect NodeShape = iota
	ShapeRounded
	ShapeStadium
	ShapeDiamond
	ShapeHexagon
	ShapeCylinder
	ShapeCircle
	ShapeSubroutine
	ShapeStart    // filled dot ● (state diagram)
	ShapeEnd      // circled dot ◉ (state diagram)
	ShapeSections // multi-compartment box (class / ER diagrams)
)

// ArrowKind specifies the glyph drawn at an edge endpoint.
type ArrowKind uint8

const (
	ArrowNone ArrowKind = iota
	ArrowNormal
	ArrowCircle
	ArrowCross
	ArrowOpen    // hollow triangle (UML inheritance / realization)
	ArrowDiamond // filled diamond (UML composition)
	ArrowHollow  // hollow diamond (UML aggregation)
)

// GraphNode represents a node in a directed graph diagram.
type GraphNode struct {
	ID       string
	Label    string
	Shape    NodeShape
	Sections [][]string // for ShapeSections: [0]=header lines, [1..]=body compartments
	Subgraph string     // optional owning subgraph ID
	HeaderK  Kind       // override kind for header (0 = default)
	BoxK     Kind       // override kind for border (0 = default)
}

// GraphEdge represents a directed or undirected connection between two nodes.
type GraphEdge struct {
	From       string
	To         string
	Label      string
	StartLabel string // optional multiplicity / cardinality near From
	EndLabel   string // optional multiplicity / cardinality near To
	LineStyle  uint8  // lineSolid, lineDotted, lineThick
	StartArrow ArrowKind
	EndArrow   ArrowKind
}

// Subgraph groups a set of nodes inside a titled frame.
type Subgraph struct {
	ID       string
	Title    string
	Parent   string
	ColorIdx int
}

// Graph is the intermediate representation shared by flowchart, state, class,
// and ER diagrams.
type Graph struct {
	Direction Direction
	Title     string
	Nodes     []*GraphNode
	nodeIndex map[string]int
	Edges     []*GraphEdge
	Subgraphs []*Subgraph
	subIndex  map[string]int
}

// NewGraph creates an empty directed graph.
func NewGraph(dir Direction) *Graph {
	return &Graph{
		Direction: dir,
		nodeIndex: map[string]int{},
		subIndex:  map[string]int{},
	}
}

// EnsureNode returns the existing node with id or creates a new one.
func (g *Graph) EnsureNode(id string) *GraphNode {
	if idx, ok := g.nodeIndex[id]; ok {
		return g.Nodes[idx]
	}
	n := &GraphNode{ID: id, Label: id, Shape: ShapeRect}
	g.nodeIndex[id] = len(g.Nodes)
	g.Nodes = append(g.Nodes, n)
	return n
}

// AddSubgraph registers a subgraph if not already present.
func (g *Graph) AddSubgraph(id, title, parent string) *Subgraph {
	if idx, ok := g.subIndex[id]; ok {
		if title != "" {
			g.Subgraphs[idx].Title = title
		}
		return g.Subgraphs[idx]
	}
	sg := &Subgraph{ID: id, Title: title, Parent: parent, ColorIdx: len(g.Subgraphs)}
	g.subIndex[id] = len(g.Subgraphs)
	g.Subgraphs = append(g.Subgraphs, sg)
	return sg
}

// AddEdge appends an edge, ensuring both endpoint nodes exist.
func (g *Graph) AddEdge(e *GraphEdge) {
	g.EnsureNode(e.From)
	g.EnsureNode(e.To)
	if e.LineStyle == lineNone {
		e.LineStyle = lineSolid
	}
	g.Edges = append(g.Edges, e)
}

// RenderGraph lays out and renders g to fit within maxWidth (when > 0).
func RenderGraph(g *Graph, maxWidth int) *Canvas {
	if len(g.Nodes) == 0 {
		return NewCanvas(0, 0)
	}
	dir := g.Direction
	c := renderGraphDir(g, dir, maxWidth)

	// If an LR/RL diagram overflows maxWidth, automatically try TD/BT and pick
	// the vertical layout when it fits better.
	if maxWidth > 0 && c.Width > maxWidth && (dir == DirLR || dir == DirRL) {
		altDir := DirTD
		if dir == DirRL {
			altDir = DirBT
		}
		alt := renderGraphDir(g, altDir, maxWidth)
		if alt.Width < c.Width {
			c = alt
		}
	}
	return c
}

type placedNode struct {
	node    *GraphNode
	layer   int
	order   int
	lines   []string   // wrapped label lines (non-section shapes)
	secWrap [][]string // wrapped lines per section (ShapeSections)
	x, y    int
	w, h    int
}

func renderGraphDir(g *Graph, dir Direction, maxWidth int) *Canvas {
	nCount := len(g.Nodes)
	idxOf := g.nodeIndex

	// 1. Identify back-edges via DFS to make the layering graph acyclic.
	isBack := make([]bool, len(g.Edges))
	adj := make([][]int, nCount)
	for ei, e := range g.Edges {
		u, v := idxOf[e.From], idxOf[e.To]
		if u == v {
			isBack[ei] = true
			continue
		}
		adj[u] = append(adj[u], ei)
	}

	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	color := make([]uint8, nCount)
	var dfs func(u int)
	dfs = func(u int) {
		color[u] = visiting
		for _, ei := range adj[u] {
			v := idxOf[g.Edges[ei].To]
			switch color[v] {
			case visiting:
				isBack[ei] = true
			case unvisited:
				dfs(v)
			}
		}
		color[u] = visited
	}
	for i := 0; i < nCount; i++ {
		if color[i] == unvisited {
			dfs(i)
		}
	}

	// 2. Longest-path topological layering on forward edges.
	layer := make([]int, nCount)
	inDeg := make([]int, nCount)
	fwdOut := make([][]int, nCount)
	fwdIn := make([][]int, nCount)
	for ei, e := range g.Edges {
		if isBack[ei] {
			continue
		}
		u, v := idxOf[e.From], idxOf[e.To]
		fwdOut[u] = append(fwdOut[u], v)
		fwdIn[v] = append(fwdIn[v], u)
		inDeg[v]++
	}

	queue := make([]int, 0, nCount)
	for i := 0; i < nCount; i++ {
		if inDeg[i] == 0 {
			queue = append(queue, i)
		}
	}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		for _, v := range fwdOut[u] {
			if layer[u]+1 > layer[v] {
				layer[v] = layer[u] + 1
			}
			inDeg[v]--
			if inDeg[v] == 0 {
				queue = append(queue, v)
			}
		}
	}

	// Pull source nodes (in-degree 0 with outgoing edges) closer to their first child
	// so diagrams like "A --> C; B --> C" where A has deeper predecessors stay balanced.
	for i := 0; i < nCount; i++ {
		if len(fwdIn[i]) == 0 && len(fwdOut[i]) > 0 {
			minChild := math.MaxInt
			for _, v := range fwdOut[i] {
				if layer[v] < minChild {
					minChild = layer[v]
				}
			}
			if minChild > 1 && minChild < math.MaxInt {
				layer[i] = minChild - 1
			}
		}
	}

	maxLayer := 0
	for _, l := range layer {
		if l > maxLayer {
			maxLayer = l
		}
	}
	// Flip layer indices for BT / RL directions.
	if dir == DirBT || dir == DirRL {
		for i := range layer {
			layer[i] = maxLayer - layer[i]
		}
	}

	layers := make([][]int, maxLayer+1)
	for i := 0; i < nCount; i++ {
		layers[layer[i]] = append(layers[layer[i]], i)
	}

	// 3. Crossing reduction using barycenter heuristic (3 forward/backward sweeps).
	posInLayer := make([]int, nCount)
	updatePos := func() {
		for _, nodes := range layers {
			for o, id := range nodes {
				posInLayer[id] = o
			}
		}
	}
	updatePos()
	for pass := 0; pass < 3; pass++ {
		// Top-down sweep
		for l := 1; l <= maxLayer; l++ {
			sortLayerBarycenter(layers[l], fwdIn, posInLayer, g.Nodes)
			updatePos()
		}
		// Bottom-up sweep
		for l := maxLayer - 1; l >= 0; l-- {
			sortLayerBarycenter(layers[l], fwdOut, posInLayer, g.Nodes)
			updatePos()
		}
	}

	// Group nodes belonging to the same subgraph together within each layer
	// so subgraph bounding boxes stay neat and non-interleaved.
	if len(g.Subgraphs) > 0 {
		for l := range layers {
			groupLayerBySubgraph(layers[l], g.Nodes)
		}
		updatePos()
	}

	// 4. Size every node.
	horizontal := dir == DirLR || dir == DirRL
	maxNodesPerLayer := 1
	for _, nodes := range layers {
		if len(nodes) > maxNodesPerLayer {
			maxNodesPerLayer = len(nodes)
		}
	}

	nodeMaxTextW := 34
	if maxWidth > 0 {
		if !horizontal {
			avail := maxWidth - 6 // margin for back-edge gutter & subgraph frame
			if len(g.Subgraphs) > 0 {
				avail -= 4
			}
			perNode := (avail - (maxNodesPerLayer-1)*2) / maxNodesPerLayer
			perNode -= 4 // box borders + padding
			if perNode < 8 {
				perNode = 8
			}
			if perNode < nodeMaxTextW {
				nodeMaxTextW = perNode
			}
		} else {
			numLayers := maxLayer + 1
			avail := maxWidth - 4 - (numLayers-1)*5
			perNode := avail / numLayers
			perNode -= 4
			if perNode < 10 {
				perNode = 10
			}
			if perNode < nodeMaxTextW {
				nodeMaxTextW = perNode
			}
		}
	}

	placed := make([]*placedNode, nCount)
	for i, n := range g.Nodes {
		p := &placedNode{node: n, layer: layer[i], order: posInLayer[i]}
		sizeNode(p, nodeMaxTextW)
		placed[i] = p
	}

	// 5. Compute coordinates for each node.
	if horizontal {
		return layoutHorizontal(g, placed, layers, isBack, dir)
	}
	return layoutVertical(g, placed, layers, isBack, dir)
}

func sortLayerBarycenter(nodes []int, neighbors [][]int, pos []int, gNodes []*GraphNode) {
	if len(nodes) <= 1 {
		return
	}
	score := make(map[int]float64, len(nodes))
	for idx, u := range nodes {
		nb := neighbors[u]
		if len(nb) == 0 {
			score[u] = float64(idx)
			continue
		}
		sum := 0.0
		for _, v := range nb {
			sum += float64(pos[v])
		}
		score[u] = sum / float64(len(nb))
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		si, sj := score[nodes[i]], score[nodes[j]]
		if math.Abs(si-sj) > 1e-6 {
			return si < sj
		}
		return gNodes[nodes[i]].Subgraph < gNodes[nodes[j]].Subgraph
	})
}

func groupLayerBySubgraph(nodes []int, gNodes []*GraphNode) {
	if len(nodes) <= 2 {
		return
	}
	firstSeen := map[string]int{}
	for i, id := range nodes {
		sg := gNodes[id].Subgraph
		if _, ok := firstSeen[sg]; !ok {
			firstSeen[sg] = i
		}
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		sgi, sgj := gNodes[nodes[i]].Subgraph, gNodes[nodes[j]].Subgraph
		if sgi == sgj {
			return false
		}
		return firstSeen[sgi] < firstSeen[sgj]
	})
}

func sizeNode(p *placedNode, maxTextW int) {
	n := p.node
	switch n.Shape {
	case ShapeStart, ShapeEnd:
		p.w = 3
		p.h = 1
		return
	case ShapeSections:
		maxW := 4
		p.secWrap = make([][]string, len(n.Sections))
		totalH := 2 // top + bottom borders
		for si, sec := range n.Sections {
			if si > 0 {
				totalH++ // divider row
			}
			var wrapped []string
			for _, line := range sec {
				for _, wl := range wrapLabel(line, maxTextW) {
					wrapped = append(wrapped, wl)
					if w := displayWidth(wl); w > maxW {
						maxW = w
					}
				}
			}
			if len(wrapped) == 0 && si == 0 {
				wrapped = []string{n.ID}
				if w := displayWidth(n.ID); w > maxW {
					maxW = w
				}
			}
			p.secWrap[si] = wrapped
			totalH += len(wrapped)
		}
		p.w = maxW + 4 // "│ " + text + " │"
		p.h = totalH
		return
	}

	label := n.Label
	if label == "" {
		label = n.ID
	}
	p.lines = wrapLabel(label, maxTextW)
	maxW := 1
	for _, l := range p.lines {
		if w := displayWidth(l); w > maxW {
			maxW = w
		}
	}
	padX := 4 // border + 1 space each side
	extraH := 2
	switch n.Shape {
	case ShapeSubroutine:
		padX = 6 // "││ " + text + " ││"
	case ShapeCylinder:
		extraH = 3 // top cap + seam + bottom
	case ShapeDiamond:
		padX = 6 // "◇ " + text + " ◇"
	case ShapeHexagon:
		padX = 6
	}
	p.w = maxW + padX
	p.h = len(p.lines) + extraH
}

func drawNode(c *Canvas, p *placedNode) {
	n := p.node
	x, y, w, h := p.x, p.y, p.w, p.h

	boxK := n.BoxK
	if boxK == KindEmpty {
		boxK = KindBox
	}
	textK := KindText
	headerK := n.HeaderK
	if headerK == KindEmpty {
		headerK = KindHeader
	}

	switch n.Shape {
	case ShapeStart:
		c.WriteCentered(x, y, w, "●", KindArrow)
		return
	case ShapeEnd:
		c.WriteCentered(x, y, w, "◉", KindArrow)
		return
	case ShapeSections:
		c.DrawBox(x, y, w, h, boxRect, boxK, true)
		row := y + 1
		for si, sec := range p.secWrap {
			if si > 0 {
				c.Set(x, row, '├', boxK)
				for dx := 1; dx < w-1; dx++ {
					c.Set(x+dx, row, '─', boxK)
				}
				c.Set(x+w-1, row, '┤', boxK)
				row++
			}
			for _, l := range sec {
				if si == 0 {
					c.WriteCentered(x+2, row, w-4, l, headerK)
				} else {
					c.WriteText(x+2, row, l, textK)
				}
				row++
			}
		}
		return
	case ShapeDiamond:
		if n.BoxK == KindEmpty {
			boxK = KindDecision
		}
		c.Ensure(x+w, y+h)
		c.Set(x+1, y, '╭', boxK)
		c.Set(x+w-2, y, '╮', boxK)
		c.Set(x+1, y+h-1, '╰', boxK)
		c.Set(x+w-2, y+h-1, '╯', boxK)
		for dx := 2; dx < w-2; dx++ {
			c.Set(x+dx, y, '─', boxK)
			c.Set(x+dx, y+h-1, '─', boxK)
		}
		mid := y + h/2
		for dy := 1; dy < h-1; dy++ {
			for dx := 1; dx < w-1; dx++ {
				c.Cells[y+dy][x+dx] = Cell{}
			}
			if y+dy == mid {
				c.Set(x, y+dy, '◇', boxK)
				c.Set(x+w-1, y+dy, '◇', boxK)
			} else {
				c.Set(x+1, y+dy, '│', boxK)
				c.Set(x+w-2, y+dy, '│', boxK)
			}
		}
		for i, l := range p.lines {
			c.WriteCentered(x+2, y+1+i, w-4, l, textK)
		}
		return
	case ShapeHexagon:
		c.Ensure(x+w, y+h)
		c.Set(x+1, y, '╭', boxK)
		c.Set(x+w-2, y, '╮', boxK)
		c.Set(x+1, y+h-1, '╰', boxK)
		c.Set(x+w-2, y+h-1, '╯', boxK)
		for dx := 2; dx < w-2; dx++ {
			c.Set(x+dx, y, '─', boxK)
			c.Set(x+dx, y+h-1, '─', boxK)
		}
		for dy := 1; dy < h-1; dy++ {
			for dx := 1; dx < w-1; dx++ {
				c.Cells[y+dy][x+dx] = Cell{}
			}
			c.Set(x, y+dy, '‹', boxK)
			c.Set(x+w-1, y+dy, '›', boxK)
		}
		for i, l := range p.lines {
			c.WriteCentered(x+2, y+1+i, w-4, l, textK)
		}
		return
	case ShapeCylinder:
		c.DrawBox(x, y, w, h, boxRounded, boxK, true)
		c.Set(x, y+1, '╞', boxK)
		for dx := 1; dx < w-1; dx++ {
			c.Set(x+dx, y+1, '═', boxK)
		}
		c.Set(x+w-1, y+1, '╡', boxK)
		for i, l := range p.lines {
			c.WriteCentered(x+2, y+2+i, w-4, l, textK)
		}
		return
	case ShapeSubroutine:
		c.DrawBox(x, y, w, h, boxRect, boxK, true)
		c.Set(x+1, y, '┬', boxK)
		c.Set(x+w-2, y, '┬', boxK)
		c.Set(x+1, y+h-1, '┴', boxK)
		c.Set(x+w-2, y+h-1, '┴', boxK)
		for dy := 1; dy < h-1; dy++ {
			c.Set(x+1, y+dy, '│', boxK)
			c.Set(x+w-2, y+dy, '│', boxK)
		}
		for i, l := range p.lines {
			c.WriteCentered(x+3, y+1+i, w-6, l, textK)
		}
		return
	case ShapeRounded, ShapeStadium:
		c.DrawBox(x, y, w, h, boxRounded, boxK, true)
		if n.Shape == ShapeStadium && h == 3 {
			c.Set(x, y+1, '(', boxK)
			c.Set(x+w-1, y+1, ')', boxK)
		}
		for i, l := range p.lines {
			c.WriteCentered(x+2, y+1+i, w-4, l, textK)
		}
		return
	case ShapeCircle:
		c.DrawBox(x, y, w, h, boxDouble, boxK, true)
		for i, l := range p.lines {
			c.WriteCentered(x+2, y+1+i, w-4, l, textK)
		}
		return
	default: // ShapeRect
		c.DrawBox(x, y, w, h, boxRect, boxK, true)
		for i, l := range p.lines {
			c.WriteCentered(x+2, y+1+i, w-4, l, textK)
		}
	}
}

// layoutVertical lays out a TD or BT graph with horizontal layers stacked vertically.
func layoutVertical(g *Graph, placed []*placedNode, layers [][]int, isBack []bool, dir Direction) *Canvas {
	idxOf := g.nodeIndex
	const hGap = 3

	// Determine how many horizontal tracks each inter-layer gap needs.
	step := 1
	if dir == DirBT {
		step = -1
	}
	gapTracks := make([]int, len(layers))
	gapHasLabel := make([]bool, len(layers))
	for ei, e := range g.Edges {
		u, v := placed[idxOf[e.From]], placed[idxOf[e.To]]
		if !isBack[ei] && v.layer == u.layer+step {
			gapIdx := min(u.layer, v.layer)
			gapTracks[gapIdx]++
			if e.Label != "" || e.StartLabel != "" || e.EndLabel != "" {
				gapHasLabel[gapIdx] = true
			}
		} else if !isBack[ei] && u.layer == v.layer {
			gapTracks[u.layer]++
		}
	}

	// Extra padding for subgraph boundaries between layers.
	sgLayerTop := make([]bool, len(layers))
	sgLayerBot := make([]bool, len(layers))
	sgBounds := computeSubgraphLayerSpans(g, placed)
	for _, sp := range sgBounds {
		sgLayerTop[sp.minL] = true
		sgLayerBot[sp.maxL] = true
	}

	// Compute width of each layer and max total width.
	layerW := make([]int, len(layers))
	maxW := 0
	for l, ids := range layers {
		w := 0
		for i, id := range ids {
			if i > 0 {
				extra := hGap
				if g.Nodes[ids[i-1]].Subgraph != g.Nodes[id].Subgraph {
					extra += 2
				}
				w += extra
			}
			w += placed[id].w
		}
		layerW[l] = w
		if w > maxW {
			maxW = w
		}
	}

	leftMargin := 0
	if len(g.Subgraphs) > 0 {
		leftMargin = 2
	}

	curY := 0
	if len(g.Subgraphs) > 0 && sgLayerTop[0] {
		curY = 2
	}

	layerBottom := make([]int, len(layers))
	for l, ids := range layers {
		startX := leftMargin + (maxW-layerW[l])/2
		curX := startX
		maxH := 0
		for i, id := range ids {
			if i > 0 {
				extra := hGap
				if g.Nodes[ids[i-1]].Subgraph != g.Nodes[id].Subgraph {
					extra += 2
				}
				curX += extra
			}
			p := placed[id]
			p.x = curX
			p.y = curY
			curX += p.w
			if p.h > maxH {
				maxH = p.h
			}
		}
		// Vertically center shorter nodes within the layer.
		for _, id := range ids {
			p := placed[id]
			p.y = curY + (maxH-p.h)/2
		}
		layerBottom[l] = curY + maxH
		vGap := 3
		if gapHasLabel[l] {
			vGap = 4
		}
		if gapTracks[l] > 3 {
			vGap = max(vGap, min(gapTracks[l]+1, 6))
		}
		if sgLayerBot[l] {
			vGap += 1
		}
		if l+1 < len(layers) && sgLayerTop[l+1] {
			vGap += 2
		}
		curY += maxH + vGap
	}

	c := NewCanvas(maxW+leftMargin+4, curY+2)

	// Draw subgraph frames first so they sit behind nodes and edges.
	sgMaxX := drawSubgraphs(c, g, placed)

	// Draw all nodes so edges never paint over node interiors/borders.
	for _, p := range placed {
		drawNode(c, p)
	}

	// Precompute port distributions on each node's facing sides.
	outCount := make([]int, len(placed))
	inCount := make([]int, len(placed))
	outUsed := make([]int, len(placed))
	inUsed := make([]int, len(placed))
	for ei, e := range g.Edges {
		u, v := idxOf[e.From], idxOf[e.To]
		if u == v {
			continue
		}
		pu, pv := placed[u], placed[v]
		if !isBack[ei] && pv.layer == pu.layer+step {
			outCount[u]++
			inCount[v]++
		}
	}

	// Route edges.
	gutterX := max(maxW+leftMargin+2, sgMaxX+2)
	channelTrack := make([]int, len(layers))
	type labelPlacement struct {
		x, y int
		text string
		kind Kind
	}
	var labels []labelPlacement

	for ei, e := range g.Edges {
		ui, vi := idxOf[e.From], idxOf[e.To]
		u, v := placed[ui], placed[vi]

		// Self-loop
		if ui == vi {
			rx := u.x + u.w
			topY := u.y
			botY := u.y + u.h - 1
			if botY == topY {
				botY = topY + 2
			}
			c.DrawPolyline([][2]int{
				{rx, topY},
				{rx + 2, topY},
				{rx + 2, botY},
				{rx, botY},
			}, e.LineStyle, KindEdge)
			if e.EndArrow != ArrowNone {
				c.Set(rx, botY, arrowRune(e.EndArrow, 'L'), KindArrow)
			}
			if e.Label != "" {
				labels = append(labels, labelPlacement{rx + 3, (topY + botY) / 2, e.Label, KindLabel})
			}
			continue
		}

		// Adjacent layer forward edge (most common!)
		if !isBack[ei] && v.layer == u.layer+step {
			sx := portPos(u.x, u.w, outUsed[ui], outCount[ui])
			outUsed[ui]++
			tx := portPos(v.x, v.w, inUsed[vi], inCount[vi])
			inUsed[vi]++

			sy, ty := u.y+u.h, v.y-1
			endDir, startDir := byte('D'), byte('U')
			if step < 0 {
				sy, ty = u.y-1, v.y+v.h
				endDir, startDir = 'U', 'D'
			}

			if sx == tx {
				c.DrawVLine(sx, sy, ty, e.LineStyle, KindEdge)
				if e.Label != "" {
					midY := (sy + ty) / 2
					labels = append(labels, labelPlacement{sx - displayWidth(e.Label)/2, midY, e.Label, KindLabel})
				}
			} else {
				loY, hiY := min(sy, ty), max(sy, ty)
				span := hiY - loY
				gapIdx := min(u.layer, v.layer)
				trackOff := channelTrack[gapIdx]
				channelTrack[gapIdx]++
				midY := loY + span/2
				if span >= 3 {
					midY = loY + 1 + (trackOff % max(span-1, 1))
				}
				c.DrawPolyline([][2]int{
					{sx, sy},
					{sx, midY},
					{tx, midY},
					{tx, ty},
				}, e.LineStyle, KindEdge)
				if e.Label != "" {
					lx := (sx+tx)/2 - displayWidth(e.Label)/2
					if lx < 0 {
						lx = 0
					}
					labels = append(labels, labelPlacement{lx, midY, e.Label, KindLabel})
				}
			}
			if e.EndArrow != ArrowNone {
				c.Set(tx, ty, arrowRune(e.EndArrow, endDir), KindArrow)
			}
			if e.StartArrow != ArrowNone {
				c.Set(sx, sy, arrowRune(e.StartArrow, startDir), KindArrow)
			}
			if e.StartLabel != "" {
				labels = append(labels, labelPlacement{sx + 2, sy, e.StartLabel, KindMuted})
			}
			if e.EndLabel != "" {
				labels = append(labels, labelPlacement{tx + 2, ty, e.EndLabel, KindMuted})
			}
			continue
		}

		// Same-layer edge: route horizontally between adjacent nodes or below layer.
		if u.layer == v.layer && !isBack[ei] {
			midY := layerBottom[u.layer]
			sx := u.x + u.w/2
			tx := v.x + v.w/2
			sy := u.y + u.h
			ty := v.y + v.h
			c.DrawPolyline([][2]int{
				{sx, sy},
				{sx, midY},
				{tx, midY},
				{tx, ty},
			}, e.LineStyle, KindEdge)
			if e.EndArrow != ArrowNone {
				c.Set(tx, ty, arrowRune(e.EndArrow, 'U'), KindArrow)
			}
			if e.Label != "" {
				lx := (sx+tx)/2 - displayWidth(e.Label)/2
				labels = append(labels, labelPlacement{max(lx, 0), midY, e.Label, KindLabel})
			}
			continue
		}

		// Long edge (skipping layers) or back-edge: route cleanly via right gutter.
		gx := gutterX
		gutterX += 2
		if e.Label != "" {
			gutterX += displayWidth(e.Label) + 2
		}
		sy := u.y + u.h/2
		ty := v.y + v.h/2
		sx := u.x + u.w
		tx := v.x + v.w
		c.DrawPolyline([][2]int{
			{sx, sy},
			{gx, sy},
			{gx, ty},
			{tx, ty},
		}, e.LineStyle, KindEdge)
		if e.EndArrow != ArrowNone {
			c.Set(tx, ty, arrowRune(e.EndArrow, 'L'), KindArrow)
		}
		if e.StartArrow != ArrowNone {
			c.Set(sx, sy, arrowRune(e.StartArrow, 'R'), KindArrow)
		}
		if e.Label != "" {
			midY := (sy + ty) / 2
			labels = append(labels, labelPlacement{gx + 1, midY, e.Label, KindLabel})
		}
	}

	// Draw edge labels last so text is always crisp and readable.
	for _, lb := range labels {
		text := " " + lb.text + " "
		lx := lb.x - 1
		if lx < 0 {
			lx = 0
			text = lb.text
		}
		c.WriteText(lx, lb.y, text, lb.kind)
	}

	// Suppress unused dir warning (dir already handled by flipping layer indices).
	_ = dir

	return c.Trim()
}

// layoutHorizontal lays out an LR or RL graph with layers arranged left to right.
func layoutHorizontal(g *Graph, placed []*placedNode, layers [][]int, isBack []bool, dir Direction) *Canvas {
	idxOf := g.nodeIndex
	const vGap = 1

	// Determine channel width between adjacent layers (accounting for edge labels).
	step := 1
	if dir == DirRL {
		step = -1
	}
	gapW := make([]int, len(layers))
	for l := range gapW {
		gapW[l] = 4
	}
	for ei, e := range g.Edges {
		u, v := placed[idxOf[e.From]], placed[idxOf[e.To]]
		if !isBack[ei] && v.layer == u.layer+step {
			need := 4
			if e.Label != "" {
				need = max(need, displayWidth(e.Label)+4)
			}
			gapIdx := min(u.layer, v.layer)
			if need > gapW[gapIdx] {
				gapW[gapIdx] = need
			}
		}
	}

	// Compute height of each layer column and max total height.
	layerH := make([]int, len(layers))
	maxH := 0
	for l, ids := range layers {
		h := 0
		for i, id := range ids {
			if i > 0 {
				h += vGap
			}
			h += placed[id].h
		}
		layerH[l] = h
		if h > maxH {
			maxH = h
		}
	}

	topMargin := 0
	if len(g.Subgraphs) > 0 {
		topMargin = 2
	}

	curX := 0
	if len(g.Subgraphs) > 0 {
		curX = 2
	}
	for l, ids := range layers {
		startY := topMargin + (maxH-layerH[l])/2
		curY := startY
		maxW := 0
		for i, id := range ids {
			if i > 0 {
				curY += vGap
			}
			p := placed[id]
			p.x = curX
			p.y = curY
			curY += p.h
			if p.w > maxW {
				maxW = p.w
			}
		}
		// Horizontally center narrower nodes within the column.
		for _, id := range ids {
			p := placed[id]
			p.x = curX + (maxW-p.w)/2
		}
		curX += maxW + gapW[l]
	}

	c := NewCanvas(curX+2, maxH+topMargin+4)
	drawSubgraphs(c, g, placed)
	for _, p := range placed {
		drawNode(c, p)
	}

	outCount := make([]int, len(placed))
	inCount := make([]int, len(placed))
	outUsed := make([]int, len(placed))
	inUsed := make([]int, len(placed))
	for ei, e := range g.Edges {
		u, v := idxOf[e.From], idxOf[e.To]
		if u == v {
			continue
		}
		if !isBack[ei] && placed[v].layer == placed[u].layer+step {
			outCount[u]++
			inCount[v]++
		}
	}

	gutterY := maxH + topMargin + 1
	if len(g.Subgraphs) > 0 {
		gutterY += 2
	}
	type labelPlacement struct {
		x, y int
		text string
		kind Kind
	}
	var labels []labelPlacement

	for ei, e := range g.Edges {
		ui, vi := idxOf[e.From], idxOf[e.To]
		u, v := placed[ui], placed[vi]

		if ui == vi {
			by := u.y + u.h
			c.DrawPolyline([][2]int{
				{u.x + 1, by},
				{u.x + 1, by + 1},
				{u.x + u.w - 2, by + 1},
				{u.x + u.w - 2, by},
			}, e.LineStyle, KindEdge)
			if e.EndArrow != ArrowNone {
				c.Set(u.x+u.w-2, by, arrowRune(e.EndArrow, 'U'), KindArrow)
			}
			if e.Label != "" {
				labels = append(labels, labelPlacement{u.x + 1, by + 2, e.Label, KindLabel})
			}
			continue
		}

		if !isBack[ei] && v.layer == u.layer+step {
			sy := portPos(u.y, u.h, outUsed[ui], outCount[ui])
			outUsed[ui]++
			ty := portPos(v.y, v.h, inUsed[vi], inCount[vi])
			inUsed[vi]++

			sx, tx := u.x+u.w, v.x-1
			endDir, startDir := byte('R'), byte('L')
			if step < 0 {
				sx, tx = u.x-1, v.x+v.w
				endDir, startDir = 'L', 'R'
			}

			if sy == ty {
				c.DrawHLine(sx, tx, sy, e.LineStyle, KindEdge)
				if e.Label != "" {
					loX := min(sx, tx)
					lx := (sx+tx)/2 - displayWidth(e.Label)/2
					labels = append(labels, labelPlacement{max(lx, loX), sy - 1, e.Label, KindLabel})
				}
			} else {
				loX := min(sx, tx)
				midX := (sx + tx) / 2
				c.DrawPolyline([][2]int{
					{sx, sy},
					{midX, sy},
					{midX, ty},
					{tx, ty},
				}, e.LineStyle, KindEdge)
				if e.Label != "" {
					ly := (sy + ty) / 2
					lx := midX - displayWidth(e.Label)/2
					labels = append(labels, labelPlacement{max(lx, loX), ly, e.Label, KindLabel})
				}
			}
			if e.EndArrow != ArrowNone {
				c.Set(tx, ty, arrowRune(e.EndArrow, endDir), KindArrow)
			}
			if e.StartArrow != ArrowNone {
				c.Set(sx, sy, arrowRune(e.StartArrow, startDir), KindArrow)
			}
			continue
		}

		// Long / back / same-layer edge via bottom gutter.
		gy := gutterY
		gutterY += 2
		sx := u.x + u.w/2
		tx := v.x + v.w/2
		sy := u.y + u.h
		ty := v.y + v.h
		c.DrawPolyline([][2]int{
			{sx, sy},
			{sx, gy},
			{tx, gy},
			{tx, ty},
		}, e.LineStyle, KindEdge)
		if e.EndArrow != ArrowNone {
			c.Set(tx, ty, arrowRune(e.EndArrow, 'U'), KindArrow)
		}
		if e.Label != "" {
			lx := (sx+tx)/2 - displayWidth(e.Label)/2
			labels = append(labels, labelPlacement{max(lx, 0), gy, e.Label, KindLabel})
		}
	}

	for _, lb := range labels {
		c.WriteText(lb.x, lb.y, lb.text, lb.kind)
	}

	_ = dir
	return c.Trim()
}

type layerSpan struct {
	minL, maxL int
}

func computeSubgraphLayerSpans(g *Graph, placed []*placedNode) map[string]layerSpan {
	spans := map[string]layerSpan{}
	for _, p := range placed {
		sg := p.node.Subgraph
		if sg == "" {
			continue
		}
		cur, ok := spans[sg]
		if !ok {
			spans[sg] = layerSpan{p.layer, p.layer}
		} else {
			if p.layer < cur.minL {
				cur.minL = p.layer
			}
			if p.layer > cur.maxL {
				cur.maxL = p.layer
			}
			spans[sg] = cur
		}
	}
	return spans
}

func drawSubgraphs(c *Canvas, g *Graph, placed []*placedNode) int {
	if len(g.Subgraphs) == 0 {
		return 0
	}
	maxRight := 0
	// Draw outermost subgraphs first (earlier in slice) so inner ones appear cleanly.
	for _, sg := range g.Subgraphs {
		minX, minY := math.MaxInt, math.MaxInt
		maxX, maxY := -1, -1
		for _, p := range placed {
			if belongsToSubgraph(g, p.node.Subgraph, sg.ID) {
				if p.x < minX {
					minX = p.x
				}
				if p.y < minY {
					minY = p.y
				}
				if p.x+p.w > maxX {
					maxX = p.x + p.w
				}
				if p.y+p.h > maxY {
					maxY = p.y + p.h
				}
			}
		}
		if maxX < 0 {
			continue
		}
		fx := max(minX-2, 0)
		fy := max(minY-2, 0)
		fw := maxX - fx + 2
		fh := maxY - fy + 1
		if titleW := displayWidth(strings.TrimSpace(sg.Title)) + 6; fw < titleW {
			fw = titleW
		}
		if fx+fw > maxRight {
			maxRight = fx + fw
		}
		c.DrawBox(fx, fy, fw, fh, boxDashed, KindSubgraph, false)
		if sg.Title != "" {
			title := " " + strings.TrimSpace(sg.Title) + " "
			c.WriteText(fx+2, fy, truncateText(title, fw-3), KindSubgraph)
		}
	}
	return maxRight
}

func belongsToSubgraph(g *Graph, nodeSG, targetSG string) bool {
	cur := nodeSG
	for cur != "" {
		if cur == targetSG {
			return true
		}
		idx, ok := g.subIndex[cur]
		if !ok {
			return false
		}
		cur = g.Subgraphs[idx].Parent
	}
	return false
}

// portPos distributes k-th port out of total ports along a side of length size
// starting at start.
func portPos(start, size, k, total int) int {
	if size <= 2 || total <= 1 {
		return start + size/2
	}
	inner := size - 2
	if total >= inner {
		return start + 1 + (k % inner)
	}
	return start + 1 + (k+1)*inner/(total+1)
}

// arrowRune returns the Unicode arrowhead for arrow kind pointing in dir ('U','D','L','R').
func arrowRune(a ArrowKind, dir byte) rune {
	switch a {
	case ArrowCircle:
		return '○'
	case ArrowCross:
		return '×'
	case ArrowDiamond:
		return '◆'
	case ArrowHollow:
		return '◇'
	case ArrowOpen:
		switch dir {
		case 'D':
			return '▽'
		case 'U':
			return '△'
		case 'R':
			return '▷'
		case 'L':
			return '◁'
		}
	default:
		switch dir {
		case 'D':
			return '▼'
		case 'U':
			return '▲'
		case 'R':
			return '▶'
		case 'L':
			return '◀'
		}
	}
	return '▶'
}
