package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"

	"mistudy-pc/internal/chess"
)

func TestDesktopAppHeadlessRenderAllViews(t *testing.T) {
	fyneApp := test.NewApp()
	defer fyneApp.Quit()
	win := fyneApp.NewWindow("Mistudy PC Test")

	tmp := t.TempDir()
	dapp, err := NewDesktopApp(fyneApp, win, tmp)
	if err != nil {
		t.Fatalf("NewDesktopApp failed: %v", err)
	}
	defer dapp.Close()

	pgn := `[Event "Apertura Italiana"]
1. e4! { [%cal Ge2e4,Re2d3] [%csl Ye4] Centro } e5 2. Nf3 Nc6 3. Bc4 Bc5 *`
	study, err := dapp.Store.CreateStudy("Italiana Test", "Desc", "white", 0, "AUTO", "", true, []byte(pgn))
	if err != nil {
		t.Fatal(err)
	}

	// Visit every native view without panics
	dapp.ShowView(ViewStudies)
	dapp.OpenStudy(study)
	dapp.ShowView(ViewECO)
	dapp.ShowView(ViewStockfish)
	dapp.ShowView(ViewAudit)
	dapp.ShowView(ViewStats)
	dapp.ShowView(ViewSettings)

	// Verify high-DPI board rendering produces a valid PNG with non-empty pieces and arrows
	bw := NewBoardWidget(win)
	pos := chess.NewPosition()
	bw.SetPosition(pos, nil)
	bw.SetAnnotations([]string{"Ge2e4"}, []string{"Rg1f3"}, []string{"Yd4"})
	img := bw.RenderSnapshot(480)
	if img == nil || img.Bounds().Dx() != 480 || img.Bounds().Dy() != 480 {
		t.Fatalf("unexpected board snapshot bounds: %+v", img.Bounds())
	}
	outPath := filepath.Join(tmp, "board_preview.png")
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()
	if info, err := os.Stat(outPath); err != nil || info.Size() < 5000 {
		t.Fatalf("expected non-trivial rendered board PNG, got %v %v", info, err)
	}
}
