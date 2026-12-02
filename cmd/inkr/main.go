// Command inkr renders Markdown (READMEs especially) in the terminal.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/muesli/termenv"
	"golang.org/x/term"

	"github.com/Ismat22/inkr/internal/pager"
	"github.com/Ismat22/inkr/internal/render"
	"github.com/Ismat22/inkr/internal/style"
	"github.com/Ismat22/inkr/internal/theme"
)

var version = "0.1.0"

const usage = `inkr — render Markdown beautifully in your terminal

Usage:
  inkr [flags] [FILE | DIR | URL | -]

With no argument, inkr reads stdin if it is piped, otherwise it looks for a
README in the current directory. A directory argument finds its README.

Flags:
  -w, --width N         total width in columns (default: terminal width, max 100)
  -m, --margin N        left/right margin (default 2)
  -t, --theme NAME      auto | dark | light (default auto, or $INKR_THEME)
      --code-theme NAME chroma style for code blocks (e.g. dracula, github)
      --color MODE      auto | always | 256 | 16 | never (default auto)
  -p, --pager MODE      auto | always | never (default auto)
      --no-urls         don't print link targets after link text
      --no-hyperlinks   don't emit OSC 8 clickable links
      --no-mermaid      render mermaid blocks as plain code instead of diagrams
  -v, --version         print version

Pager keys: j/k scroll, d/u half page, f/b page, g/G top/bottom,
[ / ] previous/next heading, / search, n/N next/prev match, q quit.
`

type config struct {
	width, margin                         int
	theme, codeTheme                      string
	color, pager                          string
	noURLs, noLinks, noMermaid, showVersn bool
	emitHeadings                          bool
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "inkr:", err)
		os.Exit(1)
	}
}

func parseArgs(args []string) (config, []string, error) {
	var c config
	fs := flag.NewFlagSet("inkr", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	for _, name := range []string{"w", "width"} {
		fs.IntVar(&c.width, name, 0, "")
	}
	for _, name := range []string{"m", "margin"} {
		fs.IntVar(&c.margin, name, 2, "")
	}
	for _, name := range []string{"t", "theme"} {
		fs.StringVar(&c.theme, name, os.Getenv("INKR_THEME"), "")
	}
	for _, name := range []string{"p", "pager"} {
		fs.StringVar(&c.pager, name, "auto", "")
	}
	for _, name := range []string{"v", "version"} {
		fs.BoolVar(&c.showVersn, name, false, "")
	}
	fs.StringVar(&c.codeTheme, "code-theme", "", "")
	fs.StringVar(&c.color, "color", "auto", "")
	fs.BoolVar(&c.noURLs, "no-urls", false, "")
	fs.BoolVar(&c.noLinks, "no-hyperlinks", false, "")
	fs.BoolVar(&c.noMermaid, "no-mermaid", false, "")
	fs.BoolVar(&c.emitHeadings, "emit-headings", false, "") // JSON on stderr, for editor plugins

	// Allow flags before and after the positional argument.
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Print(usage)
				os.Exit(0)
			}
			return c, nil, fmt.Errorf("%v\n\n%s", err, usage)
		}
		rest := fs.Args()
		if len(rest) == 0 {
			break
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
	if len(pos) > 1 {
		return c, nil, fmt.Errorf("expected at most one input, got %d", len(pos))
	}
	return c, pos, nil
}

