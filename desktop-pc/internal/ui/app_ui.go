package ui

import (
	"fmt"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"mistudy-pc/assets"
	"mistudy-pc/internal/audio"
	"mistudy-pc/internal/chess"
	"mistudy-pc/internal/data"
	"mistudy-pc/internal/engine"
	"mistudy-pc/internal/trainer"
)

type ViewID string

const (
	ViewStudies   ViewID = "studies"
	ViewTrain     ViewID = "train"
	ViewECO       ViewID = "eco"
	ViewStockfish ViewID = "stockfish"
	ViewAudit     ViewID = "audit"
	ViewStats     ViewID = "stats"
	ViewSettings  ViewID = "settings"
)

// DesktopApp ties together stores, trainer, Stockfish UCI client, audio mixer, and native Fyne UI.
type DesktopApp struct {
	FyneApp  fyne.App
	Win      fyne.Window
	Store    *data.Store
	Stats    *data.StatsStore
	Settings *data.DesktopSettings
	Audio    *audio.Mixer

	sfMu     sync.Mutex
	sfClient *engine.Client
	closed   bool

	ActiveView ViewID
	ZenMode    bool

	rootContainer *fyne.Container
	sidebar       *fyne.Container
	contentHost   *fyne.Container

	// Trainer state
	Session          *trainer.Session
	TrainBoard       *BoardWidget
	PlaybackActive   bool
	PlaybackToken    int
	LiveSFActive     bool
	SparringActive   bool
	BlindfoldActive  bool
	PeekingActive    bool
	BlitzToken       int
	BlitzRemainSec   float64
	MoveTreeVisible  bool
	NotesVisible     bool
	TrainStatusLabel *widget.Label
	TrainCommentLbl  *widget.Label
	TrainChapterSel  *widget.Select
	TrainChapterLbl  *widget.Label
	TrainSRSBdg      *widget.Label
	TrainBlitzBar    *widget.ProgressBar
	TrainEvalBar     *widget.ProgressBar
	TrainEvalLabel   *widget.Label
	TrainPVLabel     *widget.Label
	TrainTreeBox     *fyne.Container
	TrainNotesBox    *fyne.Container
	TrainNotesEntry  *widget.Entry
	TrainSANEntry    *widget.Entry
	TrainLearnBar    *fyne.Container
	TrainLearnLabel  *widget.Label
	TrainPauseBtn    *widget.Button
	TrainKeyBtn      *widget.Button
	TrainLearnBtn    *widget.Button
	TrainAltBtn      *widget.Button
	TrainBlindBtn    *widget.Button
	TrainSFBtn       *widget.Button
	TrainSparBtn     *widget.Button
	TrainPlayBtn     *widget.Button
	TrainQueueBtn    *widget.Button
	TrainTreeBtn     *widget.Button
	TrainNotesBtn    *widget.Button
	TrainDepthSel    *widget.Select
	TrainBlitzSel    *widget.Select
	TrainAnnotSel    *widget.Select

	// Studies filter state
	StudiesQuery   string
	StudiesECO     string
	StudiesFavOnly bool
	SelectedIDs    map[string]bool

	// Free Stockfish / Endgames state
	SFBoard       *BoardWidget
	SFPos         *chess.Position
	SFLastMove    *chess.Move
	SFUserColor   chess.Color
	SFStatusLbl   *widget.Label
	SFEvalLbl     *widget.Label
	SFMovesLbl    *widget.Label
	SFHistorySAN  []string
	SFThinking    bool
	SFEndgameGoal string
}

