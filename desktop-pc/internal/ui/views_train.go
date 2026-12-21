package ui

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"mistudy-pc/internal/audio"
	"mistudy-pc/internal/chess"
	"mistudy-pc/internal/data"
	"mistudy-pc/internal/trainer"
)

func (a *DesktopApp) buildTrainView() fyne.CanvasObject {
	if a.Session == nil {
		all := a.Store.ListAll()
		if len(all) > 0 {
			if sess, err := trainer.NewStudySession(a.Store, a.Stats, a.Settings, all[0]); err == nil {
				a.Session = sess
			}
		}
	}
	if a.Session == nil {
		return container.NewCenter(container.NewVBox(
			widget.NewLabel("No hay ningún estudio cargado."),
			widget.NewButton("Ir a Estudios", func() { a.ShowView(ViewStudies) }),
		))
	}

	a.TrainBoard = NewBoardWidget(a.Win)
	a.applyBoardPrefs(a.TrainBoard)
	a.TrainBoard.Flipped = a.Session.UserColor == chess.Black
	a.TrainBoard.OnMove = a.handleTrainBoardMove
	a.TrainBoard.OnAnnotation = func(key, val string) {
		if a.Session == nil {
			return
		}
		a.Session.ToggleAnnotation(key, val)
		a.refreshTrainUI()
	}

	a.TrainBlitzBar = widget.NewProgressBar()
	a.TrainBlitzBar.Hide()

	zenExitBtn := widget.NewButton("↩ "+a.t("exit_zen"), func() {
		a.ZenMode = false
		a.ShowView(ViewTrain)
	})
	if !a.ZenMode {
		zenExitBtn.Hide()
	}

	quickBar := container.NewHBox(
		widget.NewButton("📋 FEN", func() {
			if a.Session != nil && a.Session.Pos != nil {
				a.Win.Clipboard().SetContent(a.Session.Pos.FEN())
				a.setTrainStatus("📋 FEN copiado al portapapeles.")
			}
		}),
		widget.NewButton("🔄", func() {
			a.TrainBoard.Flipped = !a.TrainBoard.Flipped
			a.TrainBoard.Refresh()
		}),
		widget.NewButton("💡", func() { a.triggerHint() }),
		widget.NewButton("↺", func() { a.restartCurrentChapter() }),
		widget.NewButton("↩ Err", func() {
			if a.Session.RetryFromLastError() {
				a.refreshTrainUI()
			}
		}),
		widget.NewButton("🎲", func() {
			a.Session.JumpRandomPosition()
			a.refreshTrainUI()
		}),
		func() *widget.Button {
			a.TrainPlayBtn = widget.NewButton("▶", func() { a.togglePlayback() })
			return a.TrainPlayBtn
		}(),
		widget.NewButton("🧘", func() {
			a.ZenMode = !a.ZenMode
			a.ShowView(ViewTrain)
		}),
		zenExitBtn,
	)

	boardPane := container.NewBorder(nil, container.NewVBox(a.TrainBlitzBar, quickBar), nil, nil, a.TrainBoard)
	if a.ZenMode {
		a.refreshTrainUI()
		return container.NewCenter(boardPane)
	}

	// Right panel: Chapter selector + SRS + v5 tools + Stockfish + Feedback + Tree + Notes
	a.TrainChapterLbl = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	a.TrainSRSBdg = widget.NewLabel("")

	chOptions := a.buildChapterOptionLabels()
	a.TrainChapterSel = widget.NewSelect(chOptions, func(val string) {
		if val == "" || a.Session == nil {
			return
		}
		if idx := strings.Index(val, "."); idx > 0 {
			if n, err := strconv.Atoi(strings.TrimSpace(val[:idx])); err == nil {
				target := n - 1
				if target >= 0 && target < len(a.Session.Trees) && target != a.Session.ChapterIdx {
					a.stopPlayback()
					a.SparringActive = false
					a.Session.StartChapter(target)
					a.TrainBoard.Flipped = a.Session.UserColor == chess.Black
					a.refreshTrainUI()
				}
			}
		}
	})

	a.TrainPauseBtn = widget.NewButton("⏸", func() {
		a.Session.TogglePauseCurrentChapter()
		a.refreshTrainUI()
	})
	chapterRow := container.NewBorder(
		nil, nil,
		container.NewHBox(
			widget.NewButton("◀", func() { a.stepChapter(-1) }),
			widget.NewButton("🔍", func() { a.showChapterSearchDialog() }),
		),
		container.NewHBox(
			widget.NewButton("▶", func() { a.stepChapter(1) }),
			a.TrainPauseBtn,
		),
		a.TrainChapterSel,
	)

	// Controls v5
	depthOpts := []string{"Completa", "6 jug.", "8 jug.", "10 jug.", "12 jug.", "16 jug."}
	a.TrainDepthSel = widget.NewSelect(depthOpts, func(val string) {
		if a.Session == nil {
			return
		}
		d := 0
		switch val {
		case "6 jug.":
			d = 6
		case "8 jug.":
			d = 8
		case "10 jug.":
			d = 10
		case "12 jug.":
			d = 12
		case "16 jug.":
			d = 16
		}
		a.Session.DepthLimit = d
		p := a.Settings.GetStudyPrefs(a.Session.Study.ID)
		p.DepthLimit = d
		a.Settings.SetStudyPrefs(a.Session.Study.ID, p)
	})
	switch a.Session.DepthLimit {
	case 6:
		a.TrainDepthSel.SetSelected("6 jug.")
	case 8:
		a.TrainDepthSel.SetSelected("8 jug.")
	case 10:
		a.TrainDepthSel.SetSelected("10 jug.")
	case 12:
		a.TrainDepthSel.SetSelected("12 jug.")
	case 16:
		a.TrainDepthSel.SetSelected("16 jug.")
	default:
		a.TrainDepthSel.SetSelected("Completa")
	}

	blitzOpts := []string{"Blitz: Off", "3 s", "5 s", "10 s", "15 s", "30 s"}
	a.TrainBlitzSel = widget.NewSelect(blitzOpts, func(val string) {
		sec := 0
		switch val {
		case "3 s":
			sec = 3
		case "5 s":
			sec = 5
		case "10 s":
			sec = 10
		case "15 s":
			sec = 15
		case "30 s":
			sec = 30
		}
		a.Settings.BlitzSeconds = sec
		_ = a.Settings.Save()
		a.armBlitzForTurn()
	})
	switch a.Settings.BlitzSeconds {
	case 3:
		a.TrainBlitzSel.SetSelected("3 s")
	case 5:
		a.TrainBlitzSel.SetSelected("5 s")
	case 10:
		a.TrainBlitzSel.SetSelected("10 s")
	case 15:
		a.TrainBlitzSel.SetSelected("15 s")
	case 30:
		a.TrainBlitzSel.SetSelected("30 s")
	default:
		a.TrainBlitzSel.SetSelected("Blitz: Off")
	}

	a.TrainKeyBtn = widget.NewButton("🔑 "+a.t("only_key_moves"), func() { a.toggleOnlyKeyMoves() })
	a.TrainLearnBtn = widget.NewButton("📖 "+a.t("learn_mode"), func() { a.toggleLearnMode() })
	a.TrainAltBtn = widget.NewButton("🔄 "+a.t("alt_move"), func() {
		a.Settings.AltMoveEnabled = !a.Settings.AltMoveEnabled
		_ = a.Settings.Save()
		a.refreshTrainUI()
	})
	a.TrainQueueBtn = widget.NewButton("🔥 "+a.t("smart_queue"), func() {
		a.Session.SmartQueue = !a.Session.SmartQueue
		a.refreshTrainUI()
	})
	a.TrainBlindBtn = widget.NewButton("🙈 "+a.t("blindfold"), func() { a.toggleBlindfold() })
	a.TrainSFBtn = widget.NewButton("🧠 "+a.t("live_sf"), func() { a.toggleLiveSF() })
	a.TrainSparBtn = widget.NewButton("⚔️ "+a.t("spar_sf"), func() { a.toggleSparringMode() })
	a.TrainTreeBtn = widget.NewButton("🌲 "+a.t("move_tree"), func() {
		a.MoveTreeVisible = !a.MoveTreeVisible
		a.refreshTrainUI()
	})
	a.TrainNotesBtn = widget.NewButton("🎨 "+a.t("notes_editor"), func() {
		a.NotesVisible = !a.NotesVisible
		a.refreshTrainUI()
	})

	toolsGrid := container.NewVBox(
		container.NewGridWithColumns(2, a.TrainDepthSel, a.TrainBlitzSel),
		container.NewGridWithColumns(3, a.TrainKeyBtn, a.TrainLearnBtn, a.TrainAltBtn),
		container.NewGridWithColumns(3, a.TrainQueueBtn, a.TrainBlindBtn, a.TrainSFBtn),
		container.NewGridWithColumns(3, a.TrainSparBtn, a.TrainTreeBtn, a.TrainNotesBtn),
	)

	// Learn mode bar
	a.TrainLearnLabel = widget.NewLabel("")
	a.TrainLearnBar = container.NewHBox(
		a.TrainLearnLabel,
		layout.NewSpacer(),
		widget.NewButton("▶ Ya lo vi (Probar)", func() {
			if a.Session != nil && a.Session.LearnActive {
				a.stopPlayback()
				a.Session.LearnPhase = "test"
				a.Session.LearnUserMoves = 0
				a.Session.LearnAttemptHadError = false
				a.Session.JumpToAccess([]int{a.Session.ChapterIdx})
				a.Session.AdvanceOpponentAndKeyMoves()
				a.refreshTrainUI()
			}
		}),
	)
	a.TrainLearnBar.Hide()

	// Blindfold SAN input + peek
	a.TrainSANEntry = widget.NewEntry()
	a.TrainSANEntry.SetPlaceHolder("Jugada SAN (ej. Nf3 o Cf3)")
	a.TrainSANEntry.OnSubmitted = func(text string) {
		if a.Session == nil || strings.TrimSpace(text) == "" {
			return
		}
		mv, _, ok := a.Session.Pos.ParseSANSloppy(text)
		if !ok {
			a.setTrainStatus("Jugada ilegal o no reconocida: " + text)
			return
		}
		a.TrainSANEntry.SetText("")
		a.handleTrainBoardMove(mv)
	}
	blindBar := container.NewBorder(nil, nil, nil, widget.NewButton("👁 "+a.t("peek"), func() { a.triggerBlindfoldPeek() }), a.TrainSANEntry)

	// Live Stockfish panel
	a.TrainEvalBar = widget.NewProgressBar()
	a.TrainEvalBar.SetValue(0.5)
	a.TrainEvalLabel = widget.NewLabel("Stockfish: Off")
	a.TrainPVLabel = widget.NewLabel("")
	a.TrainPVLabel.Wrapping = fyne.TextWrapWord

	// Feedback & Comment box
	a.TrainStatusLabel = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	a.TrainStatusLabel.Wrapping = fyne.TextWrapWord
	a.TrainCommentLbl = widget.NewLabel("")
	a.TrainCommentLbl.Wrapping = fyne.TextWrapWord

	// Visual Move Tree box
	a.TrainTreeBox = container.NewVBox()

	// Notes & Arrows & PGN editor box
	a.TrainNotesEntry = widget.NewMultiLineEntry()
	a.TrainNotesEntry.SetMinRowsVisible(4)
	a.TrainNotesEntry.SetPlaceHolder("Comentario para esta jugada...")
	a.TrainAnnotSel = widget.NewSelect([]string{"🟢 Verde", "🔴 Rojo", "🟡 Amarillo", "🔵 Azul"}, func(val string) {
		if a.TrainBoard == nil {
			return
		}
		switch {
		case strings.Contains(val, "Rojo"):
			a.TrainBoard.AnnotColor = 'R'
		case strings.Contains(val, "Amarillo"):
			a.TrainBoard.AnnotColor = 'Y'
		case strings.Contains(val, "Azul"):
			a.TrainBoard.AnnotColor = 'B'
		default:
			a.TrainBoard.AnnotColor = 'G'
		}
	})
	a.TrainAnnotSel.SetSelected("🟢 Verde")

	saveNoteBtn := widget.NewButton("💾 Guardar nota", func() {
		if a.Session == nil {
			return
		}
		a.Session.SetCurrentCommentText(a.TrainNotesEntry.Text)
		a.setTrainStatus("Nota guardada.")
		a.refreshTrainUI()
	})
	editPGNBtn := widget.NewButton("✏️ "+a.t("edit_variant_pgn"), func() { a.showEditChapterPGNDialog() })
	splitBtn := widget.NewButton("✂️ "+a.t("split_study"), func() { a.showSplitStudyDialog() })
	exportBtn := widget.NewButton("⬇ "+a.t("export_pgn"), func() { a.exportCurrentStudyPGN() })

	a.TrainNotesBox = container.NewVBox(
		widget.NewSeparator(),
		container.NewHBox(widget.NewLabel("Color flecha/círculo (clic der.):"), a.TrainAnnotSel),
		a.TrainNotesEntry,
		container.NewHBox(saveNoteBtn, editPGNBtn),
		container.NewHBox(splitBtn, exportBtn),
	)

	rightContent := container.NewVBox(
		a.TrainChapterLbl,
		a.TrainSRSBdg,
		chapterRow,
		widget.NewSeparator(),
		toolsGrid,
		a.TrainLearnBar,
		blindBar,
		widget.NewSeparator(),
		a.TrainStatusLabel,
		a.TrainCommentLbl,
		widget.NewSeparator(),
		a.TrainEvalLabel,
		a.TrainEvalBar,
		a.TrainPVLabel,
		a.TrainTreeBox,
		a.TrainNotesBox,
	)

	rightScroll := container.NewVScroll(rightContent)
	rightScroll.SetMinSize(fyne.NewSize(420, 400))

	split := container.NewHSplit(boardPane, rightScroll)
	split.Offset = 0.54
	a.refreshTrainUI()
	return split
}

