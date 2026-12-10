package images

import "sync"

const (
	maxConcurrentDecodes = 2
	maxConcurrentRemote  = 4
)

// QueueStats reports queued and active feature-owned decode/frame jobs.
func QueueStats() (pending, active int) { return decodes.Stats() }

// SubmitDecode schedules bounded pixel decoding or GIF frame composition.
func SubmitDecode(job func()) { decodes.Submit(job) }

// SubmitRemote schedules bounded source fetching independently of decode work,
// so slow servers cannot starve local files and embedded data URLs.
func SubmitRemote(job func()) {
	if job == nil {
		return
	}
	go func() { remoteSlots <- struct{}{}; defer func() { <-remoteSlots }(); job() }()
}

var decodes = NewDecodeQueue(maxConcurrentDecodes)
var remoteSlots = make(chan struct{}, maxConcurrentRemote)

// displayDecodeGate serializes decodes whose estimated transient pixel planes
// do not fit the pool's allowance together. The queue already bounds concurrency
// to two workers; this gate adds a byte weight so one 48 MP JPEG source plane
// cannot be live while another is decoding, while two ordinary stills still run
// in parallel. A decode larger than the whole limit runs alone: the per-decode
// budget refuses those before they reach the gate.
var displayDecodeGate = newByteGate(maxDisplayDecodeTransientBytes)

// byteGate is a weighted counting semaphore. It is used from DecodeQueue
// workers, which never wait on work submitted through the same queue, so
// blocking inside a job cannot deadlock the pool.
type byteGate struct {
	mu    sync.Mutex
	cond  *sync.Cond
	limit int64
	used  int64
}

func newByteGate(limit int64) *byteGate {
	g := &byteGate{limit: max(limit, 1)}
	g.cond = sync.NewCond(&g.mu)
	return g
}

// acquire reserves n bytes and returns a release function. A single request
// larger than the limit is admitted alone rather than refused here; the decode
// budget is the place that refuses it.
func (g *byteGate) acquire(n int64) func() {
	if g == nil || n <= 0 {
		return func() {}
	}
	n = min(n, g.limit)
	g.mu.Lock()
	for g.used+n > g.limit {
		g.cond.Wait()
	}
	g.used += n
	g.mu.Unlock()
	return func() {
		g.mu.Lock()
		g.used -= n
		// Broadcast while holding the lock: a waiter that has not yet entered
		// Wait would otherwise miss the wakeup and sleep until another release.
		g.cond.Broadcast()
		g.mu.Unlock()
	}
}

// DecodeQueue is a fixed worker pool with a compacting FIFO for image decode
// and animation preparation jobs.
type DecodeQueue struct {
	mu      sync.Mutex
	pending []func()
	head    int
	wake    chan struct{}
	active  int
}

func NewDecodeQueue(limit int) *DecodeQueue {
	if limit < 1 {
		limit = 1
	}
	q := &DecodeQueue{wake: make(chan struct{}, 1)}
	for range limit {
		go q.worker()
	}
	return q
}

func (q *DecodeQueue) Submit(job func()) {
	if job == nil {
		return
	}
	q.mu.Lock()
	q.pending = append(q.pending, job)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *DecodeQueue) Stats() (pending, active int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.pending) - q.head, q.active
}

func (q *DecodeQueue) worker() {
	for {
		q.mu.Lock()
		if q.head < len(q.pending) {
			job := q.pending[q.head]
			q.pending[q.head] = nil
			q.head++
			q.active++
			if q.head == len(q.pending) {
				q.pending = nil
				q.head = 0
			} else if q.head >= 64 && q.head*2 >= len(q.pending) {
				q.pending = append(q.pending[:0], q.pending[q.head:]...)
				q.head = 0
			}
			q.mu.Unlock()
			job()
			q.mu.Lock()
			q.active--
			q.mu.Unlock()
			continue
		}
		q.mu.Unlock()
		<-q.wake
	}
}
