package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func init() {
	_ = mime.AddExtensionType(".wasm", "application/wasm")
	_ = mime.AddExtensionType(".woff2", "font/woff2")
	_ = mime.AddExtensionType(".svg", "image/svg+xml")
	_ = mime.AddExtensionType(".webp", "image/webp")
	_ = mime.AddExtensionType(".mp3", "audio/mpeg")
	_ = mime.AddExtensionType(".pgn", "application/x-chess-pgn")
}

type App struct {
	store      *Store
	stats      *StatsStore
	staticRoot fs.FS
}

func main() {
	portFlag := flag.Int("port", 4000, "Puerto local HTTP (ej. 4000)")
	noBrowser := flag.Bool("no-browser", false, "No abrir el navegador automáticamente al iniciar")
	dataDirFlag := flag.String("data-dir", "", "Carpeta donde guardar estudios y progreso (por defecto: ./listudy_data junto al ejecutable)")
	staticZipFlag := flag.String("static-zip", "", "Ruta a APK/ZIP que contenga assets/static/ (modo external_static)")
	staticDirFlag := flag.String("static-dir", "", "Ruta a carpeta static/ externa")
	flag.Parse()

	dataDir := *dataDirFlag
	if dataDir == "" {
		exePath, err := os.Executable()
		if err == nil {
			dataDir = filepath.Join(filepath.Dir(exePath), "listudy_data")
		} else {
			dataDir = "listudy_data"
		}
	}
	absDataDir, err := filepath.Abs(dataDir)
	if err == nil {
		dataDir = absDataDir
	}

	store, err := NewStore(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error inicializando carpeta de datos (%s): %v\n", dataDir, err)
		os.Exit(1)
	}
	statsStore := NewStatsStore(dataDir)

	var subStatic fs.FS
	switch {
	case *staticDirFlag != "":
		subStatic = os.DirFS(*staticDirFlag)
	case *staticZipFlag != "":
		zr, err := zip.OpenReader(*staticZipFlag)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error abriendo static-zip (%s): %v\n", *staticZipFlag, err)
			os.Exit(1)
		}
		defer zr.Close()
		subStatic, err = fs.Sub(&zr.Reader, "assets/static")
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error leyendo assets/static en static-zip (%s): %v\n", *staticZipFlag, err)
			os.Exit(1)
		}
	default:
		subStatic, err = getEmbeddedStatic()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error cargando recursos estáticos embebidos: %v\n", err)
			os.Exit(1)
		}
	}

	if err := LoadECO(subStatic); err != nil {
		fmt.Fprintf(os.Stderr, "Aviso cargando base ECO: %v\n", err)
	} else {
		store.BackfillECO()
	}

	app := &App{
		store:      store,
		stats:      statsStore,
		staticRoot: subStatic,
	}

	mux := app.routes()

	ln, actualPort, err := listenAvailablePort(*portFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "No se pudo abrir un puerto local: %v\n", err)
		os.Exit(1)
	}

	appURL := fmt.Sprintf("http://127.0.0.1:%d/es", actualPort)
	fmt.Println("================================================================")
	fmt.Println("  LISTUDY / MISTUDY PORTABLE v5.5 — EDICION SIN LIMITE (OFFLINE)")
	fmt.Println("================================================================")
	fmt.Printf("  URL Local       : %s\n", appURL)
	fmt.Printf("  Carpeta de Datos: %s\n", dataDir)
	fmt.Println("  Funciones v5.5  : 29 Tableros + 40 Sets de Piezas (Assets.rar)")
	fmt.Println("                    Profundidad + Clave + AltMove + Learn + SRS")
	fmt.Println("                    Zen + Blitz + Stockfish + Auditor + Backup")
	fmt.Println("----------------------------------------------------------------")
	fmt.Println("  Mantén esta ventana abierta mientras entrenas en Listudy.")
	fmt.Println("  Presiona Ctrl+C o cierra esta ventana para detener el servidor.")
	fmt.Println("================================================================")

	if !*noBrowser {
		go func() {
			time.Sleep(350 * time.Millisecond)
			openBrowser(appURL)
		}()
	}

	srv := &http.Server{
		Handler:           recoverHandler(mux),
		ReadHeaderTimeout: 30 * time.Second,
	}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "Error del servidor: %v\n", err)
		os.Exit(1)
	}
}

func recoverHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				fmt.Fprintf(os.Stderr, "HTTP panic recovered (%s %s): %v\n", r.Method, r.URL.Path, rec)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func listenAvailablePort(preferred int) (net.Listener, int, error) {
	for p := preferred; p <= preferred+25; p++ {
		addr := fmt.Sprintf("127.0.0.1:%d", p)
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, p, nil
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, 0, err
	}
	return ln, ln.Addr().(*net.TCPAddr).Port, nil
}

func openBrowser(targetURL string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL)
	case "darwin":
		cmd = exec.Command("open", targetURL)
	default:
		cmd = exec.Command("xdg-open", targetURL)
	}
	_ = cmd.Start()
}

func localeFromReq(r *http.Request) string {
	if r.URL.Path == "/en" || strings.HasPrefix(r.URL.Path, "/en/") {
		return "en"
	}
	return "es"
}

func (app *App) routes() http.Handler {
	mux := http.NewServeMux()

	// Progress disk persistence API (eliminates browser 5MB localStorage limit)
	mux.HandleFunc("GET /api/progress/{id}", app.handleGetProgress)
	mux.HandleFunc("POST /api/progress/{id}", app.handleSaveProgress)

	// Catalog, Stats & Backup v4/v5 APIs
	mux.HandleFunc("GET /api/studies/catalog", app.handleStudiesCatalog)
	mux.HandleFunc("POST /api/stats/record", app.handleRecordStatsEvent)
	mux.HandleFunc("GET /api/stats/dashboard", app.handleStatsDashboardAPI)
	mux.HandleFunc("GET /api/backup/export", app.handleBackupExport)
	mux.HandleFunc("POST /api/backup/restore", app.handleBackupRestore)

	// Variant PGN direct update & Split Study APIs
	mux.HandleFunc("POST /api/study/{id}/pgn", app.handleSaveStudyPGN)
	mux.HandleFunc("POST /api/study/{id}/split", app.handleSplitStudy)

	// Raw PGN download / streaming endpoint
	mux.HandleFunc("GET /study_pgn/{file}", app.handleServePGN)

	// Favorite / Unfavorite endpoints
	mux.HandleFunc("POST /study_favorite/{slug}", app.handleFavorite(true))
	mux.HandleFunc("POST /study_unfavorite/{slug}", app.handleFavorite(false))

	// Localized application routes (/es and /en)
	for _, loc := range []string{"es", "en"} {
		prefix := "/" + loc
		mux.HandleFunc("GET "+prefix, app.handleHome)
		mux.HandleFunc("GET "+prefix+"/{$}", app.handleHome)
		mux.HandleFunc("GET "+prefix+"/openings", app.handleECOTree)
		mux.HandleFunc("GET "+prefix+"/review", app.handleMixedReview)
		mux.HandleFunc("GET "+prefix+"/audit", app.handleRepertoireAudit)
		mux.HandleFunc("GET "+prefix+"/stats", app.handleStatsPage)
		mux.HandleFunc("GET "+prefix+"/studies", app.handleStudiesIndex)
		mux.HandleFunc("GET "+prefix+"/studies/search", app.handleStudiesSearch)
		mux.HandleFunc("GET "+prefix+"/studies/new", app.handleStudyNew)
		mux.HandleFunc("POST "+prefix+"/studies", app.handleStudyCreate)
		mux.HandleFunc("GET "+prefix+"/studies/{slug}", app.handleStudyShow)
		mux.HandleFunc("GET "+prefix+"/studies/{slug}/edit", app.handleStudyEdit)
		mux.HandleFunc("POST "+prefix+"/studies/{slug}", app.handleStudyUpdateOrDelete)
		mux.HandleFunc("DELETE "+prefix+"/studies/{slug}", app.handleStudyDelete)

		// Endgames vs Stockfish
		mux.HandleFunc("GET "+prefix+"/endgames", app.handleEndgameIndex)
		mux.HandleFunc("GET "+prefix+"/endgames/{chapter}", app.handleEndgameChapter)
		mux.HandleFunc("GET "+prefix+"/endgames/{chapter}/{subchapter}/{game}", app.handleEndgameGame)

		// Play vs Stockfish
		mux.HandleFunc("GET "+prefix+"/play-stockfish", app.handlePlayStockfish)

		// Custom Tactics & Achievements
		mux.HandleFunc("GET "+prefix+"/tactics", app.handleCustomTactic)
		mux.HandleFunc("GET "+prefix+"/tactics/custom", app.handleCustomTactic)
		mux.HandleFunc("GET "+prefix+"/achievements", app.handleAchievements)
	}

	// Static files & root redirect
	staticServer := http.FileServer(http.FS(app.staticRoot))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/es", http.StatusFound)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/stockfish/") {
			w.Header().Set("Cross-Origin-Embedder-Policy", "require-corp")
			if strings.HasSuffix(r.URL.Path, ".wasm") {
				w.Header().Set("Content-Type", "application/wasm")
			}
		}
		staticServer.ServeHTTP(w, r)
	})

	return mux
}

