package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// ============================================================================
// PERSISTENT STATS & TOP FAILED POSITIONS STORE (listudy_data/stats.json)
// ============================================================================

type DailyStat struct {
	Right int `json:"right"`
	Wrong int `json:"wrong"`
}

type ECOStat struct {
	Code  string `json:"code"`
	Right int    `json:"right"`
	Wrong int    `json:"wrong"`
}

type FailedPosEntry struct {
	Key           string `json:"key"`
	StudyID       string `json:"study_id"`
	StudySlug     string `json:"study_slug"`
	StudyTitle    string `json:"study_title"`
	ChapterIdx    int    `json:"chapter_idx"`
	ChapterName   string `json:"chapter_name"`
	AccessPathStr string `json:"access_path"` // e.g. "0,0,0,1"
	MoveNum       int    `json:"move_num"`
	ExpectedSAN   string `json:"expected_san"`
	MoveTrail     string `json:"move_trail"`
	FEN           string `json:"fen,omitempty"`
	ECOCode       string `json:"eco_code,omitempty"`
	Errors        int    `json:"errors"`
	Attempts      int    `json:"attempts"`
	LastErrorUnix int64  `json:"last_error_unix"`
}

type StatsData struct {
	Daily     map[string]DailyStat      `json:"daily"`
	ByECO     map[string]ECOStat        `json:"by_eco"`
	Positions map[string]FailedPosEntry `json:"positions"`
}

type StatsStore struct {
	mu       sync.Mutex
	filePath string
	data     StatsData
}

func NewStatsStore(baseDir string) *StatsStore {
	fp := filepath.Join(baseDir, "stats.json")
	ss := &StatsStore{
		filePath: fp,
		data: StatsData{
			Daily:     make(map[string]DailyStat),
			ByECO:     make(map[string]ECOStat),
			Positions: make(map[string]FailedPosEntry),
		},
	}
	if raw, err := os.ReadFile(fp); err == nil && len(raw) > 0 {
		var loaded StatsData
		if json.Unmarshal(raw, &loaded) == nil {
			if loaded.Daily == nil {
				loaded.Daily = make(map[string]DailyStat)
			}
			if loaded.ByECO == nil {
				loaded.ByECO = make(map[string]ECOStat)
			}
			if loaded.Positions == nil {
				loaded.Positions = make(map[string]FailedPosEntry)
			}
			ss.data = loaded
		}
	}
	return ss
}

func (ss *StatsStore) saveLocked() {
	raw, err := json.MarshalIndent(ss.data, "", "  ")
	if err != nil {
		return
	}
	_ = atomicWriteFile(ss.filePath, raw)
}

type RecordMoveEvent struct {
	StudyID       string `json:"study_id"`
	StudySlug     string `json:"study_slug"`
	StudyTitle    string `json:"study_title"`
	ECOCode       string `json:"eco_code"`
	ChapterIdx    int    `json:"chapter_idx"`
	ChapterName   string `json:"chapter_name"`
	AccessPathStr string `json:"access_path"`
	MoveNum       int    `json:"move_num"`
	ExpectedSAN   string `json:"expected_san"`
	MoveTrail     string `json:"move_trail"`
	FEN           string `json:"fen"`
	Correct       bool   `json:"correct"`
}

