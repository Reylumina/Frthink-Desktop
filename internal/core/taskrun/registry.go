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
	KindRoleplay        Kind = "roleplay"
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
	CanCancel bool
	StartedAt time.Time
	UpdatedAt time.Time
}

// Summary is an immutable, deterministically ordered snapshot of the registry
// along with precomputed status counts.
type Summary struct {
	Entries  []Entry
	Active   int
	Failed   int
	Finished int
}

type record struct {
	entry  Entry
	cancel func()
}

// Registry tracks lifecycle state across background task kinds without owning
// any UI threads. Its optional onChange callback is always invoked outside the
// internal mutex.
type Registry struct {
	mu       sync.Mutex
	records  map[Kind]record
	onChange func()
}

// NewRegistry returns a Registry that invokes onChange (if non-nil) whenever
// an entry transitions or reports progress.
func NewRegistry(onChange func()) *Registry {
	return &Registry{
		records:  make(map[Kind]record),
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
	if r.records == nil {
		r.records = make(map[Kind]record)
	}
	r.records[kind] = record{
		entry: Entry{
			Kind:      kind,
			Run:       run,
			Label:     label,
			Status:    StatusRunning,
			StartedAt: now,
			UpdatedAt: now,
		},
	}
	cb := r.onChange
	r.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// SetCancel registers or clears a cancellation callback for an active task run.
// Stale run ids or non-running entries are ignored.
func (r *Registry) SetCancel(kind Kind, run uint64, cancel func()) {
	if r == nil {
		return
	}
	r.mu.Lock()
	rec, ok := r.records[kind]
	if !ok || rec.entry.Status != StatusRunning || (run != 0 && rec.entry.Run != run) {
		r.mu.Unlock()
		return
	}
	if cancel == nil && rec.cancel == nil {
		r.mu.Unlock()
		return
	}
	rec.cancel = cancel
	rec.entry.CanCancel = cancel != nil
	r.records[kind] = rec
	cb := r.onChange
	r.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// RequestCancel marks the running entry as canceled and invokes its registered
// cancel callback (outside the mutex) if present. Returns true if a running
// entry matched and was canceled.
func (r *Registry) RequestCancel(kind Kind, run uint64) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	rec, ok := r.records[kind]
	if !ok || rec.entry.Status != StatusRunning || (run != 0 && rec.entry.Run != run) {
		r.mu.Unlock()
		return false
	}
	cancelFn := rec.cancel
	rec.cancel = nil
	rec.entry.Status = StatusCanceled
	rec.entry.CanCancel = false
	rec.entry.UpdatedAt = time.Now()
	r.records[kind] = rec
	cb := r.onChange
	r.mu.Unlock()
	if cancelFn != nil {
		cancelFn()
	}
	if cb != nil {
		cb()
	}
	return true
}

// ClearFinished removes all non-running entries and notifies listeners if any
// were removed. It returns the number of entries cleared.
func (r *Registry) ClearFinished() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	removed := 0
	for kind, rec := range r.records {
		if rec.entry.Status != StatusRunning {
			delete(r.records, kind)
			removed++
		}
	}
	if removed == 0 {
		r.mu.Unlock()
		return 0
	}
	cb := r.onChange
	r.mu.Unlock()
	if cb != nil {
		cb()
	}
	return removed
}

// Progress updates progress fields for kind if run matches the active entry.
// Stale run ids are ignored.
func (r *Registry) Progress(kind Kind, run uint64, done, total int, stage, message string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	rec, ok := r.records[kind]
	if !ok || rec.entry.Run != run || rec.entry.Status != StatusRunning {
		r.mu.Unlock()
		return
	}
	rec.entry.Done = done
	rec.entry.Total = total
	rec.entry.Stage = stage
	rec.entry.Message = message
	rec.entry.UpdatedAt = time.Now()
	r.records[kind] = rec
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
	rec, ok := r.records[kind]
	if !ok || rec.entry.Run != run || rec.entry.Status != StatusRunning {
		r.mu.Unlock()
		return
	}
	rec.cancel = nil
	rec.entry.Status = StatusCompleted
	rec.entry.Message = message
	rec.entry.Err = ""
	rec.entry.CanCancel = false
	rec.entry.UpdatedAt = time.Now()
	r.records[kind] = rec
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
	rec, ok := r.records[kind]
	if !ok || rec.entry.Run != run || rec.entry.Status != StatusRunning {
		r.mu.Unlock()
		return
	}
	rec.cancel = nil
	rec.entry.Status = StatusFailed
	rec.entry.Err = errText
	rec.entry.CanCancel = false
	rec.entry.UpdatedAt = time.Now()
	r.records[kind] = rec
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
	rec, ok := r.records[kind]
	if !ok || rec.entry.Status != StatusRunning || (run != 0 && rec.entry.Run != run) {
		r.mu.Unlock()
		return
	}
	rec.cancel = nil
	rec.entry.Status = StatusCanceled
	rec.entry.CanCancel = false
	rec.entry.UpdatedAt = time.Now()
	r.records[kind] = rec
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
	for _, rec := range r.records {
		if rec.entry.Status == StatusRunning {
			count++
		}
	}
	return count
}

// Summary returns a deterministic snapshot of all recorded entries ordered by
// Kind along with precomputed Active, Failed, and Finished counts.
func (r *Registry) Summary() Summary {
	if r == nil {
		return Summary{}
	}
	r.mu.Lock()
	sum := Summary{
		Entries: make([]Entry, 0, len(r.records)),
	}
	for _, rec := range r.records {
		entry := rec.entry
		entry.CanCancel = entry.Status == StatusRunning && rec.cancel != nil
		switch entry.Status {
		case StatusRunning:
			sum.Active++
		case StatusFailed:
			sum.Failed++
			sum.Finished++
		default:
			sum.Finished++
		}
		sum.Entries = append(sum.Entries, entry)
	}
	r.mu.Unlock()
	slices.SortFunc(sum.Entries, func(a, b Entry) int {
		return cmp.Compare(a.Kind, b.Kind)
	})
	return sum
}

// Snapshot returns a deterministic copy of all recorded entries ordered by Kind.
func (r *Registry) Snapshot() []Entry {
	if r == nil {
		return nil
	}
	return r.Summary().Entries
}