func (app *App) handleSaveStudyPGN(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "missing study id", http.StatusBadRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 500<<20)
	var payload struct {
		PGN string `json:"pgn"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(payload.PGN) == "" {
		http.Error(w, "empty PGN", http.StatusBadRequest)
		return
	}
	updated, err := app.store.SaveFullPGN(id, []byte(payload.PGN))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":         true,
		"game_count": updated.GameCount,
		"human_size": updated.HumanSize(),
	})
}

func (app *App) handleSplitStudy(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	srcStudy, ok := app.store.GetBySlugOrID(id)
	if !ok {
		http.Error(w, "study not found", http.StatusNotFound)
		return
	}
	loc := "es"
	if strings.Contains(r.Header.Get("Referer"), "/en/") {
		loc = "en"
	}
	d := getDict(loc)

	r.Body = http.MaxBytesReader(w, r.Body, 500<<20)
	var payload struct {
		Action       string `json:"action"`
		Title        string `json:"title"`
		PGN          string `json:"pgn"`
		RemainingPGN string `json:"remaining_pgn"`
		Parts        []struct {
			Title string `json:"title"`
			PGN   string `json:"pgn"`
		} `json:"parts"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}

	splitColor := srcStudy.Color
	if srcStudy.IsTactics {
		splitColor = "tactics"
	}

	switch payload.Action {
	case "create_single":
		if strings.TrimSpace(payload.PGN) == "" {
			http.Error(w, "empty PGN", http.StatusBadRequest)
			return
		}
		created, err := app.store.CreateStudy(
			payload.Title,
			srcStudy.Description,
			splitColor,
			srcStudy.OpeningIndex,
			"AUTO",
			"",
			false,
			[]byte(payload.PGN),
		)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if strings.TrimSpace(payload.RemainingPGN) != "" {
			_, _ = app.store.SaveFullPGN(srcStudy.ID, []byte(payload.RemainingPGN))
		}
		setFlashInfo(w, d["split_created_msg"])
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":           true,
			"created_id":   created.ID,
			"slug":         created.Slug,
			"redirect_url": fmt.Sprintf("/%s/studies/%s", loc, created.Slug),
		})
	case "create_batch":
		if len(payload.Parts) == 0 {
			http.Error(w, "no parts provided", http.StatusBadRequest)
			return
		}
		createdCount := 0
		for _, part := range payload.Parts {
			if strings.TrimSpace(part.PGN) == "" {
				continue
			}
			_, err := app.store.CreateStudy(
				part.Title,
				srcStudy.Description,
				splitColor,
				srcStudy.OpeningIndex,
				"AUTO",
				"",
				false,
				[]byte(part.PGN),
			)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			createdCount++
		}
		setFlashInfo(w, d["split_created_msg"])
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":            true,
			"created_count": createdCount,
			"redirect_url":  fmt.Sprintf("/%s/studies", loc),
		})
	default:
		http.Error(w, "unsupported split action", http.StatusBadRequest)
	}
}