func (ss *StatsStore) RecordEvent(ev RecordMoveEvent, st *Store) {
	ss.mu.Lock()
	defer ss.mu.Unlock()

	today := time.Now().Format("2006-01-02")
	ds := ss.data.Daily[today]
	if ev.Correct {
		ds.Right++
	} else {
		ds.Wrong++
	}
	ss.data.Daily[today] = ds

	eco := strings.ToUpper(strings.TrimSpace(ev.ECOCode))
	if eco == "" && ev.StudyID != "" && st != nil {
		if study, ok := st.GetBySlugOrID(ev.StudyID); ok {
			eco = strings.ToUpper(strings.TrimSpace(study.ECOCode))
			if ev.StudySlug == "" {
				ev.StudySlug = study.Slug
			}
			if ev.StudyTitle == "" {
				ev.StudyTitle = study.Title
			}
		}
	}
	if eco != "" {
		es := ss.data.ByECO[eco]
		es.Code = eco
		if ev.Correct {
			es.Right++
		} else {
			es.Wrong++
		}
		ss.data.ByECO[eco] = es
	}

	if ev.StudyID != "" && ev.AccessPathStr != "" {
		key := fmt.Sprintf("%s:%d:%s", ev.StudyID, ev.ChapterIdx, ev.AccessPathStr)
		pos, exists := ss.data.Positions[key]
		if !exists {
			pos = FailedPosEntry{
				Key:           key,
				StudyID:       ev.StudyID,
				StudySlug:     ev.StudySlug,
				StudyTitle:    ev.StudyTitle,
				ChapterIdx:    ev.ChapterIdx,
				ChapterName:   ev.ChapterName,
				AccessPathStr: ev.AccessPathStr,
				MoveNum:       ev.MoveNum,
				ExpectedSAN:   ev.ExpectedSAN,
				MoveTrail:     ev.MoveTrail,
				FEN:           ev.FEN,
				ECOCode:       eco,
			}
		}
		pos.Attempts++
		if ev.StudySlug != "" {
			pos.StudySlug = ev.StudySlug
		}
		if ev.StudyTitle != "" {
			pos.StudyTitle = ev.StudyTitle
		}
		if ev.ChapterName != "" {
			pos.ChapterName = ev.ChapterName
		}
		if ev.ExpectedSAN != "" {
			pos.ExpectedSAN = ev.ExpectedSAN
		}
		if ev.MoveTrail != "" {
			pos.MoveTrail = ev.MoveTrail
		}
		if ev.FEN != "" {
			pos.FEN = ev.FEN
		}
		if !ev.Correct {
			pos.Errors++
			pos.LastErrorUnix = time.Now().Unix()
		}
		if pos.Errors > 0 {
			ss.data.Positions[key] = pos
		}
	}

	ss.saveLocked()
}

func computeStreaks(daily map[string]DailyStat, now time.Time) (currentStreak, bestStreak, todayRight, todayWrong, totalRight, totalWrong int) {
	var activeDates []time.Time
	activeSet := make(map[string]bool)

	for dateStr, d := range daily {
		totalRight += d.Right
		totalWrong += d.Wrong
		if d.Right+d.Wrong > 0 {
			activeSet[dateStr] = true
			if t, err := time.Parse("2006-01-02", dateStr); err == nil {
				activeDates = append(activeDates, t)
			}
		}
	}

	todayStr := now.Format("2006-01-02")
	if td, ok := daily[todayStr]; ok {
		todayRight = td.Right
		todayWrong = td.Wrong
	}

	// Current streak: count backwards from today (or yesterday if not practiced today yet)
	cursor := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if !activeSet[cursor.Format("2006-01-02")] {
		yesterday := cursor.AddDate(0, 0, -1)
		if activeSet[yesterday.Format("2006-01-02")] {
			cursor = yesterday
		}
	}
	for activeSet[cursor.Format("2006-01-02")] {
		currentStreak++
		cursor = cursor.AddDate(0, 0, -1)
	}

	// Best streak
	sort.Slice(activeDates, func(i, j int) bool {
		return activeDates[i].Before(activeDates[j])
	})
	run := 0
	for i, dt := range activeDates {
		if i == 0 {
			run = 1
		} else {
			diffDays := int(dt.Sub(activeDates[i-1]).Hours() / 24)
			if diffDays == 1 {
				run++
			} else if diffDays > 1 {
				run = 1
			}
		}
		if run > bestStreak {
			bestStreak = run
		}
	}
	if currentStreak > bestStreak {
		bestStreak = currentStreak
	}
	return
}

// ============================================================================
// PROGRESS TREE SCANNER FOR SRS FORECAST & CATALOG PRACTICED DETECTION
// ============================================================================

