package chess

import (
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf16"
)

// CommentCmd mirrors [%cal ...] / [%csl ...] PGN commands in progress/{id}.json.
type CommentCmd struct {
	Key    string   `json:"key"`
	Values []string `json:"values"`
}

// Comment mirrors a comment entry on a move node or chapter root.
type Comment struct {
	Text     string       `json:"text,omitempty"`
	Commands []CommentCmd `json:"commands,omitempty"`
}

// MoveNode is 100% JSON-compatible with listudy_data/progress/{id}.json.
type MoveNode struct {
	Move      string      `json:"move"`
	Value     int         `json:"value"`
	Children  []*MoveNode `json:"children"`
	Comments  []Comment   `json:"comments,omitempty"`
	Nags      []string    `json:"nags,omitempty"`
	MoveIndex int         `json:"move_index"`
	Updated   int64       `json:"updated"`
	SRSStreak int         `json:"srs_streak,omitempty"`
	Due       int64       `json:"due,omitempty"`

	// Internal parser helpers (not persisted in JSON)
	rawAlt string
}

// ChapterTree is 100% JSON-compatible with listudy_data/progress/{id}.json.
type ChapterTree struct {
	Root           []*MoveNode       `json:"root"`
	Headers        map[string]string `json:"headers,omitempty"`
	Comments       []Comment         `json:"comments,omitempty"`
	FirstVariation *int              `json:"first_variation"`
	Paused         bool              `json:"paused,omitempty"`

	Validated bool `json:"-"`
}

func NewMoveNode(san string, moveIndex int, nowMs int64) *MoveNode {
	return &MoveNode{
		Move:      san,
		Value:     0,
		Children:  []*MoveNode{},
		MoveIndex: moveIndex,
		Updated:   nowMs,
	}
}

func (n *MoveNode) AddNAG(nag string) {
	if nag == "" {
		return
	}
	for _, existing := range n.Nags {
		if existing == nag {
			return
		}
	}
	n.Nags = append(n.Nags, nag)
}

func (n *MoveNode) HasKeyAnnotation() bool {
	if n == nil {
		return false
	}
	for _, nag := range n.Nags {
		if nag == "$1" || nag == "$3" || nag == "$5" {
			return true
		}
	}
	for _, c := range n.Comments {
		if strings.TrimSpace(c.Text) != "" {
			return true
		}
		for _, cmd := range c.Commands {
			if (cmd.Key == "cal" || cmd.Key == "csl") && len(cmd.Values) > 0 {
				return true
			}
		}
	}
	return false
}

func appendComment(holder *[]Comment, c Comment) {
	if strings.TrimSpace(c.Text) == "" && len(c.Commands) == 0 {
		return
	}
	if len(*holder) == 0 {
		cp := Comment{Text: c.Text}
		if len(c.Commands) > 0 {
			cp.Commands = make([]CommentCmd, len(c.Commands))
			for i, cmd := range c.Commands {
				vals := make([]string, len(cmd.Values))
				copy(vals, cmd.Values)
				cp.Commands[i] = CommentCmd{Key: cmd.Key, Values: vals}
			}
		}
		*holder = append(*holder, cp)
		return
	}
	first := &(*holder)[0]
	if c.Text != "" {
		if first.Text != "" {
			first.Text += "\n" + c.Text
		} else {
			first.Text = c.Text
		}
	}
	for _, cmd := range c.Commands {
		vals := make([]string, len(cmd.Values))
		copy(vals, cmd.Values)
		first.Commands = append(first.Commands, CommentCmd{Key: cmd.Key, Values: vals})
	}
}

// StartFEN returns the chapter's starting FEN or standard initial position.
func (t *ChapterTree) StartFEN() string {
	if t != nil && t.Headers != nil {
		if f := strings.TrimSpace(t.Headers["FEN"]); f != "" {
			return f
		}
	}
	return StartFEN
}

// DisplayName builds a clean human-readable chapter title.
func (t *ChapterTree) DisplayName(idx int) string {
	if t == nil {
		return fmt.Sprintf("Cap. %d", idx+1)
	}
	if t.Headers != nil {
		if ev := strings.TrimSpace(t.Headers["Event"]); ev != "" && ev != "?" {
			return ev
		}
		w := strings.TrimSpace(t.Headers["White"])
		b := strings.TrimSpace(t.Headers["Black"])
		if (w != "" && w != "?") || (b != "" && b != "?") {
			if w == "" {
				w = "?"
			}
			if b == "" {
				b = "?"
			}
			return w + " - " + b
		}
	}
	if len(t.Root) > 0 {
		var preview []string
		cur := t.Root
		for i := 0; i < 6 && len(cur) > 0; i++ {
			preview = append(preview, cur[0].Move)
			cur = cur[0].Children
		}
		return fmt.Sprintf("Cap. %d: %s", idx+1, strings.Join(preview, " "))
	}
	return fmt.Sprintf("Cap. %d", idx+1)
}

