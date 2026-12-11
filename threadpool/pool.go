// SPDX-FileCopyrightText: 2020-2026 João Pinheiro
// SPDX-License-Identifier: Apache-2.0

package threadpool

import (
	"context"
	"github.com/oddbit-project/blueprint/log"
	"github.com/oddbit-project/blueprint/utils"
	"sync"
	"time"
)

const (
	ErrInvalidWorkerCount = utils.Error("Invalid workerCount value")
	ErrInvalidQueueSize   = utils.Error("Invalid queueSize value")
	ErrPoolNotStarted     = utils.Error("ThreadPool not started")
	ErrPoolAlreadyStarted = utils.Error("ThreadPool already started")
)

type Pool interface {
	Stop() error
	Dispatch(j Job)
	TryDispatch(j Job) bool
	DispatchWithTimeout(j Job, timeout time.Duration) bool
	DispatchWithContext(ctx context.Context, j Job) error
	Start(ctx context.Context) error
}

type ThreadPool struct {
	// mu guards workers: a dispatch and a stop race each other by nature, and
	// the loser must be refused rather than handed a queue nobody reads.
	mu          sync.Mutex
	workers     *WorkerGroup
	workerCount int
	jobQueue    chan Job
	logger      *log.Logger
}

type OptionsFn func(*ThreadPool)

// WithLogger adds a logger to the threadpool
func WithLogger(logger *log.Logger) OptionsFn {
	return func(t *ThreadPool) {
		t.logger = logger
	}
}

// NewThreadPool is a constructor function that creates a new ThreadPool instance. It takes in parameters:
// - workerCount: the number of workers to be created in the ThreadPool. Must be greater than 0. If it's less than 1, it returns ErrInvalidWorkerCount.
// - queueSize: the size of the job queue in the ThreadPool. Must be greater than 0. If it's less than 1, it returns ErrInvalidQueueSize.
// - opts: optional functional options like WithLogger
// It returns a pointer to the created ThreadPool and an error.
//
// Example usage:
// pool, err := NewThreadPool(5, 10)
//
//	if err != nil {
//	  // handle error
//	}
//
// // Or with options:
// logger := log.NewLogger()
// pool, err := NewThreadPool(5, 10, WithLogger(logger))
//
// pool.Dispatch(job)
// ...
func NewThreadPool(workerCount int, queueSize int, opts ...OptionsFn) (*ThreadPool, error) {
	if workerCount < 1 {
		return nil, ErrInvalidWorkerCount
	}
	if queueSize < 1 {
		return nil, ErrInvalidQueueSize
	}
	pool := &ThreadPool{
		workers:     nil,
		workerCount: workerCount,
		jobQueue:    make(chan Job, queueSize),
	}
	for _, opt := range opts {
		opt(pool)
	}
	return pool, nil
}

// GetRequestCount returns the total number of requests handled by the ThreadPool.
// If the ThreadPool has not been started, it returns 0.
// It internally calls the RequestCount method of the workers in the ThreadGroup to calculate the total number of requests.
func (t *ThreadPool) GetRequestCount() uint64 {
	workers := t.group()
	if workers == nil {
		return 0
	}
	return workers.RequestCount()
}

// GetQueueLen returns the number of jobs currently in the jobQueue of the ThreadPool.
// It calculates the size of the jobQueue by using the len() function on the jobQueue slice.
// The returned value represents the number of pending jobs waiting to be processed by the workers.
func (t *ThreadPool) GetQueueLen() int {
	return len(t.jobQueue)
}

// GetQueueCapacity returns the capacity of the job queue in the ThreadPool.
func (t *ThreadPool) GetQueueCapacity() int {
	return cap(t.jobQueue)
}

// GetWorkerCount returns the current number of workers in the ThreadPool.
// It retrieves the value of workerCount from the ThreadPool and returns it.
// This count represents the number of workers that are actively processing jobs.
// Note that this count does not include idle or terminated workers.
func (t *ThreadPool) GetWorkerCount() int {
	workers := t.group()
	if workers == nil {
		return 0
	}
	return len(workers.workers)
}

