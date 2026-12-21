package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// ============================================================================
// LISTUDY PORTABLE v5 — BACKUP & RESTORE COMPLETE listudy_data/ (.ZIP)
// ============================================================================

var validSafeIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func (st *Store) ReloadFromDisk() error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := os.MkdirAll(st.pgnDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(st.progressDir, 0o755); err != nil {
		return err
	}
	data, err := os.ReadFile(st.metaFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			st.studies = []Study{}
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

func (ss *StatsStore) ReloadFromDisk() {
	if ss == nil {
		return
	}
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

func addFileToBackupZip(zw *zip.Writer, diskPath, arcName string) error {
	data, err := os.ReadFile(diskPath)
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
	_, err = w.Write(data)
	return err
}

func (app *App) handleBackupExport(w http.ResponseWriter, r *http.Request) {
	// Snapshot paths under locks so concurrent mutations do not corrupt the zip
	app.store.mu.RLock()
	baseDir := app.store.baseDir
	pgnDir := app.store.pgnDir
	progressDir := app.store.progressDir
	metaFile := app.store.metaFile
	app.store.mu.RUnlock()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	manifestBytes, _ := json.MarshalIndent(map[string]any{
		"version":     5,
		"app":         "Listudy Portable",
		"exported_at": time.Now().Format(time.RFC3339),
	}, "", "  ")
	if mw, err := zw.Create("manifest.json"); err == nil {
		_, _ = mw.Write(manifestBytes)
	}

	// Copy studies.json
	app.store.mu.RLock()
	_ = addFileToBackupZip(zw, metaFile, "studies.json")
	app.store.mu.RUnlock()

	// Copy stats.json
	if app.stats != nil {
		app.stats.mu.Lock()
		_ = addFileToBackupZip(zw, filepath.Join(baseDir, "stats.json"), "stats.json")
		app.stats.mu.Unlock()
	}

	// Copy all study_pgn/*.pgn
	if entries, err := os.ReadDir(pgnDir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".pgn") {
				continue
			}
			_ = addFileToBackupZip(zw, filepath.Join(pgnDir, ent.Name()), "study_pgn/"+ent.Name())
		}
	}

	// Copy all progress/*.json
	if entries, err := os.ReadDir(progressDir); err == nil {
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
				continue
			}
			_ = addFileToBackupZip(zw, filepath.Join(progressDir, ent.Name()), "progress/"+ent.Name())
		}
	}

	if err := zw.Close(); err != nil {
		http.Error(w, "failed to finalize backup zip", http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("listudy-backup-%s.zip", time.Now().Format("2006-01-02"))
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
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

func writeJSONError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":    false,
		"error": msg,
	})
}

