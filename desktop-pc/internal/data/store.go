package data

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"mistudy-pc/internal/chess"
)

var DefaultOpenings = []string{
	"Repertorio Personal",
	"Apertura Abierta (1.e4 e5)",
	"Defensa Siciliana",
	"Defensa Francesa",
	"Defensa Caro-Kann",
	"Gambito de Dama",
	"Defensa India de Rey",
	"Defensa Nimzoindia",
	"Defensa Eslava",
	"Apertura Inglesa",
	"Sistema Londres",
	"Finales / Táctica",
}

// Study mirrors portable/storage.go JSON schema 1:1.
type Study struct {
	ID           string    `json:"id"`
	Slug         string    `json:"slug"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Color        string    `json:"color"` // "white" or "black"
	IsTactics    bool      `json:"is_tactics,omitempty"`
	OpeningIndex int       `json:"opening_index"`
	ECOCode      string    `json:"eco_code,omitempty"`
	ECOLabelES   string    `json:"eco_label_es,omitempty"`
	ECOLabelEN   string    `json:"eco_label_en,omitempty"`
	DueCount     int       `json:"due_count"`
	MasteryPct   int       `json:"mastery_pct"`
	LichessStudy string    `json:"lichess_study,omitempty"`
	Favorite     bool      `json:"favorite"`
	GameCount    int       `json:"game_count"`
	SizeBytes    int64     `json:"size_bytes"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (s Study) BaseColor() string {
	if s.Color == "black" {
		return "black"
	}
	return "white"
}

func (s Study) OpeningName() string {
	if s.OpeningIndex >= 0 && s.OpeningIndex < len(DefaultOpenings) {
		return DefaultOpenings[s.OpeningIndex]
	}
	return DefaultOpenings[0]
}

func (s Study) OpeningDisplay(locale string) string {
	if s.ECOCode != "" {
		if locale == "en" && s.ECOLabelEN != "" {
			return s.ECOLabelEN
		}
		if locale != "en" && s.ECOLabelES != "" {
			return s.ECOLabelES
		}
		if lbl := ResolveECOLabel(s.ECOCode, locale); lbl != "" {
			return lbl
		}
		return s.ECOCode
	}
	return s.OpeningName()
}

func (s Study) HumanSize() string {
	if s.SizeBytes < 1024 {
		return fmt.Sprintf("%d B", s.SizeBytes)
	}
	if s.SizeBytes < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(s.SizeBytes)/1024.0)
	}
	return fmt.Sprintf("%.2f MB", float64(s.SizeBytes)/(1024.0*1024.0))
}

// ProgressRecord mirrors listudy_data/progress/{id}.json schema 1:1.
type ProgressRecord struct {
	Hash      string               `json:"hash"`
	Trees     []*chess.ChapterTree `json:"trees"`
	UpdatedAt int64                `json:"updated_at"`
}

type Store struct {
	mu          sync.RWMutex
	progressMu  sync.Mutex
	baseDir     string
	pgnDir      string
	progressDir string
	metaFile    string
	studies     []Study
}

func DefaultDataDir() string {
	exePath, err := os.Executable()
	if err == nil {
		return filepath.Join(filepath.Dir(exePath), "listudy_data")
	}
	abs, _ := filepath.Abs("listudy_data")
	return abs
}

func AtomicWriteFile(destPath string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(destPath), ".tmp-*")
	if err != nil {
		return os.WriteFile(destPath, data, 0o644)
	}
	tmpName := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	_ = os.Chmod(tmpName, 0o644)
	if err := os.Rename(tmpName, destPath); err != nil {
		_ = os.Remove(tmpName)
		return os.WriteFile(destPath, data, 0o644)
	}
	return nil
}

func NewStore(baseDir string) (*Store, error) {
	abs, err := filepath.Abs(baseDir)
	if err == nil {
		baseDir = abs
	}
	pgnDir := filepath.Join(baseDir, "study_pgn")
	progressDir := filepath.Join(baseDir, "progress")
	if err := os.MkdirAll(pgnDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(progressDir, 0o755); err != nil {
		return nil, err
	}
	st := &Store{
		baseDir:     baseDir,
		pgnDir:      pgnDir,
		progressDir: progressDir,
		metaFile:    filepath.Join(baseDir, "studies.json"),
		studies:     []Study{},
	}
	if err := st.load(); err != nil {
		return nil, err
	}
	return st, nil
}

func (st *Store) BaseDir() string     { return st.baseDir }
func (st *Store) PGNDir() string      { return st.pgnDir }
func (st *Store) ProgressDir() string { return st.progressDir }

func (st *Store) load() error {
	data, err := os.ReadFile(st.metaFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		st.studies = []Study{}
		return nil
	}
	var loaded []Study
	if err := json.Unmarshal(data, &loaded); err != nil {
		return err
	}
	st.studies = loaded
	return nil
}

func (st *Store) ReloadFromDisk() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	_ = os.MkdirAll(st.pgnDir, 0o755)
	_ = os.MkdirAll(st.progressDir, 0o755)
	return st.load()
}