// TreeChildren returns the slice of nodes reachable via access path [chIdx, i1, i2, ...].
func TreeChildren(trees []*ChapterTree, access []int) []*MoveNode {
	if len(access) == 0 {
		return nil
	}
	ch := access[0]
	if ch < 0 || ch >= len(trees) || trees[ch] == nil {
		return nil
	}
	nodes := trees[ch].Root
	for _, idx := range access[1:] {
		if idx < 0 || idx >= len(nodes) || nodes[idx] == nil {
			return nil
		}
		nodes = nodes[idx].Children
	}
	return nodes
}

// TreeGetNode returns the node at access path [chIdx, i1, ..., iN].
func TreeGetNode(trees []*ChapterTree, access []int) *MoveNode {
	if len(access) < 2 {
		return nil
	}
	parent := TreeChildren(trees, access[:len(access)-1])
	last := access[len(access)-1]
	if last < 0 || last >= len(parent) {
		return nil
	}
	return parent[last]
}

// TreeMoveIndex returns the index of the child with matching SAN, or -1.
func TreeMoveIndex(trees []*ChapterTree, access []int, san string) int {
	for i, n := range TreeChildren(trees, access) {
		if n != nil && n.Move == san {
			return i
		}
	}
	return -1
}

// TreeProgress returns [sumValue, maxValue] identical to tree_utils.js.
func TreeProgress(node *MoveNode) (int, int) {
	if node == nil {
		return 0, 0
	}
	sumVal := node.Value
	maxVal := 5
	for _, c := range node.Children {
		cv, cm := TreeProgress(c)
		sumVal += cv
		maxVal += cm
	}
	return sumVal, maxVal
}

// ChapterProgressPercent returns (pct 0..100, started, overdueNodes, nextDue).
func AnalyzeChapterSRS(tr *ChapterTree, nowMs int64) (pct int, overdue int, started bool, isDue bool, nextDue int64) {
	if tr == nil || len(tr.Root) == 0 || tr.Root[0] == nil {
		return 0, 0, false, false, 0
	}
	sumV, maxV := TreeProgress(tr.Root[0])
	if maxV > 0 {
		pct = int(math.Floor(float64(sumV) / float64(maxV) * 100.0))
	}
	started = sumV > 0
	var walk func([]*MoveNode)
	walk = func(nodes []*MoveNode) {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			if n.Due > 0 {
				if n.Due <= nowMs {
					overdue++
				} else if nextDue == 0 || n.Due < nextDue {
					nextDue = n.Due
				}
			}
			if len(n.Children) > 0 {
				walk(n.Children)
			}
		}
	}
	walk(tr.Root)
	if tr.Paused {
		return pct, 0, started, false, 0
	}
	isDue = overdue > 0 || (started && pct < 100)
	return pct, overdue, started, isDue, nextDue
}

// ComputeStudySRSSummary returns (dueCount, masteredCount, unstartedCount, masteryPct).
func ComputeStudySRSSummary(trees []*ChapterTree) (dueCount, masteredCount, unstartedCount, masteryPct int) {
	if len(trees) == 0 {
		return 0, 0, 0, 0
	}
	nowMs := time.Now().UnixMilli()
	sumPct := 0
	for _, tr := range trees {
		pct, overdue, started, isDue, _ := AnalyzeChapterSRS(tr, nowMs)
		sumPct += pct
		if isDue {
			dueCount++
		}
		if pct >= 100 && overdue == 0 {
			masteredCount++
		}
		if !started {
			unstartedCount++
		}
	}
	masteryPct = int(math.Round(float64(sumPct) / float64(len(trees))))
	return
}

// TreeSize returns the number of nodes in a subtree.
func TreeSize(node *MoveNode) int {
	if node == nil {
		return 0
	}
	total := 1
	for _, c := range node.Children {
		total += TreeSize(c)
	}
	return total
}