func (app *App) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<30) // up to 1 GB
	mode := "merge"
	var rawZip []byte

	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(512 << 20); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid multipart backup upload")
			return
		}
		if m := strings.TrimSpace(r.FormValue("mode")); m == "replace" {
			mode = "replace"
		}
		fh, _, err := r.FormFile("backup_file")
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "missing backup_file field")
			return
		}
		data, readErr := io.ReadAll(fh)
		_ = fh.Close()
		if readErr != nil || len(data) == 0 {
			writeJSONError(w, http.StatusBadRequest, "unable to read backup zip")
			return
		}
		rawZip = data
	} else {
		if m := strings.TrimSpace(r.URL.Query().Get("mode")); m == "replace" {
			mode = "replace"
		}
		data, err := io.ReadAll(r.Body)
		if err != nil || len(data) == 0 {
			writeJSONError(w, http.StatusBadRequest, "empty request body")
			return
		}
		rawZip = data
	}

	zr, err := zip.NewReader(bytes.NewReader(rawZip), int64(len(rawZip)))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid backup zip")
		return
	}

	var studiesRaw []byte
	var statsRaw []byte
	pgnFiles := make(map[string][]byte)
	progressFiles := make(map[string][]byte)

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		kind, baseName, ok := validateBackupZipEntryName(f.Name)
		if !ok {
			writeJSONError(w, http.StatusBadRequest, "invalid backup zip: unexpected entry "+f.Name)
			return
		}
		rc, err := f.Open()
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "corrupt entry in backup zip")
			return
		}
		content, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			writeJSONError(w, http.StatusBadRequest, "failed reading backup zip entry")
			return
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
			writeJSONError(w, http.StatusBadRequest, "invalid studies.json inside backup zip")
			return
		}
	} else if len(pgnFiles) == 0 {
		writeJSONError(w, http.StatusBadRequest, "backup zip does not contain studies.json or PGN studies")
		return
	}

	var incomingStats StatsData
	hasStats := false
	if len(statsRaw) > 0 {
		if err := json.Unmarshal(statsRaw, &incomingStats); err == nil {
			hasStats = true
		}
	}

	// Lock both stores cleanly during restore
	app.store.mu.Lock()
	if app.stats != nil {
		app.stats.mu.Lock()
	}

	if mode == "replace" {
		// Remove existing PGN & progress files
		if entries, err := os.ReadDir(app.store.pgnDir); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".pgn") {
					_ = os.Remove(filepath.Join(app.store.pgnDir, ent.Name()))
				}
			}
		}
		if entries, err := os.ReadDir(app.store.progressDir); err == nil {
			for _, ent := range entries {
				if !ent.IsDir() && strings.HasSuffix(strings.ToLower(ent.Name()), ".json") {
					_ = os.Remove(filepath.Join(app.store.progressDir, ent.Name()))
				}
			}
		}

		for fn, data := range pgnFiles {
			_ = os.WriteFile(filepath.Join(app.store.pgnDir, fn), data, 0o644)
		}
		for fn, data := range progressFiles {
			_ = os.WriteFile(filepath.Join(app.store.progressDir, fn), data, 0o644)
		}
		if len(studiesRaw) > 0 {
			app.store.studies = incomingStudies
			_ = app.store.saveLocked()
		} else {
			app.store.studies = []Study{}
			_ = app.store.saveLocked()
		}

		if app.stats != nil {
			if hasStats {
				if incomingStats.Daily == nil {
					incomingStats.Daily = make(map[string]DailyStat)
				}
				if incomingStats.ByECO == nil {
					incomingStats.ByECO = make(map[string]ECOStat)
				}
				if incomingStats.Positions == nil {
					incomingStats.Positions = make(map[string]FailedPosEntry)
				}
				app.stats.data = incomingStats
			} else {
				app.stats.data = StatsData{
					Daily:     make(map[string]DailyStat),
					ByECO:     make(map[string]ECOStat),
					Positions: make(map[string]FailedPosEntry),
				}
			}
			app.stats.saveLocked()
		}
	} else {
		// mode == "merge"
		existingIdx := make(map[string]int, len(app.store.studies))
		for i, s := range app.store.studies {
			existingIdx[s.ID] = i
		}
		updatedOrNew := make(map[string]bool)

		for _, inc := range incomingStudies {
			if idx, exists := existingIdx[inc.ID]; exists {
				if inc.UpdatedAt.After(app.store.studies[idx].UpdatedAt) {
					app.store.studies[idx] = inc
					updatedOrNew[inc.ID] = true
				}
			} else {
				existingIdx[inc.ID] = len(app.store.studies)
				app.store.studies = append(app.store.studies, inc)
				updatedOrNew[inc.ID] = true
			}
		}
		for fn, data := range pgnFiles {
			stem := strings.TrimSuffix(fn, filepath.Ext(fn))
			dest := filepath.Join(app.store.pgnDir, fn)
			if updatedOrNew[stem] {
				_ = os.WriteFile(dest, data, 0o644)
			} else if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
				_ = os.WriteFile(dest, data, 0o644)
			}
		}
		for fn, data := range progressFiles {
			stem := strings.TrimSuffix(fn, filepath.Ext(fn))
			dest := filepath.Join(app.store.progressDir, fn)
			if updatedOrNew[stem] {
				_ = os.WriteFile(dest, data, 0o644)
			} else if _, err := os.Stat(dest); errors.Is(err, os.ErrNotExist) {
				_ = os.WriteFile(dest, data, 0o644)
			}
		}
		_ = app.store.saveLocked()

		if app.stats != nil && hasStats {
			for day, incD := range incomingStats.Daily {
				cur := app.stats.data.Daily[day]
				if incD.Right > cur.Right {
					cur.Right = incD.Right
				}
				if incD.Wrong > cur.Wrong {
					cur.Wrong = incD.Wrong
				}
				app.stats.data.Daily[day] = cur
			}
			for eco, incE := range incomingStats.ByECO {
				cur := app.stats.data.ByECO[eco]
				if cur.Code == "" {
					cur.Code = incE.Code
				}
				if incE.Right > cur.Right {
					cur.Right = incE.Right
				}
				if incE.Wrong > cur.Wrong {
					cur.Wrong = incE.Wrong
				}
				app.stats.data.ByECO[eco] = cur
			}
			for k, incP := range incomingStats.Positions {
				cur, ok := app.stats.data.Positions[k]
				if !ok || incP.Errors > cur.Errors || incP.LastErrorUnix > cur.LastErrorUnix {
					app.stats.data.Positions[k] = incP
				}
			}
			app.stats.saveLocked()
		}
	}

	if app.stats != nil {
		app.stats.mu.Unlock()
	}
	app.store.mu.Unlock()

	_ = app.store.ReloadFromDisk()
	app.store.BackfillECO()
	if app.stats != nil {
		app.stats.ReloadFromDisk()
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":            true,
		"mode":          mode,
		"studies_count": len(app.store.ListAll()),
	})
}
