package trainer

import (
	"testing"

	"mistudy-pc/internal/chess"
	"mistudy-pc/internal/data"
)

func TestTrainerV5Features(t *testing.T) {
	tmp := t.TempDir()
	st, err := data.NewStore(tmp)
	if err != nil {
		t.Fatal(err)
	}
	ss := data.NewStatsStore(tmp)
	settings := data.LoadDesktopSettings(tmp)
	settings.AltMoveEnabled = true

	pgn := `[Event "Cap 1"]
1. e4 e5 2. Nf3 Nc6 3. Bb5! a6 4. Ba4 Nf6 5. O-O Be7 *

[Event "Cap 2"]
1. e4 c5 2. Nf3 d6 3. d4 cxd4 *

[Event "Cap 3 Transposicion"]
1. d4 d5 2. c4 e6 3. Nc3 *
`
	study, err := st.CreateStudy("Repertorio Test", "", "white", 0, "NONE", "", false, []byte(pgn))
	if err != nil {
		t.Fatal(err)
	}
	sess, err := NewStudySession(st, ss, settings, study)
	if err != nil {
		t.Fatal(err)
	}

	// Wrong move test (e.g. a3)
	a3, _, ok := sess.Pos.ParseSANSloppy("a3")
	if !ok {
		t.Fatal("a3 should be legal")
	}
	outErr := sess.SubmitUserMove(a3)
	if outErr.Accepted || outErr.Kind != FeedbackError {
		t.Fatalf("expected error on a3, got %+v", outErr)
	}

	// Correct move e4
	e4, _, _ := sess.Pos.ParseSANSloppy("e4")
	outOk := sess.SubmitUserMove(e4)
	if !outOk.Accepted || outOk.Kind != FeedbackSuccess {
		t.Fatalf("expected success on e4, got %+v", outOk)
	}
	// Opponent should have auto-replied e5
	if len(sess.HistorySAN) != 2 || sess.HistorySAN[1] != "e5" {
		t.Fatalf("expected opponent reply e5, history=%v", sess.HistorySAN)
	}

	// AltMove test: chapter 3 starts with d4, while chapter 1 starts with e4
	sess.StartChapter(0)
	d4, _, _ := sess.Pos.ParseSANSloppy("d4")
	outAlt := sess.SubmitUserMove(d4)
	if outAlt.Kind != FeedbackWarning || outAlt.AltMatch == nil {
		t.Fatalf("expected non-punitive AltMove warning for d4, got %+v", outAlt)
	}

	// OnlyKeyMoves skips routine 1.e4, 2.Nf3 and lands on 3.Bb5!
	sess.OnlyKeyMoves = true
	sess.StartChapter(0)
	if len(sess.NextCandidates()) == 0 || sess.NextCandidates()[0].Move != "Bb5" {
		t.Fatalf("expected OnlyKeyMoves to stop at Bb5!, got candidates=%+v history=%v", sess.NextCandidates(), sess.HistorySAN)
	}

	// DepthLimit stops at 2 moves
	sess.OnlyKeyMoves = false
	sess.DepthLimit = 2
	sess.StartChapter(0)
	e4, _, _ = sess.Pos.ParseSANSloppy("e4")
	sess.SubmitUserMove(e4)
	nf3, _, _ := sess.Pos.ParseSANSloppy("Nf3")
	outDepth := sess.SubmitUserMove(nf3)
	if !outDepth.DepthReached || !outDepth.LineFinished {
		t.Fatalf("expected depth limit reached at move 2, got %+v", outDepth)
	}

	// Pause chapter skips in SmartQueue
	sess.Trees[1].Paused = true
	sess.SmartQueue = true
	sess.ChapterIdx = 0
	nextIdx := sess.PickNextChapter()
	if nextIdx == 1 {
		t.Fatal("SmartQueue should skip paused chapter 1")
	}

	// Auditor test
	played := `[Event "Partida Online"]
1. e4 e5 2. Bc4 Nc6 *`
	findings := RunRepertoireAudit(st, []data.Study{study}, "white", played)
	if len(findings) != 1 || findings[0].PlayedSAN != "Bc4" {
		t.Fatalf("expected auditor deviation Bc4, got %+v", findings)
	}
	_ = chess.StartFEN
}
