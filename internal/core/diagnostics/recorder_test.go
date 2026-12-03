package diagnostics

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"frthink/internal/core/models"
)

func TestRecorderRingBufferAndExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "task-diagnostics.json")
	rec := NewRecorder(path)

	for i := 0; i < maxEvents+25; i++ {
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

	// Reload from disk into a fresh Recorder.
	reloaded := NewRecorder(path)
	if len(reloaded.Events()) != maxEvents {
		t.Fatalf("expected %d reloaded events, got %d", maxEvents, len(reloaded.Events()))
	}
}