func NewDesktopApp(fyneApp fyne.App, win fyne.Window, dataDir string) (*DesktopApp, error) {
	if err := data.LoadECOFromBytes(assets.ECOTSV); err != nil {
		// non-fatal, log silently
	}
	st, err := data.NewStore(dataDir)
	if err != nil {
		return nil, err
	}
	st.BackfillECO()
	ss := data.NewStatsStore(dataDir)
	settings := data.LoadDesktopSettings(dataDir)
	mixer := audio.NewMixer(settings)

	app := &DesktopApp{
		FyneApp:     fyneApp,
		Win:         win,
		Store:       st,
		Stats:       ss,
		Settings:    settings,
		Audio:       mixer,
		ActiveView:  ViewStudies,
		SelectedIDs: map[string]bool{},
		SFPos:       chess.NewPosition(),
		SFUserColor: chess.White,
	}

	if len(assets.IconPNG) > 0 {
		res := fyne.NewStaticResource("icon.png", assets.IconPNG)
		fyneApp.SetIcon(res)
		win.SetIcon(res)
	}
	fyneApp.Settings().SetTheme(MistudyTheme{Dark: settings.Theme != "light"})
	win.SetTitle(app.t("app_title"))
	win.Resize(fyne.NewSize(1240, 780))

	app.contentHost = container.NewStack()
	app.rebuildShell()
	app.setupShortcuts()
	app.ShowView(ViewStudies)
	return app, nil
}

func (a *DesktopApp) t(key string) string {
	return data.T(a.Settings.Locale, key)
}

func (a *DesktopApp) Close() {
	a.closed = true
	a.PlaybackToken++
	a.BlitzToken++
	if a.Session != nil {
		a.Session.SaveProgressNow()
	}
	a.sfMu.Lock()
	if a.sfClient != nil {
		a.sfClient.Close()
		a.sfClient = nil
	}
	a.sfMu.Unlock()
}

func (a *DesktopApp) ensureStockfish() (*engine.Client, error) {
	a.sfMu.Lock()
	defer a.sfMu.Unlock()
	if a.sfClient != nil {
		return a.sfClient, nil
	}
	cli, err := engine.NewClient(a.Store.BaseDir(), a.Settings.StockfishPath, a.Settings.StockfishThreads, a.Settings.StockfishElo)
	if err != nil {
		return nil, err
	}
	a.sfClient = cli
	return cli, nil
}

func (a *DesktopApp) resetStockfishClient() {
	a.sfMu.Lock()
	if a.sfClient != nil {
		a.sfClient.Close()
		a.sfClient = nil
	}
	a.sfMu.Unlock()
}

func (a *DesktopApp) rebuildShell() {
	titleLbl := widget.NewLabelWithStyle("♟ Mistudy PC", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	verLbl := widget.NewLabel("v5.0.2 • 100% Nativo Offline")

	makeNavBtn := func(label string, v ViewID) *widget.Button {
		btn := widget.NewButton(label, func() {
			a.ShowView(v)
		})
		btn.Alignment = widget.ButtonAlignLeading
		if a.ActiveView == v {
			btn.Importance = widget.HighImportance
		}
		return btn
	}

	right, wrong := a.Stats.TodayTotal()
	todayTotal := right + wrong
	goal := a.Settings.DailyGoal
	if goal <= 0 {
		goal = 50
	}
	goalPct := float64(todayTotal) / float64(goal)
	if goalPct > 1 {
		goalPct = 1
	}
	goalBar := widget.NewProgressBar()
	goalBar.SetValue(goalPct)
	goalLbl := widget.NewLabel(fmt.Sprintf("%s: %d / %d", a.t("daily_goal"), todayTotal, goal))

	a.sidebar = container.NewVBox(
		titleLbl,
		verLbl,
		widget.NewSeparator(),
		makeNavBtn("🏠  "+a.t("nav_studies"), ViewStudies),
		makeNavBtn("♟️  "+a.t("nav_train"), ViewTrain),
		makeNavBtn("🌳  "+a.t("nav_eco"), ViewECO),
		makeNavBtn("⚔️  "+a.t("nav_stockfish"), ViewStockfish),
		makeNavBtn("🔍  "+a.t("nav_audit"), ViewAudit),
		makeNavBtn("📊  "+a.t("nav_stats"), ViewStats),
		makeNavBtn("⚙️  "+a.t("nav_settings"), ViewSettings),
		layout.NewSpacer(),
		widget.NewSeparator(),
		goalLbl,
		goalBar,
		widget.NewButton("⌨  "+a.t("shortcuts")+" (?)", func() {
			a.showShortcutsDialog()
		}),
	)

	sidePanel := container.NewPadded(a.sidebar)
	if a.ZenMode && a.ActiveView == ViewTrain {
		a.rootContainer = container.NewStack(container.NewPadded(a.contentHost))
	} else {
		split := container.NewBorder(nil, nil, container.NewHBox(sidePanel, widget.NewSeparator()), nil, container.NewPadded(a.contentHost))
		a.rootContainer = container.NewStack(split)
	}
	a.Win.SetContent(a.rootContainer)
}

func (a *DesktopApp) ShowView(v ViewID) {
	if a.ActiveView == ViewTrain && v != ViewTrain {
		a.stopPlayback()
		a.stopBlitz()
		if a.Session != nil {
			a.Session.SaveProgressNow()
		}
	}
	a.ActiveView = v
	if v != ViewTrain {
		a.ZenMode = false
	}

	var body fyne.CanvasObject
	switch v {
	case ViewStudies:
		body = a.buildStudiesView()
	case ViewTrain:
		body = a.buildTrainView()
	case ViewECO:
		body = a.buildECOView()
	case ViewStockfish:
		body = a.buildStockfishView()
	case ViewAudit:
		body = a.buildAuditView()
	case ViewStats:
		body = a.buildStatsView()
	case ViewSettings:
		body = a.buildSettingsView()
	default:
		body = a.buildStudiesView()
	}

	a.contentHost.Objects = []fyne.CanvasObject{body}
	a.contentHost.Refresh()
	a.rebuildShell()
}

func (a *DesktopApp) isEntryFocused() bool {
	foc := a.Win.Canvas().Focused()
	if foc == nil {
		return false
	}
	_, isEntry := foc.(*widget.Entry)
	return isEntry
}

func (a *DesktopApp) setupShortcuts() {
	a.Win.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if ev.Name == fyne.KeyEscape {
			if a.ZenMode {
				a.ZenMode = false
				a.ShowView(ViewTrain)
			}
			return
		}
		if a.ActiveView != ViewTrain || a.Session == nil || a.isEntryFocused() {
			return
		}
		switch ev.Name {
		case fyne.KeySpace:
			a.triggerHint()
		case fyne.KeyLeft:
			a.stepChapter(-1)
		case fyne.KeyRight:
			a.stepChapter(1)
		}
	})

	a.Win.Canvas().SetOnTypedRune(func(r rune) {
		if a.isEntryFocused() {
			return
		}
		if r == '?' {
			a.showShortcutsDialog()
			return
		}
		if a.ActiveView != ViewTrain || a.Session == nil {
			return
		}
		switch strings.ToLower(string(r)) {
		case "h":
			a.triggerHint()
		case "p":
			a.togglePlayback()
		case "r":
			a.restartCurrentChapter()
		case "e":
			if a.Session.RetryFromLastError() {
				a.refreshTrainUI()
			}
		case "a":
			a.Session.JumpRandomPosition()
			a.refreshTrainUI()
		case "f":
			if a.TrainBoard != nil {
				a.TrainBoard.Flipped = !a.TrainBoard.Flipped
				a.TrainBoard.Refresh()
			}
		case "q":
			a.Session.SmartQueue = !a.Session.SmartQueue
			a.refreshTrainUI()
		case "z":
			a.ZenMode = !a.ZenMode
			a.ShowView(ViewTrain)
		case "/":
			a.showChapterSearchDialog()
		case "k":
			a.toggleOnlyKeyMoves()
		case "l":
			a.toggleLearnMode()
		case "m":
			a.MoveTreeVisible = !a.MoveTreeVisible
			a.refreshTrainUI()
		case "s":
			a.toggleLiveSF()
		case "b":
			a.toggleBlindfold()
		case "v":
			a.triggerBlindfoldPeek()
		case "t":
			a.cycleBlitzTimer()
		case "n":
			a.NotesVisible = !a.NotesVisible
			a.refreshTrainUI()
		}
	})
}

