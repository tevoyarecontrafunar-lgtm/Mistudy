package chess

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	pgnTagHeaderRe   = regexp.MustCompile(`^\[\s*([A-Za-z0-9_]+)\s+"((?:[^"\\]|\\.)*)"\s*\]$`)
	pgnCommentCmdRe  = regexp.MustCompile(`\[%([A-Za-z]+)\s+([^\]]*)\]`)
	pgnMultiSpaceRe  = regexp.MustCompile(`\s+`)
	pgnMoveNumRe     = regexp.MustCompile(`^(\d+)(\.+)(.*)$`)
	pgnSanCoreRe     = regexp.MustCompile(`^((O-O-O|O-O)[+#]?|[KQRBN]([a-h][1-8]|[a-h]|[1-8])?x?[a-h][1-8][+#]?|[a-h]([1-8]|x[a-h][1-8])(=[QRBN])?[+#]?)$`)
	pgnMultiDigitRe  = regexp.MustCompile(`^(.*?)(\d{2,})(.*)$`)
	pgnNullMoveRe    = regexp.MustCompile(`^(\d+\.+)?(--|Z0|0000)$`)
	pgnStandaloneNAG = map[string]string{
		"!!": "$3", "??": "$4", "!?": "$5", "?!": "$6", "!": "$1", "?": "$2",
	}
)

// SplitPGNGamesRobust splits a multi-game PGN safely respecting {...} comments and ';' line comments.
func SplitPGNGamesRobust(rawPGN string) []string {
	if rawPGN == "" {
		return nil
	}
	cleaned := strings.TrimPrefix(rawPGN, "\ufeff")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	lines := strings.Split(cleaned, "\n")

	var games []string
	var cur []string
	seenBody := false
	inBrace := false

	for _, line := range lines {
		line = strings.ReplaceAll(line, "\ufeff", "")
		trimmed := strings.TrimSpace(line)
		isHeader := !inBrace && pgnTagHeaderRe.MatchString(trimmed)

		if isHeader && seenBody {
			if len(cur) > 0 {
				games = append(games, strings.TrimSpace(strings.Join(cur, "\n")))
			}
			cur = []string{line}
			seenBody = false
		} else {
			cur = append(cur, line)
			if !isHeader && trimmed != "" {
				seenBody = true
			}
		}

		for i := 0; i < len(line); i++ {
			ch := line[i]
			if !inBrace && ch == ';' && !isHeader {
				break
			}
			if ch == '{' {
				inBrace = true
			} else if ch == '}' {
				inBrace = false
			}
		}
	}
	if len(cur) > 0 {
		joined := strings.TrimSpace(strings.Join(cur, "\n"))
		if joined != "" {
			games = append(games, joined)
		}
	}
	return games
}

func isValidFENQuick(fen string) bool {
	if fen == "" || fen == StartFEN {
		return true
	}
	parts := strings.Fields(fen)
	if len(parts) < 2 {
		return false
	}
	rows := strings.Split(parts[0], "/")
	if len(rows) != 8 {
		return false
	}
	wK, bK := 0, 0
	for _, r := range rows {
		sum := 0
		prevDigit := false
		for i := 0; i < len(r); i++ {
			c := r[i]
			if c >= '1' && c <= '8' {
				if prevDigit {
					return false
				}
				sum += int(c - '0')
				prevDigit = true
			} else if strings.IndexByte("prnbqkPRNBQK", c) >= 0 {
				if c == 'K' {
					wK++
				} else if c == 'k' {
					bK++
				}
				sum++
				prevDigit = false
			} else {
				return false
			}
		}
		if sum != 8 {
			return false
		}
	}
	return wK == 1 && bK == 1 && (parts[1] == "w" || parts[1] == "b")
}

