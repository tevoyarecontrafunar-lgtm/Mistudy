package assets

import "embed"

//go:embed pieces boards sounds eco.tsv icon.png
var FS embed.FS

//go:embed engine/stockfish_win64.exe.gz
var StockfishWin64GZ []byte

//go:embed icon.png
var IconPNG []byte

//go:embed eco.tsv
var ECOTSV []byte

// PieceSets lists the available embedded piece styles in display order.
var PieceSets = []string{
	"cburnett",
	"merida",
	"neo",
	"alpha",
	"classic_cc",
	"glass",
	"chessnut",
	"pirouetti",
	"pixel",
	"shapes",
	"letter",
}

// BoardStyles lists the available embedded board textures in display order.
var BoardStyles = []string{
	"brown",
	"tournament_green",
	"green",
	"blue",
	"walnut",
	"slate_board",
	"glass_board",
	"ic",
}
