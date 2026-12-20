package beancount

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(b testing.TB) string {
	path := filepath.Join(b.TempDir(), "index.bean")
	var buf strings.Builder
	buf.WriteString("2020-01-01 open Assets:Cash CNY\n2020-01-01 open Expenses:Food CNY\n")
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&buf, "2025-01-%02d * \"test %d\"\n  Expenses:Food  10.00 CNY\n  Assets:Cash  -10.00 CNY\n", i%28+1, i)
	}
	if err := os.WriteFile(path, []byte(buf.String()), 0600); err != nil {
		b.Fatal(err)
	}
	return path
}

const aggregate = "SELECT account, sum(number) GROUP BY account"

func bench(b *testing.B, e QueryEngine) {
	path := fixture(b)
	run := func() {
		rows, err := e.QueryCSV(context.Background(), path, aggregate)
		if err != nil || len(rows) != 2 {
			b.Fatalf("%v rows=%d", err, len(rows))
		}
	}
	run()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		run()
	}
}
func BenchmarkCLI(b *testing.B) { bench(b, CmdEngine{}) }

func BenchmarkWorker(b *testing.B) { w := NewWorker(); defer w.Close(); bench(b, w) }
func TestWorkerRefresh(t *testing.T) {
	w := NewWorker()
	defer w.Close()
	path := fixture(t)
	want, err := (CmdEngine{}).QueryCSV(t.Context(), path, aggregate)
	if err != nil {
		t.Skip(err)
	}
	raw, ok := w.query(t.Context(), path, aggregate)
	if !ok {
		t.Fatal("worker unavailable")
	}
	rows, err := parseCSV(raw)
	if err != nil || fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Fatal(rows, want, err)
	}
	if err := os.WriteFile(path, []byte("2020-01-01 open Assets:Cash CNY\n"), 0600); err != nil {
		t.Fatal(err)
	}
	next, ok := w.query(t.Context(), path, aggregate)
	if !ok || next == raw {
		t.Fatal("stale result")
	}
}

func BenchmarkWorkerDistinct(b *testing.B) {
	w := NewWorker()
	defer w.Close()
	path := fixture(b)
	if _, ok := w.query(b.Context(), path, aggregate); !ok {
		b.Fatal("worker unavailable")
	}
	benchDistinct(b, w, path)
}
func BenchmarkCLIDistinct(b *testing.B) { benchDistinct(b, CmdEngine{}, fixture(b)) }
func benchDistinct(b *testing.B, w QueryEngine, path string) {
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows, err := w.QueryCSV(b.Context(), path, fmt.Sprintf("SELECT account, sum(number) WHERE date >= 2025-01-%02d GROUP BY account", i%28+1))
		if err != nil || len(rows) != 2 {
			b.Fatal(err, len(rows))
		}
	}
}

func parallelQueries(b *testing.B, e QueryEngine) {
	path := fixture(b)
	if _, err := e.QueryCSV(b.Context(), path, aggregate); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			rows, err := e.QueryCSV(b.Context(), path, aggregate)
			if err != nil || len(rows) != 2 {
				b.Error("invalid response", err)
			}
		}
	})
}
func BenchmarkCLIParallel(b *testing.B)    { parallelQueries(b, CmdEngine{}) }
func BenchmarkWorkerParallel(b *testing.B) { w := NewWorker(); defer w.Close(); parallelQueries(b, w) }