func (app *App) handleGetProgress(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p := app.store.ProgressPath(id)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	data, err := os.ReadFile(p)
	if err != nil {
		_, _ = w.Write([]byte(`{"empty":true}`))
		return
	}
	_, _ = w.Write(data)
}

func (app *App) handleSaveProgress(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 500<<20) // up to 500 MB JSON
	body, err := io.ReadAll(r.Body)
	if err != nil || len(body) == 0 {
		http.Error(w, "invalid body", http.StatusBadRequest)
		return
	}
	p := app.store.ProgressPath(id)
	app.store.progressMu.Lock()
	writeErr := atomicWriteFile(p, body)
	app.store.progressMu.Unlock()
	if writeErr != nil {
		http.Error(w, writeErr.Error(), http.StatusInternalServerError)
		return
	}

	dueHdr := strings.TrimSpace(r.Header.Get("X-SRS-Due"))
	pctHdr := strings.TrimSpace(r.Header.Get("X-SRS-Pct"))
	if dueHdr != "" || pctHdr != "" {
		dueVal, _ := strconv.Atoi(dueHdr)
		pctVal, _ := strconv.Atoi(pctHdr)
		app.store.UpdateSRSSummary(id, dueVal, pctVal)
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func (app *App) handleServePGN(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("file")
	id := strings.TrimSuffix(filepath.Base(file), ".pgn")
	p := app.store.PGNPath(id)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if dl := strings.TrimSpace(r.URL.Query().Get("download")); dl != "" {
		safeName := slugify(strings.TrimSuffix(dl, ".pgn"))
		if safeName == "" {
			safeName = id
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pgn"`, safeName))
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	http.ServeFile(w, r, p)
}

func (app *App) handleHome(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	var buf bytes.Buffer
	_ = studiesIndexTmpl.Execute(&buf, map[string]any{
		"Locale":    loc,
		"D":         d,
		"Heading":   d["home_welcome"],
		"Subtitle":  d["home_subtitle"],
		"Studies":   app.store.ListAll(),
		"Favorites": app.store.ListFavorites(),
	})
	renderPage(w, r, loc, d["home_welcome"], template.HTML(buf.String()))
}

func (app *App) handleECOTree(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	var buf bytes.Buffer
	_ = ecoTreeTmpl.Execute(&buf, map[string]any{
		"Locale":       loc,
		"D":            d,
		"Volumes":      ecoVolumes,
		"StudyCounts":  app.store.CountByECO(),
		"InitialQuery": strings.TrimSpace(r.URL.Query().Get("q")),
	})
	renderPage(w, r, loc, d["eco_tree_title"], template.HTML(buf.String()))
}

func (app *App) handleStudiesIndex(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	var buf bytes.Buffer
	_ = studiesIndexTmpl.Execute(&buf, map[string]any{
		"Locale":    loc,
		"D":         d,
		"Heading":   d["your_studies"],
		"Subtitle":  "",
		"Studies":   app.store.ListAll(),
		"Favorites": app.store.ListFavorites(),
	})
	renderPage(w, r, loc, d["your_studies"], template.HTML(buf.String()))
}

func (app *App) handleStudiesSearch(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	q := r.URL.Query().Get("q")
	eco := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("eco")))
	var buf bytes.Buffer
	_ = studySearchTmpl.Execute(&buf, map[string]any{
		"Locale":    loc,
		"D":         d,
		"Query":     q,
		"ECOFilter": eco,
		"Studies":   app.store.SearchFiltered(q, eco),
	})
	renderPage(w, r, loc, d["search_for_studies"], template.HTML(buf.String()))
}

func (app *App) handleStudyNew(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	selectedECO := "AUTO"
	if pre := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("eco"))); pre != "" {
		if _, ok := ecoCodeMap[pre]; ok {
			selectedECO = pre
		}
	}
	isTac := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("mode")), "tactics")
	openingIdx := 0
	if isTac {
		selectedECO = "NONE"
		openingIdx = 11 // "Tácticas y Partidas Modelo"
	}
	var buf bytes.Buffer
	_ = studyFormTmpl.Execute(&buf, map[string]any{
		"Locale":      loc,
		"D":           d,
		"FormHeading": d["nav_create_study"],
		"Action":      "/" + loc + "/studies",
		"IsEdit":      false,
		"Openings":    defaultOpenings,
		"ECOVolumes":  ecoVolumes,
		"SelectedECO": selectedECO,
		"Study":       Study{Color: "white", IsTactics: isTac, OpeningIndex: openingIdx},
	})
	renderPage(w, r, loc, d["nav_create_study"], template.HTML(buf.String()))
}

