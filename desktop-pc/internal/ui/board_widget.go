package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"strconv"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"mistudy-pc/assets"
	"mistudy-pc/internal/chess"
)

var (
	assetCacheMu sync.Mutex
	pieceCache   = map[string]map[string]image.Image{}
	boardCache   = map[string]image.Image{}
)

func loadPieceSet(setName string) map[string]image.Image {
	assetCacheMu.Lock()
	defer assetCacheMu.Unlock()
	if m, ok := pieceCache[setName]; ok {
		return m
	}
	codes := []string{"wP", "wN", "wB", "wR", "wQ", "wK", "bP", "bN", "bB", "bR", "bQ", "bK"}
	m := map[string]image.Image{}
	for _, code := range codes {
		raw, err := assets.FS.ReadFile("pieces/" + setName + "/" + code + ".png")
		if err != nil {
			continue
		}
		if img, err := png.Decode(bytes.NewReader(raw)); err == nil {
			m[code] = img
		}
	}
	if len(m) == 0 && setName != "cburnett" {
		assetCacheMu.Unlock()
		res := loadPieceSet("cburnett")
		assetCacheMu.Lock()
		return res
	}
	pieceCache[setName] = m
	return m
}

func loadBoardTexture(style string) image.Image {
	assetCacheMu.Lock()
	defer assetCacheMu.Unlock()
	if img, ok := boardCache[style]; ok {
		return img
	}
	raw, err := assets.FS.ReadFile("boards/" + style + ".png")
	if err != nil {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	boardCache[style] = img
	return img
}

func parseHexColor(hex string, fallback color.NRGBA) color.NRGBA {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return fallback
	}
	r, err1 := strconv.ParseUint(h[0:2], 16, 8)
	g, err2 := strconv.ParseUint(h[2:4], 16, 8)
	b, err3 := strconv.ParseUint(h[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return fallback
	}
	return color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
}

func annotationColor(prefix byte) color.NRGBA {
	switch prefix {
	case 'R':
		return color.NRGBA{R: 220, G: 50, B: 47, A: 195}
	case 'Y':
		return color.NRGBA{R: 235, G: 185, B: 30, A: 195}
	case 'B':
		return color.NRGBA{R: 42, G: 128, B: 220, A: 195}
	default: // 'G'
		return color.NRGBA{R: 46, G: 168, B: 66, A: 195}
	}
}

// BoardWidget is a high-DPI native Fyne chess board widget with drag-and-drop,
// click-to-move, promotion popup, arrows [%cal], circles [%csl], and blindfold mode.
type BoardWidget struct {
	widget.BaseWidget

	Win         fyne.Window
	Pos         *chess.Position
	Flipped     bool
	Interactive bool
	Blindfold   bool
	Peeking     bool

	BoardStyle     string
	CustomLightHex string
	CustomDarkHex  string
	PieceSet       string

	LastMove    *chess.Move
	HintArrows  []string // e.g. ["Ge2e4"]
	PGNArrows   []string // e.g. ["Re2d3"]
	PGNCircles  []string // e.g. ["Ye4"]
	AnnotColor  byte     // 'G','R','Y','B'

	selected    chess.Square
	legalDests  map[chess.Square]bool
	dragging    bool
	dragFrom    chess.Square
	dragPos     fyne.Position
	rightOrigin chess.Square

	OnMove       func(chess.Move)
	OnAnnotation func(key, val string) // key "cal" or "csl", e.g. "Ge2e4" or "Ye4"

	mu       sync.Mutex
	lastImg  *image.NRGBA
	lastSize int
	imgObj   *canvas.Image
}

func NewBoardWidget(win fyne.Window) *BoardWidget {
	b := &BoardWidget{
		Win:         win,
		Pos:         chess.NewPosition(),
		Interactive: true,
		BoardStyle:  "tournament_green",
		PieceSet:    "cburnett",
		AnnotColor:  'G',
		selected:    chess.NoSquare,
		rightOrigin: chess.NoSquare,
		legalDests:  map[chess.Square]bool{},
		lastSize:    480,
	}
	b.imgObj = canvas.NewImageFromImage(b.renderBuffer(480))
	b.imgObj.FillMode = canvas.ImageFillContain
	b.imgObj.ScaleMode = canvas.ImageScaleSmooth
	b.ExtendBaseWidget(b)
	return b
}

func (b *BoardWidget) SetPosition(pos *chess.Position, lastMove *chess.Move) {
	b.mu.Lock()
	if pos != nil {
		b.Pos = pos.Clone()
	} else {
		b.Pos = chess.NewPosition()
	}
	b.LastMove = lastMove
	b.selected = chess.NoSquare
	b.legalDests = map[chess.Square]bool{}
	b.dragging = false
	b.mu.Unlock()
	b.Refresh()
}

func (b *BoardWidget) SetAnnotations(hintArrows, pgnArrows, pgnCircles []string) {
	b.mu.Lock()
	b.HintArrows = hintArrows
	b.PGNArrows = pgnArrows
	b.PGNCircles = pgnCircles
	b.mu.Unlock()
	b.Refresh()
}

func (b *BoardWidget) MinSize() fyne.Size {
	return fyne.NewSize(340, 340)
}

func (b *BoardWidget) CreateRenderer() fyne.WidgetRenderer {
	return &boardRenderer{board: b}
}

type boardRenderer struct {
	board *BoardWidget
}

func (r *boardRenderer) Layout(size fyne.Size) {
	dim := size.Width
	if size.Height < dim {
		dim = size.Height
	}
	if dim < 200 {
		dim = 200
	}
	x := (size.Width - dim) / 2
	y := (size.Height - dim) / 2
	r.board.imgObj.Resize(fyne.NewSize(dim, dim))
	r.board.imgObj.Move(fyne.NewPos(x, y))

	px := int(dim)
	if px > 720 {
		px = 720
	}
	if px < 256 {
		px = 256
	}
	r.board.mu.Lock()
	r.board.lastSize = px
	r.board.mu.Unlock()
}

func (r *boardRenderer) MinSize() fyne.Size {
	return fyne.NewSize(340, 340)
}

func (r *boardRenderer) Refresh() {
	r.board.mu.Lock()
	sz := r.board.lastSize
	if sz < 256 {
		sz = 480
	}
	img := r.board.renderBuffer(sz)
	r.board.lastImg = img
	r.board.mu.Unlock()
	r.board.imgObj.Image = img
	r.board.imgObj.Refresh()
}

func (r *boardRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.board.imgObj}
}

