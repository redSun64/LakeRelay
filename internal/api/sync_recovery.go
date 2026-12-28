package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/redSun64/LakeRelay/internal/sync"
)

// Snapshot pending API runs before serving requests. No independent scheduling
// loop: a startup can enqueue each interrupted batch at most once.
func (s *Server) resumeManualSyncs() {
	if s.store.Driver() != "postgres" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rows, err := s.store.DB().QueryContext(ctx, "SELECT workspace_id,job_id,id,run_key,manual_resume FROM sync_batches WHERE manual_resume<>'' AND status IN ('running','staged','publishing')")
	if err != nil {
		slog.Error("read interrupted syncs", "err", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var ws, job, batch, key, raw string
		if err = rows.Scan(&ws, &job, &batch, &key, &raw); err != nil {
			slog.Error("read sync marker", "err", err)
			return
		}
		var saved sync.ManualResume
		if json.Unmarshal([]byte(raw), &saved) != nil {
			slog.Error("invalid sync marker", "batch", batch)
			continue
		}
		runCtx, stop := context.WithCancel(context.Background())
		if _, busy := s.syncCancels.LoadOrStore(job, stop); busy {
			stop()
			continue
		}
		go func() {
			defer stop()
			defer s.syncCancels.Delete(job)
			select {
			case s.syncSem <- struct{}{}:
				defer func() { <-s.syncSem }()
			case <-runCtx.Done():
				return
			}
			current, e := s.store.GetSyncJob(runCtx, ws, job)
			if e != nil || !saved.Matches(current) {
				slog.Warn("skip changed or stopped sync", "job", job)
				return
			}
			latest, e := s.store.GetLatestSyncBatch(runCtx, job)
			if e != nil || latest.ID != batch {
				return
			}
			r := s.syncRunner()
			r.RunContext = &saved.Context
			slog.Info("resuming interrupted Studio sync", "job", job, "runKey", key)
			out, e := r.Run(runCtx, ws, job, key)
			status := out.Batch.Status
			if e != nil {
				status = "failed"
				slog.Warn("resume Studio sync", "job", job, "err", e)
			}
			s.hub.Publish(ws, "sync", map[string]any{"jobId": job, "runKey": key, "status": status})
		}()
	}
	if err = rows.Err(); err != nil {
		slog.Error("read interrupted syncs", "err", err)
	}
}
