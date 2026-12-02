package mermaid

import "strings"

type umlClass struct {
	id         string
	stereotype string
	fields     []string
	methods    []string
}

// renderClass parses Mermaid `classDiagram` into a Graph of UML compartment boxes.
func renderClass(lines []string, maxWidth int) (*Canvas, error) {
	g := NewGraph(DirTD)
	classes := map[string]*umlClass{}
	var order []string

	ensureClass := func(id string) *umlClass {
		id = strings.TrimSpace(id)
		id = strings.Trim(id, "`\"")
		if c, ok := classes[id]; ok {
			return c
		}
		c := &umlClass{id: id}
		classes[id] = c
		order = append(order, id)
		return c
	}

	var curClass *umlClass
	var curNS string

	for _, raw := range lines[1:] {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)

		if strings.HasPrefix(lower, "direction ") {
			if f := strings.Fields(line); len(f) >= 2 {
				g.Direction = parseDirection(f[1])
			}
			continue
		}
		if strings.HasPrefix(lower, "note ") || strings.HasPrefix(lower, "style ") ||
			strings.HasPrefix(lower, "cssclass ") || strings.HasPrefix(lower, "link ") ||
			strings.HasPrefix(lower, "click ") {
			continue
		}

		// Inside a `class Name { ... }` block
		if curClass != nil {
			if line == "}" {
				curClass = nil
				continue
			}
			if strings.HasPrefix(line, "<<") && strings.HasSuffix(line, ">>") {
				curClass.stereotype = line
				continue
			}
			addClassMember(curClass, line)
			continue
		}

		if line == "}" {
			curNS = ""
			continue
		}

		// `namespace Foo {`
		if strings.HasPrefix(lower, "namespace ") && strings.HasSuffix(line, "{") {
			ns := strings.TrimSpace(strings.TrimSuffix(line[len("namespace "):], "{"))
			g.AddSubgraph("ns_"+ns, ns, "")
			curNS = "ns_" + ns
			continue
		}

		// `class Name {` or `class Name`
		if strings.HasPrefix(lower, "class ") {
			rest := strings.TrimSpace(line[len("class "):])
			opens := strings.HasSuffix(rest, "{")
			if opens {
				rest = strings.TrimSpace(strings.TrimSuffix(rest, "{"))
			}
			// Handle optional `class Name["Label"]` or `class Name~T~`
			name := rest
			if sp := strings.IndexAny(rest, " \t"); sp > 0 {
				name = rest[:sp]
			}
			c := ensureClass(name)
			if curNS != "" {
				n := g.EnsureNode(c.id)
				n.Subgraph = curNS
			}
			if opens {
				curClass = c
			}
			continue
		}

		// Stereotype annotation outside block: `<<interface>> Shape`
		if strings.HasPrefix(line, "<<") {
			if closeIdx := strings.Index(line, ">>"); closeIdx > 0 {
				stereo := line[:closeIdx+2]
				name := strings.TrimSpace(line[closeIdx+2:])
				if name != "" {
					c := ensureClass(name)
					c.stereotype = stereo
				}
				continue
			}
		}

		// Relationship line: `A <|-- B : label`
		if rel, ok := parseClassRelation(line); ok {
			ensureClass(rel.From)
			ensureClass(rel.To)
			g.AddEdge(rel)
			continue
		}

		// Member shorthand: `ClassName : +int age` or `ClassName : +run()`
		if colon := strings.IndexByte(line, ':'); colon > 0 {
			left := strings.TrimSpace(line[:colon])
			right := strings.TrimSpace(line[colon+1:])
			if left != "" && !strings.ContainsAny(left, " \t") && right != "" {
				c := ensureClass(left)
				addClassMember(c, right)
			}
		}
	}

	if len(order) == 0 {
		return nil, ErrUnsupported
	}

	for _, id := range order {
		cl := classes[id]
		n := g.EnsureNode(id)
		n.Shape = ShapeSections
		var hdr []string
		if cl.stereotype != "" {
			hdr = append(hdr, cl.stereotype)
		}
		hdr = append(hdr, cl.id)
		n.Sections = [][]string{hdr}
		if len(cl.fields) > 0 {
			n.Sections = append(n.Sections, cl.fields)
		}
		if len(cl.methods) > 0 {
			n.Sections = append(n.Sections, cl.methods)
		}
	}

	return RenderGraph(g, maxWidth), nil
}