// HealBrokenFEN repairs common ChessBase/Chessable typos in [FEN "..."] headers.
func HealBrokenFEN(fen, firstMoveSAN string) string {
	fen = strings.TrimSpace(fen)
	if fen == "" || fen == StartFEN {
		return StartFEN
	}
	if isValidFENQuick(fen) {
		if _, err := NewPositionFromFEN(fen); err == nil {
			return fen
		}
	}
	if _, err := NewPositionFromFEN(fen); err == nil {
		return fen
	}

	parts := strings.Fields(fen)
	rows := strings.Split(parts[0], "/")
	if len(rows) == 8 {
		// Fix multi-digit empty-square typo e.g. R1BR14 -> R1BR4
		fixed := make([]string, 8)
		for i, row := range rows {
			if m := pgnMultiDigitRe.FindStringSubmatch(row); len(m) == 4 {
				used := 0
				rest := m[1] + m[3]
				for j := 0; j < len(rest); j++ {
					ch := rest[j]
					if ch >= '1' && ch <= '8' {
						used += int(ch - '0')
					} else {
						used++
					}
				}
				rem := 8 - used
				if rem >= 1 && rem <= 8 {
					fixed[i] = m[1] + strconv.Itoa(rem) + m[3]
					continue
				}
			}
			fixed[i] = row
		}
		cand1 := strings.Join(append([]string{strings.Join(fixed, "/")}, parts[1:]...), " ")
		if _, err := NewPositionFromFEN(cand1); err == nil {
			return cand1
		}

		// Fix square coordinate typo embedded in rank e.g. N1Nd4nn1 -> N1Nb1nn1
		pieces := []string{"b", "B", "n", "N", "p", "P", "r", "R", "q", "Q", "k", "K"}
		for rIdx := 0; rIdx < 8; rIdx++ {
			sqRe := regexp.MustCompile(`[a-h]` + strconv.Itoa(8-rIdx))
			if sqRe.MatchString(rows[rIdx]) {
				prePost := sqRe.Split(rows[rIdx], 2)
				if len(prePost) == 2 {
					used := 1
					rest := prePost[0] + prePost[1]
					for j := 0; j < len(rest); j++ {
						ch := rest[j]
						if ch >= '1' && ch <= '8' {
							used += int(ch - '0')
						} else {
							used++
						}
					}
					rem := 8 - used
					if rem >= 0 && rem <= 7 {
						for _, pc := range pieces {
							remStr := ""
							if rem > 0 {
								remStr = strconv.Itoa(rem)
							}
							newRow := prePost[0] + pc + remStr + prePost[1]
							testRows := append([]string{}, rows...)
							testRows[rIdx] = newRow
							cand2 := strings.Join(append([]string{strings.Join(testRows, "/")}, parts[1:]...), " ")
							if pos, err := NewPositionFromFEN(cand2); err == nil {
								if firstMoveSAN == "" {
									return cand2
								}
								if _, _, ok := pos.ParseSANSloppy(firstMoveSAN); ok {
									return cand2
								}
							}
						}
					}
				}
			}
		}
	}
	return StartFEN
}

func parseCommentBlock(rawText string) (Comment, bool) {
	var cmds []CommentCmd
	text := rawText
	if strings.Contains(text, "[%") {
		text = pgnCommentCmdRe.ReplaceAllStringFunc(text, func(m string) string {
			sub := pgnCommentCmdRe.FindStringSubmatch(m)
			if len(sub) == 3 {
				key := sub[1]
				rawVals := strings.Split(sub[2], ",")
				var vals []string
				for _, v := range rawVals {
					if tv := strings.TrimSpace(v); tv != "" {
						vals = append(vals, tv)
					}
				}
				if len(vals) > 0 {
					cmds = append(cmds, CommentCmd{Key: key, Values: vals})
				}
			}
			return " "
		})
	}
	cleanText := strings.TrimSpace(pgnMultiSpaceRe.ReplaceAllString(text, " "))
	if cleanText == "" && len(cmds) == 0 {
		return Comment{}, false
	}
	return Comment{Text: cleanText, Commands: cmds}, true
}

type astItem struct {
	kind  string // "word", "comment", "rav"
	val   string
	items []astItem
}

func tokenizeAST(body string) []astItem {
	root := &astItem{kind: "rav"}
	stack := []*astItem{root}
	i := 0
	n := len(body)
	for i < n {
		ch := body[i]
		if ch <= ' ' {
			i++
			continue
		}
		if ch == '{' {
			end := strings.IndexByte(body[i+1:], '}')
			var text string
			if end == -1 {
				text = body[i+1:]
				i = n
			} else {
				text = body[i+1 : i+1+end]
				i = i + 1 + end + 1
			}
			top := stack[len(stack)-1]
			top.items = append(top.items, astItem{kind: "comment", val: text})
			continue
		}
		if ch == ';' {
			end := strings.IndexByte(body[i+1:], '\n')
			var text string
			if end == -1 {
				text = body[i+1:]
				i = n
			} else {
				text = body[i+1 : i+1+end]
				i = i + 1 + end + 1
			}
			top := stack[len(stack)-1]
			top.items = append(top.items, astItem{kind: "comment", val: text})
			continue
		}
		if ch == '(' {
			rav := astItem{kind: "rav"}
			top := stack[len(stack)-1]
			top.items = append(top.items, rav)
			stack = append(stack, &top.items[len(top.items)-1])
			i++
			continue
		}
		if ch == ')' {
			if len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			i++
			continue
		}
		j := i
		for j < n {
			c := body[j]
			if c <= ' ' || c == '{' || c == '}' || c == '(' || c == ')' || c == ';' {
				break
			}
			j++
		}
		top := stack[len(stack)-1]
		top.items = append(top.items, astItem{kind: "word", val: body[i:j]})
		i = j
	}
	return root.items
}

