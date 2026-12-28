package sync

import (
	"testing"

	"github.com/redSun64/LakeRelay/internal/model"
)

func TestManualResumeScope(t *testing.T) {
	job := model.SyncJob{ID: "orders", Mode: "full", StorageMode: "s3", Status: "running", TargetTable: "orders"}
	saved := ManualResume{Definition: syncDefinitionHash(job)}
	if !saved.Matches(job) {
		t.Fatal("interrupted full load must resume")
	}
	for _, status := range []string{"idle", "canceled", "success", "failed"} {
		other := job
		other.Status = status
		if saved.Matches(other) {
			t.Errorf("must not resume %s", status)
		}
	}
	job.TargetTable = "edited"
	if saved.Matches(job) {
		t.Fatal("must not resume a modified job")
	}
}