func (r *boardRenderer) Destroy() {}

func (b *BoardWidget) squareFromPos(p fyne.Position) chess.Square {
	pos := b.imgObj.Position()
	sz := b.imgObj.Size()
	if sz.Width <= 1 || sz.Height <= 1 {
		return chess.NoSquare
	}
	rx := p.X - pos.X
	ry := p.Y - pos.Y
	if rx < 0 || ry < 0 || rx >= sz.Width || ry >= sz.Height {
		return chess.NoSquare
	}
	col := int(rx / (sz.Width / 8.0))
	row := int(ry / (sz.Height / 8.0))
	if col < 0 || col > 7 || row < 0 || row > 7 {
		return chess.NoSquare
	}
	file := col
	rank := 7 - row
	if b.Flipped {
		file = 7 - col
		rank = row
	}
	return chess.MakeSquare(file, rank)
}

func (b *BoardWidget) squareCenterPx(sq chess.Square, sqPx float64) (float64, float64) {
	col := sq.File()
	row := 7 - sq.Rank()
	if b.Flipped {
		col = 7 - sq.File()
		row = sq.Rank()
	}
	return (float64(col) + 0.5) * sqPx, (float64(row) + 0.5) * sqPx
}

func (b *BoardWidget) Tapped(ev *fyne.PointEvent) {
	if !b.Interactive || b.Pos == nil {
		return
	}
	sq := b.squareFromPos(ev.Position)
	if sq == chess.NoSquare {
		return
	}
	if b.selected != chess.NoSquare {
		if sq == b.selected {
			b.selected = chess.NoSquare
			b.legalDests = map[chess.Square]bool{}
			b.Refresh()
			return
		}
		if b.legalDests[sq] {
			from := b.selected
			b.selected = chess.NoSquare
			b.legalDests = map[chess.Square]bool{}
			b.tryMove(from, sq)
			return
		}
	}
	pc := b.Pos.PieceAt(sq)
	if !pc.IsEmpty() && pc.Color() == b.Pos.Turn() {
		b.selected = sq
		b.legalDests = map[chess.Square]bool{}
		for _, dst := range b.Pos.LegalDests(sq) {
			b.legalDests[dst] = true
		}
		b.Refresh()
	} else {
		b.selected = chess.NoSquare
		b.legalDests = map[chess.Square]bool{}
		b.Refresh()
	}
}

