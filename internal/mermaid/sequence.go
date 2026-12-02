package mermaid

import (
	"fmt"
	"sort"
	"strings"
)

type seqParticipant struct {
	id    string
	label string
	actor bool
}

type seqEventKind uint8

const (
	seqMsg seqEventKind = iota
	seqNote
	seqBlockStart
	seqBlockDiv
	seqBlockEnd
	seqActivate
	seqDeactivate
)

type seqEvent struct {
	kind      seqEventKind
	from, to  int
	text      string
	lineStyle uint8
	arrow     ArrowKind
	actDelta  int // +1 activate target, -1 deactivate source
	notePos   string
	blockKind string // alt, loop, opt, par, critical, break, rect, else, and, option
}

func renderSequence(lines []string, maxWidth int) (*Canvas, error) {
	var participants []*seqParticipant
	partIdx := map[string]int{}
	ensurePart := func(id string) int {
		id = strings.TrimSpace(id)
		if idx, ok := partIdx[id]; ok {
			return idx
		}
		p := &seqParticipant{id: id, label: id}
		idx := len(participants)
		partIdx[id] = idx
		participants = append(participants, p)
		return idx
	}

	var events []seqEvent
	autoNum := false
	msgSeq := 0

	for _, raw := range lines[1:] {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)

		switch {
		case lower == "autonumber":
			autoNum = true
			continue

		case strings.HasPrefix(lower, "participant ") || strings.HasPrefix(lower, "actor "):
			isActor := strings.HasPrefix(lower, "actor ")
			rest := strings.TrimSpace(line[strings.IndexByte(line, ' ')+1:])
			id, label := parseParticipantDecl(rest)
			idx := ensurePart(id)
			participants[idx].label = label
			participants[idx].actor = isActor
			continue

		case strings.HasPrefix(lower, "activate "):
			id := strings.TrimSpace(line[len("activate "):])
			events = append(events, seqEvent{kind: seqActivate, from: ensurePart(id)})
			continue

		case strings.HasPrefix(lower, "deactivate "):
			id := strings.TrimSpace(line[len("deactivate "):])
			events = append(events, seqEvent{kind: seqDeactivate, from: ensurePart(id)})
			continue

		case strings.HasPrefix(lower, "note "):
			if ev, ok := parseSeqNote(line[len("note "):], ensurePart); ok {
				events = append(events, ev)
			}
			continue

		case lower == "end":
			events = append(events, seqEvent{kind: seqBlockEnd})
			continue

		case hasSeqBlockPrefix(lower):
			bk, label := splitFirstWord(line)
			bkLow := strings.ToLower(bk)
			if bkLow == "else" || bkLow == "and" || bkLow == "option" {
				events = append(events, seqEvent{kind: seqBlockDiv, blockKind: bkLow, text: label})
			} else {
				events = append(events, seqEvent{kind: seqBlockStart, blockKind: bkLow, text: label})
			}
			continue

		case strings.HasPrefix(lower, "title:") || strings.HasPrefix(lower, "box ") ||
			strings.HasPrefix(lower, "link ") || strings.HasPrefix(lower, "links ") ||
			strings.HasPrefix(lower, "create ") || strings.HasPrefix(lower, "destroy "):
			continue
		}

		if ev, ok := parseSeqMessage(line, ensurePart); ok {
			if autoNum {
				msgSeq++
				if ev.text != "" {
					ev.text = fmt.Sprintf("%d. %s", msgSeq, ev.text)
				} else {
					ev.text = fmt.Sprintf("%d.", msgSeq)
				}
			}
			events = append(events, ev)
		}
	}

	if len(participants) == 0 {
		return nil, ErrUnsupported
	}

	return layoutSequence(participants, events, maxWidth), nil
}

func parseParticipantDecl(rest string) (id, label string) {
	// `A as Alice` (case-insensitive ` as `)
	lower := strings.ToLower(rest)
	if idx := strings.Index(lower, " as "); idx > 0 {
		id = strings.TrimSpace(rest[:idx])
		label = unquote(strings.TrimSpace(rest[idx+4:]))
		return id, label
	}
	id = unquote(strings.TrimSpace(rest))
	return id, id
}

