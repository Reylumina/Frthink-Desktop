package taskrun

import (
	"cmp"
	"slices"
	"sync"
	"time"
)

// Kind identifies a background task category tracked by Registry.
type Kind string

// Known task kinds tracked by the unified task registry.
const (
	KindWorldRefresh    Kind = "world_refresh"
	KindDistillation    Kind = "distillation"
	KindCharacterIngest Kind = "character_ingest"
	KindLongTermRules   Kind = "long_term_rules"
	KindCorpusExtract   Kind = "corpus_extract"
	KindRewrite         Kind = "rewrite"
	KindTranslation     Kind = "translation"
	KindStyleLearning   Kind = "style_learning"
	KindWritingPlan     Kind = "writing_plan"
	KindBubbleRevision  Kind = "bubble_revision"
	KindEnhancedWriting Kind = "enhanced_writing"
)

// Status describes the lifecycle state of a task entry.
type Status string

// Lifecycle states for a tracked task entry.
const (
	StatusIdle      Status = "idle"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
	StatusCanceled  Status = "canceled"
)

// Entry is an immutable snapshot of one task kind's most recent run.
type Entry struct {
	Kind      Kind
	Run       uint64
	Label     string
	Status    Status
	Stage     string
	Done      int
	Total     int
	Message   string
	Err       string
	StartedAt time.Time
	UpdatedAt time.Time
}

// Registry tracks lifecycle state across background task kinds without owning
// any UI threads. Its optional onChange callback is always invoked outside the
// internal mutex.
type Registry struct {
	mu       sync.Mutex
	entries  map[Kind]Entry
	onChange func()
}

// NewRegistry returns a Registry that invokes onChange (if non-nil) whenever
// an entry transitions or reports progress.
func NewRegistry(onChange func()) *Registry {
	return &Registry{
		entries:  make(map[Kind]Entry),
		onChange: onChange,
	}
}

// Start marks kind as running for the given run id and label.
func (r *Registry) Start(kind Kind, run uint64, label string) {
	if r == nil {
		return
	}
	now := time.Now()
	r.mu.Lock()
	r.entries[kind] = Entry{
		Kind:      kind,
		Run:       run,
		Label:     label,
		Status:    StatusRunning,
		StartedAt: now,
		UpdatedAt: now,
	}
	cb := r.onChange
	r.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// Progress updates progress fields for kind if run matches the active entry.
// Stale run ids are ignored.
func (r *Registry) Progress(kind Kind, run uint64, done, total int, stage, message string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	entry, ok := r.entries[kind]
	if !ok || entry.Run != run || entry.Status != StatusRunning {
		r.mu.Unlock()
		return
	}
	entry.Done = done
	entry.Total = total
	entry.Stage = stage
	entry.Message = message
	entry.UpdatedAt = time.Now()
	r.entries[kind] = entry
	cb := r.onChange
	r.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// Complete marks kind as completed if run matches the active entry.
// Stale run ids are ignored.
func (r *Registry) Complete(kind Kind, run uint64, message string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	entry, ok := r.entries[kind]
	if !ok || entry.Run != run || entry.Status != StatusRunning {
		r.mu.Unlock()
		return
	}
	entry.Status = StatusCompleted
	entry.Message = message
	entry.Err = ""
	entry.UpdatedAt = time.Now()
	r.entries[kind] = entry
	cb := r.onChange
	r.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// Fail marks kind as failed if run matches the active entry.
// Stale run ids are ignored.
func (r *Registry) Fail(kind Kind, run uint64, errText string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	entry, ok := r.entries[kind]
	if !ok || entry.Run != run || entry.Status != StatusRunning {
		r.mu.Unlock()
		return
	}
	entry.Status = StatusFailed
	entry.Err = errText
	entry.UpdatedAt = time.Now()
	r.entries[kind] = entry
	cb := r.onChange
	r.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// Cancel marks kind as canceled if run matches the active entry, or if run is 0
// and kind currently has a running entry.
func (r *Registry) Cancel(kind Kind, run uint64) {
	if r == nil {
		return
	}
	r.mu.Lock()
	entry, ok := r.entries[kind]
	if !ok || entry.Status != StatusRunning || (run != 0 && entry.Run != run) {
		r.mu.Unlock()
		return
	}
	entry.Status = StatusCanceled
	entry.UpdatedAt = time.Now()
	r.entries[kind] = entry
	cb := r.onChange
	r.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// ActiveCount returns the number of task kinds currently in StatusRunning.
func (r *Registry) ActiveCount() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	count := 0
	for _, entry := range r.entries {
		if entry.Status == StatusRunning {
			count++
		}
	}
	return count
}

// Snapshot returns a deterministic copy of all recorded entries ordered by Kind.
func (r *Registry) Snapshot() []Entry {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	out := make([]Entry, 0, len(r.entries))
	for _, entry := range r.entries {
		out = append(out, entry)
	}
	r.mu.Unlock()
	slices.SortFunc(out, func(a, b Entry) int {
		return cmp.Compare(a.Kind, b.Kind)
	})
	return out
}
