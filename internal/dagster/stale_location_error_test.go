package dagster

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/redSun64/LakeRelay/internal/model"
)

const (
	fakeLocationSuccessResp = `{"data":{"workspaceOrError":{"__typename":"Workspace","locationEntries":[{"name":"ads_orchestrator","loadStatus":"LOADED","locationOrLoadError":{"__typename":"RepositoryLocation","repositories":[{"name":"__repository__","displayMetadata":[],"assetNodes":[]}]}}]}}}`
	fakeLocationFailureResp = `{"data":{"workspaceOrError":{"__typename":"Workspace","locationEntries":[{"name":"ads_orchestrator","loadStatus":"LOAD_FAILURE","locationOrLoadError":{"__typename":"PythonError","message":"dagster._core.errors.DagsterUserCodeUnreachableError: Could not reach user code server. gRPC Error code: UNAVAILABLE\n"}}]}}}`
)

type fakeLocationServer struct {
	mu       sync.Mutex
	fail     bool
	inFlight int32
	maxSeen  int32
	delay    time.Duration
}

func newFakeLocationServer(fail bool) *fakeLocationServer {
	return &fakeLocationServer{fail: fail}
}

func (f *fakeLocationServer) setFail(fail bool) {
	f.mu.Lock()
	f.fail = fail
	f.mu.Unlock()
}

func (f *fakeLocationServer) handler(w http.ResponseWriter, r *http.Request) {
	cur := atomic.AddInt32(&f.inFlight, 1)
	for {
		prev := atomic.LoadInt32(&f.maxSeen)
		if cur <= prev || atomic.CompareAndSwapInt32(&f.maxSeen, prev, cur) {
			break
		}
	}
	defer atomic.AddInt32(&f.inFlight, -1)
	f.mu.Lock()
	fail := f.fail
	delay := f.delay
	f.mu.Unlock()
	if delay > 0 {
		time.Sleep(delay)
	}
	w.Header().Set("Content-Type", "application/json")
	if fail {
		_, _ = w.Write([]byte(fakeLocationFailureResp))
		return
	}
	_, _ = w.Write([]byte(fakeLocationSuccessResp))
}

func (f *fakeLocationServer) start(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	return srv
}

