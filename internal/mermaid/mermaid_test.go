package mermaid

import (
	"errors"
	"strings"
	"testing"
)

func TestFlowchartTD(t *testing.T) {
	src := `
flowchart TD
    A[Start] --> B{Valid?}
    B -->|Yes| C[(Database)]
    B -->|No| D([Error])
    C --> E((Done))
`
	c, err := Render(src, 80)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := c.String()
	for _, want := range []string{"Start", "Valid?", "Yes", "No", "Database", "Error", "Done", "▼", "◇", "╞"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestFlowchartLRAndAutoReflow(t *testing.T) {
	src := `
flowchart LR
    A[Input Markdown] --> B[Goldmark Parser] --> C[AST Renderer] --> D[Terminal Output]
`
	wide, err := Render(src, 100)
	if err != nil {
		t.Fatalf("wide render failed: %v", err)
	}
	if !strings.Contains(wide.String(), "▶") {
		t.Errorf("expected horizontal arrows in wide render:\n%s", wide.String())
	}

	// Narrow width should auto-reflow LR -> TD so it fits much better.
	narrow, err := Render(src, 35)
	if err != nil {
		t.Fatalf("narrow render failed: %v", err)
	}
	if narrow.Width >= wide.Width {
		t.Errorf("expected narrow reflow (%d) to be narrower than wide (%d):\n%s", narrow.Width, wide.Width, narrow.String())
	}
	if !strings.Contains(narrow.String(), "▼") {
		t.Errorf("expected vertical arrows after auto-reflow:\n%s", narrow.String())
	}
}

func TestFlowchartSubgraphCycleAndStyles(t *testing.T) {
	src := `
---
title: Pipeline Flow
---
graph TD
    %% comment line
    subgraph Ingestion
        A[Read] --> B[Parse]
    end
    B -.->|retry| A
    B ==> C[[Process]]
    C & A --> D{{Finish}}
    style A fill:#f9f
    classDef hi stroke:#f00
`
	c, err := Render(src, 80)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := c.String()
	for _, want := range []string{"Pipeline Flow", "Ingestion", "Read", "Parse", "Process", "Finish", "retry"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestFlowchartBTAndRL(t *testing.T) {
	for _, dir := range []string{"BT", "RL"} {
		src := "flowchart " + dir + "\nA[One] --> B[Two]\n"
		c, err := Render(src, 80)
		if err != nil {
			t.Fatalf("dir %s failed: %v", dir, err)
		}
		out := c.String()
		if !strings.Contains(out, "One") || !strings.Contains(out, "Two") {
			t.Errorf("dir %s missing nodes:\n%s", dir, out)
		}
	}
}

func TestSequenceDiagram(t *testing.T) {
	src := `
sequenceDiagram
    autonumber
    actor U as User
    participant A as API Server
    participant D as DB
    U->>+A: GET /items
    A->>A: Validate token
    alt Cache hit
        A-->>U: 200 Cached
    else Cache miss
        A->>+D: SELECT * FROM items
        D-->>-A: rows
        Note over A,D: Populate cache
        A-->>-U: 200 OK
    end
`
	c, err := Render(src, 80)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := c.String()
	for _, want := range []string{
		"User", "API Server", "DB",
		"1. GET /items", "2. Validate token",
		"[alt Cache hit]", "[else Cache miss]",
		"Populate cache", "200 OK", "▶", "◀",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestStateDiagram(t *testing.T) {
	src := `
stateDiagram-v2
    [*] --> Idle
    Idle --> Running : start
    state Running {
        [*] --> Active
        Active --> Paused : pause
        Paused --> Active : resume
    }
    Running --> [*] : stop
`
	c, err := Render(src, 80)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := c.String()
	for _, want := range []string{"●", "◉", "Idle", "Running", "Active", "Paused", "start", "pause"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestClassDiagram(t *testing.T) {
	src := `
classDiagram
    class Animal {
        <<abstract>>
        +String name
        +speak() void
    }
    class Dog {
        +fetch() void
    }
    Animal <|-- Dog : extends
`
	c, err := Render(src, 80)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := c.String()
	for _, want := range []string{"<<abstract>>", "Animal", "+String name", "+speak() void", "Dog", "+fetch() void", "extends"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestERDiagram(t *testing.T) {
	src := `
erDiagram
    CUSTOMER ||--o{ ORDER : places
    CUSTOMER {
        int id PK
        string email UK
    }
    ORDER {
        int id PK
        int customer_id FK
    }
`
	c, err := Render(src, 80)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := c.String()
	for _, want := range []string{"CUSTOMER", "ORDER", "int id PK", "string email UK", "places", "0..*"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestPieChart(t *testing.T) {
	src := `
pie showData
    title Languages
    "Go" : 65
    "Lua" : 25
    "Shell" : 10
`
	c, err := Render(src, 60)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := c.String()
	for _, want := range []string{"Languages", "Go", "Lua", "Shell", "65.0%", "25.0%", "10.0%", "█"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if c.Width > 60 {
		t.Errorf("pie chart width %d exceeded 60:\n%s", c.Width, out)
	}
}

func TestGitGraph(t *testing.T) {
	src := `
gitGraph
    commit id: "init"
    branch feat
    checkout feat
    commit id: "add mermaid"
    checkout main
    commit id: "docs"
    merge feat tag: "v0.2.0"
`
	c, err := Render(src, 60)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := c.String()
	for _, want := range []string{"main", "feat", "init", "add mermaid", "docs", "(v0.2.0)", "●", "◉"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestUnsupportedFallback(t *testing.T) {
	_, err := Render("unknownDiagram\n  foo bar", 80)
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("expected ErrUnsupported, got %v", err)
	}
	_, err = Render("", 80)
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("expected ErrUnsupported for empty input, got %v", err)
	}
}

func TestSequenceRectColors(t *testing.T) {
	src := `
sequenceDiagram
    participant SPA as Sanctum SPA
    participant API as EPIS Portal
    rect rgb(238, 250, 240)
        Note over SPA,API: Sanctum Cookie-Based Flow
        SPA->>API: GET /sanctum/csrf-cookie
        rect rgba(191, 223, 255, 0.2)
            API-->>SPA: 204 No Content
        end
    end
`
	c, err := Render(src, 80)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := c.String()
	if strings.Contains(out, "[rect ") || strings.Contains(out, "rgb(") || strings.Contains(out, "rgba(") {
		t.Errorf("raw rect color syntax leaked into output:\n%s", out)
	}
	for _, want := range []string{"Sanctum SPA", "EPIS Portal", "Sanctum Cookie-Based Flow", "GET /sanctum/csrf-cookie", "204 No Content"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	var outerBg, innerBg, outerFg, innerFg int
	for y := 0; y < c.Height; y++ {
		for x := 0; x < c.Width; x++ {
			cell := c.Cells[y][x]
			switch cell.BgTint {
			case "#eefaf0":
				outerBg++
			case "#bfdfff":
				innerBg++
			}
			switch cell.FgTint {
			case "#eefaf0":
				outerFg++
			case "#bfdfff":
				innerFg++
			}
		}
	}
	if outerBg == 0 || innerBg == 0 || outerFg == 0 || innerFg == 0 {
		t.Errorf("expected both outer and inner rect tints (outerBg=%d innerBg=%d outerFg=%d innerFg=%d)", outerBg, innerBg, outerFg, innerFg)
	}
}

func TestParseRectColor(t *testing.T) {
	cases := []struct {
		in       string
		wantHex  string
		wantRest string
		wantOK   bool
	}{
		{"rgb(238, 250, 240)", "#eefaf0", "", true},
		{"rgba(191, 223, 255, .15)", "#bfdfff", "", true},
		{"RGB(255 0 128 / 50%)", "#ff0080", "", true},
		{"#abc", "#aabbcc", "", true},
		{"#123456", "#123456", "", true},
		{"lightblue", "#add8e6", "", true},
		{"rgb(238, 250, 240) Auth Flow", "#eefaf0", "Auth Flow", true},
		{"not-a-color", "", "not-a-color", false},
	}
	for _, tc := range cases {
		gotHex, gotRest, gotOK := parseRectColor(tc.in)
		if gotHex != tc.wantHex || gotRest != tc.wantRest || gotOK != tc.wantOK {
			t.Errorf("parseRectColor(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.in, gotHex, gotRest, gotOK, tc.wantHex, tc.wantRest, tc.wantOK)
		}
	}
}