func (a *DesktopApp) buildChapterOptionLabels() []string {
	if a.Session == nil {
		return nil
	}
	opts := make([]string, len(a.Session.Trees))
	for i, tr := range a.Session.Trees {
		mark := ""
		if tr != nil && tr.Paused {
			mark = "⏸ "
		}
		opts[i] = fmt.Sprintf("%d. %s%s", i+1, mark, tr.DisplayName(i))
	}
	return opts
}

func (a *DesktopApp) setTrainStatus(msg string) {
	if a.TrainStatusLabel != nil {
		a.TrainStatusLabel.SetText(msg)
	}
}

func (a *DesktopApp) refreshTrainUI() {
	if a.Session == nil || a.TrainBoard == nil {
		return
	}
	a.applyBoardPrefs(a.TrainBoard)
	a.TrainBoard.Blindfold = a.BlindfoldActive
	a.TrainBoard.Peeking = a.PeekingActive
	a.TrainBoard.SetPosition(a.Session.Pos, a.Session.LastMove)

	pgnArrows, pgnCircles := a.Session.CurrentAnnotations()
	var hints []string
	if !a.SparringActive {
		hints = a.Session.HintArrows()
	}
	a.TrainBoard.SetAnnotations(hints, pgnArrows, pgnCircles)

	studyTitle := a.Session.Study.Title
	if a.Session.MixedMode {
		studyTitle = a.Session.MixedTitle
	}
	if a.TrainChapterLbl != nil {
		a.TrainChapterLbl.SetText(fmt.Sprintf("%s  •  %d/%d", studyTitle, a.Session.ChapterIdx+1, len(a.Session.Trees)))
	}
	if a.TrainSRSBdg != nil {
		due, mastered, _, avgPct := chess.ComputeStudySRSSummary(a.Session.Trees)
		a.TrainSRSBdg.SetText(fmt.Sprintf("📅 %d %s  •  ✓ %d/%d %s (%d%%)  •  Sesión: +%d / -%d",
			due, a.t("due_today"), mastered, len(a.Session.Trees), a.t("mastered"), avgPct, a.Session.SessionRight, a.Session.SessionWrong))
	}
	if a.TrainChapterSel != nil {
		opts := a.buildChapterOptionLabels()
		a.TrainChapterSel.Options = opts
		if a.Session.ChapterIdx >= 0 && a.Session.ChapterIdx < len(opts) {
			a.TrainChapterSel.Selected = opts[a.Session.ChapterIdx]
		}
		a.TrainChapterSel.Refresh()
	}

	// Status & comment
	if a.TrainStatusLabel != nil {
		prefix := ""
		switch a.Session.FeedbackKind {
		case trainer.FeedbackSuccess:
			prefix = "✅ "
		case trainer.FeedbackWarning:
			prefix = "⚠️ "
		case trainer.FeedbackError:
			prefix = "❌ "
		}
		a.TrainStatusLabel.SetText(prefix + a.Session.FeedbackText)
	}
	if a.TrainCommentLbl != nil {
		ct := a.Session.CurrentCommentText()
		a.TrainCommentLbl.SetText(ct)
	}

	// Toggle button styling
	setHigh := func(btn *widget.Button, active bool) {
		if btn == nil {
			return
		}
		if active {
			btn.Importance = widget.HighImportance
		} else {
			btn.Importance = widget.MediumImportance
		}
		btn.Refresh()
	}
	if tr := a.Session.CurrentChapter(); tr != nil && a.TrainPauseBtn != nil {
		if tr.Paused {
			a.TrainPauseBtn.SetText("▶")
		} else {
			a.TrainPauseBtn.SetText("⏸")
		}
	}
	setHigh(a.TrainKeyBtn, a.Session.OnlyKeyMoves)
	setHigh(a.TrainLearnBtn, a.Session.LearnActive)
	setHigh(a.TrainAltBtn, a.Settings.AltMoveEnabled)
	setHigh(a.TrainQueueBtn, a.Session.SmartQueue)
	setHigh(a.TrainBlindBtn, a.BlindfoldActive)
	setHigh(a.TrainSFBtn, a.LiveSFActive)
	setHigh(a.TrainSparBtn, a.SparringActive)
	setHigh(a.TrainTreeBtn, a.MoveTreeVisible)
	setHigh(a.TrainNotesBtn, a.NotesVisible)
	if a.TrainPlayBtn != nil {
		if a.PlaybackActive {
			a.TrainPlayBtn.SetText("⏹")
		} else {
			a.TrainPlayBtn.SetText("▶")
		}
	}

	if a.TrainLearnBar != nil {
		if a.Session.LearnActive {
			a.TrainLearnBar.Show()
			phaseTxt := "👁 Demostración — observa"
			if a.Session.LearnPhase == "test" {
				phaseTxt = "✍️ Tu turno — repite sin pistas"
			}
			a.TrainLearnLabel.SetText(fmt.Sprintf("Tramo %d (%d jug.) • %s", a.Session.LearnStage, a.Session.LearnStage*trainer.LearnBlockSize, phaseTxt))
		} else {
			a.TrainLearnBar.Hide()
		}
	}

	if a.TrainTreeBox != nil {
		if a.MoveTreeVisible {
			a.renderVisualMoveTree()
			a.TrainTreeBox.Show()
		} else {
			a.TrainTreeBox.Hide()
		}
	}

	if a.TrainNotesBox != nil {
		if a.NotesVisible {
			a.TrainNotesEntry.SetText(a.Session.CurrentCommentText())
			a.TrainNotesBox.Show()
		} else {
			a.TrainNotesBox.Hide()
		}
	}

	if a.LiveSFActive {
		a.refreshLiveStockfish()
	}
	a.armBlitzForTurn()
}