func (b *BoardWidget) TappedSecondary(ev *fyne.PointEvent) {
	if b.OnAnnotation == nil {
		return
	}
	sq := b.squareFromPos(ev.Position)
	if sq == chess.NoSquare {
		return
	}
	col := b.AnnotColor
	if col == 0 {
		col = 'G'
	}
	b.OnAnnotation("csl", string(col)+sq.String())
}

func (b *BoardWidget) MouseDown(ev *desktop.MouseEvent) {
	if ev.Button == desktop.MouseButtonSecondary {
		b.rightOrigin = b.squareFromPos(ev.Position)
		return
	}
	if !b.Interactive || ev.Button != desktop.MouseButtonPrimary || b.Pos == nil {
		return
	}
	sq := b.squareFromPos(ev.Position)
	if sq == chess.NoSquare {
		return
	}
	pc := b.Pos.PieceAt(sq)
	if !pc.IsEmpty() && pc.Color() == b.Pos.Turn() {
		b.selected = sq
		b.dragFrom = sq
		b.legalDests = map[chess.Square]bool{}
		for _, dst := range b.Pos.LegalDests(sq) {
			b.legalDests[dst] = true
		}
	}
}

func (b *BoardWidget) MouseUp(ev *desktop.MouseEvent) {
	if ev.Button == desktop.MouseButtonSecondary && b.rightOrigin != chess.NoSquare {
		dest := b.squareFromPos(ev.Position)
		orig := b.rightOrigin
		b.rightOrigin = chess.NoSquare
		if dest != chess.NoSquare && b.OnAnnotation != nil {
			col := b.AnnotColor
			if col == 0 {
				col = 'G'
			}
			if orig == dest {
				b.OnAnnotation("csl", string(col)+dest.String())
			} else {
				b.OnAnnotation("cal", string(col)+orig.String()+dest.String())
			}
		}
		return
	}
}

func (b *BoardWidget) Dragged(ev *fyne.DragEvent) {
	if !b.Interactive || b.Pos == nil {
		return
	}
	if !b.dragging {
		sq := b.squareFromPos(ev.Position)
		if sq == chess.NoSquare {
			return
		}
		pc := b.Pos.PieceAt(sq)
		if pc.IsEmpty() || pc.Color() != b.Pos.Turn() {
			return
		}
		b.dragging = true
		b.dragFrom = sq
		b.selected = sq
		b.legalDests = map[chess.Square]bool{}
		for _, dst := range b.Pos.LegalDests(sq) {
			b.legalDests[dst] = true
		}
	}
	b.dragPos = ev.Position
	b.Refresh()
}

func (b *BoardWidget) DragEnd() {
	if !b.dragging {
		return
	}
	from := b.dragFrom
	to := b.squareFromPos(b.dragPos)
	b.dragging = false
	if to != chess.NoSquare && to != from && b.legalDests[to] {
		b.selected = chess.NoSquare
		b.legalDests = map[chess.Square]bool{}
		b.tryMove(from, to)
		return
	}
	b.Refresh()
}