func (st *Store) saveLocked() error {
	data, err := json.MarshalIndent(st.studies, "", "  ")
	if err != nil {
		return err
	}
	return AtomicWriteFile(st.metaFile, data)
}

func (st *Store) BackfillECO() {
	st.mu.Lock()
	defer st.mu.Unlock()
	changed := false
	for i := range st.studies {
		if st.studies[i].ECOCode != "" {
			continue
		}
		pgnPath := filepath.Join(st.pgnDir, st.studies[i].ID+".pgn")
		raw, err := os.ReadFile(pgnPath)
		if err != nil || len(raw) == 0 {
			continue
		}
		code, es, en := DetectECOFromPGN(raw)
		if code != "" {
			st.studies[i].ECOCode = code
			st.studies[i].ECOLabelES = es
			st.studies[i].ECOLabelEN = en
			changed = true
		}
	}
	if changed {
		_ = st.saveLocked()
	}
}

func (st *Store) UpdateSRSSummary(slugOrID string, dueCount, masteryPct int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	idPrefix := strings.SplitN(slugOrID, "-", 2)[0]
	for i, s := range st.studies {
		if s.Slug == slugOrID || s.ID == slugOrID || s.ID == idPrefix {
			if dueCount < 0 {
				dueCount = 0
			}
			if masteryPct < 0 {
				masteryPct = 0
			} else if masteryPct > 100 {
				masteryPct = 100
			}
			if st.studies[i].DueCount != dueCount || st.studies[i].MasteryPct != masteryPct {
				st.studies[i].DueCount = dueCount
				st.studies[i].MasteryPct = masteryPct
				_ = st.saveLocked()
			}
			return
		}
	}
}

func (st *Store) CountByECO() map[string]int {
	st.mu.RLock()
	defer st.mu.RUnlock()
	counts := make(map[string]int)
	for _, s := range st.studies {
		if s.ECOCode != "" {
			counts[s.ECOCode]++
		}
	}
	return counts
}

