// Package diagnostics records structured runtime events for LLM generation,
// world refresh, distillation, and body sync, and exports DiagnosticReport JSON.
package diagnostics

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"frthink/internal/core/models"
)

const maxEvents = 500

// Recorder stores recent DiagnosticEvent entries in memory and optionally
// mirrors them to a local JSON file.
type Recorder struct {
	mu       sync.Mutex
	writeMu  sync.Mutex
	events   []models.DiagnosticEvent
	filePath string
}

// NewRecorder creates a Recorder. If filePath is non-empty, existing events are
// loaded on creation and new events are persisted atomically.
func NewRecorder(filePath string) *Recorder {
	r := &Recorder{
		events:   make([]models.DiagnosticEvent, 0, 64),
		filePath: filePath,
	}
	if filePath != "" {
		r.loadExisting()
	}
	return r
}

func (r *Recorder) loadExisting() {
	raw, err := os.ReadFile(r.filePath)
	if err != nil {
		return
	}
	var report models.DiagnosticReport
	if err := json.Unmarshal(raw, &report); err == nil && len(report.Events) > 0 {
		if len(report.Events) > maxEvents {
			report.Events = report.Events[len(report.Events)-maxEvents:]
		}
		r.events = append(r.events, report.Events...)
	}
}

// Record appends one DiagnosticEvent, capping the ring buffer at maxEvents.
func (r *Recorder) Record(ev models.DiagnosticEvent) {
	if ev.Timestamp == 0 {
		ev.Timestamp = time.Now().UnixMilli()
	}
	r.mu.Lock()
	r.events = append(r.events, ev)
	if len(r.events) > maxEvents {
		r.events = append([]models.DiagnosticEvent(nil), r.events[len(r.events)-maxEvents:]...)
	}
	snapshot := append([]models.DiagnosticEvent(nil), r.events...)
	path := r.filePath
	r.mu.Unlock()

	if path != "" {
		r.writeMu.Lock()
		defer r.writeMu.Unlock()
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		report := models.DiagnosticReport{
			Format:      models.DiagnosticReportFormat,
			Platform:    runtime.GOOS + "/" + runtime.GOARCH,
			GeneratedAt: time.Now().UnixMilli(),
			Events:      snapshot,
		}
		if data, err := json.MarshalIndent(report, "", "  "); err == nil {
			tmp := path + ".tmp"
			if os.WriteFile(tmp, data, 0o600) == nil {
				_ = os.Rename(tmp, path)
			}
		}
	}
}

// Events returns a copy of the recorded events in chronological order.
func (r *Recorder) Events() []models.DiagnosticEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]models.DiagnosticEvent, len(r.events))
	copy(out, r.events)
	return out
}

// Clear removes all recorded events.
func (r *Recorder) Clear() {
	r.mu.Lock()
	r.events = r.events[:0]
	path := r.filePath
	r.mu.Unlock()
	if path != "" {
		r.writeMu.Lock()
		defer r.writeMu.Unlock()
		_ = os.Remove(path)
	}
}

// BuildReport constructs a DiagnosticReport ready for export as Frthink-Diagnostics-<stamp>.json.
func (r *Recorder) BuildReport(appVersion string) models.DiagnosticReport {
	return models.DiagnosticReport{
		Format:      models.DiagnosticReportFormat,
		AppVersion:  appVersion,
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
		GeneratedAt: time.Now().UnixMilli(),
		Events:      r.Events(),
	}
}

// ExportJSON serializes BuildReport as indented UTF-8 JSON.
func (r *Recorder) ExportJSON(appVersion string) ([]byte, error) {
	return json.MarshalIndent(r.BuildReport(appVersion), "", "  ")
}