func hasSeqBlockPrefix(lower string) bool {
	for _, kw := range []string{"loop", "alt", "else", "opt", "par", "and", "critical", "option", "break", "rect"} {
		if lower == kw || strings.HasPrefix(lower, kw+" ") {
			return true
		}
	}
	return false
}

func splitFirstWord(s string) (string, string) {
	if idx := strings.IndexAny(s, " \t"); idx >= 0 {
		return s[:idx], strings.TrimSpace(s[idx+1:])
	}
	return s, ""
}

func parseSeqNote(rest string, ensurePart func(string) int) (seqEvent, bool) {
	colon := strings.IndexByte(rest, ':')
	if colon < 0 {
		return seqEvent{}, false
	}
	spec := strings.TrimSpace(rest[:colon])
	text := strings.TrimSpace(rest[colon+1:])
	specLow := strings.ToLower(spec)

	switch {
	case strings.HasPrefix(specLow, "right of "):
		id := strings.TrimSpace(spec[len("right of "):])
		p := ensurePart(id)
		return seqEvent{kind: seqNote, notePos: "right", from: p, to: p, text: text}, true
	case strings.HasPrefix(specLow, "left of "):
		id := strings.TrimSpace(spec[len("left of "):])
		p := ensurePart(id)
		return seqEvent{kind: seqNote, notePos: "left", from: p, to: p, text: text}, true
	case strings.HasPrefix(specLow, "over "):
		ids := strings.Split(strings.TrimSpace(spec[len("over "):]), ",")
		p1 := ensurePart(ids[0])
		p2 := p1
		if len(ids) >= 2 {
			p2 = ensurePart(ids[1])
		}
		return seqEvent{kind: seqNote, notePos: "over", from: min(p1, p2), to: max(p1, p2), text: text}, true
	}
	return seqEvent{}, false
}

// seqArrows ordered longest-first so `-->>` matches before `-->` or `->`.
var seqArrows = []struct {
	op    string
	style uint8
	arrow ArrowKind
}{
	{"-->>", lineDotted, ArrowNormal},
	{"->>", lineSolid, ArrowNormal},
	{"--x", lineDotted, ArrowCross},
	{"-x", lineSolid, ArrowCross},
	{"--)", lineDotted, ArrowNormal},
	{"-)", lineSolid, ArrowNormal},
	{"-->", lineDotted, ArrowNormal},
	{"->", lineSolid, ArrowNormal},
}

func parseSeqMessage(line string, ensurePart func(string) int) (seqEvent, bool) {
	// Split optional `: message text` (only after the arrow).
	bestPos := -1
	bestIdx := -1
	for i, a := range seqArrows {
		if pos := strings.Index(line, a.op); pos > 0 {
			if bestPos < 0 || pos < bestPos || (pos == bestPos && len(a.op) > len(seqArrows[bestIdx].op)) {
				bestPos = pos
				bestIdx = i
			}
		}
	}
	if bestPos < 0 {
		return seqEvent{}, false
	}

	op := seqArrows[bestIdx]
	fromStr := strings.TrimSpace(line[:bestPos])
	after := line[bestPos+len(op.op):]

	actDelta := 0
	if strings.HasPrefix(after, "+") {
		actDelta = 1
		after = after[1:]
	} else if strings.HasPrefix(after, "-") {
		actDelta = -1
		after = after[1:]
	}

	toStr := after
	text := ""
	if colon := strings.IndexByte(after, ':'); colon >= 0 {
		toStr = strings.TrimSpace(after[:colon])
		text = strings.TrimSpace(after[colon+1:])
	} else {
		toStr = strings.TrimSpace(toStr)
	}
	if fromStr == "" || toStr == "" {
		return seqEvent{}, false
	}

	return seqEvent{
		kind:      seqMsg,
		from:      ensurePart(fromStr),
		to:        ensurePart(toStr),
		text:      text,
		lineStyle: op.style,
		arrow:     op.arrow,
		actDelta:  actDelta,
	}, true
}

