package mermaid

import (
	"strings"
	"unicode"
)

// renderFlowchart parses a Mermaid `flowchart` or `graph` diagram and renders it.
func renderFlowchart(lines []string, maxWidth int) (*Canvas, error) {
	headerFields := strings.Fields(strings.TrimSuffix(strings.TrimSpace(lines[0]), ";"))
	dir := DirTD
	if len(headerFields) >= 2 {
		dir = parseDirection(headerFields[1])
	}
	g := NewGraph(dir)

	var sgStack []string
	currentSG := func() string {
		if len(sgStack) == 0 {
			return ""
		}
		return sgStack[len(sgStack)-1]
	}

	// Flatten semicolon-separated statements on a single line (respecting quotes/brackets).
	var stmts []string
	for _, raw := range lines[1:] {
		for _, s := range splitStatements(raw) {
			s = strings.TrimSpace(s)
			if s != "" {
				stmts = append(stmts, s)
			}
		}
	}

	for _, stmt := range stmts {
		lower := strings.ToLower(stmt)
		switch {
		case strings.HasPrefix(lower, "classdef ") ||
			strings.HasPrefix(lower, "class ") ||
			strings.HasPrefix(lower, "style ") ||
			strings.HasPrefix(lower, "linkstyle ") ||
			strings.HasPrefix(lower, "click "):
			continue

		case strings.HasPrefix(lower, "direction "):
			if len(sgStack) == 0 {
				if f := strings.Fields(stmt); len(f) >= 2 {
					g.Direction = parseDirection(f[1])
				}
			}
			continue

		case lower == "end":
			if len(sgStack) > 0 {
				sgStack = sgStack[:len(sgStack)-1]
			}
			continue

		case strings.HasPrefix(lower, "subgraph ") || lower == "subgraph":
			id, title := parseSubgraphHeader(strings.TrimSpace(stmt[len("subgraph"):]), len(g.Subgraphs))
			g.AddSubgraph(id, title, currentSG())
			sgStack = append(sgStack, id)
			continue
		}

		parseFlowStatement(g, stmt, currentSG())
	}

	if len(g.Nodes) == 0 {
		return nil, ErrUnsupported
	}
	return RenderGraph(g, maxWidth), nil
}

func parseDirection(s string) Direction {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "LR":
		return DirLR
	case "RL":
		return DirRL
	case "BT":
		return DirBT
	default:
		return DirTD
	}
}

func parseSubgraphHeader(rest string, seq int) (id, title string) {
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "sg_" + itoa(seq), ""
	}
	// Pattern: `id [Title]` or `id["Title"]`
	if idx := strings.IndexByte(rest, '['); idx > 0 && strings.HasSuffix(rest, "]") {
		id = strings.TrimSpace(rest[:idx])
		title = unquote(rest[idx+1 : len(rest)-1])
		return id, title
	}
	title = unquote(rest)
	return "sg_" + itoa(seq) + "_" + title, title
}

