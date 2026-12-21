package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"mistudy-pc/assets"
	"mistudy-pc/internal/audio"
	"mistudy-pc/internal/chess"
	"mistudy-pc/internal/data"
	"mistudy-pc/internal/trainer"
)

// ============================================================================
// 1. ECO OPENINGS EXPLORER (A00–E99 offline, 3,865+ variations)
// ============================================================================

func (a *DesktopApp) buildECOView() fyne.CanvasObject {
	previewBoard := NewBoardWidget(a.Win)
	a.applyBoardPrefs(previewBoard)
	previewBoard.Interactive = false

	var selectedVar *data.ECOVariation
	titleLbl := widget.NewLabelWithStyle("Selecciona una apertura ECO", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	titleLbl.Wrapping = fyne.TextWrapWord
	movesLbl := widget.NewLabel("")
	movesLbl.Wrapping = fyne.TextWrapWord

	createBtn := widget.NewButton("➕ "+a.t("create_from_eco"), func() {
		if selectedVar == nil {
			return
		}
		sideOpts := []string{a.t("white"), a.t("black")}
		sideSel := widget.NewRadioGroup(sideOpts, nil)
		sideSel.SetSelected(sideOpts[0])
		dialog.ShowCustomConfirm(selectedVar.Code+" — "+selectedVar.Name(a.Settings.Locale), "Crear", a.t("cancel"), sideSel, func(ok bool) {
			if !ok {
				return
			}
			color := "white"
			if sideSel.Selected == sideOpts[1] {
				color = "black"
			}
			pgn := fmt.Sprintf("[Event \"%s\"]\n[ECO \"%s\"]\n\n%s *\n", selectedVar.Name(a.Settings.Locale), selectedVar.Code, selectedVar.PGN)
			st, err := a.Store.CreateStudy(selectedVar.Code+" "+selectedVar.Name(a.Settings.Locale), "Creado desde Explorador ECO offline", color, 0, selectedVar.Code, "", false, []byte(pgn))
			if err != nil {
				dialog.ShowError(err, a.Win)
				return
			}
			a.OpenStudy(st)
		}, a.Win)
	})
	createBtn.Importance = widget.HighImportance
	createBtn.Disable()

	search := widget.NewEntry()
	search.SetPlaceHolder("Buscar por código ECO (B90, C65) o nombre (Siciliana, Ruy Lopez)...")
	volSel := widget.NewSelect([]string{"Todos", "A", "B", "C", "D", "E"}, nil)
	volSel.SetSelected("Todos")

	listBox := container.NewVBox()
	renderList := func() {
		q := strings.ToLower(strings.TrimSpace(search.Text))
		vol := volSel.Selected
		objs := []fyne.CanvasObject{}
		shown := 0
		for i := range data.AllECOVariations {
			v := &data.AllECOVariations[i]
			if vol != "Todos" && !strings.HasPrefix(v.Code, vol) {
				continue
			}
			label := v.Code + " — " + v.Name(a.Settings.Locale)
			if q != "" && !strings.Contains(strings.ToLower(label), q) && !strings.Contains(strings.ToLower(v.NameEN), q) && !strings.Contains(strings.ToLower(v.PGN), q) {
				continue
			}
			ev := *v
			btn := widget.NewButton(label, func() {
				selectedVar = &ev
				titleLbl.SetText(ev.Code + " — " + ev.Name(a.Settings.Locale))
				movesLbl.SetText(ev.PGN)
				createBtn.Enable()
				pos := chess.NewPosition()
				var last *chess.Move
				for _, san := range ev.Moves {
					if mv, _, ok := pos.ParseSANSloppy(san); ok {
						pos.ApplyMove(mv)
						mc := mv
						last = &mc
					}
				}
				previewBoard.SetPosition(pos, last)
			})
			btn.Alignment = widget.ButtonAlignLeading
			objs = append(objs, btn)
			shown++
			if shown >= 120 {
				break
			}
		}
		if shown == 0 {
			objs = append(objs, widget.NewLabel("Sin coincidencias."))
		}
		listBox.Objects = objs
		listBox.Refresh()
	}
	search.OnChanged = func(_ string) { renderList() }
	volSel.OnChanged = func(_ string) { renderList() }
	renderList()

	left := container.NewBorder(container.NewBorder(nil, nil, nil, volSel, search), nil, nil, nil, container.NewVScroll(listBox))
	right := container.NewBorder(
		container.NewVBox(titleLbl, movesLbl, createBtn, widget.NewSeparator()),
		nil, nil, nil,
		previewBoard,
	)
	split := container.NewHSplit(left, right)
	split.Offset = 0.45
	return split
}

// ============================================================================
// 2. STOCKFISH & ENDGAMES
// ============================================================================

func (a *DesktopApp) buildStockfishView() fyne.CanvasObject {
	if a.SFPos == nil {
		a.SFPos = chess.NewPosition()
	}
	a.SFBoard = NewBoardWidget(a.Win)
	a.applyBoardPrefs(a.SFBoard)
	a.SFBoard.Flipped = a.SFUserColor == chess.Black
	a.SFBoard.SetPosition(a.SFPos, a.SFLastMove)

	a.SFStatusLbl = widget.NewLabelWithStyle("Juega contra Stockfish nativo offline", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	a.SFEvalLbl = widget.NewLabel("")
	a.SFMovesLbl = widget.NewLabel(strings.Join(a.SFHistorySAN, " "))
	a.SFMovesLbl.Wrapping = fyne.TextWrapWord

	a.SFBoard.OnMove = func(mv chess.Move) {
		if a.SFThinking || a.SFPos.IsGameOver() {
			return
		}
		san := a.SFPos.FormatSAN(mv)
		a.SFPos.ApplyMove(mv)
		mc := mv
		a.SFLastMove = &mc
		a.SFHistorySAN = append(a.SFHistorySAN, san)
		if mv.IsCapture {
			a.Audio.Play(audio.EventCapture)
		} else {
			a.Audio.Play(audio.EventMove)
		}
		a.SFBoard.SetPosition(a.SFPos, a.SFLastMove)
		a.SFMovesLbl.SetText(strings.Join(a.SFHistorySAN, " "))
		if a.SFPos.IsCheckmate() {
			a.Audio.Play(audio.EventSuccess)
			a.SFStatusLbl.SetText("🏁 ¡Jaque mate!")
			return
		}
		if a.SFPos.IsGameOver() {
			a.SFStatusLbl.SetText("🏁 Tablas / Fin de partida.")
			return
		}
		a.runStockfishReply()
	}

	eloOpts := []string{"1200", "1400", "1600", "1800", "2000", "2200", "2500", "2850 (Máx.)"}
	eloSel := widget.NewSelect(eloOpts, func(val string) {
		elo := 1800
		if strings.HasPrefix(val, "2850") {
			elo = 2850
		} else {
			elo, _ = strconv.Atoi(val)
		}
		a.Settings.StockfishElo = elo
		_ = a.Settings.Save()
		a.sfMu.Lock()
		cli := a.sfClient
		a.sfMu.Unlock()
		if cli != nil {
			go cli.SetStrength(elo)
		}
	})
	eloSel.SetSelected(strconv.Itoa(a.Settings.StockfishElo))

	fenEntry := widget.NewEntry()
	fenEntry.SetPlaceHolder("FEN personalizado...")
	loadFENBtn := widget.NewButton(a.t("load_fen"), func() {
		pos, err := chess.NewPositionFromFEN(fenEntry.Text)
		if err != nil {
			dialog.ShowError(err, a.Win)
			return
		}
		a.SFPos = pos
		a.SFUserColor = pos.Turn()
		a.SFLastMove = nil
		a.SFHistorySAN = nil
		a.SFEndgameGoal = ""
		a.SFBoard.Flipped = a.SFUserColor == chess.Black
		a.SFBoard.SetPosition(a.SFPos, nil)
		a.SFMovesLbl.SetText("")
		a.SFStatusLbl.SetText("Posición cargada. Turno de " + a.SFUserColor.String())
	})

	newWhiteBtn := widget.NewButton("♔ "+a.t("new_game")+" (Blancas)", func() {
		a.startSFGame(chess.StartFEN, chess.White, "")
	})
	newBlackBtn := widget.NewButton("♚ "+a.t("new_game")+" (Negras)", func() {
		a.startSFGame(chess.StartFEN, chess.Black, "")
		a.runStockfishReply()
	})
	undoBtn := widget.NewButton("↩ Deshacer", func() {
		if a.SFThinking {
			return
		}
		a.SFPos.UndoMove()
		a.SFPos.UndoMove()
		if len(a.SFHistorySAN) >= 2 {
			a.SFHistorySAN = a.SFHistorySAN[:len(a.SFHistorySAN)-2]
		}
		a.SFLastMove = nil
		a.SFBoard.SetPosition(a.SFPos, nil)
		a.SFMovesLbl.SetText(strings.Join(a.SFHistorySAN, " "))
	})

	// Endgames accordion
	endgameBox := container.NewVBox()
	for _, ch := range data.AllEndgameChapters {
		items := container.NewVBox()
		for _, sub := range ch.Subchapters {
			sc := sub
			btn := widget.NewButton(fmt.Sprintf("%s (%d pos.)", sc.Name(a.Settings.Locale), len(sc.Games)), func() {
				if len(sc.Games) == 0 {
					return
				}
				g := sc.Games[0]
				goal := "Ganar"
				if g.Result == "d" {
					goal = "Hacer tablas"
				} else if g.Result == "p" {
					goal = "Coronar"
				}
				pos, err := chess.NewPositionFromFEN(g.FEN)
				if err != nil {
					return
				}
				a.startSFGame(g.FEN, pos.Turn(), sc.Name(a.Settings.Locale)+" — Objetivo: "+goal)
			})
			btn.Alignment = widget.ButtonAlignLeading
			items.Add(btn)
		}
		acc := widget.NewAccordion(widget.NewAccordionItem(ch.Name(a.Settings.Locale), items))
		endgameBox.Add(acc)
	}

	right := container.NewVScroll(container.NewVBox(
		a.SFStatusLbl,
		a.SFEvalLbl,
		container.NewHBox(widget.NewLabel("Elo Stockfish:"), eloSel),
		container.NewHBox(newWhiteBtn, newBlackBtn),
		container.NewHBox(undoBtn, widget.NewButton("🔄 Girar", func() {
			a.SFBoard.Flipped = !a.SFBoard.Flipped
			a.SFBoard.Refresh()
		})),
		container.NewBorder(nil, nil, nil, loadFENBtn, fenEntry),
		widget.NewSeparator(),
		widget.NewLabelWithStyle("Jugadas:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		a.SFMovesLbl,
		widget.NewSeparator(),
		widget.NewLabelWithStyle("Finales clásicos vs Stockfish", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		endgameBox,
	))

	split := container.NewHSplit(a.SFBoard, right)
	split.Offset = 0.56
	return split
}

func (a *DesktopApp) startSFGame(fen string, userColor chess.Color, goal string) {
	pos, err := chess.NewPositionFromFEN(fen)
	if err != nil {
		return
	}
	a.SFPos = pos
	a.SFUserColor = userColor
	a.SFLastMove = nil
	a.SFHistorySAN = nil
	a.SFEndgameGoal = goal
	a.SFBoard.Flipped = userColor == chess.Black
	a.SFBoard.SetPosition(pos, nil)
	if a.SFMovesLbl != nil {
		a.SFMovesLbl.SetText("")
	}
	if goal != "" {
		a.SFStatusLbl.SetText("🏁 " + goal)
	} else {
		a.SFStatusLbl.SetText("Nueva partida vs Stockfish")
	}
}

func (a *DesktopApp) runStockfishReply() {
	a.SFThinking = true
	fen := a.SFPos.FEN()
	blackToMove := a.SFPos.Turn() == chess.Black
	a.SFStatusLbl.SetText("⏳ Stockfish pensando...")
	go func() {
		cli, err := a.ensureStockfish()
		if err != nil {
			a.uiRefreshAsync(func() {
				a.SFThinking = false
				a.SFStatusLbl.SetText("Stockfish no disponible: " + err.Error())
			})
			return
		}
		res, err := cli.Evaluate(fen, a.Settings.StockfishDepth, 650, nil)
		a.uiRefreshAsync(func() {
			a.SFThinking = false
			if err != nil || res.BestMove == "" {
				a.SFStatusLbl.SetText("Error del motor UCI.")
				return
			}
			mv, ok := a.SFPos.ParseUCI(res.BestMove)
			if !ok {
				return
			}
			san := a.SFPos.FormatSAN(mv)
			a.SFPos.ApplyMove(mv)
			mc := mv
			a.SFLastMove = &mc
			a.SFHistorySAN = append(a.SFHistorySAN, san)
			if mv.IsCapture {
				a.Audio.Play(audio.EventCapture)
			} else {
				a.Audio.Play(audio.EventMove)
			}
			a.SFBoard.SetPosition(a.SFPos, a.SFLastMove)
			a.SFMovesLbl.SetText(strings.Join(a.SFHistorySAN, " "))
			a.SFEvalLbl.SetText(fmt.Sprintf("Eval d%d: %s", res.Depth, res.ScoreLabel(blackToMove)))
			if a.SFPos.IsCheckmate() {
				a.Audio.Play(audio.EventError)
				a.SFStatusLbl.SetText("🏁 Jaque mate.")
			} else if a.SFPos.IsGameOver() {
				a.SFStatusLbl.SetText("🏁 Fin de partida (tablas).")
			} else {
				a.SFStatusLbl.SetText("Tu turno" + func() string {
					if a.SFEndgameGoal != "" {
						return " • " + a.SFEndgameGoal
					}
					return ""
				}())
			}
		})
	}()
}

// ============================================================================
// 3. REPERTOIRE AUDITOR + LOCAL STOCKFISH VERDICT
// ============================================================================

func (a *DesktopApp) buildAuditView() fyne.CanvasObject {
	studies := a.Store.ListAll()
	sideSel := widget.NewSelect([]string{a.t("white"), a.t("black")}, nil)
	sideSel.SetSelected(a.t("white"))

	selectedStudies := map[string]bool{}
	studyChecks := container.NewVBox()
	for _, st := range studies {
		s := st
		chk := widget.NewCheck(s.Title, func(v bool) { selectedStudies[s.ID] = v })
		selectedStudies[s.ID] = true
		chk.SetChecked(true)
		studyChecks.Add(chk)
	}

	pgnEntry := widget.NewMultiLineEntry()
	pgnEntry.SetMinRowsVisible(6)
	pgnEntry.SetPlaceHolder("Pega aquí tus partidas jugadas en formato PGN o carga un archivo .pgn...")

	loadBtn := widget.NewButton("📂 Cargar PGN", func() {
		fd := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
			if err != nil || rc == nil {
				return
			}
			defer rc.Close()
			if raw, rErr := io.ReadAll(rc); rErr == nil {
				pgnEntry.SetText(string(data.NormalizePGNBytes(raw)))
			}
		}, a.Win)
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".pgn", ".txt"}))
		fd.Show()
	})

	previewBoard := NewBoardWidget(a.Win)
	a.applyBoardPrefs(previewBoard)
	previewBoard.Interactive = false

	statusLbl := widget.NewLabel("Pulsa «Auditar repertorio» para detectar desviaciones.")
	var findings []trainer.AuditFinding
	resultsBox := container.NewVBox()

	renderFindings := func() {
		objs := []fyne.CanvasObject{}
		if len(findings) == 0 {
			objs = append(objs, widget.NewLabel("Sin desviaciones detectadas."))
		}
		for i := range findings {
			f := findings[i]
			line := fmt.Sprintf("%s  •  Jug. %d: jugaste %s  (repertorio: %s)  %s",
				f.GameTitle, f.MoveNum, f.PlayedSAN, f.ExpectedLabel(), f.VerdictLabel)
			btn := widget.NewButton(line, func() {
				if pos, err := chess.NewPositionFromFEN(f.FENBefore); err == nil {
					previewBoard.SetPosition(pos, nil)
				}
			})
			btn.Alignment = widget.ButtonAlignLeading
			objs = append(objs, btn)
		}
		resultsBox.Objects = objs
		resultsBox.Refresh()
	}

	evalSFBtn := widget.NewButton("🧠 "+a.t("audit_eval_sf"), func() {
		if len(findings) == 0 {
			return
		}
		statusLbl.SetText("Evaluando desviaciones con Stockfish...")
		go func() {
			cli, err := a.ensureStockfish()
			if err != nil {
				a.uiRefreshAsync(func() {
					statusLbl.SetText("Stockfish no disponible: " + err.Error())
				})
				return
			}
			evaluated := trainer.EvaluateAuditFindingsWithStockfish(cli, findings, 10, func(cur, tot int) {
				a.uiRefreshAsync(func() {
					statusLbl.SetText(fmt.Sprintf("Evaluando %d / %d con Stockfish...", cur, tot))
				})
			})
			a.uiRefreshAsync(func() {
				findings = evaluated
				statusLbl.SetText("Evaluación Stockfish completada.")
				renderFindings()
			})
		}()
	})

	runBtn := widget.NewButton("🔍 "+a.t("audit_run"), func() {
		var chosen []data.Study
		for _, st := range studies {
			if selectedStudies[st.ID] {
				chosen = append(chosen, st)
			}
		}
		side := "white"
		if sideSel.Selected == a.t("black") {
			side = "black"
		}
		findings = trainer.RunRepertoireAudit(a.Store, chosen, side, pgnEntry.Text)
		statusLbl.SetText(fmt.Sprintf("Encontradas %d desviaciones.", len(findings)))
		renderFindings()
	})
	runBtn.Importance = widget.HighImportance

	left := container.NewVScroll(container.NewVBox(
		widget.NewLabelWithStyle("Auditor de Repertorio", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewHBox(widget.NewLabel("Color:"), sideSel, loadBtn),
		widget.NewLabel("Estudios a comparar:"),
		studyChecks,
		pgnEntry,
		container.NewHBox(runBtn, evalSFBtn),
		statusLbl,
		widget.NewSeparator(),
		resultsBox,
	))
	split := container.NewHSplit(left, previewBoard)
	split.Offset = 0.60
	return split
}

