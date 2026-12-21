package trainer

import (
	"fmt"
	"strings"

	"mistudy-pc/internal/chess"
	"mistudy-pc/internal/data"
	"mistudy-pc/internal/engine"
)

// AuditFinding describes one deviation between a played PGN game and the user's repertoire.
type AuditFinding struct {
	GameTitle     string
	Ply           int
	MoveNum       int
	Side          string // "own" | "opponent"
	FENBefore     string
	PlayedSAN     string
	ExpectedSANs  []string
	StudyTitle    string
	Verdict       string // "", "error", "inaccuracy", "ok"
	VerdictLabel  string
	EvalDiffPawns float64
}

// RunRepertoireAudit compares played games against selected studies by NormFEN4.
func RunRepertoireAudit(st *data.Store, selectedStudies []data.Study, side string, gamesPGN string) []AuditFinding {
	repMoves := map[string][]string{}
	repStudy := map[string]string{}

	targetColor := chess.White
	if side == "black" {
		targetColor = chess.Black
	}

	for _, study := range selectedStudies {
		trees, _, err := st.LoadOrBuildStudyTrees(study)
		if err != nil {
			continue
		}
		for i := range trees {
			chess.EnsureChapterValidated(trees, i)
			tr := trees[i]
			pos, err := chess.NewPositionFromFEN(tr.StartFEN())
			if err != nil {
				continue
			}
			var walk func(nodes []*chess.MoveNode)
			walk = func(nodes []*chess.MoveNode) {
				fenKey := chess.NormFEN4(pos.FEN())
				for _, n := range nodes {
					if n == nil || n.Move == "" || n.Move == "--" {
						continue
					}
					if pos.Turn() == targetColor {
						exists := false
						for _, ex := range repMoves[fenKey] {
							if ex == n.Move {
								exists = true
								break
							}
						}
						if !exists {
							repMoves[fenKey] = append(repMoves[fenKey], n.Move)
							repStudy[fenKey] = study.Title
						}
					}
					if mv, _, ok := pos.ParseSANSloppy(n.Move); ok {
						pos.ApplyMove(mv)
						walk(n.Children)
						pos.UndoMove()
					}
				}
			}
			walk(tr.Root)
		}
	}

	gameTrees := chess.ParsePGNToTreesRobust(gamesPGN)
	var findings []AuditFinding

	for gi := range gameTrees {
		chess.EnsureChapterValidated(gameTrees, gi)
		tr := gameTrees[gi]
		gameTitle := tr.DisplayName(gi)
		pos, err := chess.NewPositionFromFEN(tr.StartFEN())
		if err != nil {
			continue
		}
		nodes := tr.Root
		ply := 0
		for len(nodes) > 0 && nodes[0] != nil {
			n := nodes[0]
			if n.Move == "--" {
				pos.ApplyNullMove()
				nodes = n.Children
				ply++
				continue
			}
			fenBefore := pos.FEN()
			fenKey := chess.NormFEN4(fenBefore)
			expected := repMoves[fenKey]
			if pos.Turn() == targetColor && len(expected) > 0 {
				inRep := false
				for _, e := range expected {
					if e == n.Move {
						inRep = true
						break
					}
				}
				if !inRep {
					findings = append(findings, AuditFinding{
						GameTitle:    gameTitle,
						Ply:          ply,
						MoveNum:      pos.FullMove(),
						Side:         "own",
						FENBefore:    fenBefore,
						PlayedSAN:    n.Move,
						ExpectedSANs: expected,
						StudyTitle:   repStudy[fenKey],
					})
					break // report first own deviation per game
				}
			}
			if mv, _, ok := pos.ParseSANSloppy(n.Move); ok {
				pos.ApplyMove(mv)
				nodes = n.Children
				ply++
			} else {
				break
			}
		}
	}
	return findings
}

// EvaluateAuditFindingsWithStockfish classifies each deviation offline via UCI.
func EvaluateAuditFindingsWithStockfish(cli *engine.Client, findings []AuditFinding, depth int, onProgress func(int, int)) []AuditFinding {
	if cli == nil {
		return findings
	}
	if depth <= 0 {
		depth = 10
	}
	out := make([]AuditFinding, len(findings))
	copy(out, findings)

	for i := range out {
		if onProgress != nil {
			onProgress(i+1, len(out))
		}
		posBefore, err := chess.NewPositionFromFEN(out[i].FENBefore)
		if err != nil {
			continue
		}
		baseEval, err := cli.Evaluate(out[i].FENBefore, depth, 0, nil)
		if err != nil {
			continue
		}
		mv, _, ok := posBefore.ParseSANSloppy(out[i].PlayedSAN)
		if !ok {
			continue
		}
		posBefore.ApplyMove(mv)
		afterEval, err := cli.Evaluate(posBefore.FEN(), depth, 0, nil)
		if err != nil {
			continue
		}
		// After our move, engine reports opponent's score; negate to our perspective.
		diffCP := baseEval.ScoreCP - (-afterEval.ScoreCP)
		if diffCP < 0 {
			diffCP = 0
		}
		diffPawns := float64(diffCP) / 100.0
		out[i].EvalDiffPawns = diffPawns
		switch {
		case diffPawns > 1.0:
			out[i].Verdict = "error"
			out[i].VerdictLabel = fmt.Sprintf("🔴 Error grave (%.2f)", diffPawns)
		case diffPawns >= 0.45:
			out[i].Verdict = "inaccuracy"
			out[i].VerdictLabel = fmt.Sprintf("🟠 Imprecisión (%.2f)", diffPawns)
		default:
			out[i].Verdict = "ok"
			out[i].VerdictLabel = fmt.Sprintf("🟢 Alternativa jugable (%.2f)", diffPawns)
		}
	}
	return out
}

func (f AuditFinding) ExpectedLabel() string {
	return strings.Join(f.ExpectedSANs, " / ")
}
