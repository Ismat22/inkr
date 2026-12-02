package render

import (
	"net/url"
	"strings"

	"github.com/Ismat22/inkr/internal/style"
)

// shouldSkipThemeImage honors GitHub's `#gh-dark-mode-only` and
// `#gh-light-mode-only` URL fragments so light/dark duplicate logos don't both render.
func (r *renderer) shouldSkipThemeImage(src string) bool {
	lower := strings.ToLower(src)
	if strings.HasSuffix(lower, "#gh-dark-mode-only") && r.th.Name == "light" {
		return true
	}
	if strings.HasSuffix(lower, "#gh-light-mode-only") && r.th.Name == "dark" {
		return true
	}
	return false
}

type parsedBadge struct {
	label   string
	message string
	color   string
}

// parseBadgeURL detects common shields.io and badgen.net badge URLs and
// extracts their label, status message, and semantic color.
func parseBadgeURL(rawURL string) (parsedBadge, bool) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return parsedBadge{}, false
	}
	host := strings.ToLower(u.Host)
	switch {
	case host == "img.shields.io" || host == "shields.io":
		q := u.Query()
		p := strings.TrimPrefix(u.Path, "/")
		// Static badge: /badge/<label>-<message>-<color> or /badge/<message>-<color>
		if strings.HasPrefix(p, "badge/") {
			spec := strings.TrimPrefix(p, "badge/")
			spec = strings.TrimSuffix(spec, ".svg")
			spec = strings.TrimSuffix(spec, ".png")
			parts := splitShieldsSpec(spec)
			var b parsedBadge
			switch len(parts) {
			case 3:
				b = parsedBadge{label: parts[0], message: parts[1], color: parts[2]}
			case 2:
				b = parsedBadge{message: parts[0], color: parts[1]}
			default:
				if len(parts) > 3 {
					b = parsedBadge{
						label:   strings.Join(parts[:len(parts)-2], "-"),
						message: parts[len(parts)-2],
						color:   parts[len(parts)-1],
					}
				}
			}
			if lbl := q.Get("label"); lbl != "" {
				b.label = lbl
			}
			if msg := q.Get("message"); msg != "" {
				b.message = msg
			}
			if col := q.Get("color"); col != "" {
				b.color = col
			}
			if b.message != "" || b.label != "" {
				return b, true
			}
		}
		// Dynamic shields.io badge with explicit ?color= and optional ?label=
		if col := q.Get("color"); col != "" {
			return parsedBadge{label: q.Get("label"), color: col}, true
		}

	case host == "badgen.net" || host == "flat.badgen.net":
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		// /badge/:subject/:status/:color?
		if len(parts) >= 3 && parts[0] == "badge" {
			lbl, _ := url.PathUnescape(parts[1])
			msg, _ := url.PathUnescape(parts[2])
			col := ""
			if len(parts) >= 4 {
				col = parts[3]
			}
			return parsedBadge{label: lbl, message: msg, color: col}, true
		}
	}
	return parsedBadge{}, false
}

// splitShieldsSpec splits shields.io's single-hyphen delimiters while honoring
// escaped `--` (literal `-`) and `__` / `_` (space).
func splitShieldsSpec(spec string) []string {
	var parts []string
	var cur strings.Builder
	for i := 0; i < len(spec); i++ {
		if spec[i] == '-' {
			if i+1 < len(spec) && spec[i+1] == '-' {
				cur.WriteByte('-')
				i++
				continue
			}
			parts = append(parts, unescapeShieldsPart(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(spec[i])
	}
	parts = append(parts, unescapeShieldsPart(cur.String()))
	return parts
}

func unescapeShieldsPart(s string) string {
	if u, err := url.PathUnescape(s); err == nil {
		s = u
	}
	// shields.io maps single `_` to space and `__` to literal `_`.
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '_' {
			if i+1 < len(s) && s[i+1] == '_' {
				b.WriteByte('_')
				i++
			} else {
				b.WriteByte(' ')
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// badgeColors maps a shields.io/badgen color name or hex code to a (bg, fg)
// pair tailored to the active dark or light theme.
func (r *renderer) badgeColors(name string) (bg, fg string) {
	dark := r.th.Name != "light"
	textOnChip := "#1e1e2e"
	if !dark {
		textOnChip = "#eff1f5"
	}

	c := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "#")))
	// Direct 6-digit hex color
	if len(c) == 6 && isHex(c) {
		return "#" + c, textOnChip
	}

	if dark {
		switch c {
		case "brightgreen", "green", "success":
			return "#a6e3a1", textOnChip
		case "yellowgreen", "yellow", "important":
			return "#f9e2af", textOnChip
		case "orange", "peach":
			return "#fab387", textOnChip
		case "red", "critical":
			return "#f38ba8", textOnChip
		case "blue", "informational":
			return "#89b4fa", textOnChip
		case "cyan", "teal", "skyblue":
			return "#94e2d5", textOnChip
		case "purple", "blueviolet", "violet", "mauve":
			return "#cba6f7", textOnChip
		case "pink", "ff69b4":
			return "#f5c2e7", textOnChip
		case "lightgrey", "lightgray", "grey", "gray", "inactive":
			return "#7f849c", textOnChip
		}
	} else {
		switch c {
		case "brightgreen", "green", "success":
			return "#40a02b", textOnChip
		case "yellowgreen", "yellow", "important":
			return "#df8e1d", textOnChip
		case "orange", "peach":
			return "#fe640b", textOnChip
		case "red", "critical":
			return "#d20f39", textOnChip
		case "blue", "informational":
			return "#1e66f5", textOnChip
		case "cyan", "teal", "skyblue":
			return "#179299", textOnChip
		case "purple", "blueviolet", "violet", "mauve":
			return "#8839ef", textOnChip
		case "pink":
			return "#ea76cb", textOnChip
		case "lightgrey", "lightgray", "grey", "gray", "inactive":
			return "#8c8fa1", textOnChip
		}
	}
	return "", ""
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f')) {
			return false
		}
	}
	return true
}

// renderBadge tries to render src as a two-tone colored badge. Returns true if handled.
func (r *renderer) renderBadge(alt, src string, st style.Style, out *[]Span) bool {
	b, ok := parseBadgeURL(src)
	if !ok {
		return false
	}
	bg, fg := r.badgeColors(b.color)
	if bg == "" {
		return false
	}

	link := st.Link
	if link == "" {
		link = src
	}

	msg := b.message
	if msg == "" {
		msg = alt
	}
	if msg == "" && b.label == "" {
		return false
	}

	if b.label != "" && msg != "" {
		lblSt := st.Merge(r.th.BadgeLbl)
		lblSt.Underline = false
		lblSt.Link = link
		*out = append(*out, Span{Text: nbsp + b.label + nbsp, Style: r.withHTML(lblSt)})

		valSt := st.Merge(style.Style{Fg: fg, Bg: bg, Bold: true})
		valSt.Underline = false
		valSt.Link = link
		*out = append(*out, Span{Text: nbsp + msg + nbsp, Style: r.withHTML(valSt)})
		return true
	}

	text := msg
	if text == "" {
		text = b.label
	}
	valSt := st.Merge(style.Style{Fg: fg, Bg: bg, Bold: true})
	valSt.Underline = false
	valSt.Link = link
	*out = append(*out, Span{Text: nbsp + text + nbsp, Style: r.withHTML(valSt)})
	return true
}