func (a *DesktopApp) showShortcutsDialog() {
	text := strings.Join([]string{
		"Space / H  — Mostrar pista",
		"P          — Reproducir / detener línea",
		"R          — Reiniciar capítulo",
		"E          — Repetir desde último error",
		"A          — Posición aleatoria",
		"F          — Girar tablero",
		"Q          — Cola inteligente (débiles / hoy)",
		"Z          — Modo Zen / Enfoque",
		"/          — Buscar capítulo",
		"K          — Solo jugadas clave",
		"L          — Modo Aprender (tramos de 4)",
		"M          — Mostrar / ocultar Árbol visual",
		"S          — Evaluación Stockfish en vivo",
		"B          — Modo a Ciegas",
		"V          — Espiar piezas 1.5s",
		"T          — Cambiar reloj Blitz",
		"N          — Editor de notas y PGN",
		"← / →      — Capítulo anterior / siguiente",
		"Esc        — Salir de Modo Zen",
		"?          — Mostrar esta ayuda",
		"",
		"Click derecho / arrastrar en tablero:",
		"  Click derecho: círculo [%csl]",
		"  Arrastrar botón derecho: flecha [%cal]",
	}, "\n")
	dialog.ShowInformation(a.t("shortcuts"), text, a.Win)
}

// applyBoardPrefs syncs current settings onto any BoardWidget instance.
func (a *DesktopApp) applyBoardPrefs(bw *BoardWidget) {
	if bw == nil {
		return
	}
	bw.BoardStyle = a.Settings.BoardStyle
	bw.CustomLightHex = a.Settings.CustomLightHex
	bw.CustomDarkHex = a.Settings.CustomDarkHex
	bw.PieceSet = a.Settings.PieceSet
}

func (a *DesktopApp) OpenStudy(study data.Study) {
	sess, err := trainer.NewStudySession(a.Store, a.Stats, a.Settings, study)
	if err != nil {
		dialog.ShowError(err, a.Win)
		return
	}
	a.Session = sess
	a.SparringActive = false
	a.ShowView(ViewTrain)
}

func (a *DesktopApp) OpenStudyAtPosition(studyID string, chIdx int, accessPathStr string) {
	study, ok := a.Store.GetBySlugOrID(studyID)
	if !ok {
		return
	}
	sess, err := trainer.NewStudySession(a.Store, a.Stats, a.Settings, study)
	if err != nil {
		dialog.ShowError(err, a.Win)
		return
	}
	a.Session = sess
	a.SparringActive = false
	var path []int
	for _, tok := range strings.Split(accessPathStr, ",") {
		var v int
		if _, err := fmt.Sscanf(strings.TrimSpace(tok), "%d", &v); err == nil {
			path = append(path, v)
		}
	}
	if len(path) >= 1 {
		a.Session.JumpToAccess(path)
	} else {
		a.Session.StartChapter(chIdx)
	}
	a.ShowView(ViewTrain)
}

func (a *DesktopApp) StartMixedReview(studies []data.Study, mode string) {
	sess, err := trainer.NewMixedSession(a.Store, a.Stats, a.Settings, studies, mode)
	if err != nil {
		dialog.ShowInformation("Mistudy", "No hay capítulos disponibles para este modo de repaso.", a.Win)
		return
	}
	a.Session = sess
	a.SparringActive = false
	a.ShowView(ViewTrain)
}

func (a *DesktopApp) uiRefreshAsync(fn func()) {
	if a.closed || a.Win == nil || fn == nil {
		return
	}
	fn()
}
