package trainer

import (
	"fmt"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"mistudy-pc/internal/chess"
	"mistudy-pc/internal/data"
)

// SRSIntervalsMs matches study_extras.js SRS_INTERVALS_MS exactly.
var SRSIntervalsMs = []int64{
	0,                        // streak 0 (error -> due immediately)
	10 * 60 * 1000,           // 1 -> 10m
	4 * 60 * 60 * 1000,       // 2 -> 4h
	24 * 60 * 60 * 1000,      // 3 -> 1d
	3 * 24 * 60 * 60 * 1000,  // 4 -> 3d
	7 * 24 * 60 * 60 * 1000,  // 5 -> 7d
	21 * 24 * 60 * 60 * 1000, // 6 -> 21d
	60 * 24 * 60 * 60 * 1000, // 7+ -> 60d
}

const LearnBlockSize = 4

type FeedbackKind int

const (
	FeedbackNone FeedbackKind = iota
	FeedbackInfo
	FeedbackSuccess
	FeedbackWarning // Alt Move / Transposition (non-punitive)
	FeedbackError
)

type AltMoveMatch struct {
	SAN    string
	ChIdx  int
	ChName string
	Kind   string // "alt" | "transposition"
}

type MoveOutcome struct {
	Accepted      bool
	Capture       bool
	Kind          FeedbackKind
	Message       string
	AltMatch      *AltMoveMatch
	LineFinished  bool
	DepthReached  bool
	LearnAdvanced bool
	LearnDone     bool
	OpponentMoves []chess.Move
	AutoSkipped   []string
	RecordedEvent *data.RecordMoveEvent
}

// ChapterSource tracks origin study when running a mixed global session.
type ChapterSource struct {
	Study          data.Study
	OrigChapterIdx int
	OrigTrees      []*chess.ChapterTree
	OrigHash       string
}

type Session struct {
	Store    *data.Store
	Stats    *data.StatsStore
	Settings *data.DesktopSettings

	Study      data.Study
	Hash       string
	Trees      []*chess.ChapterTree
	MixedMode  bool
	MixedTitle string
	Sources    []ChapterSource

	ChapterIdx  int
	UserColor   chess.Color
	Pos         *chess.Position
	CurrAccess  []int // [chIdx, childIdx...] pointing at last played node (len 1 = before first move)
	HistorySAN  []string
	LastMove    *chess.Move
	LastErrPath []int
	LastErrByCh map[int][]int

	DepthLimit   int // 0=full, 6,8,10,12,16
	OnlyKeyMoves bool
	SmartQueue   bool
	TacticsMode  bool
	HintShown    bool

	// Learn mode (progressive 4-move blocks)
	LearnActive          bool
	LearnStage           int
	LearnPhase           string // "demo" | "test"
	LearnUserMoves       int
	LearnAttemptHadError bool

	// Session counters
	SessionRight int
	SessionWrong int
	SessionRun   int

	FeedbackKind FeedbackKind
	FeedbackText string

	dirty bool
}

func NewStudySession(st *data.Store, ss *data.StatsStore, settings *data.DesktopSettings, study data.Study) (*Session, error) {
	trees, hash, err := st.LoadOrBuildStudyTrees(study)
	if err != nil {
		return nil, err
	}
	prefs := settings.GetStudyPrefs(study.ID)
	chIdx := prefs.LastChapter
	if chIdx < 0 || chIdx >= len(trees) {
		chIdx = 0
	}
	s := &Session{
		Store:        st,
		Stats:        ss,
		Settings:     settings,
		Study:        study,
		Hash:         hash,
		Trees:        trees,
		ChapterIdx:   chIdx,
		TacticsMode:  study.IsTactics,
		DepthLimit:   prefs.DepthLimit,
		OnlyKeyMoves: prefs.OnlyKeyMoves,
		LastErrByCh:  map[int][]int{},
	}
	s.StartChapter(chIdx)
	return s, nil
}

