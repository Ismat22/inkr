package render

import (
	"os"
	"strings"
	"testing"

	"github.com/muesli/termenv"

	"github.com/Ismat22/inkr/internal/style"
	"github.com/Ismat22/inkr/internal/theme"
)

func plain(t *testing.T, md string, width int) []string {
	t.Helper()
	doc := Render([]byte(md), Options{
		Width:    width,
		Margin:   2,
		Theme:    theme.Dark(),
		Painter:  style.Painter{Profile: termenv.Ascii},
		ShowURLs: true,
	})
	return doc.Lines
}

func contains(lines []string, sub string) bool {
	for _, l := range lines {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func TestNoLineExceedsWidth(t *testing.T) {
	src, err := os.ReadFile("../../testdata/sample.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []int{20, 40, 60, 80, 120} {
		for i, l := range plain(t, string(src), w) {
			if got := strWidth(l); got > w {
				t.Errorf("width %d: line %d is %d cells: %q", w, i, got, l)
			}
		}
	}
}

func TestColorOutputWidth(t *testing.T) {
	src, _ := os.ReadFile("../../testdata/sample.md")
	doc := Render(src, Options{Width: 50, Margin: 2, Theme: theme.Dark(),
		Painter: style.Painter{Profile: termenv.TrueColor, Hyperlinks: true}, ShowURLs: true})
	for i, l := range doc.Plain {
		if strWidth(l) > 50 {
			t.Errorf("line %d too wide: %q", i, l)
		}
	}
	if len(doc.Lines) != len(doc.Plain) {
		t.Fatalf("painted and plain line counts differ")
	}
}

func TestElements(t *testing.T) {
	lines := plain(t, `# Title

Some *text* with `+"`code`"+` and [a link](https://x.dev).

- one
- [x] done

| a | b |
|---|---|
| 1 | 2 |

> [!TIP]
> Be nice.
`, 60)
	for _, want := range []string{
		"Title", "Some text with code and a link (https://x.dev).",
		"• one", "✔", "┌", "│ 1 │ 2 │", "💡 Tip", "┃ Be nice.",
	} {
		if !contains(lines, want) {
			t.Errorf("missing %q in:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	if contains(lines, "[!TIP]") {
		t.Error("alert marker should be hidden")
	}
}

func TestFrontMatterStripped(t *testing.T) {
	lines := plain(t, "---\ntitle: x\n---\n\nbody\n", 40)
	if contains(lines, "title: x") {
		t.Error("front matter rendered")
	}
}

func TestHTMLCenteredHeading(t *testing.T) {
	lines := plain(t, `<h1 align="center">Hello</h1>`, 40)
	for _, l := range lines {
		if strings.Contains(l, "Hello") {
			if idx := strings.Index(l, "Hello"); idx < 10 {
				t.Errorf("expected centered heading, got %q", l)
			}
			return
		}
	}
	t.Error("heading not rendered")
}

func TestHeadingsReported(t *testing.T) {
	doc := Render([]byte("# A\n\ntext\n\n## B\n"), Options{Width: 40, Theme: theme.Dark(),
		Painter: style.Painter{Profile: termenv.Ascii}})
	if len(doc.Headings) != 2 || doc.Headings[1].Text != "B" {
		t.Fatalf("unexpected headings: %+v", doc.Headings)
	}
	if !strings.Contains(doc.Plain[doc.Headings[1].Line], "B") {
		t.Errorf("heading line points at %q", doc.Plain[doc.Headings[1].Line])
	}
}

func TestWrapLongWord(t *testing.T) {
	lines := wrap([]Span{{Text: strings.Repeat("x", 25)}}, 10)
	if len(lines) != 3 || lines[0].Width() != 10 || lines[2].Width() != 5 {
		t.Fatalf("bad hard wrap: %v", lines)
	}
}

func TestAllocate(t *testing.T) {
	got := allocate([]int{5, 50, 50}, 45)
	if got[0] != 5 || got[1]+got[2] != 40 {
		t.Fatalf("allocate = %v", got)
	}
}

func TestMermaidRenderedAndWidthSafe(t *testing.T) {
	md := "```mermaid\nflowchart LR\n  A[Markdown] --> B[Renderer] --> C[Terminal]\n```\n"
	lines := plain(t, md, 80)
	for _, want := range []string{"mermaid", "Markdown", "Renderer", "Terminal", "┌", "▶"} {
		if !contains(lines, want) {
			t.Errorf("missing %q in:\n%s", want, strings.Join(lines, "\n"))
		}
	}

	// Ensure NoMermaid falls back to raw code block.
	doc := Render([]byte(md), Options{
		Width:     80,
		Margin:    2,
		Theme:     theme.Dark(),
		Painter:   style.Painter{Profile: termenv.Ascii},
		NoMermaid: true,
	})
	if !contains(doc.Lines, "flowchart LR") {
		t.Errorf("expected raw source when NoMermaid=true:\n%s", strings.Join(doc.Lines, "\n"))
	}

	// Unsupported mermaid diagram falls back cleanly to raw code block.
	bad := "```mermaid\nsankey-beta\n  A,B,10\n```\n"
	fb := plain(t, bad, 80)
	if !contains(fb, "sankey-beta") {
		t.Errorf("expected fallback code block for unsupported diagram:\n%s", strings.Join(fb, "\n"))
	}
}
