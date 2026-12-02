package mermaid

import "strings"

// renderState parses Mermaid `stateDiagram` / `stateDiagram-v2` into a Graph
// and renders it using the shared layered graph layout engine.
func renderState(lines []string, maxWidth int) (*Canvas, error) {
	g := NewGraph(DirTD)
	var sgStack []string
	currentSG := func() string {
		if len(sgStack) == 0 {
			return ""
		}
		return sgStack[len(sgStack)-1]
	}

	startSeq := 0
	endSeq := 0
	// Track the last seen [*] start/end per scope so multiple transitions from [*]
	// share one start dot, while [*] as a target creates an end dot.
	startNode := map[string]string{}
	endNode := map[string]string{}

	resolveState := func(raw string, isTarget bool) *GraphNode {
		id := strings.TrimSpace(raw)
		sg := currentSG()
		if id == "[*]" {
			if !isTarget {
				if sid, ok := startNode[sg]; ok {
					return g.EnsureNode(sid)
				}
				startSeq++
				sid := "__start_" + itoa(startSeq)
				startNode[sg] = sid
				n := g.EnsureNode(sid)
				n.Shape = ShapeStart
				n.Label = "●"
				n.Subgraph = sg
				return n
			}
			if eid, ok := endNode[sg]; ok {
				return g.EnsureNode(eid)
			}
			endSeq++
			eid := "__end_" + itoa(endSeq)
			endNode[sg] = eid
			n := g.EnsureNode(eid)
			n.Shape = ShapeEnd
			n.Label = "◉"
			n.Subgraph = sg
			return n
		}
		n := g.EnsureNode(id)
		if n.Shape == ShapeRect {
			n.Shape = ShapeRounded
		}
		if sg != "" && n.Subgraph == "" {
			n.Subgraph = sg
		}
		return n
	}

	inNote := false
	for _, raw := range lines[1:] {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)

		if inNote {
			if lower == "end note" {
				inNote = false
			}
			continue
		}
		if strings.HasPrefix(lower, "note ") {
			if !strings.Contains(line, ":") {
				inNote = true
			}
			continue
		}
		if strings.HasPrefix(lower, "direction ") {
			if len(sgStack) == 0 {
				if f := strings.Fields(line); len(f) >= 2 {
					g.Direction = parseDirection(f[1])
				}
			}
			continue
		}
		if strings.HasPrefix(lower, "classdef ") || strings.HasPrefix(lower, "class ") || strings.HasPrefix(lower, "style ") {
			continue
		}
		if line == "}" || line == "--" {
			if line == "}" && len(sgStack) > 0 {
				sgStack = sgStack[:len(sgStack)-1]
			}
			continue
		}

		// Composite state: `state CompositeName {` or `state "Display" as id {`
		if strings.HasPrefix(lower, "state ") && strings.HasSuffix(line, "{") {
			inner := strings.TrimSpace(strings.TrimSuffix(line[len("state "):], "{"))
			id, title := parseStateAlias(inner)
			g.AddSubgraph(id, title, currentSG())
			sgStack = append(sgStack, id)
			continue
		}

		// State alias: `state "Long Description" as s1`
		if strings.HasPrefix(lower, "state ") {
			inner := strings.TrimSpace(line[len("state "):])
			// Ignore `<<fork>>`, `<<join>>`, `<<choice>>` stereotype annotations
			id, title := parseStateAlias(inner)
			if id != "" {
				n := resolveState(id, false)
				if strings.Contains(lower, "<<choice>>") {
					n.Shape = ShapeDiamond
				} else {
					n.Label = title
				}
			}
			continue
		}

		// Transition: `A --> B` or `A --> B : label`
		if arrowIdx := strings.Index(line, "-->"); arrowIdx > 0 {
			left := strings.TrimSpace(line[:arrowIdx])
			right := strings.TrimSpace(line[arrowIdx+3:])
			label := ""
			if colon := strings.IndexByte(right, ':'); colon >= 0 {
				label = strings.TrimSpace(right[colon+1:])
				right = strings.TrimSpace(right[:colon])
			}
			if left != "" && right != "" {
				u := resolveState(left, false)
				v := resolveState(right, true)
				g.AddEdge(&GraphEdge{
					From:      u.ID,
					To:        v.ID,
					Label:     label,
					LineStyle: lineSolid,
					EndArrow:  ArrowNormal,
				})
			}
			continue
		}

		// State description: `s1 : some description`
		if colon := strings.IndexByte(line, ':'); colon > 0 {
			id := strings.TrimSpace(line[:colon])
			desc := strings.TrimSpace(line[colon+1:])
			if id != "" && !strings.ContainsAny(id, " \t") {
				n := resolveState(id, false)
				if n.Label == n.ID {
					n.Label = n.ID + "\n" + desc
				} else {
					n.Label += "\n" + desc
				}
			}
		}
	}

	if len(g.Nodes) == 0 {
		return nil, ErrUnsupported
	}
	return RenderGraph(g, maxWidth), nil
}

func parseStateAlias(s string) (id, title string) {
	// Remove trailing `<<stereotype>>` if present.
	if idx := strings.Index(s, "<<"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	lower := strings.ToLower(s)
	if idx := strings.Index(lower, " as "); idx > 0 {
		title = unquote(strings.TrimSpace(s[:idx]))
		id = strings.TrimSpace(s[idx+4:])
		return id, title
	}
	id = unquote(strings.TrimSpace(s))
	return id, id
}