type savedProgressFile struct {
	Hash  string          `json:"hash"`
	Trees []savedTreeItem `json:"trees"`
}

type savedTreeItem struct {
	Headers map[string]string `json:"headers"`
	Root    []savedMoveNode   `json:"root"`
	Paused  bool              `json:"paused,omitempty"`
}

type savedMoveNode struct {
	Move      string          `json:"move"`
	Value     int             `json:"value"`
	SRSStreak int             `json:"srs_streak"`
	Due       float64         `json:"due"`
	Errors    int             `json:"errors"`
	Attempts  int             `json:"attempts"`
	Children  []savedMoveNode `json:"children"`
}

func walkSavedNodes(nodes []savedMoveNode, fn func(n savedMoveNode, access []int, trail []string), prefixAccess []int, prefixTrail []string) {
	for idx, n := range nodes {
		curAcc := append(append([]int{}, prefixAccess...), idx)
		curTrail := append(append([]string{}, prefixTrail...), n.Move)
		fn(n, curAcc, curTrail)
		if len(n.Children) > 0 {
			walkSavedNodes(n.Children, fn, curAcc, curTrail)
		}
	}
}

func analyzeSavedChapter(t savedTreeItem, nowMs float64) (practiced bool, pct int, isDue bool) {
	totalVal := 0
	totalMax := 0
	overdue := 0

	walkSavedNodes(t.Root, func(n savedMoveNode, _ []int, _ []string) {
		v := n.Value
		if v < 0 {
			v = 0
		}
		if v > 5 {
			v = 5
		}
		totalVal += v
		totalMax += 5
		if v > 0 || n.Attempts > 0 || n.Errors > 0 || n.Due > 0 {
			practiced = true
		}
		if n.Due > 0 && n.Due <= nowMs {
			overdue++
		}
	}, nil, nil)

	if totalMax > 0 {
		pct = (totalVal * 100) / totalMax
	}
	if !t.Paused {
		isDue = overdue > 0 || (practiced && pct < 100)
	}
	return
}

var pgnHeaderExtractRe = regexp.MustCompile(`^\[\s*([A-Za-z0-9_]+)\s+"((?:[^"\\]|\\.)*)"\s*\]$`)

type rawChapterMeta struct {
	Index  int    `json:"index"`
	Title  string `json:"title"`
	HasFEN bool   `json:"has_fen"`
}

