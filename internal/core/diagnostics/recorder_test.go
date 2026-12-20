package diagnostics

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"frthink/internal/core/models"
)

func TestRecorderRingBufferAndExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "task-diagnostics.json")
	rec := NewRecorder(path)

	for i := range maxEvents + 25 {
		rec.Record(models.DiagnosticEvent{
			TaskRef:      "task-1",
			Operation:    "chat_stream",
			Stage:        "complete",
			Result:       "ok",
			InputTokens:  100 + i,
			OutputTokens: 50,
			ElapsedMs:    120,
			Streaming:    true,
		})
	}

	events := rec.Events()
	if got := rec.Count(); got != len(events) {
		t.Fatalf("Count = %d, want %d", got, len(events))
	}
	if len(events) != maxEvents {
		t.Fatalf("expected %d capped events, got %d", maxEvents, len(events))
	}
	if events[0].InputTokens != 125 {
		t.Fatalf("expected oldest kept event InputTokens=125, got %d", events[0].InputTokens)
	}

	raw, err := rec.ExportJSON("0.5.46")
	if err != nil {
		t.Fatalf("ExportJSON failed: %v", err)
	}
	var report models.DiagnosticReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if report.Format != models.DiagnosticReportFormat {
		t.Fatalf("unexpected format %q", report.Format)
	}
	if report.AppVersion != "0.5.46" || len(report.Events) != maxEvents {
		t.Fatalf("unexpected report header/events: version=%q len=%d", report.AppVersion, len(report.Events))
	}

	rec.Flush()
	rawDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawDisk, []byte("\n")) {
		t.Fatalf("persisted diagnostics are not compact JSON: %s", rawDisk[:80])
	}
	rec.Close()
	rec.Close()

	// Reload from disk into a fresh Recorder.
	reloaded := NewRecorder(path)
	defer reloaded.Close()
	if len(reloaded.Events()) != maxEvents {
		t.Fatalf("expected %d reloaded events, got %d", maxEvents, len(reloaded.Events()))
	}
}

func TestRecorderCountDoesNotAllocate(t *testing.T) {
	rec := NewRecorder("")
	defer rec.Close()
	rec.Record(models.DiagnosticEvent{Operation: "test"})
	if got := rec.Count(); got != 1 {
		t.Fatalf("Count = %d, want 1", got)
	}
	allocs := testing.AllocsPerRun(100, func() {
		if rec.Count() != 1 {
			t.Fatal("unexpected count")
		}
	})
	if allocs != 0 {
		t.Fatalf("Count allocated %.1f times per call", allocs)
	}
}

func TestRecorderClearWinsOverQueuedRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "task-diagnostics.json")
	rec := NewRecorder(path)
	defer rec.Close()
	for i := range 100 {
		rec.Record(models.DiagnosticEvent{TaskRef: "queued", InputTokens: i})
	}
	rec.Clear()
	rec.Record(models.DiagnosticEvent{TaskRef: "after-clear"})
	rec.Flush()

	reloaded := NewRecorder(path)
	defer reloaded.Close()
	events := reloaded.Events()
	if len(events) != 1 || events[0].TaskRef != "after-clear" {
		t.Fatalf("reloaded events = %+v", events)
	}

	rec.Clear()
	rec.Flush()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cleared diagnostics file still exists: %v", err)
	}
}

func TestRecorderConcurrentRecordClearFlushClose(t *testing.T) {
	path := filepath.Join(t.TempDir(), "task-diagnostics.json")
	rec := NewRecorder(path)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for i := range 100 {
				rec.Record(models.DiagnosticEvent{
					TaskRef:      "worker",
					InputTokens:  i,
					OutputTokens: i,
				})
			}
		})
	}
	for range 2 {
		wg.Go(func() {
			for range 40 {
				rec.Flush()
			}
		})
	}
	wg.Go(func() {
		for range 10 {
			rec.Clear()
		}
	})
	wg.Wait()
	rec.Flush()
	want := rec.Events()
	if got := rec.Count(); got != len(want) {
		t.Fatalf("Count = %d, len(Events) = %d", got, len(want))
	}

	var closeWG sync.WaitGroup
	var closes atomic.Int32
	for range 4 {
		closeWG.Go(func() {
			rec.Close()
			closes.Add(1)
		})
	}
	closeWG.Wait()
	if closes.Load() != 4 {
		t.Fatalf("Close calls = %d, want 4", closes.Load())
	}

	reloaded := NewRecorder(path)
	defer reloaded.Close()
	got := reloaded.Events()
	if !slices.Equal(want, got) {
		t.Fatalf("reloaded %d events, want %d", len(got), len(want))
	}
}
