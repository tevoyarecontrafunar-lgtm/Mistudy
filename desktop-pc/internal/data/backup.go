package data

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var validSafeIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func addFileToBackupZip(zw *zip.Writer, diskPath, arcName string) error {
	raw, err := os.ReadFile(diskPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	info, statErr := os.Stat(diskPath)
	hdr := &zip.FileHeader{
		Name:   arcName,
		Method: zip.Deflate,
	}
	if statErr == nil {
		hdr.Modified = info.ModTime()
	} else {
		hdr.Modified = time.Now()
	}
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

// ExportBackupZip writes a v5-compatible .zip archive of listudy_data/.
func ExportBackupZip(st *Store, ss *StatsStore, destPath string) error {
	outFile, err := os.Create(destPath)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(outFile)

	manifestBytes, _ := json.MarshalIndent(map[string]any{
		"version":     5,
		"app":         "Mistudy PC",
		"exported_at": time.Now().Format(time.RFC3339),
	}, "", "  ")
	if mw, err := zw.Create("manifest.json"); err == nil {
		_, _ = mw.Write(manifestBytes)
	}

	st.mu.RLock()
	baseDir := st.baseDir
	pgnDir := st.pgnDir
	progressDir := st.progressDir
	metaFile := st.metaFile
	_ = addFileToBackupZip(zw, metaFile, "studies.json")
	st.mu.RUnlock()

	if ss != nil {
		ss.mu.Lock()
		_ = addFileToBackupZip(zw, filepath.Join(baseDir, "stats.json"), "stats.json")
		ss.mu.Unlock()
	}

	if entries, err := os.ReadDir(pgnDir); err == nil {
		for _, ent := range entries {
			if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".pgn") {
				_ = addFileToBackupZip(zw, filepath.Join(pgnDir, ent.Name()), "study_pgn/"+ent.Name())
			}
		}
	}
	if entries, err := os.ReadDir(progressDir); err == nil {
		for _, ent := range entries {
			if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
				_ = addFileToBackupZip(zw, filepath.Join(progressDir, ent.Name()), "progress/"+ent.Name())
			}
		}
	}

	if err := zw.Close(); err != nil {
		_ = outFile.Close()
		return err
	}
	return outFile.Close()
}

func validateBackupZipEntryName(rawName string) (kind string, baseName string, ok bool) {
	slash := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(rawName)), "./")
	if slash == "" || strings.HasPrefix(slash, "/") || strings.Contains(slash, "..") {
		return "", "", false
	}
	clean := path.Clean(slash)
	if clean == "." || strings.HasPrefix(clean, "..") || strings.Contains(clean, "\\") {
		return "", "", false
	}
	switch clean {
	case "manifest.json":
		return "manifest", "manifest.json", true
	case "studies.json":
		return "studies", "studies.json", true
	case "stats.json":
		return "stats", "stats.json", true
	case "desktop_settings.json":
		return "settings", "desktop_settings.json", true
	}
	if strings.HasPrefix(clean, "study_pgn/") && strings.Count(clean, "/") == 1 {
		fn := strings.TrimPrefix(clean, "study_pgn/")
		if strings.HasSuffix(strings.ToLower(fn), ".pgn") {
			stem := fn[:len(fn)-4]
			if validSafeIDRe.MatchString(stem) {
				return "pgn", stem + ".pgn", true
			}
		}
	}
	if strings.HasPrefix(clean, "progress/") && strings.Count(clean, "/") == 1 {
		fn := strings.TrimPrefix(clean, "progress/")
		if strings.HasSuffix(strings.ToLower(fn), ".json") {
			stem := fn[:len(fn)-5]
			if validSafeIDRe.MatchString(stem) {
				return "progress", stem + ".json", true
			}
		}
	}
	return "", "", false
}

