package mermaid

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type pieSlice struct {
	label string
	value float64
}

var eighthBlocks = []rune{' ', '▏', '▎', '▍', '▌', '▋', '▊', '▉', '█'}

// renderPie parses Mermaid `pie` charts and renders them as a horizontal
// proportional bar chart with colored slices and percentages.
func renderPie(lines []string, fmTitle string, maxWidth int) (*Canvas, error) {
	title := fmTitle
	showData := false

	header := strings.TrimSpace(lines[0])
	rest := strings.TrimSpace(header[len("pie"):])
	for rest != "" {
		low := strings.ToLower(rest)
		switch {
		case strings.HasPrefix(low, "showdata"):
			showData = true
			rest = strings.TrimSpace(rest[len("showdata"):])
		case strings.HasPrefix(low, "title "):
			title = unquote(strings.TrimSpace(rest[len("title "):]))
			rest = ""
		default:
			rest = ""
		}
	}

	var slices []pieSlice
	total := 0.0
	for _, raw := range lines[1:] {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		low := strings.ToLower(line)
		if strings.HasPrefix(low, "title ") {
			title = unquote(strings.TrimSpace(line[len("title "):]))
			continue
		}
		if low == "showdata" {
			showData = true
			continue
		}
		colon := strings.LastIndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		lbl := unquote(strings.TrimSpace(line[:colon]))
		valStr := strings.TrimSpace(line[colon+1:])
		v, err := strconv.ParseFloat(valStr, 64)
		if err != nil || v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		slices = append(slices, pieSlice{label: lbl, value: v})
		total += v
	}

	if len(slices) == 0 || total <= 0 {
		return nil, ErrUnsupported
	}

	// Format right-hand stat column (" 42.5%" or " 42.5% (120)")
	stats := make([]string, len(slices))
	maxStatW := 0
	maxVal := 0.0
	for i, s := range slices {
		if s.value > maxVal {
			maxVal = s.value
		}
		pct := s.value / total * 100
		if showData {
			stats[i] = fmt.Sprintf("%5.1f%% (%g)", pct, s.value)
		} else {
			stats[i] = fmt.Sprintf("%5.1f%%", pct)
		}
		maxStatW = max(maxStatW, displayWidth(stats[i]))
	}

	maxLblW := 0
	for _, s := range slices {
		maxLblW = max(maxLblW, displayWidth(s.label))
	}

	targetW := 60
	if maxWidth > 0 {
		targetW = min(maxWidth, 72)
	}
	// Layout per row: `│ ■ Label  ███████  42.5% │`
	// Overhead: borders+padding (4) + marker "■ " (2) + gaps (4) + statW
	overhead := 10 + maxStatW
	lblW := maxLblW
	barW := targetW - overhead - lblW
	if barW < 10 {
		// Cap label width so bars always have reasonable visual room.
		maxAllowedLbl := max((targetW-overhead)/2, 8)
		if lblW > maxAllowedLbl {
			lblW = maxAllowedLbl
		}
		barW = max(targetW-overhead-lblW, 6)
	}
	if barW > 30 {
		barW = 30
	}

	innerW := 2 + lblW + 2 + barW + 2 + maxStatW
	boxW := innerW + 4
	if title != "" {
		tw := displayWidth(title) + 4
		if maxWidth > 0 && tw > maxWidth {
			tw = maxWidth
		}
		if tw > boxW {
			extra := tw - boxW
			barW += extra
			boxW = tw
		}
	}

	hasTitle := title != ""
	boxH := len(slices) + 2
	if hasTitle {
		boxH += 2
	}

	c := NewCanvas(boxW, boxH)
	c.DrawBox(0, 0, boxW, boxH, boxRounded, KindBox, true)

	row := 1
	if hasTitle {
		c.WriteCentered(2, row, boxW-4, title, KindHeader)
		row++
		c.Set(0, row, '├', KindBox)
		for x := 1; x < boxW-1; x++ {
			c.Set(x, row, '─', KindBox)
		}
		c.Set(boxW-1, row, '┤', KindBox)
		row++
	}

	for i, s := range slices {
		ak := AccentKind(i)
		c.WriteText(2, row, "■", ak)
		lbl := truncateText(s.label, lblW)
		c.WriteText(4, row, lbl, KindText)

		barX := 4 + lblW + 2
		ratio := s.value / maxVal
		eighths := int(math.Round(ratio * float64(barW) * 8))
		if eighths == 0 && s.value > 0 {
			eighths = 1
		}
		full := eighths / 8
		rem := eighths % 8
		var bar strings.Builder
		for k := 0; k < full && k < barW; k++ {
			bar.WriteRune('█')
		}
		if rem > 0 && full < barW {
			bar.WriteRune(eighthBlocks[rem])
		}
		c.WriteText(barX, row, bar.String(), ak)

		// Subtle track dots for remaining bar width
		used := full
		if rem > 0 {
			used++
		}
		if used < barW {
			c.WriteText(barX+used, row, strings.Repeat("·", barW-used), KindMuted)
		}

		statX := barX + barW + 2
		c.WriteText(statX, row, stats[i], KindMuted)
		row++
	}

	return c.Trim(), nil
}
