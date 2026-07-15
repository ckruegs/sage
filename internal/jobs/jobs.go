// Package jobs tracks in-flight scan operations so the REST API can report
// progress and support cancellation. Jobs are held in memory only — they do
// not persist across process restarts.
package jobs

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Status represents the lifecycle state of a scan job.
type Status string

const (
	// StatusRunning indicates the scan is currently in progress.
	StatusRunning Status = "running"
	// StatusCompleted indicates the scan finished successfully.
	StatusCompleted Status = "completed"
	// StatusFailed indicates the scan encountered an error.
	StatusFailed Status = "failed"
	// StatusCancelled indicates the scan was cancelled by the user.
	StatusCancelled Status = "cancelled"
)

// Job represents a single host scan in progress or recently finished.
type Job struct {
	ID        string    `json:"job_id"`
	Host      string    `json:"host"`
	Status    Status    `json:"status"`
	Stage     string    `json:"stage"`
	Progress  int       `json:"progress"` // 0-100
	Error     string    `json:"error,omitempty"`
	StartedAt time.Time `json:"started_at"`
	UpdatedAt time.Time `json:"updated_at"`

	cancel context.CancelFunc
}

// Update is the payload broadcast to WebSocket listeners whenever a job's
// state changes.
type Update struct {
	JobID    string `json:"job_id"`
	Host     string `json:"host"`
	Status   Status `json:"status"`
	Stage    string `json:"stage"`
	Progress int    `json:"progress"`
	Error    string `json:"error,omitempty"`
}

// BroadcastFunc is called with an Update whenever a job's state changes.
// Implementations must not block for long since they are called while
// holding the manager's lock.
type BroadcastFunc func(Update)

// Manager tracks active and recently completed scan jobs.
type Manager struct {
	mu        sync.Mutex
	jobs      map[string]*Job
	broadcast BroadcastFunc
}

// NewManager creates an empty job Manager. SetBroadcastFunc should be called
// before jobs are created if real-time updates are needed.
func NewManager() *Manager {
	return &Manager{
		jobs: make(map[string]*Job),
	}
}

// SetBroadcastFunc registers the function called on every job state change.
func (m *Manager) SetBroadcastFunc(f BroadcastFunc) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.broadcast = f
}

// Create registers a new running job for host and returns it along with a
// context that is cancelled if the job is cancelled via Cancel.
func (m *Manager) Create(parent context.Context, host string) (*Job, context.Context) {
	ctx, cancel := context.WithCancel(parent)

	now := time.Now()
	job := &Job{
		ID:        uuid.NewString(),
		Host:      host,
		Status:    StatusRunning,
		Stage:     "queued",
		Progress:  0,
		StartedAt: now,
		UpdatedAt: now,
		cancel:    cancel,
	}

	m.mu.Lock()
	m.jobs[job.ID] = job
	m.mu.Unlock()

	m.emit(job)
	return job, ctx
}

// Report updates the stage and progress of a running job. It is a no-op if
// the job has already reached a terminal status (e.g. it was cancelled).
func (m *Manager) Report(jobID, stage string, progress int) {
	m.mu.Lock()
	job, ok := m.jobs[jobID]
	if !ok || job.Status != StatusRunning {
		m.mu.Unlock()
		return
	}
	job.Stage = stage
	job.Progress = progress
	job.UpdatedAt = time.Now()
	m.mu.Unlock()

	m.emit(job)
}

// Complete marks a job as finished, either successfully (err == nil) or
// with a failure. It is a no-op if the job was already cancelled.
func (m *Manager) Complete(jobID string, err error) {
	m.mu.Lock()
	job, ok := m.jobs[jobID]
	if !ok || job.Status != StatusRunning {
		m.mu.Unlock()
		return
	}
	if err != nil {
		job.Status = StatusFailed
		job.Error = err.Error()
	} else {
		job.Status = StatusCompleted
		job.Progress = 100
		job.Stage = "done"
	}
	job.UpdatedAt = time.Now()
	m.mu.Unlock()

	m.emit(job)
}

// Cancel requests cancellation of the job's context and marks it cancelled.
// Returns false if the job does not exist or has already finished.
func (m *Manager) Cancel(jobID string) bool {
	m.mu.Lock()
	job, ok := m.jobs[jobID]
	if !ok || job.Status != StatusRunning {
		m.mu.Unlock()
		return false
	}
	job.Status = StatusCancelled
	job.Stage = "cancelled"
	job.UpdatedAt = time.Now()
	cancel := job.cancel
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	m.emit(job)
	return true
}

// Get returns a copy of the job with the given ID, if it exists.
func (m *Manager) Get(jobID string) (Job, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[jobID]
	if !ok {
		return Job{}, false
	}
	return *job, true
}

// emit calls the broadcast function (if set) with a snapshot of job.
// Must be called without holding m.mu.
func (m *Manager) emit(job *Job) {
	m.mu.Lock()
	bf := m.broadcast
	m.mu.Unlock()

	if bf == nil {
		return
	}
	bf(Update{
		JobID:    job.ID,
		Host:     job.Host,
		Status:   job.Status,
		Stage:    job.Stage,
		Progress: job.Progress,
		Error:    job.Error,
	})
}