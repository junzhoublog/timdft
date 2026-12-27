package netops

import (
	"fmt"
	"sync"
	"time"
)

// finishedJobRetention keeps finished jobs pollable for a while after completion
// so the UI can still fetch the final snapshot / log.
const finishedJobRetention = 10 * time.Minute

func scheduleJobCleanup(fn func()) { time.AfterFunc(finishedJobRetention, fn) }

// jobRegistry is the shared lifecycle bookkeeping for streaming netops jobs:
// id allocation, lookup, stop dispatch and delayed cleanup. Each family keeps
// its own state struct and run loop; only the registry mechanics are shared
// (previously every family re-implemented map + mutex + seq + cleanup).
type jobRegistry[J any] struct {
	mu     sync.Mutex
	jobs   map[string]J
	seq    int
	prefix string
	stopFn func(J)
}

func newJobRegistry[J any](prefix string, stopFn func(J)) *jobRegistry[J] {
	return &jobRegistry[J]{jobs: map[string]J{}, prefix: prefix, stopFn: stopFn}
}

func (r *jobRegistry[J]) nextID() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	return fmt.Sprintf("%s-%d-%d", r.prefix, time.Now().UnixMilli(), r.seq)
}

func (r *jobRegistry[J]) put(id string, j J) {
	r.mu.Lock()
	r.jobs[id] = j
	r.mu.Unlock()
}

// get returns the zero value (nil for pointer families) when the id is unknown
// or already cleaned up.
func (r *jobRegistry[J]) get(id string) J {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.jobs[id]
}

func (r *jobRegistry[J]) stop(id string) { r.stopFn(r.get(id)) }

// cleanup removes the job after the retention window, but only if the entry
// still points at the same job (a restarted id must not be deleted).
func (r *jobRegistry[J]) cleanup(id string, j J) {
	scheduleJobCleanup(func() {
		r.mu.Lock()
		if cur, ok := r.jobs[id]; ok && any(cur) == any(j) {
			delete(r.jobs, id)
		}
		r.mu.Unlock()
	})
}

// closeStop closes a stop channel exactly once.
func closeStop(ch chan struct{}) {
	select {
	case <-ch:
	default:
		close(ch)
	}
}