func run() error {
	c, pos, err := parseArgs(os.Args[1:])
	if err != nil {
		return err
	}
	if c.showVersn {
		fmt.Println("inkr", version)
		return nil
	}

	arg := ""
	if len(pos) == 1 {
		arg = pos[0]
	}
	name, src, err := load(arg)
	if err != nil {
		return err
	}

	out := termenv.NewOutput(os.Stdout)
	stdoutTTY := term.IsTerminal(int(os.Stdout.Fd()))
	termW, termH := 80, 24
	if stdoutTTY {
		if w, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil {
			termW, termH = w, h
		}
	}

	var profile termenv.Profile
	switch c.color {
	case "auto":
		profile = termenv.Ascii
		if stdoutTTY {
			profile = out.EnvColorProfile()
		}
	case "always", "truecolor":
		profile = termenv.TrueColor
	case "256":
		profile = termenv.ANSI256
	case "16":
		profile = termenv.ANSI
	case "never":
		profile = termenv.Ascii
	default:
		return fmt.Errorf("unknown --color %q", c.color)
	}

	th := theme.Dark()
	switch c.theme {
	case "", "auto":
		if stdoutTTY && profile != termenv.Ascii && !out.HasDarkBackground() {
			th = theme.Light()
		}
	case "dark":
	case "light":
		th = theme.Light()
	default:
		return fmt.Errorf("unknown --theme %q", c.theme)
	}
	if c.codeTheme != "" {
		th.CodeTheme = c.codeTheme
		th.CodeBg = "" // use the chosen style's own background
	}

	maxWidth := c.width
	if maxWidth <= 0 {
		maxWidth = min(termW, 100)
	}

	opts := render.Options{
		Margin:    c.margin,
		Theme:     th,
		Painter:   style.Painter{Profile: profile, Hyperlinks: !c.noLinks},
		ShowURLs:  !c.noURLs,
		NoMermaid: c.noMermaid,
	}
	renderAt := func(w int) *render.Doc {
		o := opts
		o.Width = w
		return render.Render(src, o)
	}

	doc := renderAt(maxWidth)
	usePager := false
	switch c.pager {
	case "always":
		usePager = stdoutTTY
	case "auto":
		usePager = stdoutTTY && len(doc.Lines) > termH
	case "never":
	default:
		return fmt.Errorf("unknown --pager %q", c.pager)
	}
	if usePager {
		limit := maxWidth
		if c.width <= 0 {
			limit = 100 // follow the terminal as it resizes, up to 100
		}
		return pager.Run(name, limit, th.Bullet.Fg, renderAt)
	}
	if c.emitHeadings {
		hs := doc.Headings
		if hs == nil {
			hs = []render.Heading{}
		}
		if err := json.NewEncoder(os.Stderr).Encode(hs); err != nil {
			return err
		}
	}
	_, err = io.WriteString(os.Stdout, doc.String())
	return err
}

// load resolves the input argument to a display name and its contents.
func load(arg string) (string, []byte, error) {
	switch {
	case arg == "-":
		b, err := io.ReadAll(os.Stdin)
		return "stdin", b, err
	case arg == "":
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			b, err := io.ReadAll(os.Stdin)
			return "stdin", b, err
		}
		return loadFile(".")
	case strings.HasPrefix(arg, "http://") || strings.HasPrefix(arg, "https://"):
		return fetch(arg)
	default:
		return loadFile(arg)
	}
}

func loadFile(p string) (string, []byte, error) {
	fi, err := os.Stat(p)
	if err != nil {
		return "", nil, err
	}
	if fi.IsDir() {
		readme, err := findReadme(p)
		if err != nil {
			return "", nil, err
		}
		p = readme
	}
	b, err := os.ReadFile(p)
	return p, b, err
}

// findReadme picks the most README-like file in dir.
func findReadme(dir string) (string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	rank := map[string]int{".md": 0, ".markdown": 1, ".mdown": 2, ".mkd": 3, "": 4, ".txt": 5, ".rst": 6}
	var candidates []string
	for _, e := range entries {
		n := strings.ToLower(e.Name())
		if e.IsDir() || !strings.HasPrefix(n, "readme") {
			continue
		}
		if _, ok := rank[filepath.Ext(n)]; ok && strings.TrimSuffix(n, filepath.Ext(n)) == "readme" {
			candidates = append(candidates, e.Name())
		}
	}
	if len(candidates) == 0 {
		abs, _ := filepath.Abs(dir)
		return "", fmt.Errorf("no README found in %s", abs)
	}
	sort.Slice(candidates, func(i, j int) bool {
		return rank[strings.ToLower(filepath.Ext(candidates[i]))] < rank[strings.ToLower(filepath.Ext(candidates[j]))]
	})
	return filepath.Join(dir, candidates[0]), nil
}

// fetch downloads Markdown over HTTP. GitHub "blob" URLs are rewritten to
// their raw form so you can paste a link straight from the browser.
func fetch(raw string) (string, []byte, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", nil, err
	}
	if u.Host == "github.com" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) > 3 && parts[2] == "blob" {
			u.Host = "raw.githubusercontent.com"
			u.Path = "/" + strings.Join(append(parts[:2], parts[3:]...), "/")
		}
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(u.String())
	if err != nil {
		return "", nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, fmt.Errorf("GET %s: %s", u, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	return raw, b, err
}