// splitStatements splits a flowchart line on ';' outside quotes and brackets.
func splitStatements(line string) []string {
	var out []string
	var cur strings.Builder
	depth := 0
	inQuote := byte(0)
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if inQuote != 0 {
			cur.WriteByte(ch)
			if ch == inQuote {
				inQuote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			inQuote = ch
			cur.WriteByte(ch)
			continue
		}
		switch ch {
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			if depth > 0 {
				depth--
			}
		case ';':
			if depth == 0 {
				out = append(out, cur.String())
				cur.Reset()
				continue
			}
		}
		cur.WriteByte(ch)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// flowEdgeMatch describes a parsed edge operator inside a flowchart statement.
type flowEdgeMatch struct {
	start, end int
	lineStyle  uint8
	startArrow ArrowKind
	endArrow   ArrowKind
	label      string
}

// parseFlowStatement parses chained node-edge-node statements like:
//   A[Start] --> B{OK?} -->|Yes| C((Done))
//   A & B --> C & D
//   A[Standalone Node]
func parseFlowStatement(g *Graph, stmt, sg string) {
	type segment struct {
		nodeGroup string
		edge      *flowEdgeMatch // edge leading OUT of this nodeGroup to the next
	}
	var segs []segment
	pos := 0
	for pos < len(stmt) {
		m := findNextFlowEdge(stmt, pos)
		if m == nil {
			segs = append(segs, segment{nodeGroup: strings.TrimSpace(stmt[pos:])})
			break
		}
		segs = append(segs, segment{
			nodeGroup: strings.TrimSpace(stmt[pos:m.start]),
			edge:      m,
		})
		pos = m.end
	}

	var prevNodes []*GraphNode
	var pendingEdge *flowEdgeMatch

	for _, seg := range segs {
		curNodes := parseNodeGroup(g, seg.nodeGroup, sg)
		if pendingEdge != nil && len(prevNodes) > 0 && len(curNodes) > 0 {
			for _, u := range prevNodes {
				for _, v := range curNodes {
					g.AddEdge(&GraphEdge{
						From:       u.ID,
						To:         v.ID,
						Label:      pendingEdge.label,
						LineStyle:  pendingEdge.lineStyle,
						StartArrow: pendingEdge.startArrow,
						EndArrow:   pendingEdge.endArrow,
					})
				}
			}
		}
		prevNodes = curNodes
		pendingEdge = seg.edge
	}
}

// parseNodeGroup parses `A[foo] & B(bar)` into one or more GraphNodes.
func parseNodeGroup(g *Graph, group, sg string) []*GraphNode {
	parts := splitOutsideBrackets(group, '&')
	var out []*GraphNode
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		// Strip trailing :::className shorthand.
		if idx := strings.Index(part, ":::"); idx > 0 {
			part = strings.TrimSpace(part[:idx])
		}
		id, label, shape, hasLabel := parseFlowNode(part)
		if id == "" {
			continue
		}
		n := g.EnsureNode(id)
		if hasLabel {
			n.Label = label
			n.Shape = shape
		}
		if sg != "" && n.Subgraph == "" {
			n.Subgraph = sg
		}
		out = append(out, n)
	}
	return out
}

func splitOutsideBrackets(s string, sep byte) []string {
	var out []string
	var cur strings.Builder
	depth := 0
	inQuote := byte(0)
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inQuote != 0 {
			cur.WriteByte(ch)
			if ch == inQuote {
				inQuote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			inQuote = ch
			cur.WriteByte(ch)
			continue
		}
		switch ch {
		case '[', '(', '{':
			depth++
		case ']', ')', '}':
			if depth > 0 {
				depth--
			}
		default:
			if ch == sep && depth == 0 {
				out = append(out, cur.String())
				cur.Reset()
				continue
			}
		}
		cur.WriteByte(ch)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

// parseFlowNode parses `id`, `id[Label]`, `id([Stadium])`, `id{Decision}`, etc.
func parseFlowNode(s string) (id, label string, shape NodeShape, hasLabel bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", "", ShapeRect, false
	}
	// Read identifier up to first shape opener or whitespace.
	i := 0
	for i < len(s) {
		ch := s[i]
		if ch == '[' || ch == '(' || ch == '{' || ch == '>' || unicode.IsSpace(rune(ch)) {
			break
		}
		i++
	}
	id = s[:i]
	rest := strings.TrimSpace(s[i:])
	if id == "" {
		return "", "", ShapeRect, false
	}
	if rest == "" {
		return id, id, ShapeRect, false
	}

	// Match multi-character delimiters longest-first.
	type delim struct {
		open, close string
		shape       NodeShape
	}
	delims := []delim{
		{"(((", ")))", ShapeCircle},
		{"((", "))", ShapeCircle},
		{"([", "])", ShapeStadium},
		{"[(", ")]", ShapeCylinder},
		{"[[", "]]", ShapeSubroutine},
		{"{{", "}}", ShapeHexagon},
		{"[/", "/]", ShapeRect},
		{"[\\", "\\]", ShapeRect},
		{"[/", "\\]", ShapeRect},
		{"[\\", "/]", ShapeRect},
		{"[", "]", ShapeRect},
		{"(", ")", ShapeRounded},
		{"{", "}", ShapeDiamond},
		{">", "]", ShapeRect},
	}
	for _, d := range delims {
		if strings.HasPrefix(rest, d.open) && strings.HasSuffix(rest, d.close) && len(rest) >= len(d.open)+len(d.close) {
			inner := rest[len(d.open) : len(rest)-len(d.close)]
			inner = unquote(inner)
			return id, inner, d.shape, true
		}
	}
	return id, id, ShapeRect, false
}

// findNextFlowEdge scans stmt from pos (outside quotes and node brackets) for
// the next Mermaid edge operator (`-->`, `-.->`, `==>`, `---`, `-- text -->`, etc.).
func findNextFlowEdge(stmt string, pos int) *flowEdgeMatch {
	depth := 0
	inQuote := byte(0)

	for i := pos; i < len(stmt); i++ {
		ch := stmt[i]
		if inQuote != 0 {
			if ch == inQuote {
				inQuote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			inQuote = ch
			continue
		}
		switch ch {
		case '[', '(', '{':
			depth++
			continue
		case ']', ')', '}':
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth > 0 {
			continue
		}

		if m := matchEdgeAt(stmt, i); m != nil {
			// Must have at least one non-space char before the edge (source node).
			if strings.TrimSpace(stmt[pos:m.start]) != "" {
				return m
			}
		}
	}
	return nil
}

// matchEdgeAt tries to match a flowchart edge operator starting at stmt[i].
func matchEdgeAt(stmt string, i int) *flowEdgeMatch {
	rem := stmt[i:]

	// 1. Check inline-labeled edges first:
	//    `-- label -->`, `-. label .->`, `== label ==>`
	if m := matchInlineLabelEdge(stmt, i); m != nil {
		return m
	}

	// 2. Check optional left arrow marker: `<`, `o`, `x` immediately followed by line chars.
	startArrow := ArrowNone
	j := 0
	if len(rem) >= 3 {
		switch rem[0] {
		case '<':
			if rem[1] == '-' || rem[1] == '=' {
				startArrow = ArrowNormal
				j = 1
			}
		case 'o':
			if (rem[1] == '-' && rem[2] == '-') || (rem[1] == '=' && rem[2] == '=') {
				// Only treat as start marker if preceded by space/closing bracket.
				if i == 0 || isEdgeBoundary(stmt[i-1]) {
					startArrow = ArrowCircle
					j = 1
				}
			}
		case 'x':
			if (rem[1] == '-' && rem[2] == '-') || (rem[1] == '=' && rem[2] == '=') {
				if i == 0 || isEdgeBoundary(stmt[i-1]) {
					startArrow = ArrowCross
					j = 1
				}
			}
		}
	}

	body := rem[j:]
	var lstyle uint8
	var consumed int

	switch {
	case strings.HasPrefix(body, "-."):
		// Dotted: `-.->`, `-.-`, `-..->`, etc.
		k := 1
		for k < len(body) && (body[k] == '.' || body[k] == '-') {
			k++
		}
		if k >= 3 && strings.Contains(body[:k], ".") {
			lstyle = lineDotted
			consumed = k
		}
	case strings.HasPrefix(body, "=="):
		// Thick: `==>`, `===`
		k := 0
		for k < len(body) && body[k] == '=' {
			k++
		}
		if k >= 2 {
			lstyle = lineThick
			consumed = k
		}
	case strings.HasPrefix(body, "--"):
		// Solid: `-->`, `---`, `--->`, `--o`, `--x`
		k := 0
		for k < len(body) && body[k] == '-' {
			k++
		}
		if k >= 2 {
			lstyle = lineSolid
			consumed = k
		}
	}

	if lstyle == lineNone {
		return nil
	}

	// Make sure `--` isn't part of a node ID like `my--node` when there's no arrow and no spaces.
	endIdx := i + j + consumed
	endArrow := ArrowNone
	if endIdx < len(stmt) {
		switch stmt[endIdx] {
		case '>':
			endArrow = ArrowNormal
			endIdx++
		case 'o':
			if endIdx+1 == len(stmt) || isEdgeBoundary(stmt[endIdx+1]) || stmt[endIdx+1] == '|' {
				endArrow = ArrowCircle
				endIdx++
			}
		case 'x':
			if endIdx+1 == len(stmt) || isEdgeBoundary(stmt[endIdx+1]) || stmt[endIdx+1] == '|' {
				endArrow = ArrowCross
				endIdx++
			}
		}
	}

	// Require either an arrow tip, >=3 dashes/equals, dotted pattern, or surrounding whitespace.
	if endArrow == ArrowNone && startArrow == ArrowNone && lstyle == lineSolid && consumed < 3 {
		return nil
	}
	if endArrow == ArrowNone && startArrow == ArrowNone {
		// Plain `---` or `===` or `-.-`: check boundaries so we don't split hyphenated IDs.
		if i > 0 && !isEdgeBoundary(stmt[i-1]) {
			return nil
		}
		if endIdx < len(stmt) && !isEdgeBoundary(stmt[endIdx]) && stmt[endIdx] != '|' {
			return nil
		}
	}

	// Optional `|label|` right after the edge operator.
	label := ""
	rest := strings.TrimLeft(stmt[endIdx:], " \t")
	if strings.HasPrefix(rest, "|") {
		if closePipe := strings.IndexByte(rest[1:], '|'); closePipe >= 0 {
			label = unquote(strings.TrimSpace(rest[1 : 1+closePipe]))
			endIdx = len(stmt) - len(rest) + 1 + closePipe + 1
		}
	}

	return &flowEdgeMatch{
		start:      i,
		end:        endIdx,
		lineStyle:  lstyle,
		startArrow: startArrow,
		endArrow:   endArrow,
		label:      label,
	}
}

func matchInlineLabelEdge(stmt string, i int) *flowEdgeMatch {
	rem := stmt[i:]
	type pattern struct {
		prefix string
		endOps []struct {
			op    string
			arrow ArrowKind
		}
		lstyle uint8
	}
	patterns := []pattern{
		{
			prefix: "-- ",
			lstyle: lineSolid,
			endOps: []struct {
				op    string
				arrow ArrowKind
			}{
				{" -->", ArrowNormal},
				{" ---", ArrowNone},
				{" --o", ArrowCircle},
				{" --x", ArrowCross},
			},
		},
		{
			prefix: "-. ",
			lstyle: lineDotted,
			endOps: []struct {
				op    string
				arrow ArrowKind
			}{
				{" .->", ArrowNormal},
				{" .-", ArrowNone},
			},
		},
		{
			prefix: "== ",
			lstyle: lineThick,
			endOps: []struct {
				op    string
				arrow ArrowKind
			}{
				{" ==>", ArrowNormal},
				{" ===", ArrowNone},
			},
		},
	}

	for _, pat := range patterns {
		if !strings.HasPrefix(rem, pat.prefix) {
			continue
		}
		after := rem[len(pat.prefix):]
		bestIdx := -1
		var bestOp struct {
			op    string
			arrow ArrowKind
		}
		for _, eo := range pat.endOps {
			if idx := strings.Index(after, eo.op); idx >= 0 {
				if bestIdx < 0 || idx < bestIdx {
					bestIdx = idx
					bestOp = eo
				}
			}
		}
		if bestIdx >= 0 {
			label := unquote(strings.TrimSpace(after[:bestIdx]))
			endPos := i + len(pat.prefix) + bestIdx + len(bestOp.op)
			return &flowEdgeMatch{
				start:     i,
				end:       endPos,
				lineStyle: pat.lstyle,
				endArrow:  bestOp.arrow,
				label:     label,
			}
		}
	}
	return nil
}

func isEdgeBoundary(b byte) bool {
	return b == ' ' || b == '\t' || b == ']' || b == ')' || b == '}' || b == '[' || b == '(' || b == '{'
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
