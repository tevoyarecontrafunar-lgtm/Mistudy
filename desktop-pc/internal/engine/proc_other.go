//go:build !windows

package engine

import (
	"os"
	"os/exec"
)

func configureCmdNoWindow(_ *exec.Cmd) {}

func resolveDefaultEngineBinary(_ string) (string, error) {
	for _, cand := range []string{"/usr/games/stockfish", "/usr/bin/stockfish", "stockfish"} {
		if p, err := exec.LookPath(cand); err == nil {
			return p, nil
		}
	}
	return "", os.ErrNotExist
}