func extractPGNChapterTitles(pgnBytes []byte, defaultLabel string) []rawChapterMeta {
	pgnBytes = normalizePGNBytes(pgnBytes)
	lines := strings.Split(string(pgnBytes), "\n")
	var chapters []rawChapterMeta
	headers := map[string]string{}
	seenMoves := false
	hasAnyMoves := false
	inBrace := false

	flushChapter := func() {
		idx := len(chapters)
		ev := strings.TrimSpace(headers["Event"])
		if ev == "?" {
			ev = ""
		}
		w := strings.TrimSpace(headers["White"])
		if w == "?" {
			w = ""
		}
		b := strings.TrimSpace(headers["Black"])
		if b == "?" {
			b = ""
		}
		title := ""
		if w != "" && b != "" {
			if ev != "" {
				title = fmt.Sprintf("#%d %s - %s (%s)", idx+1, w, b, ev)
			} else {
				title = fmt.Sprintf("#%d %s - %s", idx+1, w, b)
			}
		} else if ev != "" {
			title = ev
		} else {
			title = fmt.Sprintf("%s %d", defaultLabel, idx+1)
		}
		fenHdr := strings.TrimSpace(headers["FEN"])
		isCustomFen := fenHdr != "" && !strings.HasPrefix(fenHdr, "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w")
		chapters = append(chapters, rawChapterMeta{
			Index:  idx,
			Title:  title,
			HasFEN: isCustomFen,
		})
		headers = map[string]string{}
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(strings.TrimPrefix(rawLine, "\ufeff"))
		m := pgnHeaderExtractRe.FindStringSubmatch(line)
		isHeader := !inBrace && len(m) == 3

		if isHeader {
			if seenMoves {
				flushChapter()
				seenMoves = false
			}
			headers[m[1]] = m[2]
		} else if line != "" {
			seenMoves = true
			hasAnyMoves = true
		}

		for i := 0; i < len(rawLine); i++ {
			ch := rawLine[i]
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
	if seenMoves || (len(chapters) == 0 && hasAnyMoves) {
		flushChapter()
	}
	return chapters
}

// ============================================================================
// HTTP API HANDLERS FOR v4 (CATALOG, STATS, MIXED REVIEW, AUDIT)
// ============================================================================

type CatalogChapterInfo struct {
	Index     int    `json:"index"`
	Title     string `json:"title"`
	HasFEN    bool   `json:"has_fen"`
	Practiced bool   `json:"practiced"`
	Pct       int    `json:"pct"`
	IsDue     bool   `json:"is_due"`
	Paused    bool   `json:"paused"`
}

type CatalogStudyInfo struct {
	ID                string               `json:"id"`
	Slug              string               `json:"slug"`
	Title             string               `json:"title"`
	Color             string               `json:"color"`
	IsTactics         bool                 `json:"is_tactics"`
	ECOCode           string               `json:"eco_code"`
	OpeningLabel      string               `json:"opening_label"`
	GameCount         int                  `json:"game_count"`
	DueCount          int                  `json:"due_count"`
	MasteryPct        int                  `json:"mastery_pct"`
	PracticedChapters int                  `json:"practiced_chapters"`
	Chapters          []CatalogChapterInfo `json:"chapters"`
	PGN               string               `json:"pgn,omitempty"`
}

func (app *App) handleStudiesCatalog(w http.ResponseWriter, r *http.Request) {
	loc := "es"
	if strings.Contains(r.Header.Get("Referer"), "/en") || r.URL.Query().Get("locale") == "en" {
		loc = "en"
	}
	d := getDict(loc)
	includePGN := r.URL.Query().Get("include_pgn") == "1"
	studies := app.store.ListAll()
	nowMs := float64(time.Now().UnixMilli())

	out := make([]CatalogStudyInfo, 0, len(studies))
	for _, s := range studies {
		pgnBytes, _ := os.ReadFile(app.store.PGNPath(s.ID))
		rawChs := extractPGNChapterTitles(pgnBytes, d["i18n_translation_chapter"])

		var prog savedProgressFile
		if pBytes, err := os.ReadFile(app.store.ProgressPath(s.ID)); err == nil && len(pBytes) > 0 {
			_ = json.Unmarshal(pBytes, &prog)
		}

		chInfos := make([]CatalogChapterInfo, 0, len(rawChs))
		practicedCount := 0
		for i, rc := range rawChs {
			ci := CatalogChapterInfo{
				Index:  i,
				Title:  rc.Title,
				HasFEN: rc.HasFEN,
			}
			if i < len(prog.Trees) {
				prac, pct, due := analyzeSavedChapter(prog.Trees[i], nowMs)
				ci.Practiced = prac
				ci.Pct = pct
				ci.IsDue = due
				ci.Paused = prog.Trees[i].Paused
				if prac {
					practicedCount++
				}
			}
			chInfos = append(chInfos, ci)
		}

		item := CatalogStudyInfo{
			ID:                s.ID,
			Slug:              s.Slug,
			Title:             s.Title,
			Color:             s.Color,
			IsTactics:         s.IsTactics,
			ECOCode:           s.ECOCode,
			OpeningLabel:      s.OpeningDisplay(loc),
			GameCount:         len(chInfos),
			DueCount:          s.DueCount,
			MasteryPct:        s.MasteryPct,
			PracticedChapters: practicedCount,
			Chapters:          chInfos,
		}
		if includePGN {
			item.PGN = string(pgnBytes)
		}
		out = append(out, item)
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":      true,
		"studies": out,
	})
}

func (app *App) handleRecordStatsEvent(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	var ev RecordMoveEvent
	if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}
	if app.stats != nil {
		app.stats.RecordEvent(ev, app.store)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

type ForecastDay struct {
	Label    string `json:"label"`
	DateISO  string `json:"date_iso"`
	DueNodes int    `json:"due_nodes"`
}

type ECOFamilyRow struct {
	Family      string `json:"family"`
	Label       string `json:"label"`
	Studies     int    `json:"studies"`
	MasteryPct  int    `json:"mastery_pct"`
	AccuracyPct int    `json:"accuracy_pct"`
	Attempts    int    `json:"attempts"`
}

func (app *App) buildStatsDashboard(locale string) map[string]any {
	now := time.Now()
	d := getDict(locale)

	app.stats.mu.Lock()
	dailyCopy := make(map[string]DailyStat, len(app.stats.data.Daily))
	for k, v := range app.stats.data.Daily {
		dailyCopy[k] = v
	}
	ecoCopy := make(map[string]ECOStat, len(app.stats.data.ByECO))
	for k, v := range app.stats.data.ByECO {
		ecoCopy[k] = v
	}
	posMap := make(map[string]FailedPosEntry, len(app.stats.data.Positions))
	for k, v := range app.stats.data.Positions {
		posMap[k] = v
	}
	app.stats.mu.Unlock()

	curStreak, bestStreak, todayRight, todayWrong, totalRight, totalWrong := computeStreaks(dailyCopy, now)

	// Prepare 7-day SRS forecast buckets (Day 0 = Today + overdue, Day 1 = Tomorrow ... Day 6)
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	dayEndsMs := make([]float64, 7)
	forecast := make([]ForecastDay, 7)
	dayNamesES := []string{"Dom", "Lun", "Mar", "Mié", "Jue", "Vie", "Sáb"}
	dayNamesEN := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

	for i := 0; i < 7; i++ {
		dayDate := startOfToday.AddDate(0, 0, i)
		endOfDay := dayDate.Add(24*time.Hour - time.Millisecond)
		dayEndsMs[i] = float64(endOfDay.UnixMilli())
		lbl := ""
		if i == 0 {
			lbl = d["stats_day_today"]
		} else if i == 1 {
			lbl = d["stats_day_tomorrow"]
		} else {
			if locale == "en" {
				lbl = fmt.Sprintf("%s %d", dayNamesEN[int(dayDate.Weekday())], dayDate.Day())
			} else {
				lbl = fmt.Sprintf("%s %d", dayNamesES[int(dayDate.Weekday())], dayDate.Day())
			}
		}
		forecast[i] = ForecastDay{
			Label:   lbl,
			DateISO: dayDate.Format("2006-01-02"),
		}
	}

	// Scan all studies & saved progress trees for SRS 7-day forecast, ECO family mastery, and fallback failed nodes
	studies := app.store.ListAll()
	type ecoAgg struct {
		studies int
		sumPct  int
		right   int
		wrong   int
	}
	volAgg := map[string]*ecoAgg{
		"A": {}, "B": {}, "C": {}, "D": {}, "E": {}, "OTHER": {},
	}

	for _, s := range studies {
		vol := "OTHER"
		if len(s.ECOCode) > 0 {
			first := strings.ToUpper(s.ECOCode[:1])
			if _, ok := volAgg[first]; ok {
				vol = first
			}
		}
		volAgg[vol].studies++
		volAgg[vol].sumPct += s.MasteryPct

		var prog savedProgressFile
		pBytes, err := os.ReadFile(app.store.ProgressPath(s.ID))
		if err != nil || len(pBytes) == 0 {
			continue
		}
		if json.Unmarshal(pBytes, &prog) != nil {
			continue
		}

		for chIdx, tr := range prog.Trees {
			chName := strings.TrimSpace(tr.Headers["Event"])
			if chName == "" || chName == "?" {
				chName = fmt.Sprintf("%s %d", d["i18n_translation_chapter"], chIdx+1)
			}
			// Walk tree nodes
			var scan func(nodes []savedMoveNode, parentAccess []int, parentTrail []string, ply int)
			scan = func(nodes []savedMoveNode, parentAccess []int, parentTrail []string, ply int) {
				if len(nodes) == 0 {
					return
				}
				// Check node due dates for 7-day forecast & collect node-level errors if not already in posMap
				maxNodeErr := 0
				var expectedSANs []string
				for idx, n := range nodes {
					expectedSANs = append(expectedSANs, n.Move)
					if !tr.Paused && n.Due > 0 {
						for dayIdx := 0; dayIdx < 7; dayIdx++ {
							if n.Due <= dayEndsMs[dayIdx] {
								forecast[dayIdx].DueNodes++
								break
							}
						}
					}
					if n.Errors > maxNodeErr {
						maxNodeErr = n.Errors
					}
					curAcc := append(append([]int{}, parentAccess...), idx)
					moveLbl := n.Move
					moveNum := 1 + (ply / 2)
					if ply%2 == 0 {
						moveLbl = fmt.Sprintf("%d.%s", moveNum, n.Move)
					} else if len(parentTrail) == 0 {
						moveLbl = fmt.Sprintf("%d...%s", moveNum, n.Move)
					}
					curTrail := append(append([]string{}, parentTrail...), moveLbl)
					if len(n.Children) > 0 {
						scan(n.Children, curAcc, curTrail, ply+1)
					}
				}
				if maxNodeErr > 0 {
					accParts := make([]string, len(parentAccess))
					for i, v := range parentAccess {
						accParts[i] = fmt.Sprintf("%d", v)
					}
					accStr := strings.Join(accParts, ",")
					key := fmt.Sprintf("%s:%d:%s", s.ID, chIdx, accStr)
					if existing, ok := posMap[key]; !ok || maxNodeErr > existing.Errors {
						posMap[key] = FailedPosEntry{
							Key:           key,
							StudyID:       s.ID,
							StudySlug:     s.Slug,
							StudyTitle:    s.Title,
							ChapterIdx:    chIdx,
							ChapterName:   chName,
							AccessPathStr: accStr,
							MoveNum:       1 + (ply / 2),
							ExpectedSAN:   strings.Join(expectedSANs, " / "),
							MoveTrail:     strings.Join(parentTrail, " "),
							ECOCode:       s.ECOCode,
							Errors:        maxNodeErr,
							Attempts:      maxNodeErr,
						}
					}
				}
			}
			scan(tr.Root, []int{chIdx}, nil, 0)
		}
	}

	for code, es := range ecoCopy {
		vol := "OTHER"
		if len(code) > 0 {
			first := strings.ToUpper(code[:1])
			if _, ok := volAgg[first]; ok {
				vol = first
			}
		}
		volAgg[vol].right += es.Right
		volAgg[vol].wrong += es.Wrong
	}

	volTitlesES := map[string]string{
		"A":     "Vol. A (A00–A99) — Flanco, Inglesa, Réti, Holandesa",
		"B":     "Vol. B (B00–B99) — Semiabiertas (Siciliana, Caro-Kann, Pirc)",
		"C":     "Vol. C (C00–C99) — Abiertas (Española, Italiana) y Francesa",
		"D":     "Vol. D (D00–D99) — Cerradas, Gambito de Dama, Eslava, Grünfeld",
		"E":     "Vol. E (E00–E99) — Defensas Indias y Catalana",
		"OTHER": " Táctica / Finales / Sin código ECO",
	}
	volTitlesEN := map[string]string{
		"A":     "Vol. A (A00–A99) — Flank, English, Réti, Dutch",
		"B":     "Vol. B (B00–B99) — Semi-Open (Sicilian, Caro-Kann, Pirc)",
		"C":     "Vol. C (C00–C99) — Open Games (Ruy Lopez, Italian) & French",
		"D":     "Vol. D (D00–D99) — Closed, Queen's Gambit, Slav, Grünfeld",
		"E":     "Vol. E (E00–E99) — Indian Defenses & Catalan",
		"OTHER": "Tactics / Endgames / Uncategorized",
	}

	var ecoRows []ECOFamilyRow
	for _, k := range []string{"A", "B", "C", "D", "E", "OTHER"} {
		agg := volAgg[k]
		attempts := agg.right + agg.wrong
		if agg.studies == 0 && attempts == 0 {
			continue
		}
		mast := 0
		if agg.studies > 0 {
			mast = agg.sumPct / agg.studies
		}
		acc := 100
		if attempts > 0 {
			acc = (agg.right * 100) / attempts
		}
		lbl := volTitlesES[k]
		if locale == "en" {
			lbl = volTitlesEN[k]
		}
		ecoRows = append(ecoRows, ECOFamilyRow{
			Family:      k,
			Label:       strings.TrimSpace(lbl),
			Studies:     agg.studies,
			MasteryPct:  mast,
			AccuracyPct: acc,
			Attempts:    attempts,
		})
	}

	// Top 10 most failed positions
	allFailed := make([]FailedPosEntry, 0, len(posMap))
	for _, p := range posMap {
		if p.Errors > 0 {
			allFailed = append(allFailed, p)
		}
	}
	sort.Slice(allFailed, func(i, j int) bool {
		if allFailed[i].Errors != allFailed[j].Errors {
			return allFailed[i].Errors > allFailed[j].Errors
		}
		return allFailed[i].LastErrorUnix > allFailed[j].LastErrorUnix
	})
	if len(allFailed) > 10 {
		allFailed = allFailed[:10]
	}

	maxForecast := 1
	for _, fd := range forecast {
		if fd.DueNodes > maxForecast {
			maxForecast = fd.DueNodes
		}
	}

	totalAttempts := totalRight + totalWrong
	globalAcc := 100
	if totalAttempts > 0 {
		globalAcc = (totalRight * 100) / totalAttempts
	}

	return map[string]any{
		"current_streak": curStreak,
		"best_streak":    bestStreak,
		"today_moves":    todayRight + todayWrong,
		"total_moves":    totalAttempts,
		"global_acc_pct": globalAcc,
		"forecast":       forecast,
		"max_forecast":   maxForecast,
		"eco_rows":       ecoRows,
		"top_failed":     allFailed,
	}
}

func (app *App) handleStatsDashboardAPI(w http.ResponseWriter, r *http.Request) {
	loc := "es"
	if r.URL.Query().Get("locale") == "en" || strings.Contains(r.Header.Get("Referer"), "/en") {
		loc = "en"
	}
	payload := app.buildStatsDashboard(loc)
	payload["ok"] = true
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(payload)
}

func (app *App) handleStatsPage(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	dash := app.buildStatsDashboard(loc)
	dash["Locale"] = loc
	dash["D"] = d

	var buf bytes.Buffer
	_ = statsPageTmpl.Execute(&buf, dash)
	renderPage(w, r, loc, d["nav_stats"], template.HTML(buf.String()))
}

func (app *App) handleRepertoireAudit(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	var buf bytes.Buffer
	_ = auditPageTmpl.Execute(&buf, map[string]any{
		"Locale":  loc,
		"D":       d,
		"Studies": app.store.ListAll(),
	})
	renderPage(w, r, loc, d["nav_audit"], template.HTML(buf.String()))
}

func (app *App) handleMixedReview(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	if mode == "" {
		mode = "random"
	}
	heading := d["home_random_review_btn"]
	if mode == "custom" {
		heading = d["home_select_review_btn"]
	} else if mode == "top_errors" {
		heading = d["stats_train_top10_btn"]
	}

	fakeStudy := Study{
		ID:        "mixed_session",
		Slug:      "mixed-session",
		Title:     heading,
		Color:     "white",
		GameCount: 0,
	}
	var buf bytes.Buffer
	_ = studyShowTmpl.Execute(&buf, map[string]any{
		"Locale":         loc,
		"D":              d,
		"Study":          fakeStudy,
		"UpdatedUnix":    time.Now().UnixNano(),
		"IsMixedSession": true,
		"MixedMode":      mode,
	})
	renderPage(w, r, loc, heading, template.HTML(buf.String()))
}
