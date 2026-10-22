package task

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

// ErrSupervisorClosed is returned when attempting to start a task on a closed supervisor.
var ErrSupervisorClosed = errors.New("task supervisor is closed")

// ErrorHandler is called when a supervised task returns an error.
type ErrorHandler func(err error)

// TaskSupervisor coordinates background goroutines, error handling, and graceful shutdown.
type TaskSupervisor struct {
	source        string
	mu            sync.Mutex
	wg            sync.WaitGroup
	nextTaskID    atomic.Int64
	tasks         map[int64]context.CancelFunc
	errorHandlers []ErrorHandler
	ctx           context.Context
	cancel        context.CancelFunc
	closed        atomic.Bool
	closeOnce     sync.Once
}

// NewTaskSupervisor creates a new supervisor derived from parentCtx.
func NewTaskSupervisor(source string, parentCtx context.Context) *TaskSupervisor {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	return &TaskSupervisor{
		source: source,
		tasks:  make(map[int64]context.CancelFunc),
		ctx:    ctx,
		cancel: cancel,
	}
}

// AddErrorHandler registers a global error handler for the supervisor.
func (s *TaskSupervisor) AddErrorHandler(h ErrorHandler) {
	if h == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errorHandlers = append(s.errorHandlers, h)
}

// Go launches a task function in a monitored goroutine.
// The task receives a cancellable context derived from the supervisor.
// Returns the unique task ID or an error if the supervisor is closed.
func (s *TaskSupervisor) Go(fn func(ctx context.Context) error, onError ...ErrorHandler) (int64, error) {
	if s.closed.Load() {
		return 0, ErrSupervisorClosed
	}

	taskID := s.nextTaskID.Add(1)
	taskCtx, taskCancel := context.WithCancel(s.ctx)

	s.mu.Lock()
	if s.closed.Load() {
		s.mu.Unlock()
		taskCancel()
		return 0, ErrSupervisorClosed
	}
	s.tasks[taskID] = taskCancel
	s.mu.Unlock()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			delete(s.tasks, taskID)
			s.mu.Unlock()
			taskCancel()
		}()

		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("task panicked: %v", r)
				}
			}()
			err = fn(taskCtx)
		}()

		if err != nil && !errors.Is(err, context.Canceled) {
			s.handleError(err, onError)
		}
	}()

	return taskID, nil
}

func (s *TaskSupervisor) handleError(err error, taskSpecific []ErrorHandler) {
	for _, h := range taskSpecific {
		if h != nil {
			h(err)
			return
		}
	}

	s.mu.Lock()
	handlers := make([]ErrorHandler, len(s.errorHandlers))
	copy(handlers, s.errorHandlers)
	s.mu.Unlock()

	for _, h := range handlers {
		h(err)
	}
}

// CancelTask cancels an individual running task by ID.
func (s *TaskSupervisor) CancelTask(taskID int64) bool {
	s.mu.Lock()
	cancel, ok := s.tasks[taskID]
	s.mu.Unlock()
	if ok && cancel != nil {
		cancel()
		return true
	}
	return false
}

// Shutdown cancels all running tasks and blocks until they finish or waitCtx expires.
func (s *TaskSupervisor) Shutdown(waitCtx context.Context) error {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		s.cancel()
	})

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-waitCtx.Done():
		return waitCtx.Err()
	}
}

// Context returns the supervisor's root context.
func (s *TaskSupervisor) Context() context.Context {
	return s.ctx
}