func addClassMember(c *umlClass, member string) {
	member = strings.TrimSpace(member)
	if member == "" {
		return
	}
	if strings.Contains(member, "(") {
		c.methods = append(c.methods, member)
	} else {
		c.fields = append(c.fields, member)
	}
}

type classRelOp struct {
	op         string
	lineStyle  uint8
	startArrow ArrowKind
	endArrow   ArrowKind
}

// Ordered longest-first so `<|--` matches before `--`.
var classRelOps = []classRelOp{
	{"<|--", lineSolid, ArrowOpen, ArrowNone},
	{"--|>", lineSolid, ArrowNone, ArrowOpen},
	{"<|..", lineDotted, ArrowOpen, ArrowNone},
	{"..|>", lineDotted, ArrowNone, ArrowOpen},
	{"*--", lineSolid, ArrowDiamond, ArrowNone},
	{"--*", lineSolid, ArrowNone, ArrowDiamond},
	{"o--", lineSolid, ArrowHollow, ArrowNone},
	{"--o", lineSolid, ArrowNone, ArrowHollow},
	{"<-->", lineSolid, ArrowNormal, ArrowNormal},
	{"<..>", lineDotted, ArrowNormal, ArrowNormal},
	{"-->", lineSolid, ArrowNone, ArrowNormal},
	{"<--", lineSolid, ArrowNormal, ArrowNone},
	{"..>", lineDotted, ArrowNone, ArrowNormal},
	{"<..", lineDotted, ArrowNormal, ArrowNone},
	{"--", lineSolid, ArrowNone, ArrowNone},
	{"..", lineDotted, ArrowNone, ArrowNone},
}

func parseClassRelation(line string) (*GraphEdge, bool) {
	label := ""
	main := line
	if colon := strings.IndexByte(line, ':'); colon >= 0 {
		label = strings.TrimSpace(line[colon+1:])
		main = strings.TrimSpace(line[:colon])
	}

	for _, ro := range classRelOps {
		idx := strings.Index(main, ro.op)
		if idx <= 0 {
			continue
		}
		left := strings.TrimSpace(main[:idx])
		right := strings.TrimSpace(main[idx+len(ro.op):])
		if left == "" || right == "" {
			continue
		}
		fromID, startCard := splitClassCard(left, true)
		toID, endCard := splitClassCard(right, false)
		if fromID == "" || toID == "" {
			continue
		}
		return &GraphEdge{
			From:       fromID,
			To:         toID,
			Label:      label,
			StartLabel: startCard,
			EndLabel:   endCard,
			LineStyle:  ro.lineStyle,
			StartArrow: ro.startArrow,
			EndArrow:   ro.endArrow,
		}, true
	}
	return nil, false
}

// splitClassCard separates optional quoted multiplicity from class name:
// left side: `Customer "1"` -> ("Customer", "1")
// right side: `"*" Order` -> ("Order", "*")
func splitClassCard(s string, isLeft bool) (id, card string) {
	s = strings.TrimSpace(s)
	if isLeft {
		if q1 := strings.IndexByte(s, '"'); q1 > 0 {
			if q2 := strings.LastIndexByte(s, '"'); q2 > q1 {
				return strings.TrimSpace(s[:q1]), s[q1+1 : q2]
			}
		}
		if f := strings.Fields(s); len(f) > 0 {
			return f[0], ""
		}
		return s, ""
	}
	if strings.HasPrefix(s, "\"") {
		if q2 := strings.IndexByte(s[1:], '"'); q2 >= 0 {
			return strings.TrimSpace(s[q2+2:]), s[1 : q2+1]
		}
	}
	if f := strings.Fields(s); len(f) > 0 {
		return f[len(f)-1], ""
	}
	return s, ""
}
