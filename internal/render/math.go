package render

import (
	"strings"
	"unicode"

	"github.com/Ismat22/inkr/internal/style"
)

var supMap = map[rune]rune{
	'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴',
	'5': '⁵', '6': '⁶', '7': '⁷', '8': '⁸', '9': '⁹',
	'+': '⁺', '-': '⁻', '=': '⁼', '(': '⁽', ')': '⁾',
	'a': 'ᵃ', 'b': 'ᵇ', 'c': 'ᶜ', 'd': 'ᵈ', 'e': 'ᵉ', 'f': 'ᶠ',
	'g': 'ᵍ', 'h': 'ʰ', 'i': 'ⁱ', 'j': 'ʲ', 'k': 'ᵏ', 'l': 'ˡ',
	'm': 'ᵐ', 'n': 'ⁿ', 'o': 'ᵒ', 'p': 'ᵖ', 'r': 'ʳ', 's': 'ˢ',
	't': 'ᵗ', 'u': 'ᵘ', 'v': 'ᵛ', 'w': 'ʷ', 'x': 'ˣ', 'y': 'ʸ', 'z': 'ᶻ',
}

var subMap = map[rune]rune{
	'0': '₀', '1': '₁', '2': '₂', '3': '₃', '4': '₄',
	'5': '₅', '6': '₆', '7': '₇', '8': '₈', '9': '₉',
	'+': '₊', '-': '₋', '=': '₌', '(': '₍', ')': '₎',
	'a': 'ₐ', 'e': 'ₑ', 'h': 'ₕ', 'i': 'ᵢ', 'j': 'ⱼ', 'k': 'ₖ',
	'l': 'ₗ', 'm': 'ₘ', 'n': 'ₙ', 'o': 'ₒ', 'p': 'ₚ', 'r': 'ᵣ',
	's': 'ₛ', 't': 'ₜ', 'u': 'ᵤ', 'v': 'ᵥ', 'x': 'ₓ',
}