func (app *App) handleStudyCreate(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)

	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			setFlashError(w, err.Error())
			http.Redirect(w, r, "/"+loc+"/studies/new", http.StatusSeeOther)
			return
		}
	} else {
		if err := r.ParseForm(); err != nil {
			setFlashError(w, err.Error())
			http.Redirect(w, r, "/"+loc+"/studies/new", http.StatusSeeOther)
			return
		}
	}

	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" && r.MultipartForm != nil && len(r.MultipartForm.File["pgn"]) > 0 {
		fn := filepath.Base(r.MultipartForm.File["pgn"][0].Filename)
		if ext := filepath.Ext(fn); strings.EqualFold(ext, ".pgn") || strings.EqualFold(ext, ".txt") {
			fn = strings.TrimSuffix(fn, ext)
		}
		fn = strings.TrimSpace(strings.ReplaceAll(fn, "_", " "))
		if fn != "" {
			title = fn
		}
	}
	desc := r.FormValue("description")
	color := r.FormValue("color")
	openingIdx, _ := strconv.Atoi(r.FormValue("opening_index"))
	ecoChoice := strings.TrimSpace(r.FormValue("eco_code"))
	if ecoChoice == "" {
		ecoChoice = "AUTO"
	}
	lichessURL := strings.TrimSpace(r.FormValue("lichess_study"))
	favorite := r.FormValue("favorite") == "true"

	pgnBytes, errMsg := extractSubmittedPGN(r, d, true, "")
	if errMsg != "" {
		setFlashError(w, errMsg)
		var buf bytes.Buffer
		_ = studyFormTmpl.Execute(&buf, map[string]any{
			"Locale":      loc,
			"D":           d,
			"FormHeading": d["nav_create_study"],
			"Action":      "/" + loc + "/studies",
			"IsEdit":      false,
			"Openings":    defaultOpenings,
			"ECOVolumes":  ecoVolumes,
			"SelectedECO": ecoChoice,
			"Study": Study{
				Title:        title,
				Description:  desc,
				Color:        color,
				OpeningIndex: openingIdx,
				LichessStudy: lichessURL,
				Favorite:     favorite,
			},
		})
		renderPage(w, r, loc, d["nav_create_study"], template.HTML(buf.String()))
		return
	}

	study, err := app.store.CreateStudy(title, desc, color, openingIdx, ecoChoice, lichessURL, favorite, pgnBytes)
	if err != nil {
		setFlashError(w, err.Error())
		http.Redirect(w, r, "/"+loc+"/studies/new", http.StatusSeeOther)
		return
	}

	setFlashInfo(w, d["study_created"])
	http.Redirect(w, r, fmt.Sprintf("/%s/studies/%s", loc, study.Slug), http.StatusSeeOther)
}

