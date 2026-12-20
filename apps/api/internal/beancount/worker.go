package beancount

import (
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed worker.py
var workerScript string

type Worker struct {
	CmdEngine
	gate   chan struct{}
	python string
	cmd    *exec.Cmd
	in     *json.Encoder
	out    *json.Decoder
}

func NewWorker() *Worker {
	python := os.Getenv("BEANLY_PYTHON")
	if python == "" {
		home, _ := os.UserHomeDir()
		python = filepath.Join(home, ".local", "share", "beanly", "beancount-venv", "Scripts", "python.exe")
		if _, err := os.Stat(python); err != nil {
			python = "python3"
		}
	}
	return &Worker{gate: make(chan struct{}, 1), python: python}
}

func (w *Worker) stop() {
	if w.cmd != nil {
		w.cmd.Process.Kill()
		w.cmd.Wait()
		w.cmd = nil
	}
}
func (w *Worker) Close() { w.gate <- struct{}{}; defer func() { <-w.gate }(); w.stop() }

func (w *Worker) start() error {
	cmd := exec.Command(w.python, "-u", "-c", workerScript)
	cmd.Env = envWithUTF8()
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	w.cmd = cmd
	w.in = json.NewEncoder(in)
	w.out = json.NewDecoder(out)
	return nil
}
func (w *Worker) query(ctx context.Context, path, q string) (string, bool) {
	select {
	case w.gate <- struct{}{}:
	case <-ctx.Done():
		return "", false
	}
	defer func() { <-w.gate }()
	if w.cmd == nil && w.start() != nil {
		return "", false
	}
	done := make(chan *string, 1)
	go func() {
		var result *string
		if w.in.Encode([]string{path, q}) == nil && w.out.Decode(&result) == nil {
			done <- result
		} else {
			done <- nil
		}
	}()
	select {
	case result := <-done:
		if result != nil {
			return *result, true
		}
		w.stop()
	case <-ctx.Done():
		w.stop()
		<-done
	case <-time.After(30 * time.Second):
		w.stop()
		<-done
	}
	return "", false
}
func (w *Worker) QueryCSV(ctx context.Context, path, q string) ([]Row, error) {
	if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(q)), "SELECT ") {
		if value, ok := w.query(ctx, path, q); ok {
			return parseCSV(value)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return w.CmdEngine.QueryCSV(ctx, path, q)
}