func astToReadableNote(items []astItem) string {
	var parts []string
	for _, it := range items {
		switch it.kind {
		case "word":
			parts = append(parts, it.val)
		case "comment":
			if c, ok := parseCommentBlock(it.val); ok && c.Text != "" {
				parts = append(parts, c.Text)
			}
		case "rav":
			if sub := astToReadableNote(it.items); sub != "" {
				parts = append(parts, "("+sub+")")
			}
		}
	}
	return strings.TrimSpace(pgnMultiSpaceRe.ReplaceAllString(strings.Join(parts, " "), " "))
}

type parsedSANToken struct {
	moveNumOnly bool
	hasMoveNum  bool
	moveNum     int
	dots        int
	result      string
	nagOnly     string
	san         string
	rawAlt      string
	nags        []string
	isNull      bool
}

func parseSANSyntactic(rawTok string) *parsedSANToken {
	s := strings.TrimSpace(rawTok)
	if s == "" {
		return nil
	}
	hasNum := false
	moveNum := 0
	dots := 0
	if m := pgnMoveNumRe.FindStringSubmatch(s); len(m) == 4 {
		hasNum = true
		moveNum, _ = strconv.Atoi(m[1])
		dots = len(m[2])
		s = m[3]
	}
	if s == "" {
		return &parsedSANToken{moveNumOnly: true, hasMoveNum: hasNum, moveNum: moveNum, dots: dots}
	}
	if s == "*" || s == "1-0" || s == "0-1" || s == "1/2-1/2" || s == "½-½" {
		return &parsedSANToken{result: s}
	}
	if strings.HasPrefix(s, "$") && len(s) > 1 {
		allDigits := true
		for i := 1; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return &parsedSANToken{nagOnly: s}
		}
	}
	if nag, ok := pgnStandaloneNAG[s]; ok {
		return &parsedSANToken{nagOnly: nag}
	}
	if s == "--" || s == "Z0" || s == "0000" {
		return &parsedSANToken{san: "--", isNull: true, hasMoveNum: hasNum, moveNum: moveNum, dots: dots}
	}

	var nags []string
	switch {
	case strings.Contains(s, "!!"):
		nags = append(nags, "$3")
	case strings.Contains(s, "!?"):
		nags = append(nags, "$5")
	case strings.Contains(s, "?!"):
		nags = append(nags, "$6")
	case strings.Contains(s, "??"):
		nags = append(nags, "$4")
	case strings.Contains(s, "!"):
		nags = append(nags, "$1")
	case strings.Contains(s, "?"):
		nags = append(nags, "$2")
	}
	switch {
	case strings.Contains(s, "+-"):
		nags = append(nags, "$18")
	case strings.Contains(s, "-+") || strings.Contains(s, "−+"):
		nags = append(nags, "$19")
	case strings.Contains(s, "±"):
		nags = append(nags, "$16")
	case strings.Contains(s, "∓"):
		nags = append(nags, "$17")
	case strings.Contains(s, "⩲"):
		nags = append(nags, "$14")
	case strings.Contains(s, "⩱"):
		nags = append(nags, "$15")
	case strings.Contains(s, "∞"):
		nags = append(nags, "$13")
	}

	runes := []rune(s)
	if mapped, ok := figurineRunes[runes[0]]; ok {
		s = string(mapped) + string(runes[1:])
	}
	if strings.HasPrefix(s, "0-0-0") {
		s = "O-O-O" + s[5:]
	} else if strings.HasPrefix(s, "0-0") {
		s = "O-O" + s[3:]
	}
	// Strip trailing Informant/eval marks
	s = strings.TrimRightFunc(s, func(r rune) bool {
		return strings.ContainsRune("!?±∓⩲⩱∞−↑⭡→⭢⇆⮅□⨀⊕∆⌓Ν", r)
	})
	for {
		orig := s
		for _, suf := range []string{"+-", "-+", "−+", "+−", "="} {
			s = strings.TrimSuffix(s, suf)
		}
		if s == orig {
			break
		}
	}
	// Spanish promotion suffix e.g. =D -> =Q
	if idx := strings.IndexByte(s, '='); idx >= 0 && idx+1 < len(s) {
		if rep, ok := spanishPieceMap[s[idx+1]]; ok {
			s = s[:idx+1] + string(rep) + s[idx+2:]
		}
	}

	if pgnSanCoreRe.MatchString(s) {
		tok := &parsedSANToken{san: s, nags: nags, hasMoveNum: hasNum, moveNum: moveNum, dots: dots}
		if len(s) >= 2 && s[0] == 'R' && strings.IndexByte("abcdefgh12345678x", s[1]) >= 0 {
			tok.rawAlt = "K" + s[1:]
		}
		return tok
	}
	if strings.HasSuffix(s, "N") && len(s) > 2 && pgnSanCoreRe.MatchString(s[:len(s)-1]) {
		base := s[:len(s)-1]
		tok := &parsedSANToken{san: base, nags: nags, hasMoveNum: hasNum, moveNum: moveNum, dots: dots}
		if len(base) >= 2 && base[0] == 'R' && strings.IndexByte("abcdefgh12345678x", base[1]) >= 0 {
			tok.rawAlt = "K" + base[1:]
		}
		return tok
	}
	if len(s) >= 2 && strings.IndexByte("DCAT", s[0]) >= 0 && strings.IndexByte("abcdefgh12345678x", s[1]) >= 0 {
		mapped := string(spanishPieceMap[s[0]]) + s[1:]
		if pgnSanCoreRe.MatchString(mapped) {
			return &parsedSANToken{san: mapped, rawAlt: s, nags: nags, hasMoveNum: hasNum, moveNum: moveNum, dots: dots}
		}
	}
	return nil
}