func (app *App) handleStudyShow(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	slug := r.PathValue("slug")

	study, ok := app.store.GetBySlugOrID(slug)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if study.Slug != slug {
		http.Redirect(w, r, fmt.Sprintf("/%s/studies/%s", loc, study.Slug), http.StatusFound)
		return
	}

	var buf bytes.Buffer
	_ = studyShowTmpl.Execute(&buf, map[string]any{
		"Locale":      loc,
		"D":           d,
		"Study":       study,
		"UpdatedUnix": study.UpdatedAt.UnixNano(),
	})
	renderPage(w, r, loc, study.Title, template.HTML(buf.String()))
}

func (app *App) handleStudyEdit(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	slug := r.PathValue("slug")

	study, ok := app.store.GetBySlugOrID(slug)
	if !ok {
		http.NotFound(w, r)
		return
	}

	selectedECO := study.ECOCode
	if selectedECO == "" {
		selectedECO = "AUTO"
	}

	var buf bytes.Buffer
	_ = studyFormTmpl.Execute(&buf, map[string]any{
		"Locale":      loc,
		"D":           d,
		"FormHeading": d["edit"] + ": " + study.Title,
		"Action":      fmt.Sprintf("/%s/studies/%s", loc, study.Slug),
		"IsEdit":      true,
		"Openings":    defaultOpenings,
		"ECOVolumes":  ecoVolumes,
		"SelectedECO": selectedECO,
		"Study":       study,
	})
	renderPage(w, r, loc, d["edit"]+" "+study.Title, template.HTML(buf.String()))
}

func (app *App) handleStudyUpdateOrDelete(w http.ResponseWriter, r *http.Request) {
	// Check if phoenix_html_shim submitted _method=delete
	contentType := r.Header.Get("Content-Type")
	if strings.HasPrefix(contentType, "multipart/form-data") {
		_ = r.ParseMultipartForm(64 << 20)
	} else {
		_ = r.ParseForm()
	}

	if strings.EqualFold(r.FormValue("_method"), "delete") {
		app.handleStudyDelete(w, r)
		return
	}

	loc := localeFromReq(r)
	d := getDict(loc)
	slug := r.PathValue("slug")

	existing, ok := app.store.GetBySlugOrID(slug)
	if !ok {
		http.NotFound(w, r)
		return
	}

	title := r.FormValue("title")
	desc := r.FormValue("description")
	color := r.FormValue("color")
	openingIdx, _ := strconv.Atoi(r.FormValue("opening_index"))
	ecoChoice := strings.TrimSpace(r.FormValue("eco_code"))
	lichessURL := strings.TrimSpace(r.FormValue("lichess_study"))
	favorite := r.FormValue("favorite") == "true"
	appendMode := r.FormValue("pgn_mode") == "append"

	newPGN, errMsg := extractSubmittedPGN(r, d, false, existing.LichessStudy)
	if errMsg != "" {
		setFlashError(w, errMsg)
		http.Redirect(w, r, fmt.Sprintf("/%s/studies/%s/edit", loc, existing.Slug), http.StatusSeeOther)
		return
	}

	updated, pgnChanged, err := app.store.UpdateStudy(slug, title, desc, color, openingIdx, ecoChoice, lichessURL, favorite, newPGN, appendMode)
	if err != nil {
		setFlashError(w, err.Error())
		http.Redirect(w, r, fmt.Sprintf("/%s/studies/%s/edit", loc, existing.Slug), http.StatusSeeOther)
		return
	}

	if pgnChanged {
		setFlashInfo(w, d["study_updated_pgn"])
	} else {
		setFlashInfo(w, d["study_updated_info"])
	}
	http.Redirect(w, r, fmt.Sprintf("/%s/studies/%s", loc, updated.Slug), http.StatusSeeOther)
}