// toSuperscript converts ASCII characters with Unicode superscript equivalents.
// If any character lacks a superscript glyph, it falls back to "^" + s when
// fallbackCaret is true, or leaves unmapped runes as-is when false.
func toSuperscript(s string, fallbackCaret bool) string {
	var b strings.Builder
	for _, r := range s {
		if sr, ok := supMap[r]; ok {
			b.WriteRune(sr)
		} else if fallbackCaret {
			return "^(" + s + ")"
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// toSubscript converts ASCII characters with Unicode subscript equivalents.
func toSubscript(s string, fallbackUnderscore bool) string {
	var b strings.Builder
	for _, r := range s {
		if sr, ok := subMap[r]; ok {
			b.WriteRune(sr)
		} else if fallbackUnderscore {
			return "_(" + s + ")"
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

var latexSymbols = map[string]string{
	// Greek lowercase
	"alpha": "α", "beta": "β", "gamma": "γ", "delta": "δ", "epsilon": "ε",
	"varepsilon": "ε", "zeta": "ζ", "eta": "η", "theta": "θ", "vartheta": "ϑ",
	"iota": "ι", "kappa": "κ", "lambda": "λ", "mu": "μ", "nu": "ν",
	"xi": "ξ", "pi": "π", "varpi": "ϖ", "rho": "ρ", "sigma": "σ",
	"tau": "τ", "upsilon": "υ", "phi": "φ", "varphi": "ϕ", "chi": "χ",
	"psi": "ψ", "omega": "ω",
	// Greek uppercase
	"Gamma": "Γ", "Delta": "Δ", "Theta": "Θ", "Lambda": "Λ", "Xi": "Ξ",
	"Pi": "Π", "Sigma": "Σ", "Upsilon": "Υ", "Phi": "Φ", "Psi": "Ψ", "Omega": "Ω",
	// Operators & relations
	"times": "×", "cdot": "·", "div": "÷", "pm": "±", "mp": "∓",
	"le": "≤", "leq": "≤", "ge": "≥", "geq": "≥", "ne": "≠", "neq": "≠",
	"approx": "≈", "equiv": "≡", "sim": "∼", "simeq": "≃", "cong": "≅",
	"propto": "∝", "ll": "≪", "gg": "≫",
	// Calculus & big operators
	"sum": "∑", "prod": "∏", "int": "∫", "iint": "∬", "oint": "∮",
	"partial": "∂", "nabla": "∇", "infty": "∞", "deg": "°", "prime": "′",
	// Logic & sets
	"forall": "∀", "exists": "∃", "nexists": "∄", "neg": "¬", "lnot": "¬",
	"land": "∧", "wedge": "∧", "lor": "∨", "vee": "∨",
	"in": "∈", "notin": "∉", "ni": "∋", "subset": "⊂", "supset": "⊃",
	"subseteq": "⊆", "supseteq": "⊇", "cup": "∪", "cap": "∩",
	"emptyset": "∅", "varnothing": "∅", "setminus": "∖",
	// Arrows
	"to": "→", "rightarrow": "→", "leftarrow": "←", "leftrightarrow": "↔",
	"Rightarrow": "⇒", "Leftarrow": "⇐", "Leftrightarrow": "⇔", "iff": "⇔",
	"implies": "⇒", "mapsto": "↦", "uparrow": "↑", "downarrow": "↓",
	// Dots & misc
	"ldots": "…", "cdots": "⋯", "vdots": "⋮", "ddots": "⋱", "dots": "…",
	"star": "⋆", "circ": "∘", "bullet": "•", "oplus": "⊕", "otimes": "⊗",
	"perp": "⊥", "parallel": "∥", "angle": "∠", "triangle": "△",
	"langle": "⟨", "rangle": "⟩", "lceil": "⌈", "rceil": "⌉",
	"lfloor": "⌊", "rfloor": "⌋",
	"quad": "  ", "qquad": "    ", ",": " ", ";": " ", "!": "", " ": " ",
	"{": "{", "}": "}", "%": "%", "$": "$", "&": "&", "_": "_", "#": "#",
	"left": "", "right": "", "big": "", "Big": "", "bigg": "", "Bigg": "",
}

var latexTextFuncs = map[string]bool{
	"sin": true, "cos": true, "tan": true, "cot": true, "sec": true, "csc": true,
	"arcsin": true, "arccos": true, "arctan": true, "sinh": true, "cosh": true, "tanh": true,
	"log": true, "ln": true, "exp": true, "lim": true, "min": true, "max": true,
	"sup": true, "inf": true, "det": true, "dim": true, "ker": true, "gcd": true,
	"arg": true, "deg": true, "mod": true, "Pr": true,
}

// formatMath converts common LaTeX math notation into clean Unicode math text.
func formatMath(expr string) string {
	expr = strings.TrimSpace(expr)
	var b strings.Builder
	i := 0
	for i < len(expr) {
		ch := expr[i]
		switch ch {
		case '\\':
			i++
			if i >= len(expr) {
				break
			}
			// Line break `\\` inside aligned math
			if expr[i] == '\\' {
				b.WriteByte('\n')
				i++
				continue
			}
			// Single-character escaped symbol like `\,`, `\{`, `\%`
			if !unicode.IsLetter(rune(expr[i])) {
				cmd := expr[i : i+1]
				i++
				if sym, ok := latexSymbols[cmd]; ok {
					b.WriteString(sym)
				} else {
					b.WriteString(cmd)
				}
				continue
			}
			start := i
			for i < len(expr) && unicode.IsLetter(rune(expr[i])) {
				i++
			}
			cmd := expr[start:i]
			switch cmd {
			case "frac", "dfrac", "tfrac":
				num, next := readMathArg(expr, i)
				den, next2 := readMathArg(expr, next)
				i = next2
				b.WriteString("(" + formatMath(num) + ")/(" + formatMath(den) + ")")
			case "sqrt":
				// Optional root index `[n]`
				root := ""
				j := skipSpaces(expr, i)
				if j < len(expr) && expr[j] == '[' {
					if end := strings.IndexByte(expr[j+1:], ']'); end >= 0 {
						root = toSuperscript(strings.TrimSpace(expr[j+1:j+1+end]), false)
						i = j + 1 + end + 1
					}
				}
				arg, next := readMathArg(expr, i)
				i = next
				farg := formatMath(arg)
				if len([]rune(farg)) <= 1 {
					b.WriteString(root + "√" + farg)
				} else {
					b.WriteString(root + "√(" + farg + ")")
				}
			case "text", "textrm", "textbf", "textit", "mathrm", "mathbf", "mathit", "mathsf", "mathtt", "operatorname":
				arg, next := readMathArg(expr, i)
				i = next
				b.WriteString(arg)
			case "mathbb":
				arg, next := readMathArg(expr, i)
				i = next
				b.WriteString(toBlackboard(arg))
			case "hat", "bar", "vec", "tilde", "overline":
				arg, next := readMathArg(expr, i)
				i = next
				b.WriteString(formatMath(arg))
				switch cmd {
				case "hat":
					b.WriteRune('\u0302')
				case "bar", "overline":
					b.WriteRune('\u0304')
				case "vec":
					b.WriteRune('\u20d7')
				case "tilde":
					b.WriteRune('\u0303')
				}
			case "begin", "end":
				// Skip environment name e.g. `\begin{aligned}`
				_, next := readMathArg(expr, i)
				i = next
			default:
				if sym, ok := latexSymbols[cmd]; ok {
					b.WriteString(sym)
				} else if latexTextFuncs[cmd] {
					b.WriteString(cmd)
				} else {
					b.WriteString(cmd)
				}
			}

		case '^':
			i++
			arg, next := readMathArg(expr, i)
			i = next
			b.WriteString(toSuperscript(formatMath(arg), true))

		case '_':
			i++
			arg, next := readMathArg(expr, i)
			i = next
			b.WriteString(toSubscript(formatMath(arg), true))

		case '{', '}':
			i++

		case '&':
			b.WriteByte(' ')
			i++

		default:
			b.WriteByte(ch)
			i++
		}
	}
	return collapseMathSpaces(b.String())
}

func skipSpaces(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

func readMathArg(s string, i int) (string, int) {
	i = skipSpaces(s, i)
	if i >= len(s) {
		return "", i
	}
	if s[i] == '{' {
		depth := 0
		start := i + 1
		for j := i; j < len(s); j++ {
			if s[j] == '{' {
				depth++
			} else if s[j] == '}' {
				depth--
				if depth == 0 {
					return s[start:j], j + 1
				}
			}
		}
		return s[start:], len(s)
	}
	// Single token: either a backslash command or a single UTF-8 rune.
	if s[i] == '\\' {
		j := i + 1
		for j < len(s) && unicode.IsLetter(rune(s[j])) {
			j++
		}
		if j == i+1 && j < len(s) {
			j++
		}
		return s[i:j], j
	}
	return s[i : i+1], i + 1
}

func toBlackboard(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case 'R':
			b.WriteRune('ℝ')
		case 'N':
			b.WriteRune('ℕ')
		case 'Z':
			b.WriteRune('ℤ')
		case 'Q':
			b.WriteRune('ℚ')
		case 'C':
			b.WriteRune('ℂ')
		case 'E':
			b.WriteRune('𝔼')
		case 'P':
			b.WriteRune('ℙ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func collapseMathSpaces(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(wsRe.ReplaceAllString(l, " "))
	}
	return strings.Join(lines, "\n")
}

// mathBlock renders a display math block (`$$...$$` or ```math) as a centered
// Unicode math expression inside a subtle shaded panel.
func (r *renderer) mathBlock(raw string, width int) []Line {
	formatted := strings.TrimSpace(formatMath(raw))
	if formatted == "" {
		return nil
	}
	bg := r.th.CodeBg
	base := style.Style{Bg: bg}
	mathSt := base.Merge(r.th.Math)

	const padX = 2
	inner := max(width-2*padX, 4)
	padSpan := Span{Text: strings.Repeat(" ", padX), Style: base}

	label := r.th.CodeLabel
	label.Bg = bg
	top := alignRight(Line{{Text: "math  ", Style: label}}, width)
	if len(top) > 1 {
		top[0].Style = base
	}
	out := []Line{pad(top, width, base)}

	for _, rawLine := range strings.Split(formatted, "\n") {
		rawLine = strings.TrimSpace(rawLine)
		if rawLine == "" {
			out = append(out, pad(Line{}, width, base))
			continue
		}
		for _, wl := range wrap([]Span{{Text: rawLine, Style: mathSt}}, inner) {
			cl := center(wl, inner)
			if len(cl) > 0 && cl[0].Style == (style.Style{}) {
				cl[0].Style = base
			}
			row := append(Line{padSpan}, cl...)
			out = append(out, pad(row, width, base))
		}
	}
	out = append(out, pad(Line{}, width, base))
	return out
}

// splitInlineMath splits text on GitHub-style `$...$` inline math spans while
// leaving currency amounts like `$5 and $10` untouched.
func splitInlineMath(text string) []struct {
	text   string
	isMath bool
} {
	if !strings.Contains(text, "$") {
		return []struct {
			text   string
			isMath bool
		}{{text: text}}
	}
	var out []struct {
		text   string
		isMath bool
	}
	plainStart := 0
	for i := 0; i < len(text); i++ {
		if text[i] != '$' {
			continue
		}
		// Skip escaped `\$` or `$$`
		if i > 0 && text[i-1] == '\\' {
			continue
		}
		if i+1 >= len(text) || text[i+1] == '$' || text[i+1] == ' ' || text[i+1] == '\t' {
			continue
		}
		// Find matching closing `$`
		closeIdx := -1
		for j := i + 1; j < len(text); j++ {
			if text[j] == '$' && text[j-1] != '\\' {
				if text[j-1] == ' ' || text[j-1] == '\t' {
					break
				}
				// Currency guard: closing `$` followed immediately by a digit (e.g., `$5 and $10`)
				if j+1 < len(text) && text[j+1] >= '0' && text[j+1] <= '9' {
					break
				}
				closeIdx = j
				break
			}
		}
		if closeIdx < 0 {
			continue
		}
		expr := text[i+1 : closeIdx]
		// Additional currency guard: pure numbers like `$5$` aren't math unless they contain letters/operators.
		if isPureCurrency(expr) {
			continue
		}
		if i > plainStart {
			out = append(out, struct {
				text   string
				isMath bool
			}{text: text[plainStart:i]})
		}
		out = append(out, struct {
			text   string
			isMath bool
		}{text: formatMath(expr), isMath: true})
		i = closeIdx
		plainStart = closeIdx + 1
	}
	if plainStart < len(text) {
		out = append(out, struct {
			text   string
			isMath bool
		}{text: text[plainStart:]})
	}
	return out
}

func isPureCurrency(s string) bool {
	hasDigit := false
	for _, r := range s {
		if unicode.IsDigit(r) {
			hasDigit = true
			continue
		}
		if r == '.' || r == ',' {
			continue
		}
		return false
	}
	return hasDigit
}