func (a *DesktopApp) renderVisualMoveTree() {
	tr := a.Session.CurrentChapter()
	if tr == nil || len(tr.Root) == 0 {
		a.TrainTreeBox.Objects = []fyne.CanvasObject{widget.NewLabel("(Sin jugadas)")}
		a.TrainTreeBox.Refresh()
		return
	}
	objs := []fyne.CanvasObject{widget.NewSeparator(), widget.NewLabelWithStyle("Árbol de jugadas", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})}
	var walk func(nodes []*chess.MoveNode, prefix []int, depth int)
	count := 0
	walk = func(nodes []*chess.MoveNode, prefix []int, depth int) {
		for i, n := range nodes {
			if n == nil || count >= 48 {
				return
			}
			count++
			path := append(append([]int{}, prefix...), i)
			indent := strings.Repeat("  ", minInt(depth, 8))
			moveStr := chess.LocalizeSAN(n.Move, a.Settings.Locale)
			btn := widget.NewButton(fmt.Sprintf("%s%s  [%d/5]", indent, moveStr, n.Value), func() {
				a.Session.JumpToAccess(path)
				a.refreshTrainUI()
			})
			btn.Alignment = widget.ButtonAlignLeading
			if sameIntSlice(path, a.Session.CurrAccess) {
				btn.Importance = widget.HighImportance
			}
			objs = append(objs, btn)
			if len(n.Children) > 0 {
				walk(n.Children, path, depth+1)
			}
		}
	}
	walk(tr.Root, []int{a.Session.ChapterIdx}, 0)
	a.TrainTreeBox.Objects = objs
	a.TrainTreeBox.Refresh()
}

