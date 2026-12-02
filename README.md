# inkr

Render Markdown beautifully in your terminal and inside Neovim. `inkr` is
built for READMEs: GitHub-flavored Markdown, alerts, badges, centered HTML
headers, tables, and syntax-highlighted code.

```bash
inkr                      # README in the current directory
inkr docs/guide.md        # a file
inkr ~/src/some-project   # a directory's README
cat CHANGELOG.md | inkr   # stdin
inkr https://github.com/owner/repo/blob/main/README.md
```

## Features

- **GFM**: tables (aligned, wrapped to fit), task lists, strikethrough,
  autolinks, footnotes, and emoji shortcodes such as `:rocket:`
- **GitHub alerts**: `> [!NOTE]`, `[!TIP]`, `[!IMPORTANT]`, `[!WARNING]`, `[!CAUTION]`
- **README HTML**: `<p align="center">`, `<h1>`–`<h6>` (included in heading
  jumps), HTML `<table>`, `<pre><code>`, `<blockquote>`, `<ol>`/`<ul>`/`<dl>`,
  `<details>`/`<summary>`, `<kbd>`, `<sup>`/`<sub>`, `<br>`, `<picture>` dark/light
  sources, `#gh-dark-mode-only` / `#gh-light-mode-only` images, and two-tone
  colored `shields.io` / `badgen.net` badges
- **Math**: display (`$$...$$`, ```` ```math ````) and inline (`$...$`) LaTeX
  rendered with Unicode math symbols, fractions, roots, and scripts
- **Code blocks** highlighted by [chroma](https://github.com/alecthomas/chroma)
  on a shaded panel with no side borders, so copy-paste stays clean
- **Mermaid diagrams** rendered natively as Unicode art: flowcharts, sequence,
  state, class, ER, pie charts, and git graphs (with automatic reflow for narrow
  terminals and code-block fallback for unsupported types)
- **Clickable links** via OSC 8, with the URL shown as text too
- **Dark and light themes** (Catppuccin), auto-detected from the terminal
- **Built-in pager** that re-wraps on resize, with search and heading jumps
- Truecolor / 256 / 16 colors, and plain output when piped

## Install

Requires Go 1.26+ (per `go.mod`). The repo is private, so Go needs to be
allowed to fetch it directly:

```bash
go env -w GOPRIVATE=github.com/Ismat22/*
go install github.com/Ismat22/inkr/cmd/inkr@latest
```

From a checkout:

```bash
go install ./cmd/inkr        # installs to $(go env GOPATH)/bin
# or
make build                   # builds ./bin/inkr (used by the Neovim plugin)
```

## CLI

| Flag | Default | Description |
|------|---------|-------------|
| `-w, --width N` | terminal width, max 100 | total render width |
| `-m, --margin N` | `2` | left/right margin |
| `-t, --theme` | `auto` | `auto`, `dark`, `light` (or `$INKR_THEME`) |
| `--code-theme NAME` | theme's | any chroma style, e.g. `dracula`, `github`, `nord` |
| `--color MODE` | `auto` | `auto`, `always`, `256`, `16`, `never` |
| `-p, --pager MODE` | `auto` | `auto` pages when output is taller than the screen |
| `--no-urls` | | hide link targets |
| `--no-hyperlinks` | | disable OSC 8 links |
| `--no-mermaid` | | render mermaid blocks as plain code |

### Pager keys

| Key | Action |
|-----|--------|
| `j` / `k`, arrows | scroll a line |
| `d` / `u` | half page |
| `f` / `b`, space | full page |
| `g` / `G` | top / bottom |
| `]` / `[`, tab | next / previous heading |
| `/`, `n` / `N` | search, next / previous match |
| `?` | help |
| `q` | quit |

## Neovim

The repo is also a Neovim plugin (Neovim 0.10+). It runs the `inkr` CLI and
shows the colored output in a terminal buffer (`nvim_open_term`), so the
preview looks exactly like the CLI and stays a normal scrollable,
searchable buffer.

With [lazy.nvim](https://github.com/folke/lazy.nvim) — no `build` option is
needed; the repo's root `build.lua` automatically builds (or downloads a
prebuilt release binary) on install and update:

```lua
{
  "Ismat22/inkr", -- private: the machine needs GitHub access (SSH key or `gh auth login`)
  cmd = { "Inkr", "InkrSplit", "InkrFloat", "InkrTab", "InkrToggle", "InkrBuild" },
  keys = {
    { "<leader>mp", "<cmd>InkrToggle<cr>", desc = "Markdown preview (inkr)" },
    { "<leader>ms", "<cmd>InkrSplit<cr>", desc = "Markdown live split (inkr)" },
  },
  opts = {},
}
```

| Command | Description |
|---------|-------------|
| `:Inkr [path]` | preview the current Markdown buffer, a file/dir, or the project README |
| `:InkrSplit [path]` | live side-by-side preview that updates as you type |
| `:InkrFloat [path]` / `:InkrTab [path]` | force a layout |
| `:InkrToggle` | toggle the preview for the current buffer |
| `:InkrBuild` | manually rebuild or download the `inkr` binary |

In the preview, `q`/`<Esc>` closes it and `]]`/`[[` jump between headings.
Run `:checkhealth inkr` to verify the setup.

<details>
<summary>Default options</summary>

```lua
require("inkr").setup({
  cmd = nil,          -- inkr binary; nil = plugin's bin/inkr, then $PATH
  layout = "float",   -- "float" | "vsplit" | "split" | "tab"
  max_width = 100,    -- cap on text width; false = fill the window
  margin = 2,
  live = true,        -- re-render on edit / save / resize / 'background' change
  debounce = 150,     -- ms
  float = { width = 0.8, height = 0.85, border = "rounded" },
  args = {},          -- extra CLI args, e.g. { "--code-theme", "dracula" }
  keys = { close = { "q", "<Esc>" }, next_heading = "]]", prev_heading = "[[" },
})
```

</details>

## Development

```bash
make test     # go test ./...
make demo     # render testdata/sample.md
```

Layout:

```text
cmd/inkr/          CLI entry point
internal/render/   Markdown AST → styled lines (goldmark + chroma)
internal/mermaid/  Mermaid parser & Unicode diagram renderer
internal/pager/    full-screen pager (bubbletea)
internal/theme/    dark / light palettes
internal/style/    styles → ANSI escape sequences (termenv)
lua/inkr/          Neovim plugin
plugin/inkr.lua    Neovim commands
```

> [!TIP]
> `inkr README.md` is a good way to check how this file renders.
