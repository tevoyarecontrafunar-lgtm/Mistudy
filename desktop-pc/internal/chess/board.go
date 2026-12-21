package chess

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const StartFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

type Color uint8

const (
	White Color = 0
	Black Color = 1
)

func (c Color) Other() Color {
	if c == White {
		return Black
	}
	return White
}

func (c Color) String() string {
	if c == Black {
		return "black"
	}
	return "white"
}

type PieceType uint8

const (
	NoPiece PieceType = 0
	Pawn    PieceType = 1
	Knight  PieceType = 2
	Bishop  PieceType = 3
	Rook    PieceType = 4
	Queen   PieceType = 5
	King    PieceType = 6
)

type Piece uint8

const (
	Empty  Piece = 0
	WPawn  Piece = 1
	WKnight Piece = 2
	WBishop Piece = 3
	WRook  Piece = 4
	WQueen Piece = 5
	WKing  Piece = 6
	BPawn  Piece = 9
	BKnight Piece = 10
	BBishop Piece = 11
	BRook  Piece = 12
	BQueen Piece = 13
	BKing  Piece = 14
)

func MakePiece(c Color, pt PieceType) Piece {
	if pt == NoPiece {
		return Empty
	}
	if c == Black {
		return Piece(pt | 8)
	}
	return Piece(pt)
}

func (p Piece) Type() PieceType {
	return PieceType(p & 7)
}

func (p Piece) Color() Color {
	if p&8 != 0 {
		return Black
	}
	return White
}

func (p Piece) IsEmpty() bool {
	return p == Empty
}

func (p Piece) Code() string {
	switch p {
	case WPawn:
		return "wP"
	case WKnight:
		return "wN"
	case WBishop:
		return "wB"
	case WRook:
		return "wR"
	case WQueen:
		return "wQ"
	case WKing:
		return "wK"
	case BPawn:
		return "bP"
	case BKnight:
		return "bN"
	case BBishop:
		return "bB"
	case BRook:
		return "bR"
	case BQueen:
		return "bQ"
	case BKing:
		return "bK"
	default:
		return ""
	}
}

func (p Piece) FENChar() byte {
	switch p {
	case WPawn:
		return 'P'
	case WKnight:
		return 'N'
	case WBishop:
		return 'B'
	case WRook:
		return 'R'
	case WQueen:
		return 'Q'
	case WKing:
		return 'K'
	case BPawn:
		return 'p'
	case BKnight:
		return 'n'
	case BBishop:
		return 'b'
	case BRook:
		return 'r'
	case BQueen:
		return 'q'
	case BKing:
		return 'k'
	default:
		return 0
	}
}

func pieceFromFENChar(ch byte) Piece {
	switch ch {
	case 'P':
		return WPawn
	case 'N':
		return WKnight
	case 'B':
		return WBishop
	case 'R':
		return WRook
	case 'Q':
		return WQueen
	case 'K':
		return WKing
	case 'p':
		return BPawn
	case 'n':
		return BKnight
	case 'b':
		return BBishop
	case 'r':
		return BRook
	case 'q':
		return BQueen
	case 'k':
		return BKing
	default:
		return Empty
	}
}

// Square is indexed 0..63 where a1=0, b1=1, ..., h1=7, a8=56, h8=63.
type Square int8

const NoSquare Square = -1

func MakeSquare(file, rank int) Square {
	if file < 0 || file > 7 || rank < 0 || rank > 7 {
		return NoSquare
	}
	return Square(rank*8 + file)
}

func (s Square) File() int { return int(s) & 7 }
func (s Square) Rank() int { return int(s) >> 3 }

func (s Square) String() string {
	if s < 0 || s > 63 {
		return "-"
	}
	return string([]byte{byte('a' + s.File()), byte('1' + s.Rank())})
}

func ParseSquare(s string) Square {
	if len(s) != 2 {
		return NoSquare
	}
	f := int(s[0] - 'a')
	r := int(s[1] - '1')
	if f < 0 || f > 7 || r < 0 || r > 7 {
		return NoSquare
	}
	return MakeSquare(f, r)
}

const (
	CastleWK uint8 = 1 << 0
	CastleWQ uint8 = 1 << 1
	CastleBK uint8 = 1 << 2
	CastleBQ uint8 = 1 << 3
)

type Move struct {
	From      Square
	To        Square
	Promotion PieceType
	IsCapture bool
	IsEP      bool
	IsCastle  bool
	IsNull    bool
}

func (m Move) UCI() string {
	if m.IsNull {
		return "0000"
	}
	u := m.From.String() + m.To.String()
	switch m.Promotion {
	case Queen:
		u += "q"
	case Rook:
		u += "r"
	case Bishop:
		u += "b"
	case Knight:
		u += "n"
	}
	return u
}