func sameIntSlice(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (a *DesktopApp) handleTrainBoardMove(mv chess.Move) {
	if a.Session == nil {
		return
	}
	a.stopBlitz()

	if a.SparringActive {
		if mv.IsCapture {
			a.Audio.Play(audio.EventCapture)
		} else {
			a.Audio.Play(audio.EventMove)
		}
		a.Session.Pos.ApplyMove(mv)
		mvCopy := mv
		a.Session.LastMove = &mvCopy
		a.Session.HistorySAN = append(a.Session.HistorySAN, mv.UCI())
		a.refreshTrainUI()
		if a.Session.Pos.IsGameOver() {
			a.setTrainStatus("Partida finalizada.")
			return
		}
		go a.playSparringReply()
		return
	}

	outcome := a.Session.SubmitUserMove(mv)
	if !outcome.Accepted {
		if outcome.Kind == trainer.FeedbackWarning {
			a.Audio.Play(audio.EventMove)
		} else {
			a.Audio.Play(audio.EventError)
		}
		a.refreshTrainUI()
		return
	}

	if outcome.LineFinished {
		a.Audio.Play(audio.EventSuccess)
	} else if outcome.Capture {
		a.Audio.Play(audio.EventCapture)
	} else {
		a.Audio.Play(audio.EventMove)
	}
	a.refreshTrainUI()

	if outcome.LearnAdvanced {
		a.setTrainStatus(fmt.Sprintf("🎉 Tramo superado! Avanzando a tramo %d...", a.Session.LearnStage))
		a.runLearnDemo()
		return
	}
	if outcome.LineFinished && a.Session.SmartQueue {
		time.AfterFunc(1200*time.Millisecond, func() {
			if a.Session != nil && a.ActiveView == ViewTrain {
				next := a.Session.PickNextChapter()
				a.Session.StartChapter(next)
				a.TrainBoard.Flipped = a.Session.UserColor == chess.Black
				a.refreshTrainUI()
			}
		})
	}
}

func (a *DesktopApp) playSparringReply() {
	cli, err := a.ensureStockfish()
	if err != nil {
		a.setTrainStatus("Stockfish no disponible: " + err.Error())
		return
	}
	fen := a.Session.Pos.FEN()
	res, err := cli.Evaluate(fen, a.Settings.StockfishDepth, 600, nil)
	if err != nil || res.BestMove == "" {
		return
	}
	a.uiRefreshAsync(func() {
		if !a.SparringActive || a.Session == nil {
			return
		}
		if mv, ok := a.Session.Pos.ParseUCI(res.BestMove); ok {
			if mv.IsCapture {
				a.Audio.Play(audio.EventCapture)
			} else {
				a.Audio.Play(audio.EventMove)
			}
			a.Session.Pos.ApplyMove(mv)
			mvCopy := mv
			a.Session.LastMove = &mvCopy
			a.refreshTrainUI()
		}
	})
}

func (a *DesktopApp) triggerHint() {
	if a.Session == nil {
		return
	}
	a.Session.HintShown = true
	a.refreshTrainUI()
}

func (a *DesktopApp) restartCurrentChapter() {
	if a.Session == nil {
		return
	}
	a.stopPlayback()
	a.SparringActive = false
	a.Session.StartChapter(a.Session.ChapterIdx)
	a.TrainBoard.Flipped = a.Session.UserColor == chess.Black
	a.refreshTrainUI()
}

func (a *DesktopApp) stepChapter(delta int) {
	if a.Session == nil || len(a.Session.Trees) == 0 {
		return
	}
	a.stopPlayback()
	a.SparringActive = false
	n := len(a.Session.Trees)
	next := (a.Session.ChapterIdx + delta + n) % n
	a.Session.StartChapter(next)
	a.TrainBoard.Flipped = a.Session.UserColor == chess.Black
	a.refreshTrainUI()
}

func (a *DesktopApp) toggleOnlyKeyMoves() {
	if a.Session == nil {
		return
	}
	a.Session.OnlyKeyMoves = !a.Session.OnlyKeyMoves
	if a.Session.OnlyKeyMoves && a.Session.LearnActive {
		a.Session.LearnActive = false
	}
	a.Session.StartChapter(a.Session.ChapterIdx)
	a.refreshTrainUI()
}

func (a *DesktopApp) toggleLearnMode() {
	if a.Session == nil {
		return
	}
	a.Session.LearnActive = !a.Session.LearnActive
	if a.Session.LearnActive {
		a.Session.OnlyKeyMoves = false
		a.Session.LearnStage = 1
		a.Session.LearnPhase = "demo"
		a.Session.LearnUserMoves = 0
		a.Session.LearnAttemptHadError = false
		a.Session.StartChapter(a.Session.ChapterIdx)
		a.refreshTrainUI()
		a.runLearnDemo()
	} else {
		a.stopPlayback()
		a.Session.StartChapter(a.Session.ChapterIdx)
		a.refreshTrainUI()
	}
}

func (a *DesktopApp) runLearnDemo() {
	if a.Session == nil || !a.Session.LearnActive {
		return
	}
	a.stopPlayback()
	a.PlaybackActive = true
	a.PlaybackToken++
	myTok := a.PlaybackToken
	maxUserMoves := a.Session.LearnStage * trainer.LearnBlockSize

	go func() {
		demoUserMoves := 0
		for a.PlaybackActive && a.PlaybackToken == myTok && a.Session != nil && a.Session.LearnActive && a.Session.LearnPhase == "demo" {
			cands := a.Session.NextCandidates()
			if len(cands) == 0 {
				break
			}
			isUserTurn := a.Session.Pos.Turn() == a.Session.UserColor
			if isUserTurn && demoUserMoves >= maxUserMoves {
				break
			}
			time.Sleep(750 * time.Millisecond)
			if !a.PlaybackActive || a.PlaybackToken != myTok {
				return
			}
			a.uiRefreshAsync(func() {
				if a.Session == nil || !a.PlaybackActive || a.PlaybackToken != myTok {
					return
				}
				cs := a.Session.NextCandidates()
				if len(cs) == 0 {
					return
				}
				if a.Session.Pos.Turn() == a.Session.UserColor {
					demoUserMoves++
				}
				n := cs[0]
				if mv, _, ok := a.Session.Pos.ParseSANSloppy(n.Move); ok {
					a.Session.Pos.ApplyMove(mv)
					mvCopy := mv
					a.Session.LastMove = &mvCopy
				}
				a.Session.CurrAccess = append(a.Session.CurrAccess, 0)
				a.Session.HistorySAN = append(a.Session.HistorySAN, n.Move)
				a.Audio.Play(audio.EventMove)
				a.refreshTrainUI()
			})
		}
		a.uiRefreshAsync(func() {
			if a.Session == nil || a.PlaybackToken != myTok {
				return
			}
			a.PlaybackActive = false
			a.Session.LearnPhase = "test"
			a.Session.LearnUserMoves = 0
			a.Session.JumpToAccess([]int{a.Session.ChapterIdx})
			a.Session.AdvanceOpponentAndKeyMoves()
			a.refreshTrainUI()
		})
	}()
}

func (a *DesktopApp) togglePlayback() {
	if a.PlaybackActive {
		a.stopPlayback()
		a.refreshTrainUI()
		return
	}
	if a.Session == nil {
		return
	}
	a.PlaybackActive = true
	a.PlaybackToken++
	myTok := a.PlaybackToken
	a.refreshTrainUI()
	go func() {
		for a.PlaybackActive && a.PlaybackToken == myTok && a.Session != nil {
			cands := a.Session.NextCandidates()
			if len(cands) == 0 {
				break
			}
			time.Sleep(850 * time.Millisecond)
			if !a.PlaybackActive || a.PlaybackToken != myTok {
				return
			}
			a.uiRefreshAsync(func() {
				if a.Session == nil || !a.PlaybackActive || a.PlaybackToken != myTok {
					return
				}
				cs := a.Session.NextCandidates()
				if len(cs) == 0 {
					a.PlaybackActive = false
					return
				}
				n := cs[0]
				if mv, _, ok := a.Session.Pos.ParseSANSloppy(n.Move); ok {
					a.Session.Pos.ApplyMove(mv)
					mvCopy := mv
					a.Session.LastMove = &mvCopy
				}
				a.Session.CurrAccess = append(a.Session.CurrAccess, 0)
				a.Session.HistorySAN = append(a.Session.HistorySAN, n.Move)
				a.Audio.Play(audio.EventMove)
				a.refreshTrainUI()
			})
		}
		a.uiRefreshAsync(func() {
			if a.PlaybackToken == myTok {
				a.PlaybackActive = false
				a.refreshTrainUI()
			}
		})
	}()
}

func (a *DesktopApp) stopPlayback() {
	a.PlaybackActive = false
	a.PlaybackToken++
}

func (a *DesktopApp) toggleBlindfold() {
	a.BlindfoldActive = !a.BlindfoldActive
	a.PeekingActive = false
	a.refreshTrainUI()
}

func (a *DesktopApp) triggerBlindfoldPeek() {
	if !a.BlindfoldActive {
		return
	}
	a.PeekingActive = true
	a.refreshTrainUI()
	time.AfterFunc(1500*time.Millisecond, func() {
		a.uiRefreshAsync(func() {
			a.PeekingActive = false
			a.refreshTrainUI()
		})
	})
}

func (a *DesktopApp) toggleLiveSF() {
	a.LiveSFActive = !a.LiveSFActive
	if !a.LiveSFActive {
		if a.TrainEvalLabel != nil {
			a.TrainEvalLabel.SetText("Stockfish: Off")
		}
		if a.TrainPVLabel != nil {
			a.TrainPVLabel.SetText("")
		}
	}
	a.refreshTrainUI()
}

func (a *DesktopApp) refreshLiveStockfish() {
	if a.Session == nil || a.Session.Pos == nil {
		return
	}
	fen := a.Session.Pos.FEN()
	blackToMove := a.Session.Pos.Turn() == chess.Black
	if a.TrainEvalLabel != nil {
		a.TrainEvalLabel.SetText("Stockfish pensando...")
	}
	go func() {
		cli, err := a.ensureStockfish()
		if err != nil {
			a.uiRefreshAsync(func() {
				if a.TrainEvalLabel != nil {
					a.TrainEvalLabel.SetText("Stockfish no disponible: " + err.Error())
				}
			})
			return
		}
		res, err := cli.Evaluate(fen, a.Settings.StockfishDepth, 750, nil)
		if err != nil {
			return
		}
		a.uiRefreshAsync(func() {
			if !a.LiveSFActive || a.TrainEvalLabel == nil {
				return
			}
			a.TrainEvalLabel.SetText(fmt.Sprintf("Stockfish d%d: %s  (%s)", res.Depth, res.ScoreLabel(blackToMove), res.BestMove))
			if a.TrainEvalBar != nil {
				a.TrainEvalBar.SetValue(res.WhiteWinProb(blackToMove))
			}
			if a.TrainPVLabel != nil {
				pvParts := strings.Fields(res.PV)
				if len(pvParts) > 8 {
					pvParts = pvParts[:8]
				}
				a.TrainPVLabel.SetText("PV: " + strings.Join(pvParts, " "))
			}
		})
	}()
}

func (a *DesktopApp) toggleSparringMode() {
	a.SparringActive = !a.SparringActive
	if a.SparringActive {
		a.setTrainStatus("⚔️ Modo Sparring activo — juega libremente contra Stockfish.")
	} else {
		a.Session.StartChapter(a.Session.ChapterIdx)
	}
	a.refreshTrainUI()
}

func (a *DesktopApp) cycleBlitzTimer() {
	seq := []int{0, 3, 5, 10, 15, 30}
	next := 0
	for i, v := range seq {
		if v == a.Settings.BlitzSeconds {
			next = seq[(i+1)%len(seq)]
			break
		}
	}
	a.Settings.BlitzSeconds = next
	_ = a.Settings.Save()
	a.ShowView(ViewTrain)
}

func (a *DesktopApp) stopBlitz() {
	a.BlitzToken++
	if a.TrainBlitzBar != nil {
		a.TrainBlitzBar.Hide()
	}
}

func (a *DesktopApp) armBlitzForTurn() {
	a.stopBlitz()
	if a.Settings.BlitzSeconds <= 0 || a.Session == nil || a.TrainBlitzBar == nil || a.ActiveView != ViewTrain {
		return
	}
	if a.PlaybackActive || len(a.Session.NextCandidates()) == 0 || a.Session.Pos.Turn() != a.Session.UserColor {
		return
	}
	total := float64(a.Settings.BlitzSeconds)
	a.BlitzRemainSec = total
	a.TrainBlitzBar.SetValue(1.0)
	a.TrainBlitzBar.Show()
	myTok := a.BlitzToken
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			if a.BlitzToken != myTok {
				return
			}
			a.BlitzRemainSec -= 0.1
			frac := a.BlitzRemainSec / total
			if frac <= 0 {
				a.uiRefreshAsync(func() {
					if a.BlitzToken != myTok {
						return
					}
					a.TrainBlitzBar.SetValue(0)
					a.Session.HintShown = true
					a.setTrainStatus("⏱ " + a.t("blitz_timeout"))
					a.refreshTrainUI()
				})
				return
			}
			a.uiRefreshAsync(func() {
				if a.BlitzToken == myTok && a.TrainBlitzBar != nil {
					a.TrainBlitzBar.SetValue(frac)
				}
			})
		}
	}()
}

