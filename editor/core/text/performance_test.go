package text_test

import (
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/wheregrassdreams/tarn/editor/core/text"
)

// BenchmarkApply10MiB measures the edit hot path without materializing Text()
// snapshots. The p50/p99 metrics are from per-operation wall-clock samples;
// ns/op and allocs/op/bytes/op come from testing.B.
func BenchmarkApply10MiB(b *testing.B) {
	source := strings.Repeat("0123456789abcdef", (10<<20)/16)
	session, err := text.NewSession(source)
	if err != nil {
		b.Fatal(err)
	}
	const insertion = "x"
	start := text.Offset(len(source) / 2)
	samples := make([]int64, 0, min(b.N, 512))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		began := time.Now()
		at := start + text.Offset(i)
		state := session.Snapshot()
		tx := state.Transaction()
		tx.Replace(text.Range{From: at, To: at}, insertion)
		tx.SetSelection(text.Cursor(at + 1))
		if _, err := session.Apply(tx); err != nil {
			b.Fatal(err)
		}
		elapsed := time.Since(began).Nanoseconds()
		if len(samples) < cap(samples) {
			samples = append(samples, elapsed)
		}
	}
	b.StopTimer()
	if len(samples) > 0 {
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		b.ReportMetric(float64(samples[(len(samples)-1)/2]), "p50-ns/op")
		b.ReportMetric(float64(samples[(len(samples)-1)*99/100]), "p99-ns/op")
	}
}

// BenchmarkEditThenGraphemeNavigation10MiB exercises the post-edit UI path:
// one local transaction followed immediately by next/previous-caret queries.
// Undo restores the source while advancing the revision, so every query sees a
// fresh immutable buffer version as it does after consecutive keystrokes.
func BenchmarkEditThenGraphemeNavigation10MiB(b *testing.B) {
	source := strings.Repeat("0123456789abcdef", (10<<20)/16)
	session, err := text.NewSession(source)
	if err != nil {
		b.Fatal(err)
	}
	start := text.Offset(len(source) / 2)
	samples := make([]int64, 0, min(b.N, 512))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		began := time.Now()
		state := session.Snapshot()
		at := start + text.Offset(i%1024)
		tx := state.Transaction()
		tx.Replace(text.Range{From: at, To: at}, "x")
		tx.SetSelection(text.Cursor(at + 1))
		if _, err := session.Apply(tx); err != nil {
			b.Fatal(err)
		}
		view := session.Snapshot().View()
		next := view.NextGrapheme(at + 1)
		previous := view.PreviousGrapheme(next)
		if previous != at+1 {
			b.Fatalf("navigation returned previous=%d, want %d", previous, at+1)
		}
		if _, ok := session.Undo(); !ok {
			b.Fatal("undo failed to restore benchmark source")
		}
		elapsed := time.Since(began).Nanoseconds()
		if len(samples) < cap(samples) {
			samples = append(samples, elapsed)
		}
	}
	b.StopTimer()
	if len(samples) > 0 {
		sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
		b.ReportMetric(float64(samples[(len(samples)-1)/2]), "p50-ns/op")
		b.ReportMetric(float64(samples[(len(samples)-1)*99/100]), "p99-ns/op")
	}
}