type undoState struct {
	captured   Piece
	castle     uint8
	ep         Square
	halfMove   int
	fullMove   int
	movedPiece Piece
}

// Position represents a full chess position with move history.
type Position struct {
	squares  [64]Piece
	turn     Color
	castle   uint8
	ep       Square
	halfMove int
	fullMove int
	history  []undoEntry
}

type undoEntry struct {
	move Move
	undo undoState
}

func NewPosition() *Position {
	p := &Position{}
	_ = p.LoadFEN(StartFEN)
	return p
}

func NewPositionFromFEN(fen string) (*Position, error) {
	p := &Position{}
	if err := p.LoadFEN(fen); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Position) Clone() *Position {
	cp := *p
	cp.history = nil
	return &cp
}

func (p *Position) PieceAt(sq Square) Piece {
	if sq < 0 || sq > 63 {
		return Empty
	}
	return p.squares[sq]
}

func (p *Position) Turn() Color    { return p.turn }
func (p *Position) Castling() uint8 { return p.castle }
func (p *Position) EP() Square     { return p.ep }
func (p *Position) HalfMove() int  { return p.halfMove }
func (p *Position) FullMove() int  { return p.fullMove }

func (p *Position) LoadFEN(fen string) error {
	fen = strings.TrimSpace(strings.TrimPrefix(fen, "\ufeff"))
	if fen == "" {
		fen = StartFEN
	}
	parts := strings.Fields(fen)
	if len(parts) < 2 {
		return errors.New("invalid FEN: too few fields")
	}
	rows := strings.Split(parts[0], "/")
	if len(rows) != 8 {
		return errors.New("invalid FEN: expected 8 ranks")
	}
	var sqs [64]Piece
	wKings, bKings := 0, 0
	for rIdx, row := range rows {
		rank := 7 - rIdx
		file := 0
		for i := 0; i < len(row); i++ {
			ch := row[i]
			if ch >= '1' && ch <= '8' {
				file += int(ch - '0')
				continue
			}
			pc := pieceFromFENChar(ch)
			if pc == Empty || file >= 8 {
				return fmt.Errorf("invalid FEN rank %d: %s", rank+1, row)
			}
			if pc == WKing {
				wKings++
			} else if pc == BKing {
				bKings++
			}
			sqs[MakeSquare(file, rank)] = pc
			file++
		}
		if file != 8 {
			return fmt.Errorf("invalid FEN rank %d width %d", rank+1, file)
		}
	}
	if wKings != 1 || bKings != 1 {
		return errors.New("invalid FEN: must contain exactly one king per side")
	}

	var turn Color
	switch parts[1] {
	case "w":
		turn = White
	case "b":
		turn = Black
	default:
		return errors.New("invalid FEN side to move")
	}

	var castle uint8
	if len(parts) >= 3 && parts[2] != "-" {
		for i := 0; i < len(parts[2]); i++ {
			switch parts[2][i] {
			case 'K':
				castle |= CastleWK
			case 'Q':
				castle |= CastleWQ
			case 'k':
				castle |= CastleBK
			case 'q':
				castle |= CastleBQ
			}
		}
	}

	ep := NoSquare
	if len(parts) >= 4 && parts[3] != "-" {
		ep = ParseSquare(parts[3])
	}

	hm := 0
	if len(parts) >= 5 {
		if v, err := strconv.Atoi(parts[4]); err == nil && v >= 0 {
			hm = v
		}
	}
	fm := 1
	if len(parts) >= 6 {
		if v, err := strconv.Atoi(parts[5]); err == nil && v >= 1 {
			fm = v
		}
	}

	p.squares = sqs
	p.turn = turn
	p.castle = castle
	p.ep = ep
	p.halfMove = hm
	p.fullMove = fm
	p.history = nil
	return nil
}

