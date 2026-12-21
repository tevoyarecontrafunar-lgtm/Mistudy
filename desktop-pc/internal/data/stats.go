package data

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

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

type RecordMoveEvent struct {
	StudyID       string
	StudySlug     string
	StudyTitle    string
	ECOCode       string
	ChapterIdx    int
	ChapterName   string
	AccessPathStr string
	MoveNum       int
	ExpectedSAN   string
	MoveTrail     string
	FEN           string
	Correct       bool
}

type Achievement struct {
	ID       string
	Icon     string
	TitleES  string
	TitleEN  string
	DescES   string
	DescEN   string
	Unlocked bool
}

type StatsSummary struct {
	TodayRight     int
	TodayWrong     int
	TotalRight     int
	TotalWrong     int
	AccuracyPct    int
	StreakDays     int
	TopFailed      []FailedPosEntry
	ByECOList      []ECOStat
	DailyLast14    []DailyRow
	Achievements   []Achievement
}

type DailyRow struct {
	Day   string
	Right int
	Wrong int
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
	ss.ReloadFromDisk()
	return ss
}

func (ss *StatsStore) ReloadFromDisk() {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	fresh := StatsData{
		Daily:     make(map[string]DailyStat),
		ByECO:     make(map[string]ECOStat),
		Positions: make(map[string]FailedPosEntry),
	}
	if raw, err := os.ReadFile(ss.filePath); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		var loaded StatsData
		if json.Unmarshal(raw, &loaded) == nil {
			if loaded.Daily != nil {
				fresh.Daily = loaded.Daily
			}
			if loaded.ByECO != nil {
				fresh.ByECO = loaded.ByECO
			}
			if loaded.Positions != nil {
				fresh.Positions = loaded.Positions
			}
		}
	}
	ss.data = fresh
}

func (ss *StatsStore) saveLocked() {
	raw, err := json.MarshalIndent(ss.data, "", "  ")
	if err != nil {
		return
	}
	_ = AtomicWriteFile(ss.filePath, raw)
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
		if eco != "" {
			pos.ECOCode = eco
		}
		if !ev.Correct {
			pos.Errors++
			pos.LastErrorUnix = time.Now().Unix()
		}
		ss.data.Positions[key] = pos
	}

	ss.saveLocked()
}

func (ss *StatsStore) TodayTotal() (right, wrong int) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	today := time.Now().Format("2006-01-02")
	ds := ss.data.Daily[today]
	return ds.Right, ds.Wrong
}

func (ss *StatsStore) BuildSummary(studyCount, masteredStudies int) StatsSummary {
	ss.mu.Lock()
	defer ss.mu.Unlock()

	now := time.Now()
	todayStr := now.Format("2006-01-02")
	today := ss.data.Daily[todayStr]

	var totalR, totalW int
	for _, d := range ss.data.Daily {
		totalR += d.Right
		totalW += d.Wrong
	}
	acc := 0
	if totalR+totalW > 0 {
		acc = int(float64(totalR) * 100.0 / float64(totalR+totalW))
	}

	// Streak calculation
	streak := 0
	for i := 0; i < 3650; i++ {
		day := now.AddDate(0, 0, -i).Format("2006-01-02")
		d := ss.data.Daily[day]
		if d.Right+d.Wrong > 0 {
			streak++
		} else if i == 0 {
			continue // allow today to not yet be practiced
		} else {
			break
		}
	}

	// Last 14 days
	daily14 := make([]DailyRow, 0, 14)
	for i := 13; i >= 0; i-- {
		day := now.AddDate(0, 0, -i).Format("2006-01-02")
		d := ss.data.Daily[day]
		daily14 = append(daily14, DailyRow{Day: day, Right: d.Right, Wrong: d.Wrong})
	}

	// Top 10 failed positions
	var failed []FailedPosEntry
	for _, p := range ss.data.Positions {
		if p.Errors > 0 {
			failed = append(failed, p)
		}
	}
	sort.Slice(failed, func(i, j int) bool {
		if failed[i].Errors != failed[j].Errors {
			return failed[i].Errors > failed[j].Errors
		}
		return failed[i].LastErrorUnix > failed[j].LastErrorUnix
	})
	if len(failed) > 10 {
		failed = failed[:10]
	}

	// ECO stats sorted by attempts
	ecoList := make([]ECOStat, 0, len(ss.data.ByECO))
	for _, e := range ss.data.ByECO {
		ecoList = append(ecoList, e)
	}
	sort.Slice(ecoList, func(i, j int) bool {
		return ecoList[i].Right+ecoList[i].Wrong > ecoList[j].Right+ecoList[j].Wrong
	})

	totalMoves := totalR + totalW
	achievements := []Achievement{
		{ID: "first_move", Icon: "🌱", TitleES: "Primer Paso", TitleEN: "First Step", DescES: "Completa tu primera jugada entrenada", DescEN: "Complete your first trained move", Unlocked: totalMoves >= 1},
		{ID: "moves_50", Icon: "🔥", TitleES: "Calentamiento (50)", TitleEN: "Warm-up (50)", DescES: "Entrena 50 jugadas", DescEN: "Train 50 moves", Unlocked: totalMoves >= 50},
		{ID: "moves_250", Icon: "⚡", TitleES: "Ritmo Firme (250)", TitleEN: "Steady Pace (250)", DescES: "Entrena 250 jugadas", DescEN: "Train 250 moves", Unlocked: totalMoves >= 250},
		{ID: "moves_1000", Icon: "🏆", TitleES: "Maestro Local (1000)", TitleEN: "Local Master (1000)", DescES: "Entrena 1.000 jugadas", DescEN: "Train 1,000 moves", Unlocked: totalMoves >= 1000},
		{ID: "streak_3", Icon: "📅", TitleES: "Racha 3 días", TitleEN: "3-Day Streak", DescES: "Estudia 3 días seguidos", DescEN: "Study 3 days in a row", Unlocked: streak >= 3},
		{ID: "streak_7", Icon: "🌟", TitleES: "Racha Semanal", TitleEN: "7-Day Streak", DescES: "Estudia 7 días seguidos", DescEN: "Study 7 days in a row", Unlocked: streak >= 7},
		{ID: "library_3", Icon: "📚", TitleES: "Biblioteca", TitleEN: "Library", DescES: "Crea 3 o más estudios", DescEN: "Create 3 or more studies", Unlocked: studyCount >= 3},
		{ID: "master_1", Icon: "👑", TitleES: "Primer Dominio", TitleEN: "First Mastery", DescES: "Lleva un estudio al 100 %", DescEN: "Reach 100% on a study", Unlocked: masteredStudies >= 1},
	}

	return StatsSummary{
		TodayRight:   today.Right,
		TodayWrong:   today.Wrong,
		TotalRight:   totalR,
		TotalWrong:   totalW,
		AccuracyPct:  acc,
		StreakDays:   streak,
		TopFailed:    failed,
		ByECOList:    ecoList,
		DailyLast14:  daily14,
		Achievements: achievements,
	}
}