// NewMixedSession combines chapters from multiple studies ("due", "random", or "selected").
func NewMixedSession(st *data.Store, ss *data.StatsStore, settings *data.DesktopSettings, studies []data.Study, mode string) (*Session, error) {
	nowMs := time.Now().UnixMilli()
	var mixedTrees []*chess.ChapterTree
	var sources []ChapterSource

	for _, study := range studies {
		trees, hash, err := st.LoadOrBuildStudyTrees(study)
		if err != nil || len(trees) == 0 {
			continue
		}
		for i, tr := range trees {
			if tr == nil || tr.Paused || len(tr.Root) == 0 {
				continue
			}
			_, _, _, isDue, _ := chess.AnalyzeChapterSRS(tr, nowMs)
			if mode == "due" && !isDue {
				continue
			}
			mixedTrees = append(mixedTrees, tr)
			sources = append(sources, ChapterSource{
				Study:          study,
				OrigChapterIdx: i,
				OrigTrees:      trees,
				OrigHash:       hash,
			})
		}
	}
	if len(mixedTrees) == 0 {
		return nil, fmt.Errorf("no chapters match filter (%s)", mode)
	}
	if mode == "random" {
		rng := rand.New(rand.NewSource(time.Now().UnixNano()))
		rng.Shuffle(len(mixedTrees), func(i, j int) {
			mixedTrees[i], mixedTrees[j] = mixedTrees[j], mixedTrees[i]
			sources[i], sources[j] = sources[j], sources[i]
		})
	}
	title := "Repaso mixto (" + mode + ")"
	if mode == "due" {
		title = "📅 Pendientes hoy"
	} else if mode == "random" {
		title = "🎲 Repaso aleatorio"
	} else if mode == "selected" {
		title = "🎯 Selección personalizada"
	}
	s := &Session{
		Store:       st,
		Stats:       ss,
		Settings:    settings,
		Study:       sources[0].Study,
		Trees:       mixedTrees,
		MixedMode:   true,
		MixedTitle:  title,
		Sources:     sources,
		LastErrByCh: map[int][]int{},
	}
	s.StartChapter(0)
	return s, nil
}

func (s *Session) StartChapter(chIdx int) {
	if len(s.Trees) == 0 {
		s.Pos = chess.NewPosition()
		s.CurrAccess = nil
		s.HistorySAN = nil
		s.LastMove = nil
		s.FeedbackKind = FeedbackInfo
		s.FeedbackText = data.T(s.locale(), "notes_only_chapter")
		return
	}
	if chIdx < 0 {
		chIdx = 0
	} else if chIdx >= len(s.Trees) {
		chIdx = len(s.Trees) - 1
	}
	s.ChapterIdx = chIdx
	if s.MixedMode && chIdx < len(s.Sources) {
		s.Study = s.Sources[chIdx].Study
		s.TacticsMode = s.Study.IsTactics
	}
	chess.EnsureChapterValidated(s.Trees, chIdx)
	tr := s.Trees[chIdx]

	pos, err := chess.NewPositionFromFEN(tr.StartFEN())
	if err != nil {
		pos = chess.NewPosition()
	}
	s.Pos = pos
	s.CurrAccess = []int{chIdx}
	s.HistorySAN = nil
	s.LastMove = nil
	s.HintShown = false

	// Determine training side
	if s.TacticsMode {
		s.UserColor = pos.Turn()
	} else if s.Study.BaseColor() == "black" {
		s.UserColor = chess.Black
	} else {
		s.UserColor = chess.White
	}

	if s.LearnActive {
		s.LearnStage = 1
		s.LearnPhase = "demo"
		s.LearnUserMoves = 0
		s.LearnAttemptHadError = false
	}

	if !s.MixedMode {
		p := s.Settings.GetStudyPrefs(s.Study.ID)
		p.LastChapter = chIdx
		p.DepthLimit = s.DepthLimit
		p.OnlyKeyMoves = s.OnlyKeyMoves
		s.Settings.SetStudyPrefs(s.Study.ID, p)
	}

	if len(tr.Root) == 0 {
		s.FeedbackKind = FeedbackInfo
		s.FeedbackText = data.T(s.locale(), "notes_only_chapter")
		return
	}

	s.FeedbackKind = FeedbackInfo
	s.FeedbackText = s.CurrentChapterName()

	// Auto-advance opponent moves if it is not the user's turn (and not in Learn demo)
	if !s.LearnActive || s.LearnPhase == "test" {
		s.AdvanceOpponentAndKeyMoves()
	}
}

func (s *Session) locale() string {
	if s.Settings != nil && s.Settings.Locale == "en" {
		return "en"
	}
	return "es"
}

func (s *Session) CurrentChapter() *chess.ChapterTree {
	if s.ChapterIdx < 0 || s.ChapterIdx >= len(s.Trees) {
		return nil
	}
	return s.Trees[s.ChapterIdx]
}

