package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
)

const (
	importUploadTTL = 30 * time.Minute
	importJobTTL    = 24 * time.Hour
)

var safeUploadIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{4,80}$`)

type stagedImportUpload struct {
	ID          string
	WorkspaceID string
	FileName    string
	FilePath    string
	SizeBytes   int64
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

type ImportJob struct {
	ID          string `json:"id"`
	RunID       string `json:"runId,omitempty"`
	WorkspaceID string `json:"workspaceId"`
	UploadID    string `json:"uploadId,omitempty"`
	FileName    string `json:"fileName"`
	Sheet       string `json:"sheet"`
	Table       string `json:"table"`
	Mode        string `json:"mode"`   // "new" | "append" | "replace"
	Status      string `json:"status"` // "queued" | "running" | "completed" | "failed" | "canceled"
	Stage       string `json:"stage"`  // "queued" | "parsing" | "validating" | "staging" | "publishing" | "completed" | "failed" | "canceled"
	RowCount    int64  `json:"rowCount,omitempty"`
	SizeBytes   int64  `json:"sizeBytes,omitempty"`
	AssetID     string `json:"assetId,omitempty"`
	Version     int    `json:"version,omitempty"`
	SnapshotID  int64  `json:"snapshotId,omitempty"`
	Error       string `json:"error,omitempty"`
	CreatedAt   string `json:"createdAt"`
	StartedAt   string `json:"startedAt,omitempty"`
	FinishedAt  string `json:"finishedAt,omitempty"`
	CanCancel   bool   `json:"canCancel"`

	cancel    context.CancelFunc
	hidden    bool
	updatedAt time.Time
}

type importManager struct {
	mu      sync.Mutex
	baseDir string
	uploads map[string]*stagedImportUpload
	jobs    map[string]*ImportJob
	hidden  map[string]bool // runIDs dismissed from drawer
}

func newImportManager(dataDir string) *importManager {
	dir := filepath.Join(dataDir, "tmp", "imports")
	_ = os.MkdirAll(dir, 0o700)
	return &importManager{
		baseDir: dir,
		uploads: map[string]*stagedImportUpload{},
		jobs:    map[string]*ImportJob{},
		hidden:  map[string]bool{},
	}
}

func (m *importManager) close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.cancel != nil && j.CanCancel {
			j.cancel()
		}
	}
}

func (m *importManager) cleanupLocked(now time.Time) {
	for id, u := range m.uploads {
		if now.After(u.ExpiresAt) {
			_ = os.Remove(u.FilePath)
			delete(m.uploads, id)
		}
	}
	cutoff := now.Add(-importJobTTL)
	for id, j := range m.jobs {
		if (j.Status == "completed" || j.Status == "failed" || j.Status == "canceled") && j.updatedAt.Before(cutoff) {
			delete(m.jobs, id)
		}
	}
}

func (m *importManager) stageUpload(wsID, fileName string, data []byte) (*stagedImportUpload, error) {
	if err := os.MkdirAll(m.baseDir, 0o700); err != nil {
		return nil, err
	}
	id := store.NewID("upl")
	if !safeUploadIDRe.MatchString(id) {
		return nil, fmt.Errorf("invalid generated upload id")
	}
	target := filepath.Join(m.baseDir, id+".bin")
	cleanBase := filepath.Clean(m.baseDir) + string(os.PathSeparator)
	if !strings.HasPrefix(filepath.Clean(target), cleanBase) {
		return nil, fmt.Errorf("invalid staging path")
	}
	if err := os.WriteFile(target, data, 0o600); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	entry := &stagedImportUpload{
		ID:          id,
		WorkspaceID: wsID,
		FileName:    fileName,
		FilePath:    target,
		SizeBytes:   int64(len(data)),
		CreatedAt:   now,
		ExpiresAt:   now.Add(importUploadTTL),
	}
	m.mu.Lock()
	m.cleanupLocked(now)
	m.uploads[id] = entry
	m.mu.Unlock()
	return entry, nil
}

func (m *importManager) readUpload(wsID, uploadID string) (string, []byte, error) {
	uploadID = strings.TrimSpace(uploadID)
	if !safeUploadIDRe.MatchString(uploadID) {
		return "", nil, fmt.Errorf("无效的 uploadId")
	}
	now := time.Now().UTC()
	m.mu.Lock()
	m.cleanupLocked(now)
	u, ok := m.uploads[uploadID]
	if !ok || u.WorkspaceID != wsID {
		m.mu.Unlock()
		return "", nil, store.ErrNotFound
	}
	fileName := u.FileName
	filePath := u.FilePath
	// Extend TTL slightly while active user configures columns.
	u.ExpiresAt = now.Add(importUploadTTL)
	m.mu.Unlock()

	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", nil, store.ErrNotFound
	}
	return fileName, data, nil
}

func (m *importManager) consumeUpload(wsID, uploadID string) {
	uploadID = strings.TrimSpace(uploadID)
	if uploadID == "" {
		return
	}
	m.mu.Lock()
	if u, ok := m.uploads[uploadID]; ok && u.WorkspaceID == wsID {
		_ = os.Remove(u.FilePath)
		delete(m.uploads, uploadID)
	}
	m.mu.Unlock()
}

func (m *importManager) putJob(j *ImportJob) {
	m.mu.Lock()
	m.cleanupLocked(time.Now().UTC())
	j.updatedAt = time.Now().UTC()
	m.jobs[j.ID] = j
	m.mu.Unlock()
}

func (m *importManager) updateJob(wsID, jobID string, fn func(j *ImportJob)) (ImportJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[jobID]
	if !ok || j.WorkspaceID != wsID {
		return ImportJob{}, false
	}
	fn(j)
	j.updatedAt = time.Now().UTC()
	return *j, true
}

func (m *importManager) listJobs(wsID string) ([]ImportJob, map[string]bool, map[string]bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cleanupLocked(time.Now().UTC())
	out := make([]ImportJob, 0)
	seenRuns := make(map[string]bool)
	hidden := make(map[string]bool, len(m.hidden))
	for k, v := range m.hidden {
		hidden[k] = v
	}
	for _, j := range m.jobs {
		if j.WorkspaceID != wsID {
			continue
		}
		if j.RunID != "" {
			seenRuns[j.RunID] = true
		}
		if j.hidden {
			continue
		}
		out = append(out, *j)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out, seenRuns, hidden
}

func (m *importManager) hasActive(wsID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, j := range m.jobs {
		if j.WorkspaceID == wsID && (j.Status == "queued" || j.Status == "running") {
			return true
		}
	}
	return false
}

func (m *importManager) purgeWorkspace(wsID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, u := range m.uploads {
		if u.WorkspaceID == wsID {
			_ = os.Remove(u.FilePath)
			delete(m.uploads, id)
		}
	}
	for id, j := range m.jobs {
		if j.WorkspaceID == wsID {
			if j.RunID != "" {
				delete(m.hidden, j.RunID)
			}
			delete(m.jobs, id)
		}
	}
}

func (m *importManager) deleteOrCancel(wsID, jobID string) (canceled bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j, ok := m.jobs[jobID]; ok && j.WorkspaceID == wsID {
		if j.Status == "queued" || j.Status == "running" {
			if !j.CanCancel {
				return false, errors.New("正在提交 DuckLake 快照，暂不支持取消")
			}
			if j.cancel != nil {
				j.cancel()
			}
			j.Status = "canceled"
			j.Stage = "canceled"
			j.CanCancel = false
			j.FinishedAt = model.NowISO()
			j.updatedAt = time.Now().UTC()
			return true, nil
		}
		j.hidden = true
		if j.RunID != "" {
			m.hidden[j.RunID] = true
		}
		return false, nil
	}
	// Historical run item dismissed by runId.
	if strings.HasPrefix(jobID, "run_") || strings.HasPrefix(jobID, "run-") {
		m.hidden[jobID] = true
		return false, nil
	}
	return false, store.ErrNotFound
}

func (s *Server) listMergedImportJobs(ctx context.Context, wsID string) []ImportJob {
	jobs, seenRuns, hidden := s.imports.listJobs(wsID)
	runs, _, err := s.store.ListRunsFiltered(ctx, wsID, store.RunFilter{TargetType: "import", Limit: 30})
	if err == nil {
		cutoff := time.Now().UTC().Add(-importJobTTL)
		for _, r := range runs {
			if seenRuns[r.ID] || hidden[r.ID] {
				continue
			}
			if r.StartedAt != "" {
				if ts, perr := time.Parse(time.RFC3339, r.StartedAt); perr == nil && ts.Before(cutoff) {
					continue
				}
			}
			status := r.Status
			stage := r.Status
			errMsg := r.Error
			if status == "success" {
				status = "completed"
				stage = "completed"
			} else if status == "running" {
				// Not tracked in memory => interrupted by previous restart.
				status = "failed"
				stage = "failed"
				if errMsg == "" {
					errMsg = "任务被服务重启中断，请重新导入"
				}
			}
			rows := r.RowsWritten
			if rows == 0 {
				rows = r.RowsRead
			}
			jobs = append(jobs, ImportJob{
				ID:          r.ID,
				RunID:       r.ID,
				WorkspaceID: wsID,
				FileName:    r.TargetName,
				Table:       r.TargetName,
				Status:      status,
				Stage:       stage,
				RowCount:    rows,
				Error:       errMsg,
				CreatedAt:   r.StartedAt,
				StartedAt:   r.StartedAt,
				FinishedAt:  r.FinishedAt,
				CanCancel:   false,
			})
		}
	}
	sort.Slice(jobs, func(i, j int) bool {
		return jobs[i].CreatedAt > jobs[j].CreatedAt
	})
	return jobs
}

func (s *Server) handleListImports(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	writeJSON(w, http.StatusOK, map[string]any{"imports": s.listMergedImportJobs(r.Context(), ws.ID)})
}

func (s *Server) handleDeleteImport(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	jobID := chi.URLParam(r, "jobId")
	canceled, err := s.imports.deleteOrCancel(ws.ID, jobID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "导入任务不存在")
			return
		}
		writeError(w, http.StatusConflict, "cannot_cancel", err.Error())
		return
	}
	if canceled {
		if j, ok := s.imports.updateJob(ws.ID, jobID, func(*ImportJob) {}); ok {
			s.hub.Publish(ws.ID, "import_job", j)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "canceled": canceled})
}

func (s *Server) handleListBackgroundTasks(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	imports := s.listMergedImportJobs(r.Context(), ws.ID)
	exports := s.bundles.list(ws.ID)
	active := 0
	for _, j := range imports {
		if j.Status == "queued" || j.Status == "running" {
			active++
		}
	}
	for _, j := range exports {
		if j.Status == "queued" || j.Status == "running" {
			active++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"imports":     imports,
		"exports":     exports,
		"activeCount": active,
	})
}

func (s *Server) updateImportJob(wsID, jobID string, fn func(j *ImportJob)) {
	if updated, ok := s.imports.updateJob(wsID, jobID, fn); ok {
		s.hub.Publish(wsID, "import_job", updated)
	}
}
