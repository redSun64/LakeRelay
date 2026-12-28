package sync

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/syncfilter"
)

// Only the direct Studio API needs a restart marker. A Dagster retry reuses
// its frozen definition, run key and logical period through the execute API.
type ManualResume struct {
	Definition string
	Context    model.RunContext
}

func (r *Runner) trackManual(ctx context.Context, job model.SyncJob, batch model.SyncBatch) (func(), error) {
	if r.RunContext == nil {
		rc, err := syncfilter.BuildRunContext(time.Now().UTC(), "Asia/Shanghai", "", 0)
		if err != nil {
			return nil, err
		}
		r.RunContext = &rc
	}
	raw, err := json.Marshal(ManualResume{Definition: syncDefinitionHash(job), Context: *r.RunContext})
	if err != nil {
		return nil, err
	}
	db := r.Store.DB()
	if _, err = db.ExecContext(ctx, "UPDATE sync_batches SET manual_resume=? WHERE id=?", string(raw), batch.ID); err != nil {
		return nil, err
	}
	// Normal completion, failure and cancellation are terminal. Only process
	// death leaves a marker. Check terminal status again during startup.
	return func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.ExecContext(cleanup, "UPDATE sync_batches SET manual_resume='' WHERE id=?", batch.ID); err != nil {
			slog.Warn("clear sync recovery marker", "batch", batch.ID, "err", err)
		}
	}, nil
}

func (m ManualResume) Matches(job model.SyncJob) bool {
	return job.Mode == "full" && job.StorageMode == "s3" && job.Status == "running" && m.Definition == syncDefinitionHash(job)
}
