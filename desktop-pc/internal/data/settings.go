package data

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type SoundChannel struct {
	Enabled bool    `json:"enabled"`
	Volume  float64 `json:"volume"` // 0.0 .. 1.0
}

type StudyPrefs struct {
	LastChapter  int  `json:"last_chapter"`
	DepthLimit   int  `json:"depth_limit"` // 0, 6, 8, 10, 12, 16
	OnlyKeyMoves bool `json:"only_key_moves"`
}

// DesktopSettings stores native desktop preferences in listudy_data/desktop_settings.json.
type DesktopSettings struct {
	mu sync.Mutex `json:"-"`

	filePath string `json:"-"`

	Locale         string `json:"locale"`           // "es" | "en"
	Theme          string `json:"theme"`            // "dark" | "light"
	BoardStyle     string `json:"board_style"`      // brown, tournament_green, ... or "custom"
	CustomLightHex string `json:"custom_light_hex"` // e.g. "#F0D9B5"
	CustomDarkHex  string `json:"custom_dark_hex"`  // e.g. "#B58863"
	PieceSet       string `json:"piece_set"`        // cburnett, merida, neo, ...

	SoundMove    SoundChannel `json:"sound_move"`
	SoundCapture SoundChannel `json:"sound_capture"`
	SoundSuccess SoundChannel `json:"sound_success"`
	SoundError   SoundChannel `json:"sound_error"`

	SRSPace        float64 `json:"srs_pace"`         // 0.5, 1.0, 1.5
	DailyGoal      int     `json:"daily_goal"`       // e.g. 50
	AltMoveEnabled bool    `json:"alt_move_enabled"` // true by default
	BlitzSeconds   int     `json:"blitz_seconds"`    // 0, 3, 5, 10, 15, 30
	HintMode       string  `json:"hint_mode"`        // "new2x", "new5x", "always", "hidden"
	AutoRetryErr   bool    `json:"auto_retry_err"`
	MoveDelayMs    int     `json:"move_delay_ms"`

	StockfishElo     int    `json:"stockfish_elo"`     // 1000..3000
	StockfishDepth   int    `json:"stockfish_depth"`   // 8..20
	StockfishThreads int    `json:"stockfish_threads"` // 1..8
	StockfishPath    string `json:"stockfish_path"`    // optional custom UCI exe

	PerStudy map[string]StudyPrefs `json:"per_study"`
}

func defaultDesktopSettings(baseDir string) *DesktopSettings {
	return &DesktopSettings{
		filePath:         filepath.Join(baseDir, "desktop_settings.json"),
		Locale:           "es",
		Theme:            "dark",
		BoardStyle:       "tournament_green",
		CustomLightHex:   "#EEEED2",
		CustomDarkHex:    "#769656",
		PieceSet:         "cburnett",
		SoundMove:        SoundChannel{Enabled: true, Volume: 0.75},
		SoundCapture:     SoundChannel{Enabled: true, Volume: 0.85},
		SoundSuccess:     SoundChannel{Enabled: true, Volume: 0.75},
		SoundError:       SoundChannel{Enabled: true, Volume: 0.70},
		SRSPace:          1.0,
		DailyGoal:        50,
		AltMoveEnabled:   true,
		BlitzSeconds:     0,
		HintMode:         "new2x",
		AutoRetryErr:     false,
		MoveDelayMs:      300,
		StockfishElo:     1800,
		StockfishDepth:   12,
		StockfishThreads: 2,
		PerStudy:         map[string]StudyPrefs{},
	}
}

func LoadDesktopSettings(baseDir string) *DesktopSettings {
	s := defaultDesktopSettings(baseDir)
	raw, err := os.ReadFile(s.filePath)
	if err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, s)
	}
	if s.Locale != "en" {
		s.Locale = "es"
	}
	if s.Theme != "light" {
		s.Theme = "dark"
	}
	if s.BoardStyle == "" {
		s.BoardStyle = "tournament_green"
	}
	if s.PieceSet == "" {
		s.PieceSet = "cburnett"
	}
	if s.SRSPace < 0.25 || s.SRSPace > 3.0 {
		s.SRSPace = 1.0
	}
	if s.DailyGoal <= 0 {
		s.DailyGoal = 50
	}
	if s.StockfishElo < 800 || s.StockfishElo > 3200 {
		s.StockfishElo = 1800
	}
	if s.StockfishDepth < 4 || s.StockfishDepth > 24 {
		s.StockfishDepth = 12
	}
	if s.StockfishThreads < 1 {
		s.StockfishThreads = 1
	}
	if s.PerStudy == nil {
		s.PerStudy = map[string]StudyPrefs{}
	}
	return s
}

func (s *DesktopSettings) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return AtomicWriteFile(s.filePath, raw)
}

func (s *DesktopSettings) GetStudyPrefs(studyID string) StudyPrefs {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.PerStudy == nil {
		return StudyPrefs{}
	}
	return s.PerStudy[studyID]
}

func (s *DesktopSettings) SetStudyPrefs(studyID string, p StudyPrefs) {
	s.mu.Lock()
	if s.PerStudy == nil {
		s.PerStudy = map[string]StudyPrefs{}
	}
	s.PerStudy[studyID] = p
	s.mu.Unlock()
	_ = s.Save()
}