func (st *Store) ListAll() []Study {
	st.mu.RLock()
	defer st.mu.RUnlock()
	out := make([]Study, len(st.studies))
	copy(out, st.studies)
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

func (st *Store) SearchFiltered(query, ecoFilter string, favOnly bool) []Study {
	all := st.ListAll()
	q := strings.ToLower(strings.TrimSpace(query))
	eco := strings.ToUpper(strings.TrimSpace(ecoFilter))
	var matches []Study
	for _, s := range all {
		if favOnly && !s.Favorite {
			continue
		}
		if eco != "" && eco != "TODOS" && eco != "ALL" {
			if len(eco) == 1 {
				if !strings.HasPrefix(strings.ToUpper(s.ECOCode), eco) {
					continue
				}
			} else if strings.ToUpper(s.ECOCode) != eco {
				continue
			}
		}
		if q != "" {
			if !strings.Contains(strings.ToLower(s.Title), q) &&
				!strings.Contains(strings.ToLower(s.Description), q) &&
				!strings.Contains(strings.ToLower(s.OpeningName()), q) &&
				!strings.Contains(strings.ToLower(s.ECOCode), q) &&
				!strings.Contains(strings.ToLower(s.ECOLabelES), q) &&
				!strings.Contains(strings.ToLower(s.ECOLabelEN), q) {
				continue
			}
		}
		matches = append(matches, s)
	}
	return matches
}

func (st *Store) GetBySlugOrID(slugOrID string) (Study, bool) {
	st.mu.RLock()
	defer st.mu.RUnlock()
	idPrefix := strings.SplitN(slugOrID, "-", 2)[0]
	for _, s := range st.studies {
		if s.Slug == slugOrID || s.ID == slugOrID || s.ID == idPrefix {
			return s, true
		}
	}
	return Study{}, false
}

func (st *Store) PGNPath(id string) string {
	safeID := filepath.Base(strings.SplitN(id, "-", 2)[0])
	return filepath.Join(st.pgnDir, safeID+".pgn")
}

func (st *Store) ProgressPath(id string) string {
	safeID := filepath.Base(strings.SplitN(id, "-", 2)[0])
	return filepath.Join(st.progressDir, safeID+".json")
}

func (st *Store) ReadPGN(id string) (string, error) {
	raw, err := os.ReadFile(st.PGNPath(id))
	if err != nil {
		return "", err
	}
	return string(NormalizePGNBytes(raw)), nil
}

// LoadOrBuildStudyTrees loads compatible progress/{id}.json or parses study_pgn/{id}.pgn.
func (st *Store) LoadOrBuildStudyTrees(study Study) ([]*chess.ChapterTree, string, error) {
	rawPGN, err := st.ReadPGN(study.ID)
	if err != nil {
		return nil, "", err
	}
	currHash, _ := chess.ComputeStudyHashes(rawPGN, study.BaseColor())

	st.progressMu.Lock()
	data, readErr := os.ReadFile(st.ProgressPath(study.ID))
	st.progressMu.Unlock()

	if readErr == nil && len(bytes.TrimSpace(data)) > 0 {
		var rec ProgressRecord
		if err := json.Unmarshal(data, &rec); err == nil {
			if chess.ComputeHashesMatch(rec.Hash, rawPGN, study.BaseColor()) && chess.IsCachedTreesHealthy(rec.Trees, rawPGN) {
				return rec.Trees, currHash, nil
			}
		}
	}

	trees := chess.ParsePGNToTreesRobust(rawPGN)
	return trees, currHash, nil
}

// SaveStudyProgress writes progress/{id}.json atomically and updates studies.json SRS summary.
func (st *Store) SaveStudyProgress(study Study, hash string, trees []*chess.ChapterTree) error {
	if hash == "" {
		if rawPGN, err := st.ReadPGN(study.ID); err == nil {
			hash, _ = chess.ComputeStudyHashes(rawPGN, study.BaseColor())
		}
	}
	rec := ProgressRecord{
		Hash:      hash,
		Trees:     trees,
		UpdatedAt: time.Now().UnixMilli(),
	}
	payload, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	st.progressMu.Lock()
	writeErr := AtomicWriteFile(st.ProgressPath(study.ID), payload)
	st.progressMu.Unlock()
	if writeErr != nil {
		return writeErr
	}
	due, _, _, pct := chess.ComputeStudySRSSummary(trees)
	st.UpdateSRSSummary(study.ID, due, pct)
	return nil
}

func resolveStudyECO(ecoChoice string, pgnBytes []byte) (code, labelES, labelEN string) {
	choice := strings.ToUpper(strings.TrimSpace(ecoChoice))
	if choice == "NONE" {
		return "", "", ""
	}
	if choice != "" && choice != "AUTO" {
		if grp, ok := ecoCodeMap[choice]; ok {
			if len(pgnBytes) > 0 {
				if detCode, detES, detEN := DetectECOFromPGN(pgnBytes); detCode == choice {
					return detCode, detES, detEN
				}
			}
			return grp.Code, grp.FullLabel("es"), grp.FullLabel("en")
		}
	}
	if len(pgnBytes) > 0 {
		return DetectECOFromPGN(pgnBytes)
	}
	return "", "", ""
}

func (st *Store) CreateStudy(title, desc, color string, openingIdx int, ecoChoice, lichessURL string, favorite bool, pgnBytes []byte) (Study, error) {
	st.mu.Lock()
	defer st.mu.Unlock()

	pgnBytes = NormalizePGNBytes(pgnBytes)
	id := randomAlnum(6)
	for st.idExistsLocked(id) {
		id = randomAlnum(6)
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "Estudio " + id
	}
	desc = strings.TrimSpace(desc)
	isTactics := false
	if color == "tactics" {
		isTactics = true
		color = "white"
	} else if color != "black" {
		color = "white"
	}
	slug := id + "-" + Slugify(title)
	pgnPath := filepath.Join(st.pgnDir, id+".pgn")
	if err := AtomicWriteFile(pgnPath, pgnBytes); err != nil {
		return Study{}, err
	}
	ecoCode, ecoES, ecoEN := resolveStudyECO(ecoChoice, pgnBytes)
	now := time.Now().UTC()
	study := Study{
		ID:           id,
		Slug:         slug,
		Title:        title,
		Description:  desc,
		Color:        color,
		IsTactics:    isTactics,
		OpeningIndex: openingIdx,
		ECOCode:      ecoCode,
		ECOLabelES:   ecoES,
		ECOLabelEN:   ecoEN,
		LichessStudy: strings.TrimSpace(lichessURL),
		Favorite:     favorite,
		GameCount:    CountPGNGames(pgnBytes),
		SizeBytes:    int64(len(pgnBytes)),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	st.studies = append(st.studies, study)
	if err := st.saveLocked(); err != nil {
		return Study{}, err
	}
	return study, nil
}

func (st *Store) UpdateStudy(slugOrID, title, desc, color string, openingIdx int, ecoChoice string, favorite bool, newPGN []byte, appendMode bool) (Study, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	idPrefix := strings.SplitN(slugOrID, "-", 2)[0]
	idx := -1
	for i, s := range st.studies {
		if s.Slug == slugOrID || s.ID == slugOrID || s.ID == idPrefix {
			idx = i
			break
		}
	}
	if idx == -1 {
		return Study{}, errors.New("study not found")
	}
	cur := st.studies[idx]
	if t := strings.TrimSpace(title); t != "" {
		cur.Title = t
		cur.Slug = cur.ID + "-" + Slugify(t)
	}
	cur.Description = strings.TrimSpace(desc)
	if color == "tactics" {
		cur.IsTactics = true
		if cur.Color != "black" {
			cur.Color = "white"
		}
	} else if color == "black" {
		cur.IsTactics = false
		cur.Color = "black"
	} else {
		cur.IsTactics = false
		cur.Color = "white"
	}
	cur.OpeningIndex = openingIdx
	cur.Favorite = favorite
	cur.UpdatedAt = time.Now().UTC()

	pgnPath := filepath.Join(st.pgnDir, cur.ID+".pgn")
	if len(newPGN) > 0 {
		newPGN = NormalizePGNBytes(newPGN)
		finalPGN := newPGN
		if appendMode {
			if existing, err := os.ReadFile(pgnPath); err == nil && len(existing) > 0 {
				finalPGN = append(NormalizePGNBytes(existing), '\n', '\n')
				finalPGN = append(finalPGN, newPGN...)
			}
		}
		if err := AtomicWriteFile(pgnPath, finalPGN); err != nil {
			return Study{}, err
		}
		cur.GameCount = CountPGNGames(finalPGN)
		cur.SizeBytes = int64(len(finalPGN))
		cur.ECOCode, cur.ECOLabelES, cur.ECOLabelEN = resolveStudyECO(ecoChoice, finalPGN)
	} else if strings.TrimSpace(ecoChoice) != "" {
		existing, _ := os.ReadFile(pgnPath)
		cur.ECOCode, cur.ECOLabelES, cur.ECOLabelEN = resolveStudyECO(ecoChoice, existing)
	}
	st.studies[idx] = cur
	if err := st.saveLocked(); err != nil {
		return Study{}, err
	}
	return cur, nil
}

func (st *Store) SaveFullPGN(slugOrID string, pgnBytes []byte) (Study, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	pgnBytes = NormalizePGNBytes(pgnBytes)
	idPrefix := strings.SplitN(slugOrID, "-", 2)[0]
	idx := -1
	for i, s := range st.studies {
		if s.Slug == slugOrID || s.ID == slugOrID || s.ID == idPrefix {
			idx = i
			break
		}
	}
	if idx == -1 {
		return Study{}, errors.New("study not found")
	}
	cur := st.studies[idx]
	if err := AtomicWriteFile(filepath.Join(st.pgnDir, cur.ID+".pgn"), pgnBytes); err != nil {
		return Study{}, err
	}
	cur.GameCount = CountPGNGames(pgnBytes)
	cur.SizeBytes = int64(len(pgnBytes))
	if cur.ECOCode == "" {
		cur.ECOCode, cur.ECOLabelES, cur.ECOLabelEN = DetectECOFromPGN(pgnBytes)
	}
	cur.UpdatedAt = time.Now().UTC()
	st.studies[idx] = cur
	if err := st.saveLocked(); err != nil {
		return Study{}, err
	}
	return cur, nil
}

func (st *Store) SetFavorite(slugOrID string, fav bool) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	idPrefix := strings.SplitN(slugOrID, "-", 2)[0]
	for i, s := range st.studies {
		if s.Slug == slugOrID || s.ID == slugOrID || s.ID == idPrefix {
			st.studies[i].Favorite = fav
			return st.saveLocked()
		}
	}
	return errors.New("study not found")
}

func (st *Store) DeleteStudy(slugOrID string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	idPrefix := strings.SplitN(slugOrID, "-", 2)[0]
	idx := -1
	var target Study
	for i, s := range st.studies {
		if s.Slug == slugOrID || s.ID == slugOrID || s.ID == idPrefix {
			idx = i
			target = s
			break
		}
	}
	if idx == -1 {
		return errors.New("study not found")
	}
	st.studies = append(st.studies[:idx], st.studies[idx+1:]...)
	_ = os.Remove(filepath.Join(st.pgnDir, target.ID+".pgn"))
	_ = os.Remove(filepath.Join(st.progressDir, target.ID+".json"))
	return st.saveLocked()
}

// SplitStudy creates one new study per chapter chunk (or a single extracted study).
func (st *Store) SplitStudyChapters(src Study, chapterGroups [][]*chess.ChapterTree, titles []string) ([]Study, error) {
	splitColor := src.BaseColor()
	if src.IsTactics {
		splitColor = "tactics"
	}
	var created []Study
	for i, grp := range chapterGroups {
		if len(grp) == 0 {
			continue
		}
		pgnStr := chess.SerializeTreesToPGN(grp)
		title := fmt.Sprintf("%s — Parte %d", src.Title, i+1)
		if i < len(titles) && strings.TrimSpace(titles[i]) != "" {
			title = strings.TrimSpace(titles[i])
		}
		ns, err := st.CreateStudy(title, src.Description, splitColor, src.OpeningIndex, "AUTO", "", false, []byte(pgnStr))
		if err != nil {
			return created, err
		}
		created = append(created, ns)
	}
	return created, nil
}

func (st *Store) idExistsLocked(id string) bool {
	for _, s := range st.studies {
		if s.ID == id {
			return true
		}
	}
	return false
}

func randomAlnum(n int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	var sb strings.Builder
	for i := 0; i < n; i++ {
		num, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			sb.WriteByte('a')
			continue
		}
		sb.WriteByte(chars[num.Int64()])
	}
	return sb.String()
}

var nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)
var pgnTagHeaderRe = regexp.MustCompile(`^\[\s*[A-Za-z0-9_]+\s+"(?:[^"\\]|\\.)*"\s*\]$`)

func Slugify(s string) string {
	lower := strings.ToLower(s)
	repl := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")
	lower = repl.Replace(lower)
	res := strings.Trim(nonSlugRe.ReplaceAllString(lower, "-"), "-")
	if res == "" {
		return "estudio"
	}
	if len(res) > 50 {
		res = strings.Trim(res[:50], "-")
	}
	return res
}

var cp1252Extra = [32]rune{
	0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178,
}

func NormalizePGNBytes(raw []byte) []byte {
	if len(raw) == 0 {
		return raw
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if len(raw) >= 2 && ((raw[0] == 0xFF && raw[1] == 0xFE) || (raw[0] == 0xFE && raw[1] == 0xFF)) {
		le := raw[0] == 0xFF
		u16 := make([]uint16, 0, (len(raw)-2)/2)
		for i := 2; i+1 < len(raw); i += 2 {
			var code uint16
			if le {
				code = uint16(raw[i]) | (uint16(raw[i+1]) << 8)
			} else {
				code = (uint16(raw[i]) << 8) | uint16(raw[i+1])
			}
			u16 = append(u16, code)
		}
		raw = []byte(string(utf16.Decode(u16)))
	}
	var s string
	if utf8.Valid(raw) {
		s = string(raw)
	} else {
		var sb strings.Builder
		sb.Grow(len(raw) + 64)
		for len(raw) > 0 {
			r, size := utf8.DecodeRune(raw)
			if r != utf8.RuneError || size > 1 {
				sb.WriteRune(r)
				raw = raw[size:]
				continue
			}
			b := raw[0]
			if b >= 0x80 && b <= 0x9F {
				sb.WriteRune(cp1252Extra[b-0x80])
			} else {
				sb.WriteRune(rune(b))
			}
			raw = raw[1:]
		}
		s = sb.String()
	}
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return []byte(s)
}

func CountPGNGames(pgn []byte) int {
	pgn = NormalizePGNBytes(pgn)
	lines := strings.Split(string(pgn), "\n")
	count := 0
	seenMoves := false
	hasAnyMoves := false
	inBrace := false
	for _, rawLine := range lines {
		line := strings.TrimSpace(strings.TrimPrefix(rawLine, "\ufeff"))
		isHeader := !inBrace && pgnTagHeaderRe.MatchString(line)
		if isHeader {
			if seenMoves {
				count++
				seenMoves = false
			}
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
	if seenMoves || (count == 0 && hasAnyMoves) {
		count++
	}
	return count
}