func (s *Session) CurrentChapterName() string {
	tr := s.CurrentChapter()
	if tr == nil {
		return ""
	}
	name := tr.DisplayName(s.ChapterIdx)
	if s.MixedMode && s.ChapterIdx < len(s.Sources) {
		return s.Sources[s.ChapterIdx].Study.Title + " • " + name
	}
	return name
}

func (s *Session) NextCandidates() []*chess.MoveNode {
	return chess.TreeChildren(s.Trees, s.CurrAccess)
}

func (s *Session) CurrentNode() *chess.MoveNode {
	return chess.TreeGetNode(s.Trees, s.CurrAccess)
}

// CurrentComments returns comment text for the current node (or chapter root).
func (s *Session) CurrentComments() []chess.Comment {
	if len(s.CurrAccess) >= 2 {
		if n := s.CurrentNode(); n != nil && len(n.Comments) > 0 {
			return n.Comments
		}
	}
	if tr := s.CurrentChapter(); tr != nil && len(tr.Comments) > 0 {
		return tr.Comments
	}
	return nil
}

// CurrentCommentText returns formatted plain-text comment for display.
func (s *Session) CurrentCommentText() string {
	comments := s.CurrentComments()
	var parts []string
	for _, c := range comments {
		if t := strings.TrimSpace(c.Text); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.Join(parts, "\n")
}

// CurrentAnnotations extracts [%cal] arrows and [%csl] circles from current node comments.
func (s *Session) CurrentAnnotations() (arrows []string, circles []string) {
	for _, c := range s.CurrentComments() {
		for _, cmd := range c.Commands {
			switch cmd.Key {
			case "cal":
				arrows = append(arrows, cmd.Values...)
			case "csl":
				circles = append(circles, cmd.Values...)
			}
		}
	}
	return
}

// ShouldShowMoveHints returns true when expected move arrows should be shown.
func (s *Session) ShouldShowMoveHints() bool {
	if s.HintShown {
		return true
	}
	if s.LearnActive && s.LearnPhase == "test" {
		return false
	}
	if s.LearnActive && s.LearnPhase == "demo" {
		return true
	}
	if s.TacticsMode {
		return false
	}
	mode := "new2x"
	if s.Settings != nil && s.Settings.HintMode != "" {
		mode = s.Settings.HintMode
	}
	switch mode {
	case "always":
		return true
	case "hidden":
		return false
	case "new5x":
		for _, c := range s.NextCandidates() {
			if c != nil && c.Value < 5 {
				return true
			}
		}
		return false
	default: // "new2x"
		for _, c := range s.NextCandidates() {
			if c != nil && c.Value < 2 {
				return true
			}
		}
		return false
	}
}

// HintArrows returns UCI-encoded hint arrows ("Ge2e4") when hints are active.
func (s *Session) HintArrows() []string {
	if !s.ShouldShowMoveHints() {
		return nil
	}
	var out []string
	for _, n := range s.NextCandidates() {
		if n == nil || n.Move == "--" {
			continue
		}
		mv, _, ok := s.Pos.ParseSANSloppy(n.Move)
		if !ok {
			continue
		}
		color := "G"
		if n.Value >= 2 {
			color = "B"
		}
		out = append(out, color+mv.From.String()+mv.To.String())
	}
	return out
}

func (s *Session) HasReachedDepthLimit() bool {
	if s.DepthLimit <= 0 || len(s.CurrAccess) < 2 {
		return false
	}
	movesPlayed := (len(s.CurrAccess) - 1 + 1) / 2
	return movesPlayed >= s.DepthLimit
}

func (s *Session) ChapterHasUserKeyMoves() bool {
	tr := s.CurrentChapter()
	if tr == nil || len(tr.Root) == 0 {
		return false
	}
	startPos, err := chess.NewPositionFromFEN(tr.StartFEN())
	startSide := chess.White
	if err == nil {
		startSide = startPos.Turn()
	}
	var walk func(nodes []*chess.MoveNode, side chess.Color) bool
	walk = func(nodes []*chess.MoveNode, side chess.Color) bool {
		for _, n := range nodes {
			if n == nil {
				continue
			}
			if side == s.UserColor && n.HasKeyAnnotation() {
				return true
			}
			if len(n.Children) > 0 && walk(n.Children, side.Other()) {
				return true
			}
		}
		return false
	}
	return walk(tr.Root, startSide)
}

func (s *Session) pickOpponentChild(candidates []*chess.MoveNode) (int, *chess.MoveNode) {
	if len(candidates) == 0 {
		return -1, nil
	}
	if len(candidates) == 1 {
		return 0, candidates[0]
	}
	// Prefer branches with lowest SRS value (size-weighted randomization on ties)
	minVal := 999
	var pool []int
	for i, c := range candidates {
		if c == nil {
			continue
		}
		v := chess.TreeMinValue(c)
		if v < minVal {
			minVal = v
			pool = []int{i}
		} else if v == minVal {
			pool = append(pool, i)
		}
	}
	if len(pool) == 0 {
		return 0, candidates[0]
	}
	if len(pool) == 1 {
		return pool[0], candidates[pool[0]]
	}
	totalWeight := 0
	weights := make([]int, len(pool))
	for k, idx := range pool {
		w := chess.TreeSize(candidates[idx])
		if w < 1 {
			w = 1
		}
		weights[k] = w
		totalWeight += w
	}
	r := rand.Intn(totalWeight)
	acc := 0
	for k, idx := range pool {
		acc += weights[k]
		if r < acc {
			return idx, candidates[idx]
		}
	}
	return pool[0], candidates[pool[0]]
}

// AdvanceOpponentAndKeyMoves plays opponent moves (and routine non-key user moves if OnlyKeyMoves is on).
func (s *Session) AdvanceOpponentAndKeyMoves() (played []string, finished bool) {
	hasKey := s.OnlyKeyMoves && s.ChapterHasUserKeyMoves()
	for i := 0; i < 64; i++ {
		if s.HasReachedDepthLimit() {
			return played, true
		}
		cands := s.NextCandidates()
		if len(cands) == 0 {
			return played, true
		}
		if s.Pos.Turn() == s.UserColor {
			if !hasKey {
				return played, false
			}
			// If any candidate at this ply is a key move, stop for user
			anyKey := false
			for _, c := range cands {
				if c != nil && c.HasKeyAnnotation() {
					anyKey = true
					break
				}
			}
			if anyKey {
				return played, false
			}
			// Auto-play routine user move
			n := cands[0]
			if !s.applyTreeMove(0, n) {
				return played, true
			}
			played = append(played, n.Move)
			continue
		}
		// Opponent turn
		idx, n := s.pickOpponentChild(cands)
		if n == nil || !s.applyTreeMove(idx, n) {
			return played, true
		}
		played = append(played, n.Move)
	}
	return played, false
}

func (s *Session) applyTreeMove(childIdx int, n *chess.MoveNode) bool {
	if n.Move == "--" {
		s.Pos.ApplyNullMove()
		s.LastMove = nil
	} else {
		mv, canon, ok := s.Pos.ParseSANSloppy(n.Move)
		if !ok {
			return false
		}
		n.Move = canon
		s.Pos.ApplyMove(mv)
		mvCopy := mv
		s.LastMove = &mvCopy
	}
	s.CurrAccess = append(s.CurrAccess, childIdx)
	s.HistorySAN = append(s.HistorySAN, n.Move)
	return true
}

func (s *Session) markSRSMove(san string, correct bool) {
	cands := s.NextCandidates()
	nowMs := time.Now().UnixMilli()
	pace := 1.0
	if s.Settings != nil && s.Settings.SRSPace >= 0.25 {
		pace = s.Settings.SRSPace
	}
	if correct {
		for _, n := range cands {
			if n != nil && n.Move == san {
				if n.Value < 5 {
					n.Value++
				}
				n.Updated = nowMs
				streak := n.SRSStreak + 1
				if streak >= len(SRSIntervalsMs) {
					streak = len(SRSIntervalsMs) - 1
				}
				n.SRSStreak = streak
				n.Due = nowMs + int64(float64(SRSIntervalsMs[streak])*pace)
				break
			}
		}
	} else {
		for _, n := range cands {
			if n != nil {
				n.Value = 0
				n.Updated = nowMs
				n.SRSStreak = 0
				n.Due = nowMs
			}
		}
	}
	s.dirty = true
}

// SubmitUserMove validates a legal move played on the board or typed as SAN.
func (s *Session) SubmitUserMove(mv chess.Move) MoveOutcome {
	cands := s.NextCandidates()
	if len(cands) == 0 {
		return MoveOutcome{Kind: FeedbackInfo, Message: data.T(s.locale(), "end_of_line"), LineFinished: true}
	}
	playedSAN := s.Pos.FormatSAN(mv)
	fenBefore := s.Pos.FEN()

	matchIdx := chess.TreeMoveIndex(s.Trees, s.CurrAccess, playedSAN)
	if matchIdx == -1 {
		// Check Alt Move / Transposition across the study (non-punitive)
		if s.Settings == nil || s.Settings.AltMoveEnabled {
			if alt := s.FindAltMoveInStudy(fenBefore, playedSAN); alt != nil {
				msg := fmt.Sprintf("🔄 %s existe en otro capítulo: %s", playedSAN, alt.ChName)
				if s.locale() == "en" {
					msg = fmt.Sprintf("🔄 %s exists in another chapter: %s", playedSAN, alt.ChName)
				}
				if alt.Kind == "transposition" {
					msg = fmt.Sprintf("🔄 Transposición válida hacia: %s", alt.ChName)
					if s.locale() == "en" {
						msg = fmt.Sprintf("🔄 Valid transposition to: %s", alt.ChName)
					}
				}
				s.FeedbackKind = FeedbackWarning
				s.FeedbackText = msg
				return MoveOutcome{
					Accepted: false,
					Kind:     FeedbackWarning,
					Message:  msg,
					AltMatch: alt,
				}
			}
		}

		// Record real error
		s.SessionWrong++
		s.SessionRun = 0
		s.LastErrPath = append([]int{}, s.CurrAccess...)
		s.LastErrByCh[s.ChapterIdx] = append([]int{}, s.CurrAccess...)
		if s.LearnActive {
			s.LearnAttemptHadError = true
		}

		ev := s.buildStatEvent(cands[0].Move, fenBefore, false)
		s.markSRSMove(playedSAN, false)
		s.HintShown = true
		if s.Stats != nil {
			s.Stats.RecordEvent(ev, s.Store)
		}
		s.SaveProgressAsync()

		msg := data.T(s.locale(), "wrong_move")
		s.FeedbackKind = FeedbackError
		s.FeedbackText = msg
		return MoveOutcome{
			Accepted:      false,
			Kind:          FeedbackError,
			Message:       msg,
			RecordedEvent: &ev,
		}
	}

	// Correct move!
	ev := s.buildStatEvent(playedSAN, fenBefore, true)
	s.markSRSMove(playedSAN, true)
	s.SessionRight++
	s.SessionRun++
	s.HintShown = false
	node := cands[matchIdx]
	isCap := mv.IsCapture
	s.applyTreeMove(matchIdx, node)
	if s.Stats != nil {
		s.Stats.RecordEvent(ev, s.Store)
	}

	outcome := MoveOutcome{
		Accepted:      true,
		Capture:       isCap,
		Kind:          FeedbackSuccess,
		Message:       data.T(s.locale(), "right_move"),
		RecordedEvent: &ev,
	}

	if s.LearnActive && s.LearnPhase == "test" {
		s.LearnUserMoves++
		target := s.LearnStage * LearnBlockSize
		if s.LearnUserMoves >= target {
			if !s.LearnAttemptHadError {
				s.LearnStage++
				outcome.LearnAdvanced = true
			}
			s.LearnPhase = "demo"
			s.LearnUserMoves = 0
			s.LearnAttemptHadError = false
		}
	}

	if s.HasReachedDepthLimit() {
		outcome.DepthReached = true
		outcome.LineFinished = true
		outcome.Message = data.T(s.locale(), "depth_reached")
		delete(s.LastErrByCh, s.ChapterIdx)
		s.FeedbackKind = FeedbackSuccess
		s.FeedbackText = outcome.Message
		s.SaveProgressAsync()
		return outcome
	}

	autoMoves, finished := s.AdvanceOpponentAndKeyMoves()
	outcome.AutoSkipped = autoMoves
	if finished {
		outcome.LineFinished = true
		outcome.Message = data.T(s.locale(), "end_of_line")
		if s.LearnActive {
			outcome.LearnDone = true
		}
		delete(s.LastErrByCh, s.ChapterIdx)
	}
	s.FeedbackKind = FeedbackSuccess
	s.FeedbackText = outcome.Message
	s.SaveProgressAsync()
	return outcome
}

func (s *Session) buildStatEvent(expectedSAN, fenBefore string, correct bool) data.RecordMoveEvent {
	pathParts := make([]string, len(s.CurrAccess))
	for i, v := range s.CurrAccess {
		pathParts[i] = strconv.Itoa(v)
	}
	moveNum := (len(s.CurrAccess) + 1) / 2
	return data.RecordMoveEvent{
		StudyID:       s.Study.ID,
		StudySlug:     s.Study.Slug,
		StudyTitle:    s.Study.Title,
		ECOCode:       s.Study.ECOCode,
		ChapterIdx:    s.ChapterIdx,
		ChapterName:   s.CurrentChapterName(),
		AccessPathStr: strings.Join(pathParts, ","),
		MoveNum:       moveNum,
		ExpectedSAN:   expectedSAN,
		MoveTrail:     strings.Join(s.HistorySAN, " "),
		FEN:           fenBefore,
		Correct:       correct,
	}
}

// JumpToAccess navigates directly to an access path inside the current (or specified) chapter.
func (s *Session) JumpToAccess(access []int) {
	if len(access) == 0 {
		return
	}
	chIdx := access[0]
	if chIdx < 0 || chIdx >= len(s.Trees) {
		return
	}
	chess.EnsureChapterValidated(s.Trees, chIdx)
	s.ChapterIdx = chIdx
	tr := s.Trees[chIdx]
	pos, err := chess.NewPositionFromFEN(tr.StartFEN())
	if err != nil {
		pos = chess.NewPosition()
	}
	s.Pos = pos
	s.CurrAccess = []int{chIdx}
	s.HistorySAN = nil
	s.LastMove = nil
	s.HintShown = false

	nodes := tr.Root
	for _, idx := range access[1:] {
		if idx < 0 || idx >= len(nodes) || nodes[idx] == nil {
			break
		}
		n := nodes[idx]
		if n.Move == "--" {
			s.Pos.ApplyNullMove()
			s.LastMove = nil
		} else if mv, _, ok := s.Pos.ParseSANSloppy(n.Move); ok {
			s.Pos.ApplyMove(mv)
			mvCopy := mv
			s.LastMove = &mvCopy
		} else {
			break
		}
		s.CurrAccess = append(s.CurrAccess, idx)
		s.HistorySAN = append(s.HistorySAN, n.Move)
		nodes = n.Children
	}
}

func (s *Session) RetryFromLastError() bool {
	path, ok := s.LastErrByCh[s.ChapterIdx]
	if !ok || len(path) == 0 {
		return false
	}
	s.JumpToAccess(path)
	s.FeedbackKind = FeedbackInfo
	s.FeedbackText = "Reintentando desde el último error."
	if s.locale() == "en" {
		s.FeedbackText = "Retrying from last mistake."
	}
	return true
}

func (s *Session) JumpRandomPosition() {
	tr := s.CurrentChapter()
	if tr == nil || len(tr.Root) == 0 {
		return
	}
	var paths [][]int
	var walk func(nodes []*chess.MoveNode, prefix []int, side chess.Color)
	walk = func(nodes []*chess.MoveNode, prefix []int, side chess.Color) {
		if len(nodes) == 0 {
			return
		}
		if side == s.UserColor {
			cp := append([]int{}, prefix...)
			paths = append(paths, cp)
		}
		for i, n := range nodes {
			if n != nil && len(n.Children) > 0 {
				next := append(append([]int{}, prefix...), i)
				walk(n.Children, next, side.Other())
			}
		}
	}
	startSide := s.Pos.Turn()
	if sp, err := chess.NewPositionFromFEN(tr.StartFEN()); err == nil {
		startSide = sp.Turn()
	}
	walk(tr.Root, []int{s.ChapterIdx}, startSide)
	if len(paths) == 0 {
		s.StartChapter(s.ChapterIdx)
		return
	}
	pick := paths[rand.Intn(len(paths))]
	s.JumpToAccess(pick)
}

func (s *Session) PickNextChapter() int {
	if len(s.Trees) == 0 {
		return 0
	}
	if !s.SmartQueue {
		return (s.ChapterIdx + 1) % len(s.Trees)
	}
	nowMs := time.Now().UnixMilli()
	// 1. Active session errors in other non-paused chapters
	for idx := range s.LastErrByCh {
		if idx != s.ChapterIdx && idx >= 0 && idx < len(s.Trees) && s.Trees[idx] != nil && !s.Trees[idx].Paused {
			return idx
		}
	}
	bestOverdue := -1
	maxOverdue := 0
	bestWeak := -1
	lowestPct := 101
	firstUnstarted := -1
	for off := 1; off <= len(s.Trees); off++ {
		idx := (s.ChapterIdx + off) % len(s.Trees)
		tr := s.Trees[idx]
		if tr == nil || tr.Paused {
			continue
		}
		pct, overdue, started, _, _ := chess.AnalyzeChapterSRS(tr, nowMs)
		if overdue > maxOverdue {
			maxOverdue = overdue
			bestOverdue = idx
		}
		if started && pct < 100 && pct < lowestPct {
			lowestPct = pct
			bestWeak = idx
		}
		if !started && firstUnstarted == -1 {
			firstUnstarted = idx
		}
	}
	if bestOverdue != -1 {
		return bestOverdue
	}
	if bestWeak != -1 {
		return bestWeak
	}
	if firstUnstarted != -1 {
		return firstUnstarted
	}
	return (s.ChapterIdx + 1) % len(s.Trees)
}

func (s *Session) TogglePauseCurrentChapter() bool {
	tr := s.CurrentChapter()
	if tr == nil {
		return false
	}
	tr.Paused = !tr.Paused
	s.dirty = true
	s.SaveProgressNow()
	return tr.Paused
}

// ToggleAnnotation modifies a [%cal] arrow or [%csl] circle on the current node and persists it.
func (s *Session) ToggleAnnotation(key, val string) {
	var target *[]chess.Comment
	if len(s.CurrAccess) >= 2 {
		if n := s.CurrentNode(); n != nil {
			target = &n.Comments
		}
	} else if tr := s.CurrentChapter(); tr != nil {
		target = &tr.Comments
	}
	if target == nil {
		return
	}
	if len(*target) == 0 {
		*target = []chess.Comment{{Commands: []chess.CommentCmd{{Key: key, Values: []string{val}}}}}
		s.dirty = true
		s.SaveProgressNow()
		return
	}
	c := &(*target)[0]
	for ci := range c.Commands {
		if c.Commands[ci].Key == key {
			for vi, existing := range c.Commands[ci].Values {
				if existing == val {
					c.Commands[ci].Values = append(c.Commands[ci].Values[:vi], c.Commands[ci].Values[vi+1:]...)
					s.dirty = true
					s.SaveProgressNow()
					return
				}
			}
			c.Commands[ci].Values = append(c.Commands[ci].Values, val)
			s.dirty = true
			s.SaveProgressNow()
			return
		}
	}
	c.Commands = append(c.Commands, chess.CommentCmd{Key: key, Values: []string{val}})
	s.dirty = true
	s.SaveProgressNow()
}

// SetCurrentCommentText replaces the plain text comment on the current node and saves.
func (s *Session) SetCurrentCommentText(text string) {
	text = strings.TrimSpace(text)
	var target *[]chess.Comment
	if len(s.CurrAccess) >= 2 {
		if n := s.CurrentNode(); n != nil {
			target = &n.Comments
		}
	} else if tr := s.CurrentChapter(); tr != nil {
		target = &tr.Comments
	}
	if target == nil {
		return
	}
	if len(*target) == 0 {
		if text == "" {
			return
		}
		*target = []chess.Comment{{Text: text}}
	} else {
		(*target)[0].Text = text
	}
	s.dirty = true
	s.SaveProgressNow()
}

// SaveCurrentStudyPGN serializes trees back to study_pgn/{id}.pgn and re-hashes progress.
func (s *Session) SaveCurrentStudyPGN() error {
	if s.MixedMode || s.Store == nil {
		return nil
	}
	fullPGN := chess.SerializeTreesToPGN(s.Trees)
	if _, err := s.Store.SaveFullPGN(s.Study.ID, []byte(fullPGN)); err != nil {
		return err
	}
	s.Hash, _ = chess.ComputeStudyHashes(fullPGN, s.Study.BaseColor())
	return s.Store.SaveStudyProgress(s.Study, s.Hash, s.Trees)
}

func (s *Session) SaveProgressAsync() {
	if !s.dirty || s.Store == nil {
		return
	}
	s.dirty = false
	go s.SaveProgressNow()
}

func (s *Session) SaveProgressNow() {
	if s.Store == nil {
		return
	}
	if s.MixedMode {
		saved := map[string]bool{}
		for _, src := range s.Sources {
			if saved[src.Study.ID] {
				continue
			}
			saved[src.Study.ID] = true
			_ = s.Store.SaveStudyProgress(src.Study, src.OrigHash, src.OrigTrees)
		}
		return
	}
	_ = s.Store.SaveStudyProgress(s.Study, s.Hash, s.Trees)
}

// FindAltMoveInStudy mirrors study_v5.js two-phase Alt Move & transposition detection (<10ms).
func (s *Session) FindAltMoveInStudy(fenBefore, playedSAN string) *AltMoveMatch {
	searchTrees := s.Trees
	effChIdx := s.ChapterIdx
	if s.MixedMode && s.ChapterIdx < len(s.Sources) {
		searchTrees = s.Sources[s.ChapterIdx].OrigTrees
		effChIdx = s.Sources[s.ChapterIdx].OrigChapterIdx
	}
	if len(searchTrees) == 0 || playedSAN == "" {
		return nil
	}
	curStartFEN4 := chess.NormFEN4(searchTrees[effChIdx].StartFEN())

	// Phase 1: Instant O(chapters * ply) SAN prefix match
	var sameFallback *AltMoveMatch
	for chIdx, tr := range searchTrees {
		if tr == nil || len(tr.Root) == 0 {
			continue
		}
		if chess.NormFEN4(tr.StartFEN()) != curStartFEN4 {
			continue
		}
		if treeHasSANPrefixAndMove(tr.Root, s.HistorySAN, 0, playedSAN) {
			hit := &AltMoveMatch{
				SAN:    playedSAN,
				ChIdx:  chIdx,
				ChName: tr.DisplayName(chIdx),
				Kind:   "alt",
			}
			if chIdx != effChIdx {
				return hit
			}
			if sameFallback == nil {
				sameFallback = hit
			}
		}
	}

	// Phase 2: Move-order transposition check (plies 2..20, strict 10ms cap)
	currPly := len(s.HistorySAN)
	if currPly < 2 || currPly > 20 {
		return sameFallback
	}
	testPos, err := chess.NewPositionFromFEN(fenBefore)
	if err != nil {
		return sameFallback
	}
	mv, cleanSAN, ok := testPos.ParseSANSloppy(playedSAN)
	if !ok {
		return sameFallback
	}
	testPos.ApplyMove(mv)
	preFEN4 := chess.NormFEN4(fenBefore)
	postFEN4 := chess.NormFEN4(testPos.FEN())

	deadline := time.Now().Add(10 * time.Millisecond)
	steps := 0
	const maxSteps = 220

	for off := 1; off <= len(searchTrees); off++ {
		chIdx := (effChIdx + off) % len(searchTrees)
		if chIdx == effChIdx {
			continue
		}
		tr := searchTrees[chIdx]
		if tr == nil || len(tr.Root) == 0 {
			continue
		}
		if time.Now().After(deadline) || steps >= maxSteps {
			break
		}
		sim, err := chess.NewPositionFromFEN(tr.StartFEN())
		if err != nil {
			continue
		}
		var found *AltMoveMatch
		var dfs func(nodes []*chess.MoveNode, ply int)
		dfs = func(nodes []*chess.MoveNode, ply int) {
			if found != nil || ply > currPly+1 || steps >= maxSteps || time.Now().After(deadline) {
				return
			}
			if chess.NormFEN4(sim.FEN()) == preFEN4 {
				for _, n := range nodes {
					if n != nil && n.Move == cleanSAN {
						found = &AltMoveMatch{SAN: cleanSAN, ChIdx: chIdx, ChName: tr.DisplayName(chIdx), Kind: "alt"}
						return
					}
				}
			}
			for _, n := range nodes {
				if found != nil || n == nil || n.Move == "" {
					continue
				}
				steps++
				if steps >= maxSteps || (steps&7 == 0 && time.Now().After(deadline)) {
					return
				}
				if n.Move == "--" {
					continue
				}
				m, _, ok := sim.ParseSANSloppy(n.Move)
				if !ok {
					continue
				}
				sim.ApplyMove(m)
				if chess.NormFEN4(sim.FEN()) == postFEN4 {
					found = &AltMoveMatch{SAN: cleanSAN, ChIdx: chIdx, ChName: tr.DisplayName(chIdx), Kind: "transposition"}
					sim.UndoMove()
					return
				}
				if ply+1 <= currPly+1 && len(n.Children) > 0 {
					dfs(n.Children, ply+1)
				}
				sim.UndoMove()
			}
		}
		dfs(tr.Root, 0)
		if found != nil {
			return found
		}
	}
	return sameFallback
}

func treeHasSANPrefixAndMove(nodes []*chess.MoveNode, hist []string, depth int, targetSAN string) bool {
	if len(nodes) == 0 {
		return false
	}
	if depth >= len(hist) {
		for _, n := range nodes {
			if n != nil && n.Move == targetSAN {
				return true
			}
		}
		return false
	}
	wanted := hist[depth]
	for _, n := range nodes {
		if n != nil && n.Move == wanted && len(n.Children) > 0 {
			if treeHasSANPrefixAndMove(n.Children, hist, depth+1, targetSAN) {
				return true
			}
		}
	}
	return false
}