func (b *BoardWidget) tryMove(from, to chess.Square) {
	if b.Pos == nil || b.OnMove == nil {
		b.Refresh()
		return
	}
	var matches []chess.Move
	for _, m := range b.Pos.LegalMoves() {
		if m.From == from && m.To == to {
			matches = append(matches, m)
		}
	}
	if len(matches) == 0 {
		b.Refresh()
		return
	}
	if len(matches) == 1 {
		b.OnMove(matches[0])
		return
	}
	// Promotion dialog
	if b.Win == nil {
		b.OnMove(matches[0])
		return
	}
	opts := []string{"♕ Dama (Q)", "♖ Torre (R)", "♗ Alfil (B)", "♘ Caballo (N)"}
	sel := widget.NewRadioGroup(opts, nil)
	sel.SetSelected(opts[0])
	d := dialog.NewCustomConfirm("Promoción", "Elegir", "Cancelar", sel, func(ok bool) {
		if !ok {
			b.Refresh()
			return
		}
		promo := chess.Queen
		switch sel.Selected {
		case opts[1]:
			promo = chess.Rook
		case opts[2]:
			promo = chess.Bishop
		case opts[3]:
			promo = chess.Knight
		}
		for _, m := range matches {
			if m.Promotion == promo {
				b.OnMove(m)
				return
			}
		}
		b.OnMove(matches[0])
	}, b.Win)
	d.Show()
}

func (b *BoardWidget) renderBuffer(sz int) *image.NRGBA {
	canvasImg := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	sqPx := float64(sz) / 8.0

	// 1. Board texture or custom square colors
	var tex image.Image
	if b.BoardStyle != "custom" {
		tex = loadBoardTexture(b.BoardStyle)
	}
	if tex != nil {
		drawBlitScaled(canvasImg, image.Rect(0, 0, sz, sz), tex)
	} else {
		light := parseHexColor(b.CustomLightHex, color.NRGBA{R: 238, G: 238, B: 210, A: 255})
		dark := parseHexColor(b.CustomDarkHex, color.NRGBA{R: 118, G: 150, B: 86, A: 255})
		for row := 0; row < 8; row++ {
			for col := 0; col < 8; col++ {
				c := light
				if (row+col)%2 == 1 {
					c = dark
				}
				fillRectBlend(canvasImg, rectForCell(col, row, sqPx), c)
			}
		}
	}

	// 2. Last move highlight
	if b.LastMove != nil && !b.LastMove.IsNull {
		hl := color.NRGBA{R: 245, G: 226, B: 82, A: 105}
		fillRectBlend(canvasImg, b.rectForSquare(b.LastMove.From, sqPx), hl)
		fillRectBlend(canvasImg, b.rectForSquare(b.LastMove.To, sqPx), hl)
	}

	// 3. Selected square highlight
	if b.selected != chess.NoSquare {
		fillRectBlend(canvasImg, b.rectForSquare(b.selected, sqPx), color.NRGBA{R: 32, G: 170, B: 90, A: 115})
	}

	// 4. King in check glow
	if b.Pos != nil && b.Pos.TurnInCheck() {
		ksq := b.Pos.KingSquare(b.Pos.Turn())
		if ksq != chess.NoSquare {
			fillRectBlend(canvasImg, b.rectForSquare(ksq, sqPx), color.NRGBA{R: 225, G: 45, B: 45, A: 145})
		}
	}

	// 5. PGN Circles ([%csl])
	for _, entry := range b.PGNCircles {
		if len(entry) < 3 {
			continue
		}
		sq := chess.ParseSquare(entry[1:3])
		if sq == chess.NoSquare {
			continue
		}
		cx, cy := b.squareCenterPx(sq, sqPx)
		drawRing(canvasImg, cx, cy, sqPx*0.44, sqPx*0.07, annotationColor(entry[0]))
	}

	// 6. Pieces (hidden in Blindfold mode unless Peeking)
	showPieces := !b.Blindfold || b.Peeking
	pieces := loadPieceSet(b.PieceSet)
	if showPieces && b.Pos != nil {
		for sqIdx := 0; sqIdx < 64; sqIdx++ {
			sq := chess.Square(sqIdx)
			if b.dragging && sq == b.dragFrom {
				continue
			}
			pc := b.Pos.PieceAt(sq)
			if pc.IsEmpty() {
				continue
			}
			if sprite, ok := pieces[pc.Code()]; ok {
				drawBlitScaled(canvasImg, b.rectForSquare(sq, sqPx), sprite)
			}
		}
	}

	// 7. Legal move indicators
	if b.selected != chess.NoSquare && b.Pos != nil {
		dotCol := color.NRGBA{R: 20, G: 20, B: 20, A: 90}
		for dst := range b.legalDests {
			cx, cy := b.squareCenterPx(dst, sqPx)
			if b.Pos.PieceAt(dst).IsEmpty() {
				drawFilledCircle(canvasImg, cx, cy, sqPx*0.16, dotCol)
			} else {
				drawRing(canvasImg, cx, cy, sqPx*0.46, sqPx*0.08, dotCol)
			}
		}
	}

	// 8. PGN arrows & hint arrows ([%cal])
	for _, a := range b.PGNArrows {
		b.drawArrowCode(canvasImg, a, sqPx, 0.72)
	}
	for _, a := range b.HintArrows {
		b.drawArrowCode(canvasImg, a, sqPx, 0.90)
	}

	// 9. Coordinates (subtle corner labels rendered as crisp pixel bitmap glyphs)
	b.drawCoords(canvasImg, sqPx)

	// 10. Floating dragged piece
	if b.dragging && showPieces && b.Pos != nil {
		pc := b.Pos.PieceAt(b.dragFrom)
		if sprite, ok := pieces[pc.Code()]; ok {
			origin := b.imgObj.Position()
			objSz := b.imgObj.Size()
			scale := float64(sz) / float64(objSz.Width)
			if objSz.Width <= 0 {
				scale = 1
			}
			fx := float64(b.dragPos.X-origin.X) * scale
			fy := float64(b.dragPos.Y-origin.Y) * scale
			half := int(sqPx * 0.52)
			r := image.Rect(int(fx)-half, int(fy)-half, int(fx)+half, int(fy)+half)
			drawBlitScaled(canvasImg, r, sprite)
		}
	}

	return canvasImg
}