func (p *Position) FEN() string {
	var sb strings.Builder
	for rank := 7; rank >= 0; rank-- {
		empty := 0
		for file := 0; file < 8; file++ {
			pc := p.squares[MakeSquare(file, rank)]
			if pc == Empty {
				empty++
			} else {
				if empty > 0 {
					sb.WriteByte(byte('0' + empty))
					empty = 0
				}
				sb.WriteByte(pc.FENChar())
			}
		}
		if empty > 0 {
			sb.WriteByte(byte('0' + empty))
		}
		if rank > 0 {
			sb.WriteByte('/')
		}
	}
	if p.turn == Black {
		sb.WriteString(" b ")
	} else {
		sb.WriteString(" w ")
	}
	var cStr strings.Builder
	if p.castle&CastleWK != 0 {
		cStr.WriteByte('K')
	}
	if p.castle&CastleWQ != 0 {
		cStr.WriteByte('Q')
	}
	if p.castle&CastleBK != 0 {
		cStr.WriteByte('k')
	}
	if p.castle&CastleBQ != 0 {
		cStr.WriteByte('q')
	}
	if cStr.Len() == 0 {
		sb.WriteByte('-')
	} else {
		sb.WriteString(cStr.String())
	}
	sb.WriteByte(' ')
	if p.ep != NoSquare {
		sb.WriteString(p.ep.String())
	} else {
		sb.WriteByte('-')
	}
	sb.WriteString(fmt.Sprintf(" %d %d", p.halfMove, p.fullMove))
	return sb.String()
}

// FlipTurnFEN switches side to move and clears en-passant target (for null moves "--").
func FlipTurnFEN(fen string) string {
	parts := strings.Fields(strings.TrimSpace(fen))
	if len(parts) == 0 {
		return StartFEN
	}
	for len(parts) < 6 {
		switch len(parts) {
		case 1:
			parts = append(parts, "w")
		case 2, 3:
			parts = append(parts, "-")
		case 4:
			parts = append(parts, "0")
		case 5:
			parts = append(parts, "1")
		}
	}
	if parts[1] == "w" {
		parts[1] = "b"
	} else {
		parts[1] = "w"
	}
	parts[3] = "-"
	return strings.Join(parts, " ")
}

func hasAdjacentEPPawn(boardPart, side, ep string) bool {
	if len(ep) != 2 {
		return false
	}
	epFile := int(ep[0] - 'a')
	pawnRankIdx := -1
	if ep[1] == '3' {
		pawnRankIdx = 4
	} else if ep[1] == '6' {
		pawnRankIdx = 3
	}
	if pawnRankIdx < 0 || epFile < 0 || epFile > 7 {
		return false
	}
	rows := strings.Split(boardPart, "/")
	if pawnRankIdx >= len(rows) {
		return false
	}
	wanted := byte('P')
	if side == "b" {
		wanted = 'p'
	}
	row := rows[pawnRankIdx]
	col := 0
	for i := 0; i < len(row); i++ {
		ch := row[i]
		if ch >= '1' && ch <= '8' {
			col += int(ch - '0')
		} else {
			if ch == wanted && (col == epFile-1 || col == epFile+1) {
				return true
			}
			col++
		}
	}
	return false
}

// NormFEN4 returns the normalized 4-field FEN matching study_v5.js normFen4.
func NormFEN4(fen string) string {
	parts := strings.Fields(strings.TrimSpace(fen))
	if len(parts) == 0 {
		parts = strings.Fields(StartFEN)
	}
	board := parts[0]
	side := "w"
	if len(parts) > 1 && parts[1] == "b" {
		side = "b"
	}
	castling := "-"
	if len(parts) > 2 {
		castling = parts[2]
	}
	ep := "-"
	if len(parts) > 3 && hasAdjacentEPPawn(board, side, parts[3]) {
		ep = parts[3]
	}
	return board + " " + side + " " + castling + " " + ep
}

func (p *Position) KingSquare(c Color) Square {
	target := MakePiece(c, King)
	for i := 0; i < 64; i++ {
		if p.squares[i] == target {
			return Square(i)
		}
	}
	return NoSquare
}

var (
	knightDirs = [][2]int{{-2, -1}, {-2, 1}, {-1, -2}, {-1, 2}, {1, -2}, {1, 2}, {2, -1}, {2, 1}}
	kingDirs   = [][2]int{{-1, -1}, {-1, 0}, {-1, 1}, {0, -1}, {0, 1}, {1, -1}, {1, 0}, {1, 1}}
	diagDirs   = [][2]int{{-1, -1}, {-1, 1}, {1, -1}, {1, 1}}
	orthoDirs  = [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}
)