// ============================================================================
// 4. STATISTICS, TOP 10 FAILED & ACHIEVEMENTS
// ============================================================================

func (a *DesktopApp) buildStatsView() fyne.CanvasObject {
	all := a.Store.ListAll()
	mastered := 0
	for _, s := range all {
		if s.MasteryPct >= 100 {
			mastered++
		}
	}
	sum := a.Stats.BuildSummary(len(all), mastered)

	cards := container.NewGridWithColumns(4,
		widget.NewCard("Hoy", fmt.Sprintf("+%d / -%d", sum.TodayRight, sum.TodayWrong), nil),
		widget.NewCard(a.t("stats_streak"), fmt.Sprintf("🔥 %d días", sum.StreakDays), nil),
		widget.NewCard(a.t("stats_accuracy"), fmt.Sprintf("🎯 %d%%", sum.AccuracyPct), nil),
		widget.NewCard("Total", fmt.Sprintf("%d jugadas", sum.TotalRight+sum.TotalWrong), nil),
	)

	// Top 10 Failed positions
	failedBox := container.NewVBox()
	if len(sum.TopFailed) == 0 {
		failedBox.Add(widget.NewLabel("Aún no tienes posiciones falladas registradas."))
	}
	for _, fp := range sum.TopFailed {
		entry := fp
		row := container.NewBorder(
			nil, nil, nil,
			widget.NewButton("▶ Entrenar", func() {
				a.OpenStudyAtPosition(entry.StudyID, entry.ChapterIdx, entry.AccessPathStr)
			}),
			widget.NewLabel(fmt.Sprintf("%s • %s • Jug. %d (%s) — %d errores / %d intentos",
				entry.StudyTitle, entry.ChapterName, entry.MoveNum, entry.ExpectedSAN, entry.Errors, entry.Attempts)),
		)
		failedBox.Add(row)
	}

	// ECO breakdown
	ecoBox := container.NewVBox()
	for _, e := range sum.ByECOList {
		tot := e.Right + e.Wrong
		pct := 0
		if tot > 0 {
			pct = e.Right * 100 / tot
		}
		pb := widget.NewProgressBar()
		pb.SetValue(float64(pct) / 100.0)
		ecoBox.Add(container.NewBorder(nil, nil, widget.NewLabel(fmt.Sprintf("%-4s (%d%%)", e.Code, pct)), widget.NewLabel(fmt.Sprintf("%d/%d", e.Right, tot)), pb))
	}

	// Achievements grid
	achItems := make([]fyne.CanvasObject, 0, len(sum.Achievements))
	for _, ac := range sum.Achievements {
		status := "🔒"
		if ac.Unlocked {
			status = "✅"
		}
		title := ac.TitleES
		desc := ac.DescES
		if a.Settings.Locale == "en" {
			title = ac.TitleEN
			desc = ac.DescEN
		}
		achItems = append(achItems, widget.NewCard(fmt.Sprintf("%s %s %s", status, ac.Icon, title), desc, nil))
	}

	return container.NewVScroll(container.NewVBox(
		widget.NewLabelWithStyle(a.t("nav_stats"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		cards,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(a.t("stats_top_failed"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		failedBox,
		widget.NewSeparator(),
		widget.NewLabelWithStyle("Rendimiento por código ECO", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		ecoBox,
		widget.NewSeparator(),
		widget.NewLabelWithStyle(a.t("stats_achievements"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewGridWithColumns(2, achItems...),
	))
}

// ============================================================================
// 5. SETTINGS, AUDIO MIXER, STOCKFISH PATH & BACKUP (.ZIP)
// ============================================================================

func (a *DesktopApp) buildSettingsView() fyne.CanvasObject {
	preview := NewBoardWidget(a.Win)
	a.applyBoardPrefs(preview)
	preview.Interactive = false

	boardOpts := append([]string{}, assets.BoardStyles...)
	boardOpts = append(boardOpts, "custom")
	boardSel := widget.NewSelect(boardOpts, func(val string) {
		a.Settings.BoardStyle = val
		_ = a.Settings.Save()
		a.applyBoardPrefs(preview)
		preview.Refresh()
	})
	boardSel.SetSelected(a.Settings.BoardStyle)

	pieceSel := widget.NewSelect(assets.PieceSets, func(val string) {
		a.Settings.PieceSet = val
		_ = a.Settings.Save()
		a.applyBoardPrefs(preview)
		preview.Refresh()
	})
	pieceSel.SetSelected(a.Settings.PieceSet)

	themeSel := widget.NewSelect([]string{a.t("theme_dark"), a.t("theme_light")}, func(val string) {
		if val == a.t("theme_light") {
			a.Settings.Theme = "light"
		} else {
			a.Settings.Theme = "dark"
		}
		_ = a.Settings.Save()
		a.FyneApp.Settings().SetTheme(MistudyTheme{Dark: a.Settings.Theme != "light"})
	})
	if a.Settings.Theme == "light" {
		themeSel.SetSelected(a.t("theme_light"))
	} else {
		themeSel.SetSelected(a.t("theme_dark"))
	}

	langSel := widget.NewSelect([]string{"Español (ES)", "English (EN)"}, func(val string) {
		newLoc := "es"
		if strings.Contains(val, "EN") {
			newLoc = "en"
		}
		if newLoc != a.Settings.Locale {
			a.Settings.Locale = newLoc
			_ = a.Settings.Save()
			a.Win.SetTitle(a.t("app_title"))
			a.ShowView(ViewSettings)
		}
	})
	if a.Settings.Locale == "en" {
		langSel.SetSelected("English (EN)")
	} else {
		langSel.SetSelected("Español (ES)")
	}

	paceSel := widget.NewSelect([]string{"Relajado (×1.5)", "Normal (×1.0)", "Torneo (×0.5)"}, func(val string) {
		switch {
		case strings.Contains(val, "1.5"):
			a.Settings.SRSPace = 1.5
		case strings.Contains(val, "0.5"):
			a.Settings.SRSPace = 0.5
		default:
			a.Settings.SRSPace = 1.0
		}
		_ = a.Settings.Save()
	})
	switch a.Settings.SRSPace {
	case 1.5:
		paceSel.SetSelected("Relajado (×1.5)")
	case 0.5:
		paceSel.SetSelected("Torneo (×0.5)")
	default:
		paceSel.SetSelected("Normal (×1.0)")
	}

	goalEntry := widget.NewEntry()
	goalEntry.SetText(strconv.Itoa(a.Settings.DailyGoal))
	saveGoalBtn := widget.NewButton(a.t("save"), func() {
		if v, err := strconv.Atoi(strings.TrimSpace(goalEntry.Text)); err == nil && v > 0 {
			a.Settings.DailyGoal = v
			_ = a.Settings.Save()
			a.rebuildShell()
		}
	})

	altChk := widget.NewCheck("Activar detector Alt Move / Transposiciones", func(v bool) {
		a.Settings.AltMoveEnabled = v
		_ = a.Settings.Save()
	})
	altChk.SetChecked(a.Settings.AltMoveEnabled)

	// Audio mixer rows
	makeSoundRow := func(label string, ch *data.SoundChannel, ev audio.Event) fyne.CanvasObject {
		chk := widget.NewCheck(label, func(v bool) {
			ch.Enabled = v
			_ = a.Settings.Save()
		})
		chk.SetChecked(ch.Enabled)
		sl := widget.NewSlider(0, 1)
		sl.Step = 0.05
		sl.Value = ch.Volume
		sl.OnChanged = func(v float64) {
			ch.Volume = v
			_ = a.Settings.Save()
		}
		testBtn := widget.NewButton("🔊 "+a.t("test_sound"), func() {
			a.Audio.Play(ev)
		})
		return container.NewBorder(nil, nil, chk, testBtn, sl)
	}

	// Custom UCI Stockfish path
	sfPathEntry := widget.NewEntry()
	sfPathEntry.SetPlaceHolder("Automático (Stockfish 11 embebido)")
	sfPathEntry.SetText(a.Settings.StockfishPath)
	saveSFBtn := widget.NewButton("Aplicar motor", func() {
		a.Settings.StockfishPath = strings.TrimSpace(sfPathEntry.Text)
		_ = a.Settings.Save()
		a.resetStockfishClient()
		dialog.ShowInformation("Stockfish", "Configuración de motor actualizada.", a.Win)
	})

	// Backup Export & Restore
	exportBackupBtn := widget.NewButton("💾 "+a.t("export_backup"), func() {
		fd := dialog.NewFileSave(func(wc fyne.URIWriteCloser, err error) {
			if err != nil || wc == nil {
				return
			}
			destPath := wc.URI().Path()
			_ = wc.Close()
			if err := data.ExportBackupZip(a.Store, a.Stats, destPath); err != nil {
				dialog.ShowError(err, a.Win)
				return
			}
			dialog.ShowInformation("Backup", "Backup exportado en:\n"+destPath, a.Win)
		}, a.Win)
		fd.SetFileName(fmt.Sprintf("listudy-backup-%s.zip", time.Now().Format("2006-01-02")))
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".zip"}))
		fd.Show()
	})
	exportBackupBtn.Importance = widget.HighImportance

	restoreWithMode := func(mode string) {
		fd := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
			if err != nil || rc == nil {
				return
			}
			srcPath := rc.URI().Path()
			// If URI path is virtual, copy to temp file
			var tmpFile string
			if _, statErr := os.Stat(srcPath); statErr != nil {
				raw, rErr := io.ReadAll(rc)
				_ = rc.Close()
				if rErr != nil {
					dialog.ShowError(rErr, a.Win)
					return
				}
				tmpFile = filepath.Join(os.TempDir(), "mistudy-restore.zip")
				_ = os.WriteFile(tmpFile, raw, 0o644)
				srcPath = tmpFile
			} else {
				_ = rc.Close()
			}
			if tmpFile != "" {
				defer os.Remove(tmpFile)
			}
			cnt, rErr := data.RestoreBackupZip(a.Store, a.Stats, srcPath, mode)
			if rErr != nil {
				dialog.ShowError(rErr, a.Win)
				return
			}
			dialog.ShowInformation("Backup", fmt.Sprintf("Restauración completa (%s). Estudios totales: %d", mode, cnt), a.Win)
			a.ShowView(ViewStudies)
		}, a.Win)
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".zip"}))
		fd.Show()
	}

	left := container.NewVScroll(container.NewVBox(
		widget.NewLabelWithStyle(a.t("nav_settings"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewForm(
			widget.NewFormItem(a.t("board_style"), boardSel),
			widget.NewFormItem(a.t("piece_set"), pieceSel),
			widget.NewFormItem(a.t("theme"), themeSel),
			widget.NewFormItem(a.t("language"), langSel),
			widget.NewFormItem(a.t("srs_pace"), paceSel),
			widget.NewFormItem(a.t("daily_goal"), container.NewBorder(nil, nil, nil, saveGoalBtn, goalEntry)),
			widget.NewFormItem(a.t("data_folder"), widget.NewLabel(a.Store.BaseDir())),
			widget.NewFormItem("Motor UCI externo", container.NewBorder(nil, nil, nil, saveSFBtn, sfPathEntry)),
		),
		altChk,
		widget.NewSeparator(),
		widget.NewLabelWithStyle("Mezclador de sonidos", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		makeSoundRow(a.t("sound_move"), &a.Settings.SoundMove, audio.EventMove),
		makeSoundRow(a.t("sound_capture"), &a.Settings.SoundCapture, audio.EventCapture),
		makeSoundRow(a.t("sound_success"), &a.Settings.SoundSuccess, audio.EventSuccess),
		makeSoundRow(a.t("sound_error"), &a.Settings.SoundError, audio.EventError),
		widget.NewSeparator(),
		widget.NewLabelWithStyle("Backup y Restauración (.zip compatible v5)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewHBox(
			exportBackupBtn,
			widget.NewButton("📥 "+a.t("restore_merge"), func() { restoreWithMode("merge") }),
			widget.NewButton("⚠ "+a.t("restore_replace"), func() { restoreWithMode("replace") }),
		),
		layout.NewSpacer(),
	))

	split := container.NewHSplit(left, container.NewCenter(preview))
	split.Offset = 0.62
	return split
}
