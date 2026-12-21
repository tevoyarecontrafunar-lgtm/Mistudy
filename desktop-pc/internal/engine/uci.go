package engine

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// EvalResult holds a parsed UCI evaluation line or final bestmove.
type EvalResult struct {
	Depth    int
	ScoreCP  int    // centipawns from side-to-move perspective
	IsMate   bool
	MateIn   int
	PV       string // space-separated UCI moves
	BestMove string
	Done     bool
}

// ScoreLabel formats the score from White's perspective given whose turn it is.
func (e EvalResult) ScoreLabel(blackToMove bool) string {
	sign := 1
	if blackToMove {
		sign = -1
	}
	if e.IsMate {
		m := e.MateIn * sign
		if m > 0 {
			return fmt.Sprintf("M+%d", m)
		}
		return fmt.Sprintf("M%d", m)
	}
	cp := float64(e.ScoreCP*sign) / 100.0
	return fmt.Sprintf("%+.2f", cp)
}

// WhiteWinProb maps centipawn score to [0..1] bar fill for White.
func (e EvalResult) WhiteWinProb(blackToMove bool) float64 {
	sign := 1.0
	if blackToMove {
		sign = -1.0
	}
	if e.IsMate {
		if float64(e.MateIn)*sign > 0 {
			return 0.98
		}
		return 0.02
	}
	cp := float64(e.ScoreCP) * sign
	// Smooth clamping around +/- 800 cp
	if cp >= 800 {
		return 0.96
	}
	if cp <= -800 {
		return 0.04
	}
	return 0.5 + (cp/1600.0)*0.92
}

// Client manages a single persistent UCI engine subprocess safely.
type Client struct {
	mu      sync.Mutex
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  *bufio.Scanner
	path    string
	threads int
	elo     int
	started bool
	closed  bool
	name    string
}

func NewClient(dataDir, customPath string, threads, elo int) (*Client, error) {
	binPath := strings.TrimSpace(customPath)
	if binPath == "" {
		p, err := resolveDefaultEngineBinary(dataDir)
		if err != nil {
			return nil, fmt.Errorf("stockfish not available: %w", err)
		}
		binPath = p
	}
	if threads < 1 {
		threads = 1
	}
	c := &Client{
		path:    binPath,
		threads: threads,
		elo:     elo,
	}
	if err := c.startLocked(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Client) Name() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.name
}

func (c *Client) Path() string {
	return c.path
}

func (c *Client) startLocked() error {
	cmd := exec.Command(c.path)
	configureCmdNoWindow(cmd)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	c.cmd = cmd
	c.stdin = stdin
	c.stdout = bufio.NewScanner(stdoutPipe)
	c.stdout.Buffer(make([]byte, 64*1024), 1024*1024)
	c.started = true
	c.closed = false

	_, _ = io.WriteString(c.stdin, "uci\n")
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) && c.stdout.Scan() {
		line := strings.TrimSpace(c.stdout.Text())
		if strings.HasPrefix(line, "id name ") {
			c.name = strings.TrimPrefix(line, "id name ")
		}
		if line == "uciok" {
			break
		}
	}
	_, _ = fmt.Fprintf(c.stdin, "setoption name Threads value %d\n", c.threads)
	_, _ = io.WriteString(c.stdin, "setoption name Hash value 32\n")
	if c.elo > 0 && c.elo < 2850 {
		skill := (c.elo - 800) * 20 / 2050
		if skill < 0 {
			skill = 0
		} else if skill > 20 {
			skill = 20
		}
		_, _ = fmt.Fprintf(c.stdin, "setoption name Skill Level value %d\n", skill)
		_, _ = io.WriteString(c.stdin, "setoption name UCI_LimitStrength value true\n")
		_, _ = fmt.Fprintf(c.stdin, "setoption name UCI_Elo value %d\n", c.elo)
	}
	_, _ = io.WriteString(c.stdin, "isready\n")
	for time.Now().Before(deadline) && c.stdout.Scan() {
		if strings.TrimSpace(c.stdout.Text()) == "readyok" {
			return nil
		}
	}
	return nil
}

func (c *Client) SetStrength(elo int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.elo = elo
	if !c.started || c.closed {
		return
	}
	if elo <= 0 || elo >= 2850 {
		_, _ = io.WriteString(c.stdin, "setoption name UCI_LimitStrength value false\n")
		_, _ = io.WriteString(c.stdin, "setoption name Skill Level value 20\n")
	} else {
		skill := (elo - 800) * 20 / 2050
		if skill < 0 {
			skill = 0
		} else if skill > 20 {
			skill = 20
		}
		_, _ = fmt.Fprintf(c.stdin, "setoption name Skill Level value %d\n", skill)
		_, _ = io.WriteString(c.stdin, "setoption name UCI_LimitStrength value true\n")
		_, _ = fmt.Fprintf(c.stdin, "setoption name UCI_Elo value %d\n", elo)
	}
	_, _ = io.WriteString(c.stdin, "isready\n")
	for c.stdout.Scan() {
		if strings.TrimSpace(c.stdout.Text()) == "readyok" {
			break
		}
	}
}

func (c *Client) Evaluate(fen string, depth int, movetimeMs int, onUpdate func(EvalResult)) (EvalResult, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.started || c.closed {
		return EvalResult{}, errors.New("engine closed")
	}
	_, _ = fmt.Fprintf(c.stdin, "position fen %s\n", fen)
	if movetimeMs > 0 {
		_, _ = fmt.Fprintf(c.stdin, "go movetime %d\n", movetimeMs)
	} else {
		if depth <= 0 {
			depth = 12
		}
		_, _ = fmt.Fprintf(c.stdin, "go depth %d\n", depth)
	}

	var latest EvalResult
	for c.stdout.Scan() {
		line := strings.TrimSpace(c.stdout.Text())
		if strings.HasPrefix(line, "info ") && strings.Contains(line, " score ") {
			res := parseInfoLine(line)
			if res.Depth >= latest.Depth {
				latest = res
				if onUpdate != nil {
					onUpdate(latest)
				}
			}
		} else if strings.HasPrefix(line, "bestmove ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				latest.BestMove = fields[1]
			}
			latest.Done = true
			if onUpdate != nil {
				onUpdate(latest)
			}
			return latest, nil
		}
	}
	if err := c.stdout.Err(); err != nil {
		return latest, err
	}
	return latest, errors.New("engine stream ended unexpectedly")
}

func parseInfoLine(line string) EvalResult {
	var res EvalResult
	fields := strings.Fields(line)
	for i := 0; i < len(fields); i++ {
		switch fields[i] {
		case "depth":
			if i+1 < len(fields) {
				res.Depth, _ = strconv.Atoi(fields[i+1])
				i++
			}
		case "score":
			if i+2 < len(fields) {
				kind := fields[i+1]
				val, _ := strconv.Atoi(fields[i+2])
				if kind == "cp" {
					res.ScoreCP = val
					res.IsMate = false
				} else if kind == "mate" {
					res.IsMate = true
					res.MateIn = val
				}
				i += 2
			}
		case "pv":
			if i+1 < len(fields) {
				res.PV = strings.Join(fields[i+1:], " ")
			}
			return res
		}
	}
	return res
}

func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || !c.started {
		return
	}
	c.closed = true
	_, _ = io.WriteString(c.stdin, "quit\n")
	_ = c.stdin.Close()
	if c.cmd != nil && c.cmd.Process != nil {
		done := make(chan struct{})
		go func() {
			_ = c.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
			_ = c.cmd.Process.Kill()
		}
	}
}