func (a *DesktopApp) showChapterSearchDialog() {
	if a.Session == nil {
		return
	}
	search := widget.NewEntry()
	search.SetPlaceHolder("Filtrar capítulo por nombre o número...")
	listBox := container.NewVBox()
	var dlg dialog.Dialog
	populate := func(q string) {
		lq := strings.ToLower(strings.TrimSpace(q))
		objs := []fyne.CanvasObject{}
		for i, tr := range a.Session.Trees {
			name := fmt.Sprintf("%d. %s", i+1, tr.DisplayName(i))
			if lq != "" && !strings.Contains(strings.ToLower(name), lq) {
				continue
			}
			idx := i
			btn := widget.NewButton(name, func() {
				a.Session.StartChapter(idx)
				a.TrainBoard.Flipped = a.Session.UserColor == chess.Black
				a.refreshTrainUI()
				if dlg != nil {
					dlg.Hide()
				}
			})
			btn.Alignment = widget.ButtonAlignLeading
			objs = append(objs, btn)
			if len(objs) >= 80 {
				break
			}
		}
		listBox.Objects = objs
		listBox.Refresh()
	}
	search.OnChanged = populate
	populate("")
	dlg = dialog.NewCustom("Buscar capítulo", a.t("close"), container.NewBorder(search, nil, nil, nil, container.NewVScroll(listBox)), a.Win)
	dlg.Resize(fyne.NewSize(520, 460))
	dlg.Show()
}

