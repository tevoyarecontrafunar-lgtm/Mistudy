package data

import (
	"os"
	"path/filepath"
	"testing"

	"mistudy-pc/assets"
	"mistudy-pc/internal/chess"
)

func TestStoreECOStatsAndBackupRoundTrip(t *testing.T) {
	if err := LoadECOFromBytes(assets.ECOTSV); err != nil {
		t.Fatalf("LoadECOFromBytes failed: %v", err)
	}
	if len(AllECOVariations) < 3000 {
		t.Fatalf("expected >3000 ECO variations, got %d", len(AllECOVariations))
	}

	tmp := t.TempDir()
	st, err := NewStore(tmp)
	if err != nil {
		t.Fatal(err)
	}
	ss := NewStatsStore(tmp)

	pgn := "[Event \"Siciliana\"]\n1. e4 c5 2. Nf3 d6 3. d4 cxd4 4. Nxd4 Nf6 5. Nc3 a6 *\n"
	study, err := st.CreateStudy("Mi Najdorf", "Prueba offline", "white", 0, "AUTO", "", true, []byte(pgn))
	if err != nil {
		t.Fatal(err)
	}
	if study.ECOCode != "B90" && study.ECOCode != "B92" && study.ECOCode == "" {
		t.Fatalf("expected ECO auto-detection, got %q", study.ECOCode)
	}

	trees, hash, err := st.LoadOrBuildStudyTrees(study)
	if err != nil || len(trees) != 1 {
		t.Fatalf("LoadOrBuildStudyTrees failed: err=%v len=%d", err, len(trees))
	}
	chess.EnsureChapterValidated(trees, 0)
	trees[0].Root[0].Value = 3
	if err := st.SaveStudyProgress(study, hash, trees); err != nil {
		t.Fatal(err)
	}

	// Reload and confirm progress compatibility
	trees2, _, err := st.LoadOrBuildStudyTrees(study)
	if err != nil {
		t.Fatal(err)
	}
	if trees2[0].Root[0].Value != 3 {
		t.Fatalf("expected saved value 3, got %d", trees2[0].Root[0].Value)
	}

	ss.RecordEvent(RecordMoveEvent{
		StudyID:       study.ID,
		ChapterIdx:    0,
		ChapterName:   "Siciliana",
		AccessPathStr: "0,0",
		MoveNum:       1,
		ExpectedSAN:   "e4",
		Correct:       false,
	}, st)
	summary := ss.BuildSummary(1, 0)
	if summary.TodayWrong != 1 || len(summary.TopFailed) != 1 {
		t.Fatalf("unexpected stats summary: %+v", summary)
	}

	// Backup export & restore into clean folder
	zipPath := filepath.Join(tmp, "backup.zip")
	if err := ExportBackupZip(st, ss, zipPath); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(zipPath); err != nil || info.Size() == 0 {
		t.Fatalf("backup zip missing or empty: %v", err)
	}

	tmp2 := t.TempDir()
	st2, _ := NewStore(tmp2)
	ss2 := NewStatsStore(tmp2)
	cnt, err := RestoreBackupZip(st2, ss2, zipPath, "replace")
	if err != nil || cnt != 1 {
		t.Fatalf("RestoreBackupZip failed: cnt=%d err=%v", cnt, err)
	}
	s2 := ss2.BuildSummary(1, 0)
	if s2.TodayWrong != 1 {
		t.Fatalf("expected restored stats wrong=1, got %d", s2.TodayWrong)
	}
}