func (b *BoardWidget) rectForSquare(sq chess.Square, sqPx float64) image.Rectangle {
	col := sq.File()
	row := 7 - sq.Rank()
	if b.Flipped {
		col = 7 - sq.File()
		row = sq.Rank()
	}
	return rectForCell(col, row, sqPx)
}

func rectForCell(col, row int, sqPx float64) image.Rectangle {
	x0 := int(math.Round(float64(col) * sqPx))
	y0 := int(math.Round(float64(row) * sqPx))
	x1 := int(math.Round(float64(col+1) * sqPx))
	y1 := int(math.Round(float64(row+1) * sqPx))
	return image.Rect(x0, y0, x1, y1)
}

func (b *BoardWidget) drawArrowCode(dst *image.NRGBA, code string, sqPx float64, alphaMul float64) {
	if len(code) < 5 {
		return
	}
	from := chess.ParseSquare(code[1:3])
	to := chess.ParseSquare(code[3:5])
	if from == chess.NoSquare || to == chess.NoSquare || from == to {
		return
	}
	col := annotationColor(code[0])
	col.A = uint8(float64(col.A) * alphaMul)
	x0, y0 := b.squareCenterPx(from, sqPx)
	x1, y1 := b.squareCenterPx(to, sqPx)
	drawArrow(dst, x0, y0, x1, y1, sqPx*0.14, col)
}

// RenderSnapshot returns the current board as a PNG buffer (useful for tests/previews).
func (b *BoardWidget) RenderSnapshot(sz int) *image.NRGBA {
	return b.renderBuffer(sz)
}

func blendPixel(dst *image.NRGBA, x, y int, src color.NRGBA) {
	if x < 0 || y < 0 || x >= dst.Bounds().Dx() || y >= dst.Bounds().Dy() {
		return
	}
	off := dst.PixOffset(x, y)
	sa := float64(src.A) / 255.0
	da := float64(dst.Pix[off+3]) / 255.0
	outA := sa + da*(1-sa)
	if outA <= 0 {
		return
	}
	dst.Pix[off+0] = uint8((float64(src.R)*sa + float64(dst.Pix[off+0])*da*(1-sa)) / outA)
	dst.Pix[off+1] = uint8((float64(src.G)*sa + float64(dst.Pix[off+1])*da*(1-sa)) / outA)
	dst.Pix[off+2] = uint8((float64(src.B)*sa + float64(dst.Pix[off+2])*da*(1-sa)) / outA)
	dst.Pix[off+3] = uint8(outA * 255.0)
}

