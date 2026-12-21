package engine

import (
	"testing"

	"mistudy-pc/internal/chess"
)

func TestUCIClientWithLocalStockfish(t *testing.T) {
	cli, err := NewClient(t.TempDir(), "", 1, 2000)
	if err != nil {
		t.Skipf("stockfish not available in environment: %v", err)
	}
	defer cli.Close()

	res, err := cli.Evaluate(chess.StartFEN, 8, 0, nil)
	if err != nil {
		t.Fatalf("Evaluate failed: %v", err)
	}
	if !res.Done || len(res.BestMove) < 4 {
		t.Fatalf("expected valid bestmove, got %+v", res)
	}
	if res.Depth < 1 {
		t.Fatalf("expected positive depth, got %+v", res)
	}
}