func (a *DesktopApp) showEditChapterPGNDialog() {
	if a.Session == nil || a.Session.CurrentChapter() == nil {
		return
	}
	entry := widget.NewMultiLineEntry()
	entry.SetMinRowsVisible(14)
	entry.SetText(chess.SerializeChapterToPGN(a.Session.CurrentChapter()))
	d := dialog.NewCustomConfirm(a.t("edit_variant_pgn"), a.t("save"), a.t("cancel"), entry, func(ok bool) {
		if !ok {
			return
		}
		newTrees := chess.ParsePGNToTreesRobust(entry.Text)
		if len(newTrees) == 0 {
			return
		}
		chIdx := a.Session.ChapterIdx
		wasPaused := a.Session.Trees[chIdx].Paused
		tail := append([]*chess.ChapterTree{}, a.Session.Trees[chIdx+1:]...)
		a.Session.Trees = append(append(a.Session.Trees[:chIdx], newTrees...), tail...)
		a.Session.Trees[chIdx].Paused = wasPaused
		_ = a.Session.SaveCurrentStudyPGN()
		a.Session.StartChapter(chIdx)
		a.refreshTrainUI()
	}, a.Win)
	d.Resize(fyne.NewSize(640, 480))
	d.Show()
}

func (a *DesktopApp) showSplitStudyDialog() {
	if a.Session == nil || a.Session.MixedMode || len(a.Session.Trees) < 2 {
		dialog.ShowInformation("Mistudy", "Este estudio necesita al menos 2 capítulos para separarlo.", a.Win)
		return
	}
	sizeEntry := widget.NewEntry()
	sizeEntry.SetText("10")
	form := widget.NewForm(widget.NewFormItem("Capítulos por nuevo estudio", sizeEntry))
	dialog.ShowCustomConfirm(a.t("split_study"), "Separar", a.t("cancel"), form, func(ok bool) {
		if !ok {
			return
		}
		chunkSize, err := strconv.Atoi(strings.TrimSpace(sizeEntry.Text))
		if err != nil || chunkSize < 1 {
			chunkSize = 10
		}
		var groups [][]*chess.ChapterTree
		var titles []string
		for i := 0; i < len(a.Session.Trees); i += chunkSize {
			end := minInt(i+chunkSize, len(a.Session.Trees))
			groups = append(groups, a.Session.Trees[i:end])
			titles = append(titles, fmt.Sprintf("%s (Cap. %d-%d)", a.Session.Study.Title, i+1, end))
		}
		created, err := a.Store.SplitStudyChapters(a.Session.Study, groups, titles)
		if err != nil {
			dialog.ShowError(err, a.Win)
			return
		}
		dialog.ShowInformation("Mistudy", fmt.Sprintf("Se crearon %d nuevos estudios.", len(created)), a.Win)
	}, a.Win)
}

func (a *DesktopApp) exportCurrentStudyPGN() {
	if a.Session == nil {
		return
	}
	fd := dialog.NewFileSave(func(wc fyne.URIWriteCloser, err error) {
		if err != nil || wc == nil {
			return
		}
		defer wc.Close()
		content := chess.SerializeTreesToPGN(a.Session.Trees)
		_, _ = io.WriteString(wc, content)
		a.setTrainStatus("⬇ PGN exportado correctamente.")
	}, a.Win)
	fd.SetFileName(data.Slugify(a.Session.Study.Title) + ".pgn")
	fd.SetFilter(storage.NewExtensionFileFilter([]string{".pgn"}))
	fd.Show()
}