// Start starts the execution of the ThreadPool. It returns an error if the ThreadPool
// has already been started. If the given context is nil, it will default to the background context.
// It creates a new WorkerGroup with the specified workerCount
func (t *ThreadPool) Start(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.workers != nil {
		return ErrPoolAlreadyStarted
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if t.logger != nil {
		t.logger.Info("Starting threadpool...", log.KV{"workerCount": t.workerCount, "queueSize": cap(t.jobQueue)})
	}
	var err error
	// Create a worker group with the logger
	t.workers, err = NewWorkerGroup(t.workerCount, t.jobQueue, ctx, t.logger)
	return err
}

// Stop stops the execution of the ThreadPool. It returns an error if the ThreadPool
// has not been started yet. It cancels the context and waits for all workers to finish
// their current jobs. After that, it cleans the worker list and sets the started flag to false.
// Note: this function is blocking
func (t *ThreadPool) Stop() error {
	workers := t.take()
	if workers == nil {
		return ErrPoolNotStarted
	}
	if t.logger != nil {
		t.logger.Info("Shutting down threadpool...")
	}
	// a job that was accepted has been promised a run: the queue is finished
	// before the workers leave, rather than being dropped on the floor
	workers.Drain()
	return nil
}

// take claims the worker group and clears the field in one step, so a dispatch
// racing a stop is refused rather than accepted into a queue nobody will read
// again. Clearing it only AFTER the workers have gone left a window where
// Dispatch and DispatchWithContext still saw a live pool and handed over a job
// that was then silently discarded -- no error to the caller, no run, and for a
// caller that acknowledges work elsewhere (a broker delivery, say) no way to
// learn it never happened.
// group reads the worker group under the lock.
func (t *ThreadPool) group() *WorkerGroup {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.workers
}

func (t *ThreadPool) take() *WorkerGroup {
	t.mu.Lock()
	defer t.mu.Unlock()
	workers := t.workers
	t.workers = nil
	return workers
}

// StopWithContext stops the ThreadPool, finishing the jobs already queued, and
// gives up on that if ctx is done first -- at which point the workers' context
// is cancelled and only the jobs in flight are waited for. It is Stop with a
// bound, for a shutdown that cannot be open-ended.
func (t *ThreadPool) StopWithContext(ctx context.Context) error {
	if t.logger != nil {
		t.logger.Info("Shutting down threadpool...")
	}
	workers := t.take()
	if workers == nil {
		return ErrPoolNotStarted
	}
	drained := make(chan struct{})
	go func() {
		defer close(drained)
		workers.Drain()
	}()
	select {
	case <-drained:
		return nil
	case <-ctx.Done():
		// the workers' context is cancelled and the queue abandoned, but this
		// does NOT wait for the drain to unwind: a job that ignores its context
		// would otherwise hold the shutdown open for ever, which is the one
		// thing a bounded stop exists to prevent
		go workers.Stop()
		return ctx.Err()
	}
}

// Dispatch adds a new job to the jobQueue of the ThreadPool.
// The job will be executed by one of the worker goroutines in the ThreadPool.
// The job must implement the Job interface with a Run method that takes a context.Context parameter.
//
// Example usage:
//
//	job := MyJob{}
//	threadPool.Dispatch(job)
//
// Note: This function is blocking if jobQueue is full, and it PANICS if the
// pool was never started or has been stopped. Use DispatchWithContext (which
// reports ErrPoolNotStarted) on any path that can race a shutdown.
func (t *ThreadPool) Dispatch(j Job) {
	if t.group() == nil {
		panic("Dispatch called on stopped or unstarted ThreadPool")
	}
	t.jobQueue <- j
}

// TryDispatch attempts to dispatch a job to the ThreadPool without blocking.
// It returns true if the job was successfully dispatched, false if the queue is full.
//
// Example usage:
//
//	job := MyJob{}
//	if !threadPool.TryDispatch(job) {
//	  // Handle job rejection (queue full)
//	}
func (t *ThreadPool) TryDispatch(j Job) bool {
	if t.group() == nil {
		return false
	}
	select {
	case t.jobQueue <- j:
		return true
	default:
		return false
	}
}

// DispatchWithTimeout attempts to dispatch a job with a specified timeout.
// It returns true if the job was successfully dispatched, false if the timeout was reached.
//
// Example usage:
//
//	job := MyJob{}
//	if !threadPool.DispatchWithTimeout(job, 100*time.Millisecond) {
//	  // Handle job timeout
//	}
func (t *ThreadPool) DispatchWithTimeout(j Job, timeout time.Duration) bool {
	if t.group() == nil {
		return false
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case t.jobQueue <- j:
		return true
	case <-timer.C:
		return false
	}
}

// DispatchWithContext attempts to dispatch a job respecting context cancellation.
// It returns nil if the job was successfully dispatched, or an error if the context was canceled.
//
// Example usage:
//
//	job := MyJob{}
//	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
//	defer cancel()
//
//	if err := threadPool.DispatchWithContext(ctx, job); err != nil {
//	  // Handle dispatch error (context canceled or deadline exceeded)
//	}
func (t *ThreadPool) DispatchWithContext(ctx context.Context, j Job) error {
	if t.group() == nil {
		return ErrPoolNotStarted
	}
	select {
	case t.jobQueue <- j:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