func fillRectBlend(dst *image.NRGBA, r image.Rectangle, c color.NRGBA) {
	r = r.Intersect(dst.Bounds())
	if c.A == 255 {
		draw.Draw(dst, r, &image.Uniform{C: c}, image.Point{}, draw.Src)
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			blendPixel(dst, x, y, c)
		}
	}
}

// drawBlitScaled uses bilinear filtering for sharp piece rendering at any size.
func drawBlitScaled(dst *image.NRGBA, rect image.Rectangle, src image.Image) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dw, dh := rect.Dx(), rect.Dy()
	if sw <= 0 || sh <= 0 || dw <= 0 || dh <= 0 {
		return
	}
	clipped := rect.Intersect(dst.Bounds())
	for dy := clipped.Min.Y; dy < clipped.Max.Y; dy++ {
		sy := float64(dy-rect.Min.Y) * float64(sh-1) / float64(maxInt(1, dh-1))
		y0 := int(sy)
		y1 := minInt(y0+1, sh-1)
		fy := sy - float64(y0)
		for dx := clipped.Min.X; dx < clipped.Max.X; dx++ {
			sx := float64(dx-rect.Min.X) * float64(sw-1) / float64(maxInt(1, dw-1))
			x0 := int(sx)
			x1 := minInt(x0+1, sw-1)
			fx := sx - float64(x0)

			c00 := color.NRGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y1)).(color.NRGBA)

			// Premultiplied bilinear interpolation to avoid dark fringes around transparent edges
			w00 := (1 - fx) * (1 - fy)
			w10 := fx * (1 - fy)
			w01 := (1 - fx) * fy
			w11 := fx * fy

			a00, a10, a01, a11 := float64(c00.A), float64(c10.A), float64(c01.A), float64(c11.A)
			pa := w00*a00 + w10*a10 + w01*a01 + w11*a11
			if pa < 1.0 {
				continue
			}
			pr := (w00*float64(c00.R)*a00 + w10*float64(c10.R)*a10 + w01*float64(c01.R)*a01 + w11*float64(c11.R)*a11) / pa
			pg := (w00*float64(c00.G)*a00 + w10*float64(c10.G)*a10 + w01*float64(c01.G)*a01 + w11*float64(c11.G)*a11) / pa
			pb := (w00*float64(c00.B)*a00 + w10*float64(c10.B)*a10 + w01*float64(c01.B)*a01 + w11*float64(c11.B)*a11) / pa
			blendPixel(dst, dx, dy, color.NRGBA{
				R: uint8(clampF(pr, 0, 255)),
				G: uint8(clampF(pg, 0, 255)),
				B: uint8(clampF(pb, 0, 255)),
				A: uint8(clampF(pa, 0, 255)),
			})
		}
	}
}

func drawFilledCircle(dst *image.NRGBA, cx, cy, r float64, c color.NRGBA) {
	minX := int(math.Floor(cx - r - 1))
	maxX := int(math.Ceil(cx + r + 1))
	minY := int(math.Floor(cy - r - 1))
	maxY := int(math.Ceil(cy + r + 1))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			d := math.Hypot(float64(x)-cx, float64(y)-cy)
			if d <= r+0.5 {
				cov := clampF(r+0.5-d, 0, 1)
				px := c
				px.A = uint8(float64(c.A) * cov)
				blendPixel(dst, x, y, px)
			}
		}
	}
}

func drawRing(dst *image.NRGBA, cx, cy, r, thickness float64, c color.NRGBA) {
	half := thickness / 2
	minX := int(math.Floor(cx - r - half - 1))
	maxX := int(math.Ceil(cx + r + half + 1))
	minY := int(math.Floor(cy - r - half - 1))
	maxY := int(math.Ceil(cy + r + half + 1))
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			d := math.Abs(math.Hypot(float64(x)-cx, float64(y)-cy) - r)
			if d <= half+0.5 {
				cov := clampF(half+0.5-d, 0, 1)
				px := c
				px.A = uint8(float64(c.A) * cov)
				blendPixel(dst, x, y, px)
			}
		}
	}
}