type buildResult struct {
	nodes       []*MoveNode
	firstVar    int
	rejectedRav bool
}

func buildSyntacticNodes(items []astItem, basePly, expectedFullMove int, startBlackTurn bool, rootTarget *ChapterTree, isRav bool, nowMs int64) buildResult {
	var headNodes []*MoveNode
	var curSiblings *[]*MoveNode
	var lastNode *MoveNode
	ply := basePly
	var pendingPreComments []Comment
	hasPendingNum := false
	pendingNum := 0
	pendingDots := 0
	firstVar := -1

	for idx, it := range items {
		switch it.kind {
		case "comment":
			cObj, ok := parseCommentBlock(it.val)
			if !ok {
				continue
			}
			if lastNode != nil {
				appendComment(&lastNode.Comments, cObj)
			} else if rootTarget != nil && !isRav {
				appendComment(&rootTarget.Comments, cObj)
			} else {
				pendingPreComments = append(pendingPreComments, cObj)
			}

		case "word":
			res := parseSANSyntactic(it.val)
			if res == nil {
				note := astToReadableNote(items[idx:])
				if note != "" {
					cObj := Comment{Text: "[Nota PGN: " + note + "]"}
					if lastNode != nil {
						appendComment(&lastNode.Comments, cObj)
					} else if rootTarget != nil {
						appendComment(&rootTarget.Comments, cObj)
					}
				}
				return finalizeBuild(headNodes, firstVar, rootTarget, isRav)
			}
			if res.moveNumOnly {
				hasPendingNum = true
				pendingNum = res.moveNum
				pendingDots = res.dots
				continue
			}
			if res.result != "" {
				continue
			}
			if res.nagOnly != "" {
				if lastNode != nil {
					lastNode.AddNAG(res.nagOnly)
				}
				continue
			}

			effHasNum := res.hasMoveNum || hasPendingNum
			effMoveNum := res.moveNum
			effDots := res.dots
			if !res.hasMoveNum && hasPendingNum {
				effMoveNum = pendingNum
				effDots = pendingDots
			}
			hasPendingNum = false
			pendingNum = 0
			pendingDots = 0

			relPly := ply - basePly
			if startBlackTurn {
				relPly++
			}
			curFullMove := expectedFullMove + relPly/2
			isBlackNow := relPly%2 == 1

			if isRav && effHasNum {
				if effMoveNum != curFullMove || (effDots >= 3 && !isBlackNow) {
					if len(headNodes) == 0 {
						return buildResult{firstVar: -1, rejectedRav: true}
					}
					if note := astToReadableNote(items[idx:]); note != "" && lastNode != nil {
						appendComment(&lastNode.Comments, Comment{Text: "(" + note + ")"})
					}
					return finalizeBuild(headNodes, firstVar, rootTarget, isRav)
				}
			}

			node := NewMoveNode(res.san, ply, nowMs)
			node.rawAlt = res.rawAlt
			for _, nag := range res.nags {
				node.AddNAG(nag)
			}
			for _, pc := range pendingPreComments {
				appendComment(&node.Comments, pc)
			}
			pendingPreComments = nil

			if len(headNodes) == 0 {
				headNodes = []*MoveNode{node}
				curSiblings = &headNodes
			} else if lastNode != nil {
				lastNode.Children = []*MoveNode{node}
				curSiblings = &lastNode.Children
			}
			lastNode = node
			ply++

		case "rav":
			if lastNode == nil || curSiblings == nil {
				if note := astToReadableNote(it.items); note != "" && rootTarget != nil {
					appendComment(&rootTarget.Comments, Comment{Text: "(" + note + ")"})
				}
				continue
			}
			lastRelPly := lastNode.MoveIndex - basePly
			if startBlackTurn {
				lastRelPly++
			}
			lastFullMove := expectedFullMove + lastRelPly/2
			lastWasBlack := lastRelPly%2 == 1

			hasNull := false
			var firstMoveParsed *parsedSANToken
			firstMoveIdx := -1
			for ri, sub := range it.items {
				if sub.kind == "word" && pgnNullMoveRe.MatchString(sub.val) {
					hasNull = true
				}
				if firstMoveParsed == nil && sub.kind == "word" {
					p := parseSANSyntactic(sub.val)
					if p == nil {
						break
					}
					if p.moveNumOnly {
						continue
					}
					if p.san != "" {
						firstMoveParsed = p
						firstMoveIdx = ri
					}
				}
			}
			nextDubious := false
			if firstMoveIdx >= 0 {
				for ri := firstMoveIdx + 1; ri < len(it.items); ri++ {
					nxt := it.items[ri]
					if nxt.kind == "comment" {
						continue
					}
					if nxt.kind == "word" {
						if np := parseSANSyntactic(nxt.val); np != nil && (np.nagOnly == "$2" || np.nagOnly == "$4" || np.nagOnly == "$6") {
							nextDubious = true
						}
					}
					break
				}
			}
			isDubious := nextDubious
			if !isDubious && firstMoveParsed != nil {
				for _, nag := range firstMoveParsed.nags {
					if nag == "$2" || nag == "$4" || nag == "$6" {
						isDubious = true
						break
					}
				}
			}

			attached := false
			if !hasNull && firstMoveParsed != nil && !isDubious && firstMoveParsed.san != lastNode.Move {
				subRes := buildSyntacticNodes(it.items, lastNode.MoveIndex, lastFullMove, lastWasBlack, nil, true, nowMs)
				if !subRes.rejectedRav && len(subRes.nodes) > 0 {
					for _, sn := range subRes.nodes {
						dup := false
						for _, ex := range *curSiblings {
							if ex.Move == sn.Move {
								dup = true
								break
							}
						}
						if sn.Move != lastNode.Move && !dup {
							*curSiblings = append(*curSiblings, sn)
							attached = true
						}
					}
					if attached && firstVar == -1 {
						firstVar = lastNode.MoveIndex
					}
				}
			}
			if !attached {
				if note := astToReadableNote(it.items); note != "" {
					appendComment(&lastNode.Comments, Comment{Text: "(" + note + ")"})
				}
			}
		}
	}
	return finalizeBuild(headNodes, firstVar, rootTarget, isRav)
}

