package task_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/charlesstandafer/gogo_agent_harness/apps/acp-sdk/pkg/task"
)

func TestTaskSupervisor(t *testing.T) {
	t.Run("TracksAndCompletesTasks", func(t *testing.T) {
		sup := task.NewTaskSupervisor("test", context.Background())
		completed := make(chan struct{})

		_, err := sup.Go(func(ctx context.Context) error {
			close(completed)
			return nil
		})
		if err != nil {
			t.Fatalf("sup.Go: %v", err)
		}

		select {
		case <-completed:
		case <-time.After(1 * time.Second):
			t.Fatal("task did not complete in time")
		}

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()
		if err := sup.Shutdown(shutdownCtx); err != nil {
			t.Fatalf("shutdown: %v", err)
		}
	})

	t.Run("CancelsIndividualTask", func(t *testing.T) {
		sup := task.NewTaskSupervisor("test", context.Background())
		cancelled := make(chan struct{})

		id, err := sup.Go(func(ctx context.Context) error {
			<-ctx.Done()
			close(cancelled)
			return ctx.Err()
		})
		if err != nil {
			t.Fatalf("sup.Go: %v", err)
		}

		if !sup.CancelTask(id) {
			t.Fatal("expected CancelTask to return true")
		}

		select {
		case <-cancelled:
		case <-time.After(1 * time.Second):
			t.Fatal("task was not cancelled")
		}

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()
		_ = sup.Shutdown(shutdownCtx)
	})

	t.Run("DispatchesErrors", func(t *testing.T) {
		sup := task.NewTaskSupervisor("test", context.Background())
		expectedErr := errors.New("boom")
		errReceived := make(chan error, 1)

		sup.AddErrorHandler(func(err error) {
			errReceived <- err
		})

		_, _ = sup.Go(func(ctx context.Context) error {
			return expectedErr
		})

		select {
		case err := <-errReceived:
			if !errors.Is(err, expectedErr) {
				t.Fatalf("expected %v, got %v", expectedErr, err)
			}
		case <-time.After(1 * time.Second):
			t.Fatal("error handler was not called")
		}

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()
		_ = sup.Shutdown(shutdownCtx)
	})
}

func TestMessageSender(t *testing.T) {
	t.Run("ConcurrentSendsInOrder", func(t *testing.T) {
		sup := task.NewTaskSupervisor("test", context.Background())
		defer func() {
			sCtx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
			defer cancel()
			_ = sup.Shutdown(sCtx)
		}()

		var buf bytes.Buffer
		sender, err := task.NewMessageSender(&buf, sup)
		if err != nil {
			t.Fatalf("NewMessageSender: %v", err)
		}

		const count = 50
		var wg sync.WaitGroup
		wg.Add(count)

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()

		for i := 0; i < count; i++ {
			go func() {
				defer wg.Done()
				if err := sender.Send(ctx, []byte("x\n")); err != nil {
					t.Errorf("Send failed: %v", err)
				}
			}()
		}

		wg.Wait()
		if err := sender.Close(); err != nil {
			t.Fatalf("Close failed: %v", err)
		}

		if buf.Len() != count*2 {
			t.Fatalf("expected %d bytes, got %d", count*2, buf.Len())
		}
	})
}