func drawArrow(dst *image.NRGBA, x0, y0, x1, y1, width float64, c color.NRGBA) {
	dx, dy := x1-x0, y1-y0
	dist := math.Hypot(dx, dy)
	if dist < 2 {
		return
	}
	ux, uy := dx/dist, dy/dist
	px, py := -uy, ux

	headLen := width * 2.8
	headHalf := width * 1.45
	if headLen > dist*0.55 {
		headLen = dist * 0.55
	}
	shaftEnd := dist - headLen
	halfW := width * 0.45

	minX := int(math.Floor(math.Min(x0, x1) - headHalf - 2))
	maxX := int(math.Ceil(math.Max(x0, x1) + headHalf + 2))
	minY := int(math.Floor(math.Min(y0, y1) - headHalf - 2))
	maxY := int(math.Ceil(math.Max(y0, y1) + headHalf + 2))

	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			vx, vy := float64(x)-x0, float64(y)-y0
			proj := vx*ux + vy*uy
			perp := math.Abs(vx*px + vy*py)
			inside := false
			if proj >= 0 && proj <= shaftEnd && perp <= halfW {
				inside = true
			} else if proj >= shaftEnd && proj <= dist {
				t := 1.0 - (proj-shaftEnd)/headLen
				if perp <= headHalf*t {
					inside = true
				}
			}
			if inside {
				blendPixel(dst, x, y, c)
			}
		}
	}
}

// Tiny crisp 3x5 bitmap font for coordinates (zero external font deps).
var coordGlyphs = map[byte][]string{
	'a': {"010", "101", "111", "101", "101"},
	'b': {"110", "101", "110", "101", "110"},
	'c': {"011", "100", "100", "100", "011"},
	'd': {"110", "101", "101", "101", "110"},
	'e': {"111", "100", "110", "100", "111"},
	'f': {"111", "100", "110", "100", "100"},
	'g': {"011", "100", "101", "101", "011"},
	'h': {"101", "101", "111", "101", "101"},
	'1': {"010", "110", "010", "010", "111"},
	'2': {"110", "001", "010", "100", "111"},
	'3': {"110", "001", "010", "001", "110"},
	'4': {"101", "101", "111", "001", "001"},
	'5': {"111", "100", "110", "001", "110"},
	'6': {"011", "100", "111", "101", "111"},
	'7': {"111", "001", "010", "010", "010"},
	'8': {"111", "101", "111", "101", "111"},
}

func drawGlyph(dst *image.NRGBA, ch byte, x, y, scale int, c color.NRGBA) {
	rows, ok := coordGlyphs[ch]
	if !ok {
		return
	}
	for ry, row := range rows {
		for rx := 0; rx < len(row); rx++ {
			if row[rx] == '1' {
				for sy := 0; sy < scale; sy++ {
					for sx := 0; sx < scale; sx++ {
						blendPixel(dst, x+rx*scale+sx, y+ry*scale+sy, c)
					}
				}
			}
		}
	}
}

func (b *BoardWidget) drawCoords(dst *image.NRGBA, sqPx float64) {
	scale := int(sqPx / 32)
	if scale < 1 {
		scale = 1
	}
	colLight := color.NRGBA{R: 255, G: 255, B: 255, A: 205}
	colDark := color.NRGBA{R: 28, G: 28, B: 28, A: 185}
	pad := maxInt(2, int(sqPx*0.05))
	for i := 0; i < 8; i++ {
		// Files along bottom row
		file := i
		if b.Flipped {
			file = 7 - i
		}
		fCh := byte('a' + file)
		fc := colLight
		if i%2 == 0 {
			fc = colDark
		}
		if (7+i)%2 == 1 {
			fc = colLight
		} else {
			fc = colDark
		}
		drawGlyph(dst, fCh, int(float64(i+1)*sqPx)-pad-3*scale, int(8*sqPx)-pad-5*scale, scale, fc)

		// Ranks along left column
		rank := 7 - i
		if b.Flipped {
			rank = i
		}
		rCh := byte('1' + rank)
		rc := colDark
		if i%2 == 1 {
			rc = colLight
		}
		drawGlyph(dst, rCh, pad, int(float64(i)*sqPx)+pad, scale, rc)
	}
	_ = fmt.Sprint
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