func (p *Position) IsSquareAttacked(sq Square, by Color) bool {
	if sq < 0 || sq > 63 {
		return false
	}
	f, r := sq.File(), sq.Rank()

	// Pawn attacks
	pawnRank := r - 1
	if by == Black {
		pawnRank = r + 1
	}
	pawn := MakePiece(by, Pawn)
	if pawnRank >= 0 && pawnRank <= 7 {
		if f > 0 && p.squares[MakeSquare(f-1, pawnRank)] == pawn {
			return true
		}
		if f < 7 && p.squares[MakeSquare(f+1, pawnRank)] == pawn {
			return true
		}
	}

	// Knight attacks
	knight := MakePiece(by, Knight)
	for _, d := range knightDirs {
		nsq := MakeSquare(f+d[0], r+d[1])
		if nsq != NoSquare && p.squares[nsq] == knight {
			return true
		}
	}

	// King attacks
	king := MakePiece(by, King)
	for _, d := range kingDirs {
		nsq := MakeSquare(f+d[0], r+d[1])
		if nsq != NoSquare && p.squares[nsq] == king {
			return true
		}
	}

	// Diagonal (bishop/queen)
	bishop := MakePiece(by, Bishop)
	queen := MakePiece(by, Queen)
	for _, d := range diagDirs {
		nf, nr := f+d[0], r+d[1]
		for nf >= 0 && nf <= 7 && nr >= 0 && nr <= 7 {
			pc := p.squares[MakeSquare(nf, nr)]
			if pc != Empty {
				if pc == bishop || pc == queen {
					return true
				}
				break
			}
			nf += d[0]
			nr += d[1]
		}
	}

	// Orthogonal (rook/queen)
	rook := MakePiece(by, Rook)
	for _, d := range orthoDirs {
		nf, nr := f+d[0], r+d[1]
		for nf >= 0 && nf <= 7 && nr >= 0 && nr <= 7 {
			pc := p.squares[MakeSquare(nf, nr)]
			if pc != Empty {
				if pc == rook || pc == queen {
					return true
				}
				break
			}
			nf += d[0]
			nr += d[1]
		}
	}

	return false
}

func (p *Position) InCheck(c Color) bool {
	ksq := p.KingSquare(c)
	if ksq == NoSquare {
		return false
	}
	return p.IsSquareAttacked(ksq, c.Other())
}

func (p *Position) TurnInCheck() bool {
	return p.InCheck(p.turn)
}

func (p *Position) applyRaw(m Move) undoState {
	if m.IsNull {
		u := undoState{
			castle:   p.castle,
			ep:       p.ep,
			halfMove: p.halfMove,
			fullMove: p.fullMove,
		}
		p.ep = NoSquare
		if p.turn == Black {
			p.fullMove++
		}
		p.turn = p.turn.Other()
		p.halfMove++
		return u
	}

	pc := p.squares[m.From]
	captured := p.squares[m.To]
	u := undoState{
		captured:   captured,
		castle:     p.castle,
		ep:         p.ep,
		halfMove:   p.halfMove,
		fullMove:   p.fullMove,
		movedPiece: pc,
	}

	p.squares[m.From] = Empty
	if m.IsEP {
		capRank := m.From.Rank()
		capSq := MakeSquare(m.To.File(), capRank)
		u.captured = p.squares[capSq]
		p.squares[capSq] = Empty
	}

	placed := pc
	if m.Promotion != NoPiece {
		placed = MakePiece(p.turn, m.Promotion)
	}
	p.squares[m.To] = placed

	if m.IsCastle {
		if m.To == MakeSquare(6, 0) { // WK
			p.squares[MakeSquare(5, 0)] = WRook
			p.squares[MakeSquare(7, 0)] = Empty
		} else if m.To == MakeSquare(2, 0) { // WQ
			p.squares[MakeSquare(3, 0)] = WRook
			p.squares[MakeSquare(0, 0)] = Empty
		} else if m.To == MakeSquare(6, 7) { // BK
			p.squares[MakeSquare(5, 7)] = BRook
			p.squares[MakeSquare(7, 7)] = Empty
		} else if m.To == MakeSquare(2, 7) { // BQ
			p.squares[MakeSquare(3, 7)] = BRook
			p.squares[MakeSquare(0, 7)] = Empty
		}
	}

	// Update castling rights
	if pc == WKing {
		p.castle &^= CastleWK | CastleWQ
	} else if pc == BKing {
		p.castle &^= CastleBK | CastleBQ
	}
	if m.From == MakeSquare(0, 0) || m.To == MakeSquare(0, 0) {
		p.castle &^= CastleWQ
	}
	if m.From == MakeSquare(7, 0) || m.To == MakeSquare(7, 0) {
		p.castle &^= CastleWK
	}
	if m.From == MakeSquare(0, 7) || m.To == MakeSquare(0, 7) {
		p.castle &^= CastleBQ
	}
	if m.From == MakeSquare(7, 7) || m.To == MakeSquare(7, 7) {
		p.castle &^= CastleBK
	}

	// Update EP square
	p.ep = NoSquare
	if pc.Type() == Pawn {
		dr := m.To.Rank() - m.From.Rank()
		if dr == 2 {
			p.ep = MakeSquare(m.From.File(), m.From.Rank()+1)
		} else if dr == -2 {
			p.ep = MakeSquare(m.From.File(), m.From.Rank()-1)
		}
	}

	if pc.Type() == Pawn || u.captured != Empty {
		p.halfMove = 0
	} else {
		p.halfMove++
	}
	if p.turn == Black {
		p.fullMove++
	}
	p.turn = p.turn.Other()
	return u
}

