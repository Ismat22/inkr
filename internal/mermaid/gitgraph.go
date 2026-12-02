package mermaid

import (
	"regexp"
	"strings"
)

type gitCommit struct {
	id         string
	tag        string
	branchIdx  int
	kind       string // NORMAL, HIGHLIGHT, REVERSE
	mergeFrom  int    // >= 0 if merge commit from another branch lane
	branchFrom int    // >= 0 if first commit created on a newly branched lane
	cherryFrom string
}

var (
	gitIDRe   = regexp.MustCompile(`(?i)\bid\s*:\s*"([^"]*)"`)
	gitTagRe  = regexp.MustCompile(`(?i)\btag\s*:\s*"([^"]*)"`)
	gitTypeRe = regexp.MustCompile(`(?i)\btype\s*:\s*(NORMAL|HIGHLIGHT|REVERSE)\b`)
)

// renderGitGraph parses Mermaid `gitGraph` and renders a vertical multi-lane
// commit graph with colored branch rails, merge curves, and tags.
func renderGitGraph(lines []string, maxWidth int) (*Canvas, error) {
	branches := []string{"main"}
	branchIdx := map[string]int{"main": 0}
	curBranch := 0
	// Track parent branch for newly created branches so the first commit draws a branch-off connector.
	pendingBranchFrom := map[int]int{}
	branchActive := map[int]bool{0: true}

	var commits []gitCommit
	commitSeq := 0

	for _, raw := range lines[1:] {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)

		switch {
		case lower == "commit" || strings.HasPrefix(lower, "commit "):
			commitSeq++
			id := extractGitAttr(gitIDRe, line)
			if id == "" {
				id = "c" + itoa(commitSeq)
			}
			tag := extractGitAttr(gitTagRe, line)
			ctype := strings.ToUpper(extractGitAttr(gitTypeRe, line))
			from := -1
			if p, ok := pendingBranchFrom[curBranch]; ok {
				from = p
				delete(pendingBranchFrom, curBranch)
			}
			branchActive[curBranch] = true
			commits = append(commits, gitCommit{
				id:         id,
				tag:        tag,
				branchIdx:  curBranch,
				kind:       ctype,
				mergeFrom:  -1,
				branchFrom: from,
			})

		case strings.HasPrefix(lower, "branch "):
			name := unquote(strings.Fields(strings.TrimSpace(line[len("branch "):]))[0])
			if name == "" {
				continue
			}
			if idx, ok := branchIdx[name]; ok {
				curBranch = idx
			} else {
				idx = len(branches)
				branches = append(branches, name)
				branchIdx[name] = idx
				pendingBranchFrom[idx] = curBranch
				curBranch = idx
			}

		case strings.HasPrefix(lower, "checkout ") || strings.HasPrefix(lower, "switch "):
			rest := strings.TrimSpace(line[strings.IndexByte(line, ' ')+1:])
			name := unquote(strings.Fields(rest)[0])
			if idx, ok := branchIdx[name]; ok {
				curBranch = idx
			}

		case strings.HasPrefix(lower, "merge "):
			rest := strings.TrimSpace(line[len("merge "):])
			name := unquote(strings.Fields(rest)[0])
			srcIdx, ok := branchIdx[name]
			if !ok {
				continue
			}
			commitSeq++
			id := extractGitAttr(gitIDRe, line)
			if id == "" {
				id = "merge " + name
			}
			tag := extractGitAttr(gitTagRe, line)
			commits = append(commits, gitCommit{
				id:         id,
				tag:        tag,
				branchIdx:  curBranch,
				mergeFrom:  srcIdx,
				branchFrom: -1,
			})

		case strings.HasPrefix(lower, "cherry-pick "):
			commitSeq++
			srcID := extractGitAttr(gitIDRe, line)
			tag := extractGitAttr(gitTagRe, line)
			id := "cherry-pick"
			if srcID != "" {
				id = "cherry-pick " + srcID
			}
			commits = append(commits, gitCommit{
				id:         id,
				tag:        tag,
				branchIdx:  curBranch,
				mergeFrom:  -1,
				branchFrom: -1,
				cherryFrom: srcID,
			})
		}
	}

	if len(commits) == 0 {
		return nil, ErrUnsupported
	}

	numLanes := len(branches)
	laneX := func(b int) int { return b * 3 }
	infoX := numLanes*3 + 2

	// Determine the last commit index where each lane is referenced so rails end cleanly.
	firstRow := make([]int, numLanes)
	lastRow := make([]int, numLanes)
	for i := range firstRow {
		firstRow[i] = -1
		lastRow[i] = -1
	}
	for i, cm := range commits {
		if firstRow[cm.branchIdx] < 0 {
			firstRow[cm.branchIdx] = i
		}
		lastRow[cm.branchIdx] = i
		if cm.mergeFrom >= 0 {
			if firstRow[cm.mergeFrom] < 0 {
				firstRow[cm.mergeFrom] = i
			}
			lastRow[cm.mergeFrom] = i
		}
		if cm.branchFrom >= 0 {
			if firstRow[cm.branchFrom] < 0 {
				firstRow[cm.branchFrom] = i
			}
			lastRow[cm.branchFrom] = i
		}
	}

	// Build branch legend row at the top + 2 rows per commit.
	totalH := 2 + len(commits)*2
	totalW := infoX + 20
	if maxWidth > 0 && totalW > maxWidth {
		totalW = maxWidth
	}
	c := NewCanvas(totalW, totalH)

	// Legend row: colored ● branchName
	lx := 0
	for bi, name := range branches {
		if firstRow[bi] < 0 {
			continue
		}
		item := "● " + name
		if maxWidth > 0 && lx > 0 && lx+displayWidth(item)+2 > maxWidth {
			break
		}
		c.WriteText(lx, 0, "●", AccentKind(bi))
		c.WriteText(lx+2, 0, name, KindHeader)
		lx += displayWidth(item) + 3
	}

	// Draw vertical branch rails between active rows.
	for bi := 0; bi < numLanes; bi++ {
		if firstRow[bi] < 0 {
			continue
		}
		yStart := 2 + firstRow[bi]*2
		yEnd := 2 + lastRow[bi]*2
		x := laneX(bi)
		ak := AccentKind(bi)
		for y := yStart; y <= yEnd; y++ {
			c.Set(x, y, '│', ak)
		}
	}

	// Track which branches have been labeled on their first/last commit.
	labeledBranch := map[int]bool{}
	for i, cm := range commits {
		y := 2 + i*2
		cx := laneX(cm.branchIdx)
		ak := AccentKind(cm.branchIdx)

		// Branch-off curve on the row above this commit.
		if cm.branchFrom >= 0 && cm.branchFrom != cm.branchIdx && y > 2 {
			px := laneX(cm.branchFrom)
			lo, hi := min(px, cx), max(px, cx)
			for x := lo + 1; x < hi; x++ {
				c.Set(x, y-1, '─', ak)
			}
			if px < cx {
				c.Set(px, y-1, '├', AccentKind(cm.branchFrom))
				c.Set(cx, y-1, '╮', ak)
			} else {
				c.Set(cx, y-1, '╭', ak)
				c.Set(px, y-1, '┤', AccentKind(cm.branchFrom))
			}
		}

		// Merge curve on the row above this commit.
		if cm.mergeFrom >= 0 && cm.mergeFrom != cm.branchIdx {
			mx := laneX(cm.mergeFrom)
			mak := AccentKind(cm.mergeFrom)
			lo, hi := min(mx, cx), max(mx, cx)
			for x := lo + 1; x < hi; x++ {
				c.Set(x, y, '─', mak)
			}
			if mx > cx {
				c.Set(mx, y, '╯', mak)
			} else {
				c.Set(mx, y, '╰', mak)
			}
		}

		// Commit glyph
		glyph := '●'
		switch cm.kind {
		case "HIGHLIGHT":
			glyph = '◆'
		case "REVERSE":
			glyph = '✕'
		}
		if cm.mergeFrom >= 0 {
			glyph = '◉'
		}
		c.Set(cx, y, glyph, ak)

		// Right-hand commit annotation: id [branch] (tag)
		curX := infoX
		avail := 1 << 20
		if maxWidth > 0 {
			avail = max(maxWidth-curX, 6)
		}

		var parts []struct {
			text string
			kind Kind
		}
		parts = append(parts, struct {
			text string
			kind Kind
		}{cm.id, KindText})

		if !labeledBranch[cm.branchIdx] {
			labeledBranch[cm.branchIdx] = true
			parts = append(parts, struct {
				text string
				kind Kind
			}{" [" + branches[cm.branchIdx] + "]", ak})
		}
		if cm.tag != "" {
			parts = append(parts, struct {
				text string
				kind Kind
			}{" (" + cm.tag + ")", KindDecision})
		}

		used := 0
		for _, pt := range parts {
			if used >= avail {
				break
			}
			t := truncateText(pt.text, avail-used)
			c.WriteText(curX+used, y, t, pt.kind)
			used += displayWidth(t)
		}
	}

	return c.Trim(), nil
}

func extractGitAttr(re *regexp.Regexp, line string) string {
	if m := re.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return ""
}