func layoutSequence(parts []*seqParticipant, events []seqEvent, maxWidth int) *Canvas {
	n := len(parts)
	// Determine box width for each participant.
	boxW := make([]int, n)
	partLines := make([][]string, n)
	maxPartW := 24
	if maxWidth > 0 && n > 0 {
		per := (maxWidth - 4) / n
		if per-4 < maxPartW {
			maxPartW = max(per-4, 6)
		}
	}
	maxHeaderH := 3
	for i, p := range parts {
		lines := wrapLabel(p.label, maxPartW)
		partLines[i] = lines
		w := 3
		for _, l := range lines {
			w = max(w, displayWidth(l))
		}
		boxW[i] = w + 4
		if len(lines)+2 > maxHeaderH {
			maxHeaderH = len(lines) + 2
		}
	}

	// Minimum spacing between adjacent participant centerlines.
	colGap := make([]int, max(n-1, 0))
	for i := 0; i < n-1; i++ {
		colGap[i] = boxW[i]/2 + (boxW[i+1]-boxW[i+1]/2) + 3
	}

	// Widen adjacent gaps to accommodate message labels (within maxWidth budget).
	for _, ev := range events {
		if ev.kind == seqMsg && ev.from != ev.to {
			lo, hi := min(ev.from, ev.to), max(ev.from, ev.to)
			need := displayWidth(ev.text) + 4
			if maxWidth > 0 {
				need = min(need, maxWidth/2)
			}
			curSpan := 0
			for k := lo; k < hi; k++ {
				curSpan += colGap[k]
			}
			if need > curSpan {
				extra := need - curSpan
				spanCols := hi - lo
				for k := lo; k < hi; k++ {
					add := extra / spanCols
					if k-lo < extra%spanCols {
						add++
					}
					colGap[k] += add
				}
			}
		}
	}

	// If total width exceeds maxWidth, compress gaps back down to fit.
	leftPad := 0
	for _, ev := range events {
		if ev.kind == seqBlockStart {
			leftPad = 2
			break
		}
	}
	computeCenters := func() ([]int, int) {
		cx := make([]int, n)
		cx[0] = leftPad + boxW[0]/2
		for i := 1; i < n; i++ {
			cx[i] = cx[i-1] + colGap[i-1]
		}
		total := cx[n-1] + (boxW[n-1] - boxW[n-1]/2) + leftPad
		return cx, total
	}

	cx, totalW := computeCenters()
	if maxWidth > 0 && totalW > maxWidth && n > 1 {
		excess := totalW - maxWidth
		for excess > 0 {
			shrunk := false
			for i := range colGap {
				minGap := boxW[i]/2 + (boxW[i+1] - boxW[i+1]/2) + 1
				if colGap[i] > minGap {
					colGap[i]--
					excess--
					shrunk = true
					if excess == 0 {
						break
					}
				}
			}
			if !shrunk {
				break
			}
		}
		cx, totalW = computeCenters()
	}

	// Track self-message width overflow on the rightmost participant.
	rightExtra := 0
	for _, ev := range events {
		if ev.kind == seqMsg && ev.from == ev.to && ev.from == n-1 {
			need := max(displayWidth(ev.text)+4, 8)
			avail := totalW - cx[n-1]
			if need > avail {
				rightExtra = max(rightExtra, need-avail)
			}
		}
	}
	totalW += rightExtra

	// Pass 1: calculate vertical positions of each event.
	type blockFrame struct {
		startY int
		kind   string
		text   string
		divs   []struct {
			y    int
			kind string
			text string
		}
		endY  int
		depth int
	}
	var openBlocks []*blockFrame
	var finishedBlocks []*blockFrame

	// Pre-render rows onto a growable canvas.
	c := NewCanvas(totalW, maxHeaderH+4)

	drawPartBoxes := func(topY int) {
		for i, p := range parts {
			bx := cx[i] - boxW[i]/2
			bc := boxRect
			k := KindBox
			if p.actor {
				bc = boxRounded
				k = KindDecision
			}
			c.DrawBox(bx, topY, boxW[i], maxHeaderH, bc, k, true)
			yOff := (maxHeaderH - 2 - len(partLines[i])) / 2
			for li, l := range partLines[i] {
				c.WriteCentered(bx+2, topY+1+yOff+li, boxW[i]-4, l, KindHeader)
			}
		}
	}

	curY := maxHeaderH + 1

	// Track lifelines & activations per row so we can draw lifelines first,
	// then events on top.
	type activeSpan struct {
		part   int
		startY int
		endY   int
	}
	actDepth := make([]int, n)
	actStart := make([]int, n)
	var actSpans []activeSpan

	type scheduledDraw struct {
		y  int
		ev seqEvent
		// wrapped lines for labels / notes
		lines []string
	}
	var draws []scheduledDraw

	for _, ev := range events {
		switch ev.kind {
		case seqActivate:
			if actDepth[ev.from] == 0 {
				actStart[ev.from] = curY
			}
			actDepth[ev.from]++
		case seqDeactivate:
			if actDepth[ev.from] > 0 {
				actDepth[ev.from]--
				if actDepth[ev.from] == 0 {
					actSpans = append(actSpans, activeSpan{ev.from, actStart[ev.from], curY})
				}
			}
		case seqBlockStart:
			bf := &blockFrame{startY: curY, kind: ev.blockKind, text: ev.text, depth: len(openBlocks)}
			openBlocks = append(openBlocks, bf)
			curY += 2
		case seqBlockDiv:
			if len(openBlocks) > 0 {
				top := openBlocks[len(openBlocks)-1]
				top.divs = append(top.divs, struct {
					y    int
					kind string
					text string
				}{y: curY, kind: ev.blockKind, text: ev.text})
				curY += 2
			}
		case seqBlockEnd:
			if len(openBlocks) > 0 {
				top := openBlocks[len(openBlocks)-1]
				openBlocks = openBlocks[:len(openBlocks)-1]
				top.endY = curY
				finishedBlocks = append(finishedBlocks, top)
				curY += 2
			}
		case seqNote:
			noteMaxW := 28
			if maxWidth > 0 {
				noteMaxW = min(noteMaxW, max(maxWidth-6, 10))
			}
			nLines := wrapLabel(ev.text, noteMaxW)
			draws = append(draws, scheduledDraw{y: curY, ev: ev, lines: nLines})
			curY += len(nLines) + 3
		case seqMsg:
			if ev.from == ev.to {
				lblW := 24
				if maxWidth > 0 {
					lblW = min(lblW, max(maxWidth-cx[ev.from]-4, 8))
				}
				mLines := wrapLabel(ev.text, lblW)
				draws = append(draws, scheduledDraw{y: curY, ev: ev, lines: mLines})
				curY += len(mLines) + 3
			} else {
				spanW := absInt(cx[ev.to]-cx[ev.from]) - 2
				if spanW < 6 {
					spanW = 6
				}
				mLines := wrapLabel(ev.text, spanW)
				draws = append(draws, scheduledDraw{y: curY, ev: ev, lines: mLines})
				curY += len(mLines) + 2
				if ev.actDelta > 0 {
					if actDepth[ev.to] == 0 {
						actStart[ev.to] = curY - 1
					}
					actDepth[ev.to]++
				} else if ev.actDelta < 0 && actDepth[ev.from] > 0 {
					actDepth[ev.from]--
					if actDepth[ev.from] == 0 {
						actSpans = append(actSpans, activeSpan{ev.from, actStart[ev.from], curY - 1})
					}
				}
			}
		}
	}

	// Close any unclosed activations or blocks gracefully.
	for i := 0; i < n; i++ {
		if actDepth[i] > 0 {
			actSpans = append(actSpans, activeSpan{i, actStart[i], curY})
		}
	}
	for len(openBlocks) > 0 {
		top := openBlocks[len(openBlocks)-1]
		openBlocks = openBlocks[:len(openBlocks)-1]
		top.endY = curY
		finishedBlocks = append(finishedBlocks, top)
		curY += 2
	}

	bottomBoxY := curY
	c.Ensure(totalW, bottomBoxY+maxHeaderH)

	// 1. Draw lifelines behind everything.
	for i := 0; i < n; i++ {
		for y := maxHeaderH; y < bottomBoxY; y++ {
			c.Set(cx[i], y, '┆', KindEdge)
		}
	}
	// Draw activation bars over lifelines.
	for _, as := range actSpans {
		for y := as.startY; y <= as.endY && y < bottomBoxY; y++ {
			c.Set(cx[as.part], y, '┃', KindBox)
		}
	}

	// 2. Draw control block frames.
	type rectTintRegion struct {
		x, y, w, h int
		hex        string
		depth      int
	}
	var rectTints []rectTintRegion

	for _, bf := range finishedBlocks {
		fx := bf.depth
		fw := totalW - 2*bf.depth
		if fw < 6 {
			fw = 6
		}
		fh := bf.endY - bf.startY + 1
		c.DrawBox(fx, bf.startY, fw, fh, boxDashed, KindSubgraph, false)

		if bf.kind == "rect" {
			if hex, rest, ok := parseRectColor(bf.text); ok {
				if rest != "" {
					c.WriteText(fx+2, bf.startY, truncateText(" "+rest+" ", fw-4), KindSubgraph)
				}
				c.TintBoxBorder(fx, bf.startY, fw, fh, hex)
				rectTints = append(rectTints, rectTintRegion{
					x: fx, y: bf.startY, w: fw, h: fh, hex: hex, depth: bf.depth,
				})
				continue
			}
		}

		tag := "[" + bf.kind + "]"
		if bf.text != "" {
			tag = "[" + bf.kind + " " + bf.text + "]"
		}
		c.WriteText(fx+2, bf.startY, truncateText(" "+tag+" ", fw-4), KindSubgraph)
		for _, d := range bf.divs {
			c.Set(fx, d.y, '├', KindSubgraph)
			for dx := 1; dx < fw-1; dx++ {
				c.Set(fx+dx, d.y, '┄', KindSubgraph)
			}
			c.Set(fx+fw-1, d.y, '┤', KindSubgraph)
			dtag := "[" + d.kind + "]"
			if d.text != "" {
				dtag = "[" + d.kind + " " + d.text + "]"
			}
			c.WriteText(fx+2, d.y, truncateText(" "+dtag+" ", fw-4), KindSubgraph)
		}
	}

	// 3. Draw messages & notes.
	for _, d := range draws {
		ev := d.ev
		switch ev.kind {
		case seqMsg:
			if ev.from == ev.to {
				x := cx[ev.from]
				y := d.y
				for _, l := range d.lines {
					if l != "" {
						c.WriteText(x+2, y, l, KindLabel)
					}
					y++
				}
				c.Set(x, y, '├', KindEdge)
				c.Set(x+1, y, '─', KindEdge)
				c.Set(x+2, y, '─', KindEdge)
				c.Set(x+3, y, '╮', KindEdge)
				c.Set(x, y+1, '├', KindEdge)
				c.Set(x+1, y+1, arrowRune(ev.arrow, 'L'), KindArrow)
				c.Set(x+2, y+1, '─', KindEdge)
				c.Set(x+3, y+1, '╯', KindEdge)
			} else {
				x1, x2 := cx[ev.from], cx[ev.to]
				lo, hi := min(x1, x2), max(x1, x2)
				y := d.y
				for _, l := range d.lines {
					if l != "" {
						c.WriteCentered(lo+1, y, hi-lo-1, l, KindLabel)
					}
					y++
				}
				lineCh := '─'
				if ev.lineStyle == lineDotted {
					lineCh = '┄'
				}
				for x := lo + 1; x < hi; x++ {
					c.Set(x, y, lineCh, KindEdge)
				}
				if x1 < x2 {
					c.Set(x2-1, y, arrowRune(ev.arrow, 'R'), KindArrow)
				} else {
					c.Set(x2+1, y, arrowRune(ev.arrow, 'L'), KindArrow)
				}
			}

		case seqNote:
			nw := 4
			for _, l := range d.lines {
				nw = max(nw, displayWidth(l)+4)
			}
			nh := len(d.lines) + 2
			var nx int
			switch ev.notePos {
			case "right":
				nx = cx[ev.from] + 2
			case "left":
				nx = max(cx[ev.from]-nw-1, 0)
			default: // over
				mid := (cx[ev.from] + cx[ev.to]) / 2
				nx = max(mid-nw/2, 0)
			}
			c.DrawBox(nx, d.y, nw, nh, boxRounded, KindNote, true)
			for li, l := range d.lines {
				c.WriteCentered(nx+2, d.y+1+li, nw-4, l, KindNote)
			}
		}
	}

	// 3.5. Apply `rect` background tints outer-to-inner so nested rects override
	// outer ones without disturbing lifelines, messages, or notes.
	sort.SliceStable(rectTints, func(i, j int) bool {
		return rectTints[i].depth < rectTints[j].depth
	})
	for _, rt := range rectTints {
		c.TintRect(rt.x, rt.y, rt.w, rt.h, rt.hex)
	}

	// 4. Draw top and bottom participant boxes cleanly on top.
	drawPartBoxes(0)
	drawPartBoxes(bottomBoxY)

	return c.Trim()
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