func (p *Position) unapplyRaw(m Move, u undoState) {
	p.turn = p.turn.Other()
	p.castle = u.castle
	p.ep = u.ep
	p.halfMove = u.halfMove
	p.fullMove = u.fullMove
	if m.IsNull {
		return
	}
	p.squares[m.From] = u.movedPiece
	if m.IsEP {
		p.squares[m.To] = Empty
		p.squares[MakeSquare(m.To.File(), m.From.Rank())] = u.captured
	} else {
		p.squares[m.To] = u.captured
	}
	if m.IsCastle {
		if m.To == MakeSquare(6, 0) {
			p.squares[MakeSquare(7, 0)] = WRook
			p.squares[MakeSquare(5, 0)] = Empty
		} else if m.To == MakeSquare(2, 0) {
			p.squares[MakeSquare(0, 0)] = WRook
			p.squares[MakeSquare(3, 0)] = Empty
		} else if m.To == MakeSquare(6, 7) {
			p.squares[MakeSquare(7, 7)] = BRook
			p.squares[MakeSquare(5, 7)] = Empty
		} else if m.To == MakeSquare(2, 7) {
			p.squares[MakeSquare(0, 7)] = BRook
			p.squares[MakeSquare(3, 7)] = Empty
		}
	}
}

func (p *Position) pseudoLegalMoves() []Move {
	moves := make([]Move, 0, 40)
	us := p.turn
	them := us.Other()

	for sq := 0; sq < 64; sq++ {
		pc := p.squares[sq]
		if pc == Empty || pc.Color() != us {
			continue
		}
		from := Square(sq)
		f, r := from.File(), from.Rank()
		switch pc.Type() {
		case Pawn:
			dir := 1
			startRank := 1
			promoRank := 7
			if us == Black {
				dir = -1
				startRank = 6
				promoRank = 0
			}
			// Single push
			one := MakeSquare(f, r+dir)
			if one != NoSquare && p.squares[one] == Empty {
				if one.Rank() == promoRank {
					for _, pr := range []PieceType{Queen, Rook, Bishop, Knight} {
						moves = append(moves, Move{From: from, To: one, Promotion: pr})
					}
				} else {
					moves = append(moves, Move{From: from, To: one})
					if r == startRank {
						two := MakeSquare(f, r+2*dir)
						if two != NoSquare && p.squares[two] == Empty {
							moves = append(moves, Move{From: from, To: two})
						}
					}
				}
			}
			// Captures
			for _, df := range []int{-1, 1} {
				to := MakeSquare(f+df, r+dir)
				if to == NoSquare {
					continue
				}
				target := p.squares[to]
				if target != Empty && target.Color() == them {
					if to.Rank() == promoRank {
						for _, pr := range []PieceType{Queen, Rook, Bishop, Knight} {
							moves = append(moves, Move{From: from, To: to, Promotion: pr, IsCapture: true})
						}
					} else {
						moves = append(moves, Move{From: from, To: to, IsCapture: true})
					}
				} else if to == p.ep {
					moves = append(moves, Move{From: from, To: to, IsCapture: true, IsEP: true})
				}
			}

		case Knight:
			for _, d := range knightDirs {
				to := MakeSquare(f+d[0], r+d[1])
				if to == NoSquare {
					continue
				}
				target := p.squares[to]
				if target == Empty {
					moves = append(moves, Move{From: from, To: to})
				} else if target.Color() == them {
					moves = append(moves, Move{From: from, To: to, IsCapture: true})
				}
			}

		case Bishop, Rook, Queen:
			var dirs [][2]int
			if pc.Type() == Bishop {
				dirs = diagDirs
			} else if pc.Type() == Rook {
				dirs = orthoDirs
			} else {
				dirs = append(append([][2]int{}, diagDirs...), orthoDirs...)
			}
			for _, d := range dirs {
				nf, nr := f+d[0], r+d[1]
				for nf >= 0 && nf <= 7 && nr >= 0 && nr <= 7 {
					to := MakeSquare(nf, nr)
					target := p.squares[to]
					if target == Empty {
						moves = append(moves, Move{From: from, To: to})
					} else {
						if target.Color() == them {
							moves = append(moves, Move{From: from, To: to, IsCapture: true})
						}
						break
					}
					nf += d[0]
					nr += d[1]
				}
			}

		case King:
			for _, d := range kingDirs {
				to := MakeSquare(f+d[0], r+d[1])
				if to == NoSquare {
					continue
				}
				target := p.squares[to]
				if target == Empty {
					moves = append(moves, Move{From: from, To: to})
				} else if target.Color() == them {
					moves = append(moves, Move{From: from, To: to, IsCapture: true})
				}
			}
			// Castling
			if us == White && from == MakeSquare(4, 0) && !p.IsSquareAttacked(from, them) {
				if p.castle&CastleWK != 0 &&
					p.squares[MakeSquare(5, 0)] == Empty &&
					p.squares[MakeSquare(6, 0)] == Empty &&
					p.squares[MakeSquare(7, 0)] == WRook &&
					!p.IsSquareAttacked(MakeSquare(5, 0), them) &&
					!p.IsSquareAttacked(MakeSquare(6, 0), them) {
					moves = append(moves, Move{From: from, To: MakeSquare(6, 0), IsCastle: true})
				}
				if p.castle&CastleWQ != 0 &&
					p.squares[MakeSquare(3, 0)] == Empty &&
					p.squares[MakeSquare(2, 0)] == Empty &&
					p.squares[MakeSquare(1, 0)] == Empty &&
					p.squares[MakeSquare(0, 0)] == WRook &&
					!p.IsSquareAttacked(MakeSquare(3, 0), them) &&
					!p.IsSquareAttacked(MakeSquare(2, 0), them) {
					moves = append(moves, Move{From: from, To: MakeSquare(2, 0), IsCastle: true})
				}
			} else if us == Black && from == MakeSquare(4, 7) && !p.IsSquareAttacked(from, them) {
				if p.castle&CastleBK != 0 &&
					p.squares[MakeSquare(5, 7)] == Empty &&
					p.squares[MakeSquare(6, 7)] == Empty &&
					p.squares[MakeSquare(7, 7)] == BRook &&
					!p.IsSquareAttacked(MakeSquare(5, 7), them) &&
					!p.IsSquareAttacked(MakeSquare(6, 7), them) {
					moves = append(moves, Move{From: from, To: MakeSquare(6, 7), IsCastle: true})
				}
				if p.castle&CastleBQ != 0 &&
					p.squares[MakeSquare(3, 7)] == Empty &&
					p.squares[MakeSquare(2, 7)] == Empty &&
					p.squares[MakeSquare(1, 7)] == Empty &&
					p.squares[MakeSquare(0, 7)] == BRook &&
					!p.IsSquareAttacked(MakeSquare(3, 7), them) &&
					!p.IsSquareAttacked(MakeSquare(2, 7), them) {
					moves = append(moves, Move{From: from, To: MakeSquare(2, 7), IsCastle: true})
				}
			}
		}
	}
	return moves
}

