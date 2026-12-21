package ui

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"mistudy-pc/internal/data"
)

func (a *DesktopApp) buildStudiesView() fyne.CanvasObject {
	allStudies := a.Store.ListAll()
	totalDue := 0
	totalGames := 0
	sumPct := 0
	for _, s := range allStudies {
		totalDue += s.DueCount
		totalGames += s.GameCount
		sumPct += s.MasteryPct
	}
	avgPct := 0
	if len(allStudies) > 0 {
		avgPct = sumPct / len(allStudies)
	}

	header := container.NewHBox(
		widget.NewLabelWithStyle(a.t("nav_studies"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		layout.NewSpacer(),
		widget.NewButton("➕ "+a.t("new_study"), func() {
			a.showStudyEditorDialog(nil)
		}),
	)

	statsStrip := container.NewGridWithColumns(3,
		widget.NewCard("", fmt.Sprintf("📚 %d estudios  •  %d capítulos", len(allStudies), totalGames), nil),
		widget.NewCard("", fmt.Sprintf("📅 %d %s", totalDue, a.t("due_today")), nil),
		widget.NewCard("", fmt.Sprintf("✓ Dominio medio: %d%%", avgPct), nil),
	)

	reviewBar := container.NewHBox(
		widget.NewButton("🔥 "+a.t("review_due"), func() {
			a.StartMixedReview(a.Store.ListAll(), "due")
		}),
		widget.NewButton("🎲 "+a.t("review_random"), func() {
			a.StartMixedReview(a.Store.ListAll(), "random")
		}),
		widget.NewButton("🎯 "+a.t("review_selected"), func() {
			var chosen []data.Study
			for _, s := range a.Store.ListAll() {
				if a.SelectedIDs[s.ID] {
					chosen = append(chosen, s)
				}
			}
			if len(chosen) == 0 {
				dialog.ShowInformation("Mistudy", "Marca la casilla en al menos un estudio para repasar la selección.", a.Win)
				return
			}
			a.StartMixedReview(chosen, "selected")
		}),
	)

	searchEntry := widget.NewEntry()
	searchEntry.SetPlaceHolder(a.t("search_placeholder"))
	searchEntry.SetText(a.StudiesQuery)

	ecoOpts := []string{a.t("all_eco"), "A", "B", "C", "D", "E"}
	ecoSel := widget.NewSelect(ecoOpts, nil)
	if a.StudiesECO == "" {
		ecoSel.SetSelected(a.t("all_eco"))
	} else {
		ecoSel.SetSelected(a.StudiesECO)
	}

	favCheck := widget.NewCheck(a.t("favorites_only"), nil)
	favCheck.SetChecked(a.StudiesFavOnly)

	listContainer := container.NewVBox()

	renderList := func() {
		ecoVal := ecoSel.Selected
		if ecoVal == a.t("all_eco") {
			ecoVal = ""
		}
		items := a.Store.SearchFiltered(searchEntry.Text, ecoVal, favCheck.Checked)
		objs := make([]fyne.CanvasObject, 0, len(items))
		if len(items) == 0 {
			objs = append(objs, widget.NewLabel("No hay estudios todavía. Pulsa «➕ Nuevo / Importar PGN» o crea uno desde «🌳 Aperturas ECO»."))
		}
		for _, study := range items {
			st := study
			chk := widget.NewCheck("", func(v bool) {
				a.SelectedIDs[st.ID] = v
			})
			chk.SetChecked(a.SelectedIDs[st.ID])

			sideTag := "♔"
			if st.IsTactics {
				sideTag = "🧩"
			} else if st.Color == "black" {
				sideTag = "♚"
			}
			star := "☆"
			if st.Favorite {
				star = "★"
			}

			title := widget.NewLabelWithStyle(fmt.Sprintf("%s %s", sideTag, st.Title), fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
			metaText := fmt.Sprintf("%s  •  %d cap.  •  %s  •  📅 %d  •  ✓ %d%%",
				st.OpeningDisplay(a.Settings.Locale), st.GameCount, st.HumanSize(), st.DueCount, st.MasteryPct)
			meta := widget.NewLabel(metaText)

			pb := widget.NewProgressBar()
			pb.SetValue(float64(st.MasteryPct) / 100.0)

			trainBtn := widget.NewButton("▶ "+a.t("open_study"), func() {
				a.OpenStudy(st)
			})
			trainBtn.Importance = widget.HighImportance

			favBtn := widget.NewButton(star, func() {
				_ = a.Store.SetFavorite(st.ID, !st.Favorite)
				a.ShowView(ViewStudies)
			})
			editBtn := widget.NewButton("✏️", func() {
				sCopy := st
				a.showStudyEditorDialog(&sCopy)
			})
			delBtn := widget.NewButton("🗑", func() {
				dialog.ShowConfirm(a.t("delete_study_title"),
					fmt.Sprintf("¿Eliminar «%s» y su archivo PGN local?", st.Title),
					func(ok bool) {
						if ok {
							_ = a.Store.DeleteStudy(st.ID)
							a.ShowView(ViewStudies)
						}
					}, a.Win)
			})

			row := container.NewBorder(
				nil, nil,
				chk,
				container.NewHBox(trainBtn, favBtn, editBtn, delBtn),
				container.NewVBox(title, meta, pb),
			)
			objs = append(objs, container.NewVBox(row, widget.NewSeparator()))
		}
		listContainer.Objects = objs
		listContainer.Refresh()
	}

	searchEntry.OnChanged = func(s string) {
		a.StudiesQuery = s
		renderList()
	}
	ecoSel.OnChanged = func(s string) {
		if s == a.t("all_eco") {
			a.StudiesECO = ""
		} else {
			a.StudiesECO = s
		}
		renderList()
	}
	favCheck.OnChanged = func(v bool) {
		a.StudiesFavOnly = v
		renderList()
	}

	renderList()

	filterBar := container.NewBorder(nil, nil, nil, container.NewHBox(ecoSel, favCheck), searchEntry)
	top := container.NewVBox(header, statsStrip, reviewBar, filterBar, widget.NewSeparator())
	return container.NewBorder(top, nil, nil, nil, container.NewVScroll(listContainer))
}

func (a *DesktopApp) showStudyEditorDialog(existing *data.Study) {
	isEdit := existing != nil
	titleEntry := widget.NewEntry()
	titleEntry.SetPlaceHolder("Defensa Siciliana Najdorf / Mi curso")
	descEntry := widget.NewEntry()
	descEntry.SetPlaceHolder("Descripción opcional...")

	sideOpts := []string{a.t("white"), a.t("black"), a.t("tactics")}
	sideSel := widget.NewSelect(sideOpts, nil)
	sideSel.SetSelected(sideOpts[0])

	ecoEntry := widget.NewEntry()
	ecoEntry.SetPlaceHolder("AUTO (detecta solo) o ej. B90")
	ecoEntry.SetText("AUTO")

	favChk := widget.NewCheck(a.t("favorite"), nil)

	pgnEntry := widget.NewMultiLineEntry()
	pgnEntry.SetPlaceHolder("Pega aquí tu PGN (sin límite de tamaño) o selecciona un archivo .pgn...")
	pgnEntry.SetMinRowsVisible(8)

	appendChk := widget.NewCheck("Añadir partidas al final del PGN existente", nil)

	var loadedFileBytes []byte
	fileLbl := widget.NewLabel("Ningún archivo seleccionado")
	pickBtn := widget.NewButton("📂 Seleccionar archivo .pgn", func() {
		fd := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
			if err != nil || rc == nil {
				return
			}
			defer rc.Close()
			raw, rErr := io.ReadAll(rc)
			if rErr != nil {
				dialog.ShowError(rErr, a.Win)
				return
			}
			loadedFileBytes = raw
			fn := rc.URI().Name()
			fileLbl.SetText(fmt.Sprintf("Archivo: %s (%d KB)", fn, len(raw)/1024))
			if strings.TrimSpace(titleEntry.Text) == "" {
				titleEntry.SetText(strings.TrimSuffix(fn, filepath.Ext(fn)))
			}
		}, a.Win)
		fd.SetFilter(storage.NewExtensionFileFilter([]string{".pgn", ".txt"}))
		fd.Show()
	})

	if isEdit {
		titleEntry.SetText(existing.Title)
		descEntry.SetText(existing.Description)
		if existing.IsTactics {
			sideSel.SetSelected(sideOpts[2])
		} else if existing.Color == "black" {
			sideSel.SetSelected(sideOpts[1])
		}
		if existing.ECOCode != "" {
			ecoEntry.SetText(existing.ECOCode)
		}
		favChk.SetChecked(existing.Favorite)
	}

	formItems := []*widget.FormItem{
		widget.NewFormItem("Título", titleEntry),
		widget.NewFormItem("Descripción", descEntry),
		widget.NewFormItem("Modo / Color", sideSel),
		widget.NewFormItem("Código ECO", ecoEntry),
		widget.NewFormItem("Archivo PGN", container.NewHBox(pickBtn, fileLbl)),
		widget.NewFormItem("Texto PGN", pgnEntry),
		widget.NewFormItem("", favChk),
	}
	if isEdit {
		formItems = append(formItems, widget.NewFormItem("", appendChk))
	}

	form := widget.NewForm(formItems...)
	dialogTitle := a.t("new_study")
	if isEdit {
		dialogTitle = a.t("edit_study") + ": " + existing.Title
	}
	d := dialog.NewCustomConfirm(dialogTitle, a.t("save"), a.t("cancel"), container.NewVScroll(form), func(ok bool) {
		if !ok {
			return
		}
		color := "white"
		switch sideSel.Selected {
		case sideOpts[1]:
			color = "black"
		case sideOpts[2]:
			color = "tactics"
		}
		var pgnBytes []byte
		if len(loadedFileBytes) > 0 {
			pgnBytes = loadedFileBytes
		} else if strings.TrimSpace(pgnEntry.Text) != "" {
			pgnBytes = []byte(pgnEntry.Text)
		}
		ecoChoice := strings.TrimSpace(ecoEntry.Text)
		if ecoChoice == "" {
			ecoChoice = "AUTO"
		}

		if isEdit {
			_, err := a.Store.UpdateStudy(existing.ID, titleEntry.Text, descEntry.Text, color, existing.OpeningIndex, ecoChoice, favChk.Checked, pgnBytes, appendChk.Checked)
			if err != nil {
				dialog.ShowError(err, a.Win)
				return
			}
			a.ShowView(ViewStudies)
			return
		}

		if len(pgnBytes) == 0 {
			dialog.ShowInformation("Mistudy", "Sube un archivo .pgn o pega texto PGN para crear el estudio.", a.Win)
			return
		}
		created, err := a.Store.CreateStudy(titleEntry.Text, descEntry.Text, color, 0, ecoChoice, "", favChk.Checked, pgnBytes)
		if err != nil {
			dialog.ShowError(err, a.Win)
			return
		}
		a.OpenStudy(created)
	}, a.Win)
	d.Resize(fyne.NewSize(680, 560))
	d.Show()
}