// TreeMaxDepth returns max ply depth of a subtree.
func TreeMaxDepth(node *MoveNode) int {
	if node == nil {
		return 0
	}
	if len(node.Children) == 0 {
		return 1
	}
	maxD := 0
	for _, c := range node.Children {
		if d := TreeMaxDepth(c); d > maxD {
			maxD = d
		}
	}
	return 1 + maxD
}

func hasGrandchildren(node *MoveNode) bool {
	if node == nil || len(node.Children) == 0 {
		return false
	}
	for _, c := range node.Children {
		if c != nil && len(c.Children) > 0 {
			return true
		}
	}
	return false
}

// TreeMinValue returns the minimum SRS value in a subtree matching filter.
func TreeMinValue(node *MoveNode) int {
	if node == nil {
		return 5
	}
	cur := node.Value
	for _, c := range node.Children {
		if hasGrandchildren(c) {
			if cv := TreeMinValue(c); cv < cur {
				cur = cv
			}
		}
	}
	return cur
}

// JSStringHash replicates elixir-server/assets/js/modules/hash.js EXACTLY
// including UTF-16 code units and JS reduce() without initial value:
//   const reducer = (acc, value) => (acc + value.charCodeAt(0) || 0) % 100000;
// When s[0] is non-numeric, step 1 produces NaN ("[" + 69 -> "[69" % 100000 = NaN),
// then step 2 computes (NaN + code || 0) % 100000 = 0, and step 3+ sums normally.
func JSStringHash(s string) int {
	units := utf16.Encode([]rune(s))
	if len(units) == 0 {
		return 0
	}
	if len(units) == 1 {
		return int(units[0])
	}
	firstChar := string(rune(units[0]))
	concat := firstChar + fmt.Sprintf("%d", units[1])
	var acc int64
	startIdx := 2
	if parsed, ok := parseJSNumber(concat); ok {
		acc = parsed % 100000
	} else {
		// Step 1 yielded NaN; step 2 yields (NaN + units[2] || 0) % 100000 = 0
		acc = 0
		startIdx = 3
	}
	for i := startIdx; i < len(units); i++ {
		acc = (acc + int64(units[i])) % 100000
	}
	return int(acc)
}

func parseJSNumber(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, true
	}
	var val float64
	if _, err := fmt.Sscanf(s, "%f", &val); err != nil {
		// Check strict digits
		return 0, false
	}
	// Verify no trailing garbage
	for i, r := range s {
		if (r >= '0' && r <= '9') || r == '.' || (i == 0 && (r == '-' || r == '+')) {
			continue
		}
		return 0, false
	}
	return int64(val), true
}

// LegacyCleanPGN matches pgn_v52.js legacy_clean_pgn.
func LegacyCleanPGN(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", "\n")
	s = strings.ReplaceAll(s, "½", "1/2")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&#39;", "'")
	s = strings.ReplaceAll(s, "\ufeff", "")
	s = strings.ReplaceAll(s, ")", " ) ")
	s = strings.ReplaceAll(s, "(", " ( ")
	s = strings.ReplaceAll(s, "{", " { ")
	s = strings.ReplaceAll(s, "}", " } ")
	s = strings.ReplaceAll(s, "0-0-0", "O-O-O")
	s = strings.ReplaceAll(s, "0-0", "O-O")
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return s
}

// CleanPGNNonDestructive matches window.clean_pgn in v5.0.2.
func CleanPGNNonDestructive(raw string) string {
	s := strings.ReplaceAll(raw, "\ufeff", "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&#39;", "'")
	return s
}

// ComputeStudyHashes returns (currentHash, legacyHash) matching study.js exactly.
func ComputeStudyHashes(rawPGN, baseColor string) (string, string) {
	if baseColor != "black" {
		baseColor = "white"
	}
	clean := CleanPGNNonDestructive(rawPGN)
	legacy := LegacyCleanPGN(rawPGN)
	curr := fmt.Sprintf("%d", JSStringHash(clean+baseColor)+3)
	leg := fmt.Sprintf("%d", JSStringHash(legacy+baseColor)+3)
	return curr, leg
}

// ComputeHashesMatch returns true if savedHash matches curr or legacy hash.
func ComputeHashesMatch(savedHash, rawPGN, baseColor string) bool {
	if savedHash == "" {
		return false
	}
	curr, leg := ComputeStudyHashes(rawPGN, baseColor)
	return savedHash == curr || savedHash == leg
}
