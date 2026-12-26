package dagster

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeDagsterRetryServer struct {
	server    *httptest.Server
	getCalls  atomic.Int32
	mutCalls  atomic.Int32
	statusFn  func(call int32) string
	onMutate  func()
	newRunID  string
}

func newFakeDagsterRetryServer(statusFn func(call int32) string) *fakeDagsterRetryServer {
	f := &fakeDagsterRetryServer{
		statusFn: statusFn,
		newRunID: "run-retry-new",
	}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Query string `json:"query"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(req.Query, "launchPipelineReexecution") {
			f.mutCalls.Add(1)
			if f.onMutate != nil {
				f.onMutate()
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"data": map[string]any{
					"launchPipelineReexecution": map[string]any{
						"__typename": "LaunchRunSuccess",
						"run":        map[string]any{"runId": f.newRunID},
					},
				},
			})
			return
		}
		n := f.getCalls.Add(1)
		status := f.statusFn(n)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": map[string]any{
				"runOrError": map[string]any{
					"__typename": "Run",
					"runId":      "run-parent",
					"status":     status,
					"jobName":    "test_job",
					"tags":       []any{},
				},
			},
		})
	}))
	return f
}

func (f *fakeDagsterRetryServer) client() *Client {
	c := NewClient(f.server.URL, "ads_orchestrator")
	c.RetryWaitTimeout = 250 * time.Millisecond
	c.RetryPollInterval = 15 * time.Millisecond
	return c
}

func TestRetryRunWaitsForTerminalFailureAndMutatesOnce(t *testing.T) {
	f := newFakeDagsterRetryServer(func(n int32) string {
		if n < 3 {
			return "STARTED"
		}
		return "FAILURE"
	})
	defer f.server.Close()

	newID, err := f.client().RetryRun(context.Background(), "run-parent")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if newID != "run-retry-new" {
		t.Fatalf("want run-retry-new, got %s", newID)
	}
	if f.getCalls.Load() < 3 {
		t.Fatalf("expected polling until FAILURE, got %d polls", f.getCalls.Load())
	}
	if f.mutCalls.Load() != 1 {
		t.Fatalf("expected exactly 1 mutation, got %d", f.mutCalls.Load())
	}
}

func TestRetryRunAllowsCanceledStatus(t *testing.T) {
	f := newFakeDagsterRetryServer(func(n int32) string {
		return "CANCELED"
	})
	defer f.server.Close()

	if _, err := f.client().RetryRun(context.Background(), "run-parent"); err != nil {
		t.Fatalf("unexpected error for CANCELED run: %v", err)
	}
	if f.mutCalls.Load() != 1 {
		t.Fatalf("expected 1 mutation, got %d", f.mutCalls.Load())
	}
}

func TestRetryRunRejectsAlreadySucceededWithoutMutation(t *testing.T) {
	f := newFakeDagsterRetryServer(func(n int32) string {
		return "SUCCESS"
	})
	defer f.server.Close()

	_, err := f.client().RetryRun(context.Background(), "run-parent")
	if !errors.Is(err, ErrRunAlreadySucceeded) {
		t.Fatalf("want ErrRunAlreadySucceeded, got %v", err)
	}
	if f.mutCalls.Load() != 0 {
		t.Fatalf("expected 0 mutations for SUCCESS run, got %d", f.mutCalls.Load())
	}
}

func TestRetryRunTimesOutWithoutMutation(t *testing.T) {
	f := newFakeDagsterRetryServer(func(n int32) string {
		return "STARTED"
	})
	defer f.server.Close()

	c := f.client()
	c.RetryWaitTimeout = 60 * time.Millisecond
	_, err := c.RetryRun(context.Background(), "run-parent")
	if !errors.Is(err, ErrRetryWaitTimeout) {
		t.Fatalf("want ErrRetryWaitTimeout, got %v", err)
	}
	if f.mutCalls.Load() != 0 {
		t.Fatalf("expected 0 mutations on timeout, got %d", f.mutCalls.Load())
	}
}

func TestRetryRunRespectsCancelWithoutMutation(t *testing.T) {
	f := newFakeDagsterRetryServer(func(n int32) string {
		return "STARTED"
	})
	defer f.server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(25 * time.Millisecond)
		cancel()
	}()
	c := f.client()
	c.RetryWaitTimeout = 2 * time.Second
	_, err := c.RetryRun(ctx, "run-parent")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if f.mutCalls.Load() != 0 {
		t.Fatalf("expected 0 mutations on cancel, got %d", f.mutCalls.Load())
	}
}

func TestRetryRunSerializesConcurrentCallsForSameParent(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	f := newFakeDagsterRetryServer(func(n int32) string {
		once.Do(func() { close(started) })
		<-release
		return "FAILURE"
	})
	defer f.server.Close()

	c := f.client()
	c.RetryWaitTimeout = 2 * time.Second
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			_, errs[idx] = c.RetryRun(context.Background(), "run-parent")
		}(i)
	}
	<-started
	time.Sleep(20 * time.Millisecond)
	close(release)
	wg.Wait()

	var okCount, conflictCount int
	for _, err := range errs {
		if err == nil {
			okCount++
		} else if errors.Is(err, ErrRetryInProgress) {
			conflictCount++
		} else {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if okCount != 1 || conflictCount != 1 {
		t.Fatalf("want 1 success + 1 ErrRetryInProgress, got ok=%d conflict=%d errs=%v", okCount, conflictCount, errs)
	}
	if f.mutCalls.Load() != 1 {
		t.Fatalf("expected exactly 1 mutation under concurrency, got %d", f.mutCalls.Load())
	}
}
