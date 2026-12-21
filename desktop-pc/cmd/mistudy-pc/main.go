package main

import (
	"flag"
	"fmt"
	"os"

	"fyne.io/fyne/v2/app"

	"mistudy-pc/internal/data"
	"mistudy-pc/internal/ui"
)

func main() {
	dataDirFlag := flag.String("data-dir", "", "Carpeta de datos listudy_data (por defecto junto al ejecutable)")
	flag.Parse()

	dataDir := *dataDirFlag
	if dataDir == "" {
		dataDir = data.DefaultDataDir()
	}

	fyneApp := app.NewWithID("com.mistudy.desktop.pc")
	win := fyneApp.NewWindow("Mistudy PC")

	desktopApp, err := ui.NewDesktopApp(fyneApp, win, dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error inicializando Mistudy PC (%s): %v\n", dataDir, err)
		os.Exit(1)
	}
	defer desktopApp.Close()

	win.SetCloseIntercept(func() {
		desktopApp.Close()
		win.Close()
	})

	win.ShowAndRun()
}