// LegalMoves returns all legal moves from the current position.
func (p *Position) LegalMoves() []Move {
	pseudo := p.pseudoLegalMoves()
	legal := make([]Move, 0, len(pseudo))
	us := p.turn
	for _, m := range pseudo {
		u := p.applyRaw(m)
		if !p.InCheck(us) {
			legal = append(legal, m)
		}
		p.unapplyRaw(m, u)
	}
	return legal
}

// LegalDests returns a slice of legal destination squares from the given origin square.
func (p *Position) LegalDests(from Square) []Square {
	seen := make(map[Square]bool)
	var dests []Square
	for _, m := range p.LegalMoves() {
		if m.From == from && !seen[m.To] {
			seen[m.To] = true
			dests = append(dests, m.To)
		}
	}
	return dests
}

func (p *Position) ApplyMove(m Move) {
	u := p.applyRaw(m)
	p.history = append(p.history, undoEntry{move: m, undo: u})
}

func (p *Position) ApplyNullMove() {
	m := Move{IsNull: true}
	p.ApplyMove(m)
}

func (p *Position) UndoMove() (Move, bool) {
	if len(p.history) == 0 {
		return Move{}, false
	}
	last := p.history[len(p.history)-1]
	p.history = p.history[:len(p.history)-1]
	p.unapplyRaw(last.move, last.undo)
	return last.move, true
}

func (p *Position) IsCheckmate() bool {
	return p.TurnInCheck() && len(p.LegalMoves()) == 0
}

func (p *Position) IsStalemate() bool {
	return !p.TurnInCheck() && len(p.LegalMoves()) == 0
}

func (p *Position) IsGameOver() bool {
	return len(p.LegalMoves()) == 0 || p.halfMove >= 100 || p.IsInsufficientMaterial()
}

