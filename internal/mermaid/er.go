package mermaid

import (
	"regexp"
	"strings"
)

type erEntity struct {
	name  string
	attrs []string
}

var erRelRe = regexp.MustCompile(`^(\S+)\s+([|o\}][|o\{])(--|\.\.)([|o\}][|o\{])\s+(\S+)\s*(?::\s*(.*))?$`)

// renderER parses Mermaid `erDiagram` into a Graph of entity attribute boxes.
func renderER(lines []string, maxWidth int) (*Canvas, error) {
	g := NewGraph(DirTD)
	entities := map[string]*erEntity{}
	var order []string

	ensureEntity := func(name string) *erEntity {
		name = unquote(strings.TrimSpace(name))
		if e, ok := entities[name]; ok {
			return e
		}
		e := &erEntity{name: name}
		entities[name] = e
		order = append(order, name)
		return e
	}

	var cur *erEntity
	for _, raw := range lines[1:] {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)

		if cur != nil {
			if line == "}" {
				cur = nil
				continue
			}
			// Attribute format: `type name [PK|FK|UK] ["comment"]`
			cur.attrs = append(cur.attrs, formatERAttr(line))
			continue
		}

		if strings.HasPrefix(lower, "direction ") {
			if f := strings.Fields(line); len(f) >= 2 {
				g.Direction = parseDirection(f[1])
			}
			continue
		}

		// Entity block start: `USER {`
		if strings.HasSuffix(line, "{") {
			name := strings.TrimSpace(strings.TrimSuffix(line, "{"))
			if name != "" {
				cur = ensureEntity(name)
			}
			continue
		}

		// Relationship: `CUSTOMER ||--o{ ORDER : places`
		if m := erRelRe.FindStringSubmatch(line); m != nil {
			from := ensureEntity(m[1])
			to := ensureEntity(m[5])
			lstyle := lineSolid
			if m[3] == ".." {
				lstyle = lineDotted
			}
			label := unquote(strings.TrimSpace(m[6]))
			g.AddEdge(&GraphEdge{
				From:       from.name,
				To:         to.name,
				Label:      label,
				StartLabel: erCardLabel(m[2]),
				EndLabel:   erCardLabel(m[4]),
				LineStyle:  lstyle,
				StartArrow: erArrow(m[2]),
				EndArrow:   erArrow(m[4]),
			})
			continue
		}
	}

	if len(order) == 0 {
		return nil, ErrUnsupported
	}

	for _, name := range order {
		ent := entities[name]
		n := g.EnsureNode(name)
		n.Shape = ShapeSections
		n.Sections = [][]string{{ent.name}}
		if len(ent.attrs) > 0 {
			n.Sections = append(n.Sections, ent.attrs)
		}
	}

	return RenderGraph(g, maxWidth), nil
}

func formatERAttr(line string) string {
	// Strip trailing quoted comment if long, or keep compact `type name KEY`.
	if q := strings.IndexByte(line, '"'); q > 0 {
		line = strings.TrimSpace(line[:q])
	}
	return strings.Join(strings.Fields(line), " ")
}

func erCardLabel(tok string) string {
	switch tok {
	case "||":
		return "1"
	case "|o", "o|":
		return "0..1"
	case "}|", "|{":
		return "1..*"
	case "}o", "o{":
		return "0..*"
	default:
		return tok
	}
}

func erArrow(tok string) ArrowKind {
	if strings.ContainsAny(tok, "{}") {
		return ArrowNormal
	}
	if strings.Contains(tok, "o") {
		return ArrowCircle
	}
	return ArrowNone
}
