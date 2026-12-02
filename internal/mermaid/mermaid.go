package mermaid

import (
	"errors"
	"strings"
)

// ErrUnsupported indicates that the Mermaid diagram type is not supported or
// could not be parsed cleanly. Callers should fall back to showing the source.
var ErrUnsupported = errors.New("unsupported mermaid diagram")

// Render parses a Mermaid diagram and renders it onto a styled Canvas targeting
// maxWidth cells (0 = unconstrained). Returns ErrUnsupported if the diagram
// type is unrecognized or yields no drawable content.
func Render(src string, maxWidth int) (*Canvas, error) {
	title, lines := preprocess(src)
	if len(lines) == 0 {
		return nil, ErrUnsupported
	}

	first := strings.TrimSpace(lines[0])
	lower := strings.ToLower(first)

	var (
		c   *Canvas
		err error
	)
	switch {
	case strings.HasPrefix(lower, "flowchart") || strings.HasPrefix(lower, "graph"):
		c, err = renderFlowchart(lines, maxWidth)
	case strings.HasPrefix(lower, "sequencediagram"):
		c, err = renderSequence(lines, maxWidth)
	case strings.HasPrefix(lower, "statediagram"):
		c, err = renderState(lines, maxWidth)
	case strings.HasPrefix(lower, "classdiagram"):
		c, err = renderClass(lines, maxWidth)
	case strings.HasPrefix(lower, "erdiagram"):
		c, err = renderER(lines, maxWidth)
	case lower == "pie" || strings.HasPrefix(lower, "pie "):
		c, err = renderPie(lines, title, maxWidth)
		title = "" // pie renders its own title
	case strings.HasPrefix(lower, "gitgraph"):
		c, err = renderGitGraph(lines, maxWidth)
	default:
		return nil, ErrUnsupported
	}
	if err != nil {
		return nil, err
	}
	if c == nil || c.Width == 0 || c.Height == 0 {
		return nil, ErrUnsupported
	}

	if title != "" {
		c = prependTitle(c, title, maxWidth)
	}
	return c, nil
}

// preprocess normalizes newlines, extracts YAML frontmatter title (if any),
// strips %% comments and %%{init:...}%% directives, and drops blank lines.
func preprocess(src string) (title string, lines []string) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	raw := strings.Split(src, "\n")

	i := 0
	for i < len(raw) && strings.TrimSpace(raw[i]) == "" {
		i++
	}
	// Optional YAML frontmatter inside the mermaid block:
	// ---
	// title: My Diagram
	// ---
	if i < len(raw) && strings.TrimSpace(raw[i]) == "---" {
		end := -1
		for j := i + 1; j < len(raw); j++ {
			if strings.TrimSpace(raw[j]) == "---" {
				end = j
				break
			}
		}
		if end > i {
			for j := i + 1; j < end; j++ {
				line := strings.TrimSpace(raw[j])
				if strings.HasPrefix(strings.ToLower(line), "title:") {
					title = unquote(strings.TrimSpace(line[len("title:"):]))
				}
			}
			i = end + 1
		}
	}

	inDirective := false
	for ; i < len(raw); i++ {
		line := raw[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if inDirective {
			if strings.Contains(trimmed, "}%%") {
				inDirective = false
			}
			continue
		}
		if strings.HasPrefix(trimmed, "%%{") {
			if !strings.Contains(trimmed, "}%%") {
				inDirective = true
			}
			continue
		}
		if strings.HasPrefix(trimmed, "%%") {
			continue
		}
		// Strip trailing %% comment outside quotes.
		line = stripInlineComment(line)
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	return title, lines
}

func stripInlineComment(s string) string {
	inQuote := byte(0)
	for i := 0; i < len(s)-1; i++ {
		ch := s[i]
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
		if ch == '%' && s[i+1] == '%' {
			return s[:i]
		}
	}
	return s
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func prependTitle(c *Canvas, title string, maxWidth int) *Canvas {
	w := c.Width
	if maxWidth > 0 && w > maxWidth {
		w = maxWidth
	}
	t := truncateText(title, max(w, displayWidth(title)))
	if maxWidth > 0 && displayWidth(t) > maxWidth {
		t = truncateText(title, maxWidth)
	}
	outW := max(c.Width, displayWidth(t))
	out := NewCanvas(outW, c.Height+2)
	out.WriteCentered(0, 0, outW, t, KindHeader)
	dx := (outW - c.Width) / 2
	for y := 0; y < c.Height; y++ {
		copy(out.Cells[y+2][dx:dx+c.Width], c.Cells[y])
	}
	return out
}