// RestoreBackupZip imports a v5-compatible backup zip in "merge" or "replace" mode.
func RestoreBackupZip(st *Store, ss *StatsStore, zipPath, mode string) (int, error) {
	if mode != "replace" {
		mode = "merge"
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, fmt.Errorf("invalid backup zip: %w", err)
	}
	defer zr.Close()

	var studiesRaw, statsRaw []byte
	pgnFiles := map[string][]byte{}
	progressFiles := map[string][]byte{}

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		kind, baseName, ok := validateBackupZipEntryName(f.Name)
		if !ok {
			return 0, fmt.Errorf("unexpected entry in backup zip: %s", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			return 0, err
		}
		content, rErr := io.ReadAll(rc)
		_ = rc.Close()
		if rErr != nil {
			return 0, rErr
		}
		switch kind {
		case "studies":
			studiesRaw = content
		case "stats":
			statsRaw = content
		case "pgn":
			pgnFiles[baseName] = content
		case "progress":
			progressFiles[baseName] = content
		}
	}

	var incomingStudies []Study
	if len(studiesRaw) > 0 {
		if err := json.Unmarshal(studiesRaw, &incomingStudies); err != nil {
			return 0, fmt.Errorf("invalid studies.json inside backup: %w", err)
		}
	} else if len(pgnFiles) == 0 {
		return 0, errors.New("backup zip does not contain studies.json or PGN files")
	}

	var incomingStats StatsData
	hasStats := false
	if len(statsRaw) > 0 && json.Unmarshal(statsRaw, &incomingStats) == nil {
		hasStats = true
	}

	st.mu.Lock()
	if ss != nil {
		ss.mu.Lock()
	}

	if mode == "replace" {
		if entries, err := os.ReadDir(st.pgnDir); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".pgn") {
					_ = os.Remove(filepath.Join(st.pgnDir, ent.Name()))
				}
			}
		}
		if entries, err := os.ReadDir(st.progressDir); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
					_ = os.Remove(filepath.Join(st.progressDir, ent.Name()))
				}
			}
		}
		for fn, raw := range pgnFiles {
			_ = AtomicWriteFile(filepath.Join(st.pgnDir, fn), raw)
		}
		for fn, raw := range progressFiles {
			_ = AtomicWriteFile(filepath.Join(st.progressDir, fn), raw)
		}
		st.studies = incomingStudies
		_ = st.saveLocked()
		if ss != nil {
			if hasStats {
				if incomingStats.Daily == nil {
					incomingStats.Daily = map[string]DailyStat{}
				}
				if incomingStats.ByECO == nil {
					incomingStats.ByECO = map[string]ECOStat{}
				}
				if incomingStats.Positions == nil {
					incomingStats.Positions = map[string]FailedPosEntry{}
				}
				ss.data = incomingStats
			} else {
				ss.data = StatsData{
					Daily:     map[string]DailyStat{},
					ByECO:     map[string]ECOStat{},
					Positions: map[string]FailedPosEntry{},
				}
			}
			ss.saveLocked()
		}
	} else {
		existingIdx := map[string]int{}
		for i, s := range st.studies {
			existingIdx[s.ID] = i
		}
		updatedOrNew := map[string]bool{}
		for _, inc := range incomingStudies {
			if idx, ok := existingIdx[inc.ID]; ok {
				if inc.UpdatedAt.After(st.studies[idx].UpdatedAt) {
					st.studies[idx] = inc
					updatedOrNew[inc.ID] = true
				}
			} else {
				existingIdx[inc.ID] = len(st.studies)
				st.studies = append(st.studies, inc)
				updatedOrNew[inc.ID] = true
			}
		}
		for fn, raw := range pgnFiles {
			stem := strings.TrimSuffix(fn, filepath.Ext(fn))
			dest := filepath.Join(st.pgnDir, fn)
			if updatedOrNew[stem] {
				_ = AtomicWriteFile(dest, raw)
			} else if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
				_ = AtomicWriteFile(dest, raw)
			}
		}
		for fn, raw := range progressFiles {
			stem := strings.TrimSuffix(fn, filepath.Ext(fn))
			dest := filepath.Join(st.progressDir, fn)
			if updatedOrNew[stem] {
				_ = AtomicWriteFile(dest, raw)
			} else if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
				_ = AtomicWriteFile(dest, raw)
			}
		}
		_ = st.saveLocked()
		if ss != nil && hasStats {
			for day, incD := range incomingStats.Daily {
				cur := ss.data.Daily[day]
				if incD.Right > cur.Right {
					cur.Right = incD.Right
				}
				if incD.Wrong > cur.Wrong {
					cur.Wrong = incD.Wrong
				}
				ss.data.Daily[day] = cur
			}
			for eco, incE := range incomingStats.ByECO {
				cur := ss.data.ByECO[eco]
				if cur.Code == "" {
					cur.Code = incE.Code
				}
				if incE.Right > cur.Right {
					cur.Right = incE.Right
				}
				if incE.Wrong > cur.Wrong {
					cur.Wrong = incE.Wrong
				}
				ss.data.ByECO[eco] = cur
			}
			for k, incP := range incomingStats.Positions {
				cur, ok := ss.data.Positions[k]
				if !ok || incP.Errors > cur.Errors || incP.LastErrorUnix > cur.LastErrorUnix {
					ss.data.Positions[k] = incP
				}
			}
			ss.saveLocked()
		}
	}

	if ss != nil {
		ss.mu.Unlock()
	}
	st.mu.Unlock()

	_ = st.ReloadFromDisk()
	st.BackfillECO()
	if ss != nil {
		ss.ReloadFromDisk()
	}
	return len(st.ListAll()), nil
}