func (app *App) handleStudyDelete(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	slug := r.PathValue("slug")

	_ = app.store.DeleteStudy(slug)
	setFlashInfo(w, d["study_deleted"])
	http.Redirect(w, r, "/"+loc+"/studies", http.StatusSeeOther)
}

func (app *App) handleFavorite(fav bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		_ = app.store.SetFavorite(slug, fav)
		ref := r.Header.Get("Referer")
		loc := "es"
		if strings.Contains(ref, "/en/") {
			loc = "en"
		}
		d := getDict(loc)
		if fav {
			setFlashInfo(w, d["study_favorited"])
		} else {
			setFlashInfo(w, d["study_unfavorited"])
		}
		if ref != "" {
			http.Redirect(w, r, ref, http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/%s/studies/%s", loc, slug), http.StatusSeeOther)
	}
}

func extractSubmittedPGN(r *http.Request, d Dict, required bool, prevLichessURL string) ([]byte, string) {
	// 1. Uploaded PGN file(s) — unlimited size & multi-file merge supported
	if r.MultipartForm != nil && len(r.MultipartForm.File["pgn"]) > 0 {
		var combined bytes.Buffer
		for _, fh := range r.MultipartForm.File["pgn"] {
			if fh.Size == 0 {
				continue
			}
			f, err := fh.Open()
			if err != nil {
				continue
			}
			data, err := io.ReadAll(f)
			_ = f.Close()
			if err == nil && len(bytes.TrimSpace(data)) > 0 {
				if combined.Len() > 0 {
					combined.WriteString("\n\n")
				}
				combined.Write(data)
			}
		}
		if combined.Len() > 0 {
			return combined.Bytes(), ""
		}
	}

	// 2. Pasted PGN text
	pasted := strings.TrimSpace(r.FormValue("pgn_text"))
	if pasted != "" {
		return []byte(pasted + "\n"), ""
	}

	// 3. Lichess Study URL
	lichess := strings.TrimSpace(r.FormValue("lichess_study"))
	if lichess != "" && (required || lichess != prevLichessURL) {
		if !strings.HasPrefix(lichess, "https://lichess.org/study/") {
			return nil, d["err_not_lichess"]
		}
		cleanURL := strings.TrimSuffix(strings.TrimRight(lichess, "/"), ".pgn")
		// Strip chapter ID if user pasted https://lichess.org/study/STUDYID/CHAPTERID
		parts := strings.Split(strings.TrimPrefix(cleanURL, "https://lichess.org/study/"), "/")
		if len(parts) >= 1 && parts[0] != "" {
			cleanURL = "https://lichess.org/study/" + parts[0]
		}
		pgnURL := cleanURL + ".pgn"

		client := &http.Client{Timeout: 30 * time.Second}
		resp, err := client.Get(pgnURL)
		if err != nil || resp.StatusCode != http.StatusOK {
			if resp != nil {
				_ = resp.Body.Close()
			}
			return nil, d["err_lichess_download"]
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || len(bytes.TrimSpace(body)) == 0 {
			return nil, d["err_lichess_download"]
		}
		return body, ""
	}

	if required {
		return nil, d["err_no_pgn"]
	}
	return nil, ""
}

func (app *App) handleEndgameIndex(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	var buf bytes.Buffer
	_ = endgameIndexTmpl.Execute(&buf, map[string]any{
		"Locale":   loc,
		"D":        d,
		"Chapters": allEndgameChapters,
	})
	renderPage(w, r, loc, d["endgames_title"], template.HTML(buf.String()))
}

func (app *App) handleEndgameChapter(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	chSlug := r.PathValue("chapter")

	ch, ok := findEndgameChapter(chSlug)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var buf bytes.Buffer
	_ = endgameChapterTmpl.Execute(&buf, map[string]any{
		"Locale":  loc,
		"D":       d,
		"Chapter": ch,
	})
	renderPage(w, r, loc, ch.Name(loc), template.HTML(buf.String()))
}

func (app *App) handleEndgameGame(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	chSlug := r.PathValue("chapter")
	subSlug := r.PathValue("subchapter")
	gameNum, err := strconv.Atoi(r.PathValue("game"))
	if err != nil || gameNum < 1 {
		http.NotFound(w, r)
		return
	}

	ch, ok := findEndgameChapter(chSlug)
	if !ok {
		http.NotFound(w, r)
		return
	}
	sub, ok := findEndgameSubchapter(ch, subSlug)
	if !ok || gameNum > len(sub.Games) {
		http.NotFound(w, r)
		return
	}

	nextURL := fmt.Sprintf("/%s/endgames/%s", loc, ch.Slug)
	if gameNum < len(sub.Games) {
		nextURL = fmt.Sprintf("/%s/endgames/%s/%s/%d", loc, ch.Slug, sub.Slug, gameNum+1)
	}

	var buf bytes.Buffer
	_ = endgameGameTmpl.Execute(&buf, map[string]any{
		"Locale":     loc,
		"D":          d,
		"Chapter":    ch,
		"Subchapter": sub,
		"Index":      gameNum,
		"Game":       sub.Games[gameNum-1],
		"NextURL":    nextURL,
	})
	renderPage(w, r, loc, fmt.Sprintf("%s %d", sub.Name(loc), gameNum), template.HTML(buf.String()))
}

func (app *App) handlePlayStockfish(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	var buf bytes.Buffer
	_ = playStockfishTmpl.Execute(&buf, map[string]any{
		"Locale": loc,
		"D":      d,
	})
	renderPage(w, r, loc, d["stockfish_title"], template.HTML(buf.String()))
}

func (app *App) handleCustomTactic(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	var buf bytes.Buffer
	_ = customTacticTmpl.Execute(&buf, map[string]any{
		"Locale": loc,
		"D":      d,
	})
	renderPage(w, r, loc, d["custom_tactic_title"], template.HTML(buf.String()))
}

func (app *App) handleAchievements(w http.ResponseWriter, r *http.Request) {
	loc := localeFromReq(r)
	d := getDict(loc)
	var buf bytes.Buffer
	_ = achievementsTmpl.Execute(&buf, map[string]any{
		"Locale": loc,
		"D":      d,
	})
	renderPage(w, r, loc, d["achievements_title"], template.HTML(buf.String()))
}

func setFlashInfo(w http.ResponseWriter, msg string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "listudy_flash_info",
		Value:    url.QueryEscape(msg),
		Path:     "/",
		MaxAge:   30,
		HttpOnly: true,
	})
}

func setFlashError(w http.ResponseWriter, msg string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "listudy_flash_err",
		Value:    url.QueryEscape(msg),
		Path:     "/",
		MaxAge:   30,
		HttpOnly: true,
	})
}

func popFlash(w http.ResponseWriter, r *http.Request) (string, string) {
	var info, errMsg string
	if c, err := r.Cookie("listudy_flash_info"); err == nil && c.Value != "" {
		info, _ = url.QueryUnescape(c.Value)
		http.SetCookie(w, &http.Cookie{Name: "listudy_flash_info", Value: "", Path: "/", MaxAge: -1})
	}
	if c, err := r.Cookie("listudy_flash_err"); err == nil && c.Value != "" {
		errMsg, _ = url.QueryUnescape(c.Value)
		http.SetCookie(w, &http.Cookie{Name: "listudy_flash_err", Value: "", Path: "/", MaxAge: -1})
	}
	return info, errMsg
}
