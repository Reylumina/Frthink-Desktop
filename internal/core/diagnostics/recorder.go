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

// Recorder stores recent DiagnosticEvent entries in a bounded ring and
// coalesces background persistence to a local JSON file.
type Recorder struct {
	mu           sync.Mutex
	cond         *sync.Cond
	events       []models.DiagnosticEvent
	head         int
	count        int
	seq          uint64
	persistedSeq uint64
	filePath     string
	wake         chan struct{}
	done         chan struct{}
	closed       bool
}

// NewRecorder creates a Recorder. If filePath is non-empty, existing events are
// loaded on creation and later changes are persisted asynchronously in order.
func NewRecorder(filePath string) *Recorder {
	r := &Recorder{
		events:   make([]models.DiagnosticEvent, maxEvents),
		filePath: filePath,
		wake:     make(chan struct{}, 1),
		done:     make(chan struct{}),
	}
	r.cond = sync.NewCond(&r.mu)
	if filePath == "" {
		close(r.done)
		return r
	}
	r.loadExisting()
	go r.persistLoop()
	return r
}

func (r *Recorder) loadExisting() {
	raw, err := os.ReadFile(r.filePath)
	if err != nil {
		return
	}
	var report models.DiagnosticReport
	if err := json.Unmarshal(raw, &report); err != nil || len(report.Events) == 0 {
		return
	}
	events := report.Events
	if len(events) > maxEvents {
		events = events[len(events)-maxEvents:]
	}
	for _, event := range events {
		r.appendLocked(event)
	}
}

func (r *Recorder) appendLocked(event models.DiagnosticEvent) {
	if r.count < maxEvents {
		r.events[(r.head+r.count)%maxEvents] = event
		r.count++
		return
	}
	r.events[r.head] = event
	r.head = (r.head + 1) % maxEvents
}

func (r *Recorder) signalLocked() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Record appends one DiagnosticEvent, capping the ring buffer at maxEvents.
// Disk persistence is coalesced on the recorder goroutine.
func (r *Recorder) Record(event models.DiagnosticEvent) {
	if event.Timestamp == 0 {
		event.Timestamp = time.Now().UnixMilli()
	}
	r.mu.Lock()
	r.appendLocked(event)
	if !r.closed {
		r.seq++
		r.signalLocked()
	}
	r.mu.Unlock()
}

// Count reports how many events are currently retained without allocating.
func (r *Recorder) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.count
}

func (r *Recorder) copyEventsLocked() []models.DiagnosticEvent {
	out := make([]models.DiagnosticEvent, r.count)
	first := min(r.count, maxEvents-r.head)
	copy(out, r.events[r.head:r.head+first])
	if first < r.count {
		copy(out[first:], r.events[:r.count-first])
	}
	return out
}

// Events returns a copy of the recorded events in chronological order.
func (r *Recorder) Events() []models.DiagnosticEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.copyEventsLocked()
}

// Clear removes all recorded events.
func (r *Recorder) Clear() {
	r.mu.Lock()
	clear(r.events)
	r.head = 0
	r.count = 0
	if !r.closed {
		r.seq++
		r.signalLocked()
	}
	r.mu.Unlock()
}

func (r *Recorder) persistLoop() {
	defer close(r.done)
	for {
		<-r.wake
		for {
			step, exit := r.nextPersistStep()
			if exit {
				return
			}
			if step.target == 0 {
				break
			}
			persistReport(step.path, step.events)
			if r.completePersistStep(step.target) {
				return
			}
		}
	}
}

type persistStep struct {
	target uint64
	events []models.DiagnosticEvent
	path   string
}

func (r *Recorder) nextPersistStep() (persistStep, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	target := r.seq
	if target <= r.persistedSeq {
		return persistStep{}, r.closed
	}
	return persistStep{
		target: target,
		events: r.copyEventsLocked(),
		path:   r.filePath,
	}, false
}

func (r *Recorder) completePersistStep(target uint64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.persistedSeq = max(r.persistedSeq, target)
	r.cond.Broadcast()
	return r.closed && r.seq <= r.persistedSeq
}

func persistReport(path string, events []models.DiagnosticEvent) {
	if len(events) == 0 {
		_ = os.Remove(path)
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	report := models.DiagnosticReport{
		Format:      models.DiagnosticReportFormat,
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
		GeneratedAt: time.Now().UnixMilli(),
		Events:      events,
	}
	data, err := json.Marshal(report)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return
	}
	if err := tmp.Close(); err != nil {
		return
	}
	if err := os.Rename(name, path); err != nil {
		return
	}
	committed = true
}

// Flush waits until every mutation made before the call has reached disk.
func (r *Recorder) Flush() {
	if r.filePath == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	target := r.seq
	for r.persistedSeq < target {
		r.cond.Wait()
	}
}

// Close flushes pending writes and stops the persistence goroutine. It is safe
// to call more than once.
func (r *Recorder) Close() {
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		r.signalLocked()
	}
	r.mu.Unlock()
	<-r.done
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