func (p *Position) IsInsufficientMaterial() bool {
	var minors []Piece
	for sq := 0; sq < 64; sq++ {
		pc := p.squares[sq]
		if pc == Empty || pc.Type() == King {
			continue
		}
		if pc.Type() == Pawn || pc.Type() == Rook || pc.Type() == Queen {
			return false
		}
		minors = append(minors, pc)
	}
	return len(minors) <= 1
}

func pieceTypeSANChar(pt PieceType) string {
	switch pt {
	case Knight:
		return "N"
	case Bishop:
		return "B"
	case Rook:
		return "R"
	case Queen:
		return "Q"
	case King:
		return "K"
	default:
		return ""
	}
}

// LocalizeSAN converts standard English SAN (e.g. Nf3) to Spanish SAN (Cf3) when locale is "es".
func LocalizeSAN(san string, locale string) string {
	if locale != "es" || san == "" || san == "--" || strings.HasPrefix(san, "O-") {
		return san
	}
	repl := func(b byte) string {
		switch b {
		case 'K':
			return "R"
		case 'Q':
			return "D"
		case 'R':
			return "T"
		case 'B':
			return "A"
		case 'N':
			return "C"
		default:
			return string(b)
		}
	}
	out := san
	if len(out) > 0 && strings.IndexByte("KQRBN", out[0]) >= 0 {
		out = repl(out[0]) + out[1:]
	}
	if idx := strings.IndexByte(out, '='); idx >= 0 && idx+1 < len(out) && strings.IndexByte("QRBN", out[idx+1]) >= 0 {
		out = out[:idx+1] + repl(out[idx+1]) + out[idx+2:]
	}
	return out
}

// FormatSAN returns the canonical English SAN for a legal move in the current position.
func (p *Position) FormatSAN(m Move) string {
	if m.IsNull {
		return "--"
	}
	var sb strings.Builder
	if m.IsCastle {
		if m.To.File() == 6 {
			sb.WriteString("O-O")
		} else {
			sb.WriteString("O-O-O")
		}
	} else {
		pc := p.squares[m.From]
		if pc.Type() == Pawn {
			if m.IsCapture {
				sb.WriteByte(byte('a' + m.From.File()))
				sb.WriteByte('x')
			}
			sb.WriteString(m.To.String())
			if m.Promotion != NoPiece {
				sb.WriteByte('=')
				sb.WriteString(pieceTypeSANChar(m.Promotion))
			}
		} else {
			sb.WriteString(pieceTypeSANChar(pc.Type()))
			// Disambiguation
			needFile, needRank := false, false
			ambig := false
			for _, other := range p.LegalMoves() {
				if other.From == m.From || other.To != m.To {
					continue
				}
				if p.squares[other.From] == pc {
					ambig = true
					if other.From.File() == m.From.File() {
						needRank = true
					}
					if other.From.Rank() == m.From.Rank() {
						needFile = true
					}
				}
			}
			if ambig {
				if !needFile && !needRank {
					sb.WriteByte(byte('a' + m.From.File()))
				} else if needFile && !needRank {
					sb.WriteByte(byte('1' + m.From.Rank()))
				} else if !needFile && needRank {
					sb.WriteByte(byte('a' + m.From.File()))
				} else {
					sb.WriteByte(byte('a' + m.From.File()))
					sb.WriteByte(byte('1' + m.From.Rank()))
				}
			}
			if m.IsCapture {
				sb.WriteByte('x')
			}
			sb.WriteString(m.To.String())
		}
	}

	u := p.applyRaw(m)
	inChk := p.TurnInCheck()
	hasLegal := len(p.LegalMoves()) > 0
	p.unapplyRaw(m, u)
	if inChk {
		if !hasLegal {
			sb.WriteByte('#')
		} else {
			sb.WriteByte('+')
		}
	}
	return sb.String()
}

// ParseUCI resolves a UCI string like "e2e4" or "e7e8q" against legal moves.
func (p *Position) ParseUCI(uci string) (Move, bool) {
	u := strings.ToLower(strings.TrimSpace(uci))
	if u == "0000" || u == "--" {
		return Move{IsNull: true}, true
	}
	if len(u) < 4 {
		return Move{}, false
	}
	from := ParseSquare(u[0:2])
	to := ParseSquare(u[2:4])
	if from == NoSquare || to == NoSquare {
		return Move{}, false
	}
	promo := NoPiece
	if len(u) >= 5 {
		switch u[4] {
		case 'q':
			promo = Queen
		case 'r':
			promo = Rook
		case 'b':
			promo = Bishop
		case 'n':
			promo = Knight
		}
	}
	for _, m := range p.LegalMoves() {
		if m.From == from && m.To == to {
			if m.Promotion == promo || (promo == NoPiece && m.Promotion == Queen) {
				return m, true
			}
		}
	}
	return Move{}, false
}

