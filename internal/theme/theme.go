// Package theme holds the color palettes used by the renderer.
package theme

import "github.com/Ismat22/inkr/internal/style"

type S = style.Style

// Alert is the styling for a GitHub-style admonition (> [!NOTE]).
type Alert struct {
	Icon  string
	Title string
	Color string
}

// Theme maps every Markdown element to a style.
type Theme struct {
	Name string

	Text  S
	Muted S

	H1, H2, H3, H4, H5, H6 S
	HeadingRule            S

	Link      S
	LinkURL   S
	Code      S // inline code
	CodeTheme string
	CodeLabel S
	CodeBg    string // fallback when the chroma style has no background

	Quote    S
	QuoteBar S
	Rule     S
	Bullet   S
	Number   S
	TaskDone S
	TaskTodo S
	Image    S
	Footnote S
	Table    S // borders
	TableHdr S
	Emph     S
	Strong   S
	Strike   S
	Kbd      S
	Summary  S

	Alerts map[string]Alert
}

func alerts(note, tip, important, warning, caution string) map[string]Alert {
	return map[string]Alert{
		"NOTE":      {Icon: "ℹ", Title: "Note", Color: note},
		"TIP":       {Icon: "💡", Title: "Tip", Color: tip},
		"IMPORTANT": {Icon: "❢", Title: "Important", Color: important},
		"WARNING":   {Icon: "⚠", Title: "Warning", Color: warning},
		"CAUTION":   {Icon: "⛔", Title: "Caution", Color: caution},
	}
}

// Dark is based on the Catppuccin Mocha palette.
func Dark() Theme {
	const (
		base     = "#1e1e2e"
		surface0 = "#313244"
		surface1 = "#45475a"
		overlay1 = "#7f849c"
		subtext0 = "#a6adc8"
		mauve    = "#cba6f7"
		blue     = "#89b4fa"
		teal     = "#94e2d5"
		yellow   = "#f9e2af"
		peach    = "#fab387"
		green    = "#a6e3a1"
		red      = "#f38ba8"
		pink     = "#f5c2e7"
		sky      = "#89dceb"
	)
	return Theme{
		Name:        "dark",
		Muted:       S{Fg: overlay1},
		H1:          S{Fg: base, Bg: mauve, Bold: true},
		H2:          S{Fg: blue, Bold: true},
		H3:          S{Fg: teal, Bold: true},
		H4:          S{Fg: yellow, Bold: true},
		H5:          S{Fg: peach, Bold: true},
		H6:          S{Fg: overlay1, Bold: true},
		HeadingRule: S{Fg: surface1},
		Link:        S{Fg: blue, Underline: true},
		LinkURL:     S{Fg: overlay1},
		Code:        S{Fg: pink, Bg: surface0},
		CodeTheme:   "catppuccin-mocha",
		CodeLabel:   S{Fg: overlay1, Italic: true},
		CodeBg:      "#181825",
		Quote:       S{Fg: subtext0, Italic: true},
		QuoteBar:    S{Fg: surface1},
		Rule:        S{Fg: surface1},
		Bullet:      S{Fg: mauve},
		Number:      S{Fg: mauve},
		TaskDone:    S{Fg: green},
		TaskTodo:    S{Fg: overlay1},
		Image:       S{Fg: sky, Bg: surface0},
		Footnote:    S{Fg: mauve},
		Table:       S{Fg: surface1},
		TableHdr:    S{Fg: blue, Bold: true},
		Emph:        S{Italic: true},
		Strong:      S{Bold: true},
		Strike:      S{Strike: true, Faint: true},
		Kbd:         S{Fg: yellow, Bg: surface0, Bold: true},
		Summary:     S{Fg: blue, Bold: true},
		Alerts:      alerts(blue, green, mauve, yellow, red),
	}
}

// Light is based on the Catppuccin Latte palette.
func Light() Theme {
	const (
		base     = "#eff1f5"
		surface0 = "#ccd0da"
		surface1 = "#bcc0cc"
		overlay1 = "#8c8fa1"
		subtext0 = "#6c6f85"
		mauve    = "#8839ef"
		blue     = "#1e66f5"
		teal     = "#179299"
		yellow   = "#df8e1d"
		peach    = "#fe640b"
		green    = "#40a02b"
		red      = "#d20f39"
		pink     = "#ea76cb"
		sky      = "#04a5e5"
	)
	return Theme{
		Name:        "light",
		Muted:       S{Fg: overlay1},
		H1:          S{Fg: base, Bg: mauve, Bold: true},
		H2:          S{Fg: blue, Bold: true},
		H3:          S{Fg: teal, Bold: true},
		H4:          S{Fg: yellow, Bold: true},
		H5:          S{Fg: peach, Bold: true},
		H6:          S{Fg: overlay1, Bold: true},
		HeadingRule: S{Fg: surface1},
		Link:        S{Fg: blue, Underline: true},
		LinkURL:     S{Fg: overlay1},
		Code:        S{Fg: red, Bg: "#e6e9ef"},
		CodeTheme:   "catppuccin-latte",
		CodeLabel:   S{Fg: overlay1, Italic: true},
		CodeBg:      "#e6e9ef",
		Quote:       S{Fg: subtext0, Italic: true},
		QuoteBar:    S{Fg: surface1},
		Rule:        S{Fg: surface1},
		Bullet:      S{Fg: mauve},
		Number:      S{Fg: mauve},
		TaskDone:    S{Fg: green},
		TaskTodo:    S{Fg: overlay1},
		Image:       S{Fg: sky, Bg: surface0},
		Footnote:    S{Fg: mauve},
		Table:       S{Fg: surface1},
		TableHdr:    S{Fg: blue, Bold: true},
		Emph:        S{Italic: true},
		Strong:      S{Bold: true},
		Strike:      S{Strike: true, Faint: true},
		Kbd:         S{Fg: peach, Bg: surface0, Bold: true},
		Summary:     S{Fg: blue, Bold: true},
		Alerts:      alerts(blue, green, mauve, yellow, red),
	}
}

// ByName returns the named theme, defaulting to dark.
func ByName(name string) Theme {
	if name == "light" {
		return Light()
	}
	return Dark()
}