func TestReconcileClearsStaleLocationErrorWhenNoActiveRelease(t *testing.T) {
	o, db, id := setupTestOrchestrator(t)
	ctx := context.Background()
	other, err := db.CreateWorkspace(ctx, model.Workspace{Name: "Other", Slug: "other"})
	if err != nil {
		t.Fatal(err)
	}
	fake := newFakeLocationServer(true)
	srv := fake.start(t)
	o.Client = NewClient(srv.URL, "ads_orchestrator")

	o.ReconcileAll(ctx)
	for _, wsID := range []string{id, other.ID} {
		st, err := db.GetDagsterState(ctx, wsID)
		if err != nil {
			t.Fatal(err)
		}
		if !IsDagsterLocationLoadError(st.LastSyncError) {
			t.Fatalf("workspace %s expected location error, got %q", wsID, st.LastSyncError)
		}
		if st.ActiveReleaseID != "" || st.LoadedReleaseID != "" {
			t.Fatalf("workspace %s unexpected release state: %+v", wsID, st)
		}
	}

	// A second failure pass with the same error must not rewrite the row.
	before, err := db.GetDagsterState(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	o.ReconcileAll(ctx)
	after, err := db.GetDagsterState(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if after.UpdatedAt != before.UpdatedAt || after.LastSyncError != before.LastSyncError {
		t.Fatalf("duplicate write on unchanged failure: before=%+v after=%+v", before, after)
	}

	// Location recovers: stale location errors are cleared automatically for
	// workspaces without an active release.
	fake.setFail(false)
	o.ReconcileAll(ctx)
	for _, wsID := range []string{id, other.ID} {
		st, err := db.GetDagsterState(ctx, wsID)
		if err != nil {
			t.Fatal(err)
		}
		if st.LastSyncError != "" {
			t.Fatalf("workspace %s stale location error not cleared: %q", wsID, st.LastSyncError)
		}
		if st.ActiveReleaseID != "" || st.LoadedReleaseID != "" {
			t.Fatalf("workspace %s release state changed unexpectedly: %+v", wsID, st)
		}
	}
}

func TestReconcilePreservesUnrelatedErrorsAndStillFailingLocation(t *testing.T) {
	o, db, id := setupTestOrchestrator(t)
	ctx := context.Background()
	other, err := db.CreateWorkspace(ctx, model.Workspace{Name: "Other", Slug: "other2"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetDagsterLoaded(ctx, id, "", "Dagster code location 加载异常: dagster._core.errors.DagsterUserCodeUnreachableError: UNAVAILABLE"); err != nil {
		t.Fatal(err)
	}
	const unrelated = "Dagster 调度状态尚未完全生效: schedule missing"
	if err := db.SetDagsterLoaded(ctx, other.ID, "", unrelated); err != nil {
		t.Fatal(err)
	}
	fake := newFakeLocationServer(false)
	srv := fake.start(t)
	o.Client = NewClient(srv.URL, "ads_orchestrator")

	o.ReconcileAll(ctx)
	st, err := db.GetDagsterState(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if st.LastSyncError != "" {
		t.Fatalf("location error should clear after recovery: %q", st.LastSyncError)
	}
	st, err = db.GetDagsterState(ctx, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if st.LastSyncError != unrelated {
		t.Fatalf("unrelated error must be preserved: %q", st.LastSyncError)
	}

	// While the location is still failing, the location error remains and is
	// not cleared by later passes.
	fake.setFail(true)
	o.ReconcileAll(ctx)
	st, err = db.GetDagsterState(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !IsDagsterLocationLoadError(st.LastSyncError) {
		t.Fatalf("still-failing location error must be retained: %q", st.LastSyncError)
	}
	o.ReconcileAll(ctx)
	st2, err := db.GetDagsterState(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if st2.LastSyncError != st.LastSyncError {
		t.Fatalf("still-failing location error changed: %q -> %q", st.LastSyncError, st2.LastSyncError)
	}
}

func TestClearDagsterLocationErrorIfIsConditional(t *testing.T) {
	_, db, id := setupTestOrchestrator(t)
	ctx := context.Background()
	const locErr = "Dagster code location 加载异常: UNAVAILABLE"
	if err := db.SetDagsterLoaded(ctx, id, "", locErr); err != nil {
		t.Fatal(err)
	}
	// A newer unrelated error must not be cleared with a stale expected value.
	if err := db.SetDagsterLoaded(ctx, id, "", "unrelated newer error"); err != nil {
		t.Fatal(err)
	}
	cleared, err := db.ClearDagsterLocationErrorIf(ctx, id, locErr)
	if err != nil || cleared {
		t.Fatalf("expected no clear for changed error: cleared=%v err=%v", cleared, err)
	}
	st, err := db.GetDagsterState(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if st.LastSyncError != "unrelated newer error" {
		t.Fatalf("newer error lost: %q", st.LastSyncError)
	}
	// A workspace with an active release must not be cleared here.
	if err := db.SetDagsterLoaded(ctx, id, "", locErr); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DB().ExecContext(ctx, `UPDATE dagster_state SET active_release_id=? WHERE workspace_id=?`, "rel-1", id); err != nil {
		t.Fatal(err)
	}
	cleared, err = db.ClearDagsterLocationErrorIf(ctx, id, locErr)
	if err != nil || cleared {
		t.Fatalf("expected no clear for active release: cleared=%v err=%v", cleared, err)
	}
	st, err = db.GetDagsterState(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if st.LastSyncError != locErr {
		t.Fatalf("active release error lost: %q", st.LastSyncError)
	}
	// Exact match without active release clears exactly once.
	if _, err := db.DB().ExecContext(ctx, `UPDATE dagster_state SET active_release_id='' WHERE workspace_id=?`, id); err != nil {
		t.Fatal(err)
	}
	cleared, err = db.ClearDagsterLocationErrorIf(ctx, id, locErr)
	if err != nil || !cleared {
		t.Fatalf("expected clear: cleared=%v err=%v", cleared, err)
	}
	cleared, err = db.ClearDagsterLocationErrorIf(ctx, id, locErr)
	if err != nil || cleared {
		t.Fatalf("expected second clear to be a no-op: cleared=%v err=%v", cleared, err)
	}
}

func TestReconcileSerializesConcurrentPasses(t *testing.T) {
	o, _, _ := setupTestOrchestrator(t)
	ctx := context.Background()
	fake := newFakeLocationServer(false)
	fake.delay = 30 * time.Millisecond
	srv := fake.start(t)
	o.Client = NewClient(srv.URL, "ads_orchestrator")

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			o.ReconcileAll(ctx)
		}()
	}
	wg.Wait()
	if got := atomic.LoadInt32(&fake.maxSeen); got != 1 {
		t.Fatalf("concurrent reconcile probes observed: max in-flight=%d", got)
	}
}

func TestManualReconcileDoesNotBlockBehindBackgroundPass(t *testing.T) {
	o, _, id := setupTestOrchestrator(t)
	ctx := context.Background()
	fake := newFakeLocationServer(false)
	fake.delay = 300 * time.Millisecond
	srv := fake.start(t)
	o.Client = NewClient(srv.URL, "ads_orchestrator")

	done := make(chan struct{})
	go func() {
		o.ReconcileAll(ctx)
		close(done)
	}()
	// Wait until the background pass is inside its network probe.
	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(&fake.inFlight) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("background reconcile did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
	start := time.Now()
	o.ReconcileWorkspace(ctx, id)
	if elapsed := time.Since(start); elapsed > 150*time.Millisecond {
		t.Fatalf("manual reconcile blocked behind background pass: %v", elapsed)
	}
	if got := atomic.LoadInt32(&fake.maxSeen); got != 1 {
		t.Fatalf("manual reconcile should not start a parallel probe: max in-flight=%d", got)
	}
	<-done
}

func TestIsDagsterLocationLoadErrorClassification(t *testing.T) {
	locationErrors := []string{
		"Dagster code location 加载异常: dagster._core.errors.DagsterUserCodeUnreachableError: UNAVAILABLE\n",
		"未找到 Dagster code location: ads_orchestrator",
		"连接 Dagster GraphQL 失败: dial tcp: connection refused",
		"Dagster GraphQL HTTP 503: unavailable",
	}
	for _, msg := range locationErrors {
		if !IsDagsterLocationLoadError(msg) {
			t.Fatalf("expected location error: %q", msg)
		}
	}
	unrelated := []string{
		"",
		"Dagster 调度状态尚未完全生效: schedule missing",
		"Dagster 尚未加载目标版本（target=a loaded=b）",
		"publish failed: something else",
	}
	for _, msg := range unrelated {
		if IsDagsterLocationLoadError(msg) {
			t.Fatalf("unexpected location classification for %q", msg)
		}
	}
	// Ensure the client error string keeps the expected prefix used by classification.
	if !strings.HasPrefix("Dagster code location 加载异常: x", dagsterLocationLoadErrPrefix) {
		t.Fatal("prefix mismatch")
	}
}