var (
	sanStripMarksRe = regexp.MustCompile(`[+#!?±∓⩲⩱∞=−]+$`)
	sanCoreParseRe  = regexp.MustCompile(`^([KQRBN])?([a-h])?([1-8])?x?([a-h][1-8])(?:=?([QRBNqrbn]))?$`)
	spanishPieceMap = map[byte]byte{'D': 'Q', 'T': 'R', 'A': 'B', 'C': 'N', 'R': 'K'}
	figurineRunes   = map[rune]byte{
		'\u2654': 'K', '\u2655': 'Q', '\u2656': 'R', '\u2657': 'B', '\u2658': 'N',
		'\u265A': 'K', '\u265B': 'Q', '\u265C': 'R', '\u265D': 'B', '\u265E': 'N',
	}
)

func normalizeSANInput(raw string, allowSpanish bool) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if mapped, ok := figurineRunes[runes[0]]; ok {
		s = string(mapped) + string(runes[1:])
	}
	if strings.HasPrefix(s, "0-0-0") {
		s = "O-O-O" + s[5:]
	} else if strings.HasPrefix(s, "0-0") {
		s = "O-O" + s[3:]
	}
	s = strings.TrimRight(s, "!?+#±∓⩲⩱∞−")
	s = strings.TrimSuffix(s, "+-")
	s = strings.TrimSuffix(s, "-+")
	if allowSpanish && len(s) >= 2 {
		if rep, ok := spanishPieceMap[s[0]]; ok && (strings.IndexByte("abcdefgh12345678x", s[1]) >= 0) {
			s = string(rep) + s[1:]
		}
		if idx := strings.IndexByte(s, '='); idx >= 0 && idx+1 < len(s) {
			if rep, ok := spanishPieceMap[s[idx+1]]; ok {
				s = s[:idx+1] + string(rep) + s[idx+2:]
			}
		}
	}
	// Keep promotion if present at end
	if !strings.Contains(s, "=") {
		s = sanStripMarksRe.ReplaceAllString(s, "")
	}
	return s
}

// ParseSANSloppy parses English, Spanish, or figurine SAN into a legal move.
func (p *Position) ParseSANSloppy(raw string) (Move, string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "--" || trimmed == "Z0" || trimmed == "0000" {
		return Move{IsNull: true}, "--", true
	}
	legal := p.LegalMoves()

	// Try exact canonical match first
	cleanTarget := strings.TrimRight(trimmed, "+#!?")
	for _, m := range legal {
		san := p.FormatSAN(m)
		if san == trimmed || strings.TrimRight(san, "+#") == cleanTarget {
			return m, san, true
		}
	}

	for _, allowSpanish := range []bool{false, true} {
		norm := normalizeSANInput(trimmed, allowSpanish)
		if norm == "O-O" || norm == "O-O-O" {
			targetFile := 6
			if norm == "O-O-O" {
				targetFile = 2
			}
			for _, m := range legal {
				if m.IsCastle && m.To.File() == targetFile {
					return m, p.FormatSAN(m), true
				}
			}
			continue
		}
		mm := sanCoreParseRe.FindStringSubmatch(norm)
		if len(mm) == 0 {
			continue
		}
		pt := Pawn
		if mm[1] != "" {
			switch mm[1] {
			case "K":
				pt = King
			case "Q":
				pt = Queen
			case "R":
				pt = Rook
			case "B":
				pt = Bishop
			case "N":
				pt = Knight
			}
		}
		fromFile := -1
		if mm[2] != "" {
			fromFile = int(mm[2][0] - 'a')
		}
		fromRank := -1
		if mm[3] != "" {
			fromRank = int(mm[3][0] - '1')
		}
		toSq := ParseSquare(mm[4])
		promo := NoPiece
		if mm[5] != "" {
			switch strings.ToUpper(mm[5]) {
			case "Q":
				promo = Queen
			case "R":
				promo = Rook
			case "B":
				promo = Bishop
			case "N":
				promo = Knight
			}
		}
		for _, m := range legal {
			if m.To != toSq {
				continue
			}
			if p.squares[m.From].Type() != pt {
				continue
			}
			if fromFile >= 0 && m.From.File() != fromFile {
				continue
			}
			if fromRank >= 0 && m.From.Rank() != fromRank {
				continue
			}
			if promo != NoPiece && m.Promotion != promo {
				continue
			}
			if promo == NoPiece && m.Promotion != NoPiece {
				if m.Promotion != Queen {
					continue
				}
			}
			return m, p.FormatSAN(m), true
		}
	}
	return Move{}, "", false
}
