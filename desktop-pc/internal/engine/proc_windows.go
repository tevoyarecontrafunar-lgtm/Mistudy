//go:build windows

package engine

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"mistudy-pc/assets"
)

func configureCmdNoWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000, // CREATE_NO_WINDOW
	}
}

func resolveDefaultEngineBinary(dataDir string) (string, error) {
	if len(assets.StockfishWin64GZ) == 0 {
		return "", os.ErrNotExist
	}
	engDir := filepath.Join(dataDir, "engine")
	if err := os.MkdirAll(engDir, 0o755); err != nil {
		return "", err
	}
	dest := filepath.Join(engDir, "stockfish-mistudy.exe")
	if info, err := os.Stat(dest); err == nil && info.Size() > 100*1024 {
		return dest, nil
	}
	gr, err := gzip.NewReader(bytes.NewReader(assets.StockfishWin64GZ))
	if err != nil {
		return "", err
	}
	defer gr.Close()
	tmp := dest + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, gr); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	_ = os.Rename(tmp, dest)
	return dest, nil
}