func finalizeBuild(headNodes []*MoveNode, firstVar int, rootTarget *ChapterTree, isRav bool) buildResult {
	if !isRav && len(headNodes) == 1 && headNodes[0].Move == "--" && len(headNodes[0].Children) == 0 {
		if rootTarget != nil {
			for _, c := range headNodes[0].Comments {
				appendComment(&rootTarget.Comments, c)
			}
		}
		headNodes = []*MoveNode{}
	}
	return buildResult{nodes: headNodes, firstVar: firstVar}
}

// ParsePGNToTreesRobust executes stage 1 (syntactic, <1s for 700 chapters).
func ParsePGNToTreesRobust(rawPGN string) []*ChapterTree {
	chunks := SplitPGNGamesRobust(rawPGN)
	trees := make([]*ChapterTree, 0, len(chunks))
	nowMs := time.Now().UnixMilli()

	for _, chunk := range chunks {
		lines := strings.Split(chunk, "\n")
		headers := make(map[string]string)
		var bodyLines []string
		inBrace := false

		for _, line := range lines {
			line = strings.ReplaceAll(line, "\ufeff", "")
			if !inBrace {
				if m := pgnTagHeaderRe.FindStringSubmatch(strings.TrimSpace(line)); len(m) == 3 {
					val := strings.ReplaceAll(m[2], `\"`, `"`)
					val = strings.ReplaceAll(val, `\\`, `\`)
					headers[m[1]] = val
					continue
				}
			}
			bodyLines = append(bodyLines, line)
			for i := 0; i < len(line); i++ {
				if !inBrace && line[i] == ';' {
					break
				}
				if line[i] == '{' {
					inBrace = true
				} else if line[i] == '}' {
					inBrace = false
				}
			}
		}

		ast := tokenizeAST(strings.Join(bodyLines, "\n"))
		firstSAN := ""
		for _, it := range ast {
			if it.kind == "word" {
				if p := parseSANSyntactic(it.val); p != nil && p.san != "" && p.san != "--" {
					firstSAN = p.san
					break
				}
			}
		}

		rawFEN := headers["FEN"]
		startFEN := HealBrokenFEN(rawFEN, firstSAN)
		if rawFEN != "" {
			headers["FEN"] = startFEN
		}
		fenParts := strings.Fields(startFEN)
		startBlack := len(fenParts) > 1 && fenParts[1] == "b"
		startFullMove := 1
		if len(fenParts) > 5 {
			if fm, err := strconv.Atoi(fenParts[5]); err == nil && fm >= 1 {
				startFullMove = fm
			}
		}

		tr := &ChapterTree{
			Root:    []*MoveNode{},
			Headers: headers,
		}
		res := buildSyntacticNodes(ast, 0, startFullMove, startBlack, tr, false, nowMs)
		tr.Root = res.nodes
		if res.firstVar >= 0 {
			fv := res.firstVar
			tr.FirstVariation = &fv
		}

		if len(tr.Root) > 0 || len(headers) > 0 || len(tr.Comments) > 0 {
			trees = append(trees, tr)
		}
	}
	return trees
}

func summarizeSubtreeText(node *MoveNode) string {
	if node == nil {
		return ""
	}
	parts := []string{node.Move}
	if len(node.Comments) > 0 && node.Comments[0].Text != "" {
		parts = append(parts, node.Comments[0].Text)
	}
	if len(node.Children) > 0 && node.Children[0] != nil {
		parts = append(parts, summarizeSubtreeText(node.Children[0]))
	}
	return strings.Join(parts, " ")
}

func recomputeFirstVariation(nodes []*MoveNode) *int {
	minVar := -1
	var walk func([]*MoveNode)
	walk = func(list []*MoveNode) {
		if len(list) == 0 {
			return
		}
		if len(list) > 1 && list[0] != nil {
			idx := list[0].MoveIndex
			if idx >= 0 && (minVar == -1 || idx < minVar) {
				minVar = idx
			}
		}
		for _, n := range list {
			if n != nil && len(n.Children) > 0 {
				walk(n.Children)
			}
		}
	}
	walk(nodes)
	if minVar >= 0 {
		return &minVar
	}
	return nil
}

// EnsureChapterValidated executes stage 2 (lazy legal move validation and FEN healing).
func EnsureChapterValidated(trees []*ChapterTree, chIdx int) {
	if chIdx < 0 || chIdx >= len(trees) || trees[chIdx] == nil || trees[chIdx].Validated {
		return
	}
	tr := trees[chIdx]
	tr.Validated = true

	fen := tr.StartFEN()
	pos := NewPosition()
	if err := pos.LoadFEN(fen); err != nil {
		fen = StartFEN
		if tr.Headers == nil {
			tr.Headers = map[string]string{}
		}
		tr.Headers["FEN"] = fen
		_ = pos.LoadFEN(fen)
	}

	// Heal continuation puzzle whose [FEN] had a typo but previous chapter ended cleanly before it
	if len(tr.Root) > 0 && tr.Root[0] != nil && tr.Root[0].Move != "" && tr.Root[0].Move != "--" {
		testPos := pos.Clone()
		_, _, ok := testPos.ParseSANSloppy(tr.Root[0].Move)
		if !ok && tr.Root[0].rawAlt != "" {
			_, _, ok = testPos.ParseSANSloppy(tr.Root[0].rawAlt)
		}
		if !ok && chIdx > 0 && trees[chIdx-1] != nil {
			EnsureChapterValidated(trees, chIdx-1)
			prev := trees[chIdx-1]
			prevPos, err := NewPositionFromFEN(prev.StartFEN())
			if err == nil {
				cur := prev.Root
				for len(cur) > 0 && cur[0] != nil {
					if cur[0].Move == "--" {
						prevPos.ApplyNullMove()
					} else if mv, _, mvOK := prevPos.ParseSANSloppy(cur[0].Move); mvOK {
						prevPos.ApplyMove(mv)
					} else {
						break
					}
					cur = cur[0].Children
				}
				if _, _, pOK := prevPos.ParseSANSloppy(tr.Root[0].Move); pOK {
					fen = prevPos.FEN()
					if tr.Headers == nil {
						tr.Headers = map[string]string{}
					}
					tr.Headers["FEN"] = fen
					_ = pos.LoadFEN(fen)
				}
			}
		}
	}

	var cleanNodes func(nodes []*MoveNode, curFEN string, parentComments *[]Comment) []*MoveNode
	cleanNodes = func(nodes []*MoveNode, curFEN string, parentComments *[]Comment) []*MoveNode {
		valid := make([]*MoveNode, 0, len(nodes))
		for _, n := range nodes {
			if n == nil || n.Move == "" {
				continue
			}
			sim, err := NewPositionFromFEN(curFEN)
			if err != nil {
				continue
			}
			if n.Move == "--" {
				sim.LoadFEN(FlipTurnFEN(curFEN))
			} else {
				mv, canonSAN, ok := sim.ParseSANSloppy(n.Move)
				if !ok && n.rawAlt != "" {
					mv, canonSAN, ok = sim.ParseSANSloppy(n.rawAlt)
				}
				if !ok {
					if parentComments != nil {
						appendComment(parentComments, Comment{Text: "(" + summarizeSubtreeText(n) + ")"})
					}
					continue
				}
				n.Move = canonSAN
				sim.ApplyMove(mv)
			}
			n.rawAlt = ""
			if len(n.Children) > 0 {
				n.Children = cleanNodes(n.Children, sim.FEN(), &n.Comments)
			} else {
				n.Children = []*MoveNode{}
			}
			valid = append(valid, n)
		}
		return valid
	}

	tr.Root = cleanNodes(tr.Root, fen, &tr.Comments)
	if len(tr.Root) == 1 && tr.Root[0].Move == "--" && len(tr.Root[0].Children) == 0 {
		for _, c := range tr.Root[0].Comments {
			appendComment(&tr.Comments, c)
		}
		tr.Root = []*MoveNode{}
	}
	tr.FirstVariation = recomputeFirstVariation(tr.Root)
}

// IsCachedTreesHealthy checks if loaded progress trees match rawPGN chapter count.
func IsCachedTreesHealthy(cached []*ChapterTree, rawPGN string) bool {
	if len(cached) == 0 {
		return false
	}
	for _, t := range cached {
		if t == nil || t.Root == nil {
			return false
		}
		if len(t.Root) == 1 && t.Root[0] != nil && t.Root[0].Move == "--" && len(t.Root[0].Children) == 0 {
			return false
		}
	}
	if rawPGN != "" {
		chunks := SplitPGNGamesRobust(rawPGN)
		if len(chunks) > len(cached) {
			return false
		}
	}
	return true
}

// SerializeComment formats a Comment slice back to PGN brace block {...}.
func SerializeComments(comments []Comment) string {
	var parts []string
	for _, c := range comments {
		var inner []string
		for _, cmd := range c.Commands {
			if cmd.Key != "" && len(cmd.Values) > 0 {
				inner = append(inner, fmt.Sprintf("[%%%s %s]", cmd.Key, strings.Join(cmd.Values, ",")))
			}
		}
		if t := strings.TrimSpace(c.Text); t != "" {
			clean := strings.ReplaceAll(t, "{", "(")
			clean = strings.ReplaceAll(clean, "}", ")")
			inner = append(inner, clean)
		}
		if len(inner) > 0 {
			parts = append(parts, "{ "+strings.Join(inner, " ")+" }")
		}
	}
	return strings.Join(parts, " ")
}

func serializeMoves(nodes []*MoveNode, fullMove int, isBlack bool, forceNum bool) string {
	if len(nodes) == 0 {
		return ""
	}
	var sb strings.Builder
	main := nodes[0]
	if isBlack {
		if forceNum {
			sb.WriteString(fmt.Sprintf("%d... ", fullMove))
		}
	} else {
		sb.WriteString(fmt.Sprintf("%d. ", fullMove))
	}
	sb.WriteString(main.Move)
	for _, nag := range main.Nags {
		sb.WriteByte(' ')
		sb.WriteString(nag)
	}
	if cStr := SerializeComments(main.Comments); cStr != "" {
		sb.WriteByte(' ')
		sb.WriteString(cStr)
	}
	// Sibling variations (RAVs)
	for _, alt := range nodes[1:] {
		if alt == nil {
			continue
		}
		sb.WriteString(" (")
		sb.WriteString(serializeMoves([]*MoveNode{alt}, fullMove, isBlack, true))
		sb.WriteByte(')')
	}
	// Continue main line
	if len(main.Children) > 0 {
		nextFull := fullMove
		if isBlack {
			nextFull++
		}
		nextForce := isBlack == false && len(nodes) > 1
		if isBlack && len(nodes) > 1 {
			nextForce = true
		}
		sb.WriteByte(' ')
		sb.WriteString(serializeMoves(main.Children, nextFull, !isBlack, nextForce))
	}
	return sb.String()
}

// SerializeChapterToPGN exports a single ChapterTree back to standard PGN.
func SerializeChapterToPGN(tr *ChapterTree) string {
	if tr == nil {
		return ""
	}
	var sb strings.Builder
	standardOrder := []string{"Event", "Site", "Date", "Round", "White", "Black", "Result", "SetUp", "FEN"}
	written := map[string]bool{}
	for _, k := range standardOrder {
		if v, ok := tr.Headers[k]; ok {
			esc := strings.ReplaceAll(v, `\`, `\\`)
			esc = strings.ReplaceAll(esc, `"`, `\"`)
			sb.WriteString(fmt.Sprintf("[%s \"%s\"]\n", k, esc))
			written[k] = true
		}
	}
	var extraKeys []string
	for k := range tr.Headers {
		if !written[k] {
			extraKeys = append(extraKeys, k)
		}
	}
	sort.Strings(extraKeys)
	for _, k := range extraKeys {
		esc := strings.ReplaceAll(tr.Headers[k], `\`, `\\`)
		esc = strings.ReplaceAll(esc, `"`, `\"`)
		sb.WriteString(fmt.Sprintf("[%s \"%s\"]\n", k, esc))
	}
	if len(tr.Headers) > 0 {
		sb.WriteByte('\n')
	}
	if cStr := SerializeComments(tr.Comments); cStr != "" {
		sb.WriteString(cStr)
		sb.WriteByte(' ')
	}
	fenParts := strings.Fields(tr.StartFEN())
	startBlack := len(fenParts) > 1 && fenParts[1] == "b"
	startFull := 1
	if len(fenParts) > 5 {
		if fm, err := strconv.Atoi(fenParts[5]); err == nil && fm >= 1 {
			startFull = fm
		}
	}
	if len(tr.Root) > 0 {
		sb.WriteString(serializeMoves(tr.Root, startFull, startBlack, true))
	}
	res := "*"
	if tr.Headers != nil && strings.TrimSpace(tr.Headers["Result"]) != "" {
		res = strings.TrimSpace(tr.Headers["Result"])
	}
	if len(tr.Root) > 0 || len(tr.Comments) > 0 {
		sb.WriteByte(' ')
	}
	sb.WriteString(res)
	return strings.TrimSpace(sb.String())
}

// SerializeTreesToPGN exports all chapters joined with blank lines.
func SerializeTreesToPGN(trees []*ChapterTree) string {
	var parts []string
	for _, tr := range trees {
		if tr == nil {
			continue
		}
		if s := SerializeChapterToPGN(tr); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n\n") + "\n"
}
