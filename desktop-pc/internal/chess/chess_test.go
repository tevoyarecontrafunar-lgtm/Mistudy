package chess

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestLegalMovesAndSpecials(t *testing.T) {
	pos := NewPosition()
	if got := len(pos.LegalMoves()); got != 20 {
		t.Fatalf("expected 20 initial moves, got %d", got)
	}

	// Scholar's mate
	for _, san := range []string{"e4", "e5", "Qh5", "Nc6", "Bc4", "Nf6", "Qxf7#"} {
		mv, got, ok := pos.ParseSANSloppy(san)
		if !ok {
			t.Fatalf("failed parsing move %s", san)
		}
		if san == "Qxf7#" && got != "Qxf7#" {
			t.Fatalf("expected Qxf7#, got %s", got)
		}
		pos.ApplyMove(mv)
	}
	if !pos.IsCheckmate() {
		t.Fatal("expected checkmate")
	}

	// Spanish SAN + en passant + castling
	p2 := NewPosition()
	for _, san := range []string{"e4", "e5", "Cf3", "Cc6", "Ab5", "a6", "Aa4", "Cf6", "0-0"} {
		mv, _, ok := p2.ParseSANSloppy(san)
		if !ok {
			t.Fatalf("failed Spanish/castle move %s", san)
		}
		p2.ApplyMove(mv)
	}
	if p2.PieceAt(MakeSquare(6, 0)) != WKing || p2.PieceAt(MakeSquare(5, 0)) != WRook {
		t.Fatalf("castling did not move king/rook properly: %s", p2.FEN())
	}

	// En passant
	epPos, err := NewPositionFromFEN("rnbqkbnr/ppp1pppp/8/3pP3/8/8/PPPP1PPP/RNBQKBNR w KQkq d6 0 2")
	if err != nil {
		t.Fatal(err)
	}
	mv, got, ok := epPos.ParseSANSloppy("exd6")
	if !ok || !mv.IsEP {
		t.Fatalf("expected en passant exd6, got %v %s %v", ok, got, mv.IsEP)
	}
	epPos.ApplyMove(mv)
	if epPos.PieceAt(MakeSquare(3, 4)) != Empty {
		t.Fatal("captured en passant pawn should be removed")
	}
}

func TestJSStringHashCompatibility(t *testing.T) {
	// Verified directly in Node.js against elixir-server/assets/js/modules/hash.js
	got1 := JSStringHash("1. e4 e5white") + 3
	if got1 != 1065 {
		t.Fatalf("expected 1065 for test1, got %d", got1)
	}
	got2 := JSStringHash("[Event \"Test\"]\n1. d4 d5black") + 3
	if got2 != 1922 {
		t.Fatalf("expected 1922 for test2, got %d", got2)
	}
}

func TestPGNV52UniversalParsingAndStress(t *testing.T) {
	sample := `[Event "Italiana v5"]
[FEN "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"]
1. e4! { [%cal Ge2e4,Re2d3] [%csl Ye4] Primera jugada } e5 2. Cf3+- (2. Ac4? { dudosa }) Cc6 3. Ab5 ± *

[Event "Solo Notas"]
{ Este capitulo no tiene jugadas, solo lectura. } *

[Event "Nula"]
1. e4 -- 2. d4 *

[Event "FEN Roto"]
[FEN "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKB12 w KQkq - 0 1"]
1. e4 e5 *
`
	trees := ParsePGNToTreesRobust(sample)
	if len(trees) != 4 {
		t.Fatalf("expected 4 chapters, got %d", len(trees))
	}
	for i := range trees {
		EnsureChapterValidated(trees, i)
	}
	if len(trees[0].Root) == 0 || trees[0].Root[0].Move != "e4" {
		t.Fatalf("unexpected first move: %+v", trees[0].Root)
	}
	if !trees[0].Root[0].HasKeyAnnotation() {
		t.Fatal("expected e4 to be detected as key move")
	}
	if len(trees[1].Root) != 0 || len(trees[1].Comments) == 0 {
		t.Fatalf("expected notes-only chapter, got root=%d comments=%d", len(trees[1].Root), len(trees[1].Comments))
	}
	if len(trees[2].Root) == 0 || trees[2].Root[0].Children[0].Move != "--" {
		t.Fatalf("expected null move preserved")
	}
	if roundTrip := SerializeChapterToPGN(trees[0]); !strings.Contains(roundTrip, "[%cal Ge2e4,Re2d3]") {
		t.Fatalf("serialized PGN lost arrows: %s", roundTrip)
	}

	// Stress test: 700 chapters < 1s
	var sb strings.Builder
	for i := 0; i < 700; i++ {
		fmt.Fprintf(&sb, "[Event \"Cap %d\"]\n1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 4. Ba4 Nf6 5. O-O Be7 *\n\n", i+1)
	}
	start := time.Now()
	big := ParsePGNToTreesRobust(sb.String())
	elapsed := time.Since(start)
	if len(big) != 700 {
		t.Fatalf("expected 700 chapters, got %d", len(big))
	}
	if elapsed > time.Second {
		t.Fatalf("stage-1 parsing 700 chapters took too long: %v", elapsed)
	}
}
