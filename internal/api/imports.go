package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/redSun64/LakeRelay/internal/importer"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
)

func (s *Server) uploadFileFromRequest(w http.ResponseWriter, r *http.Request) (string, []byte, error) {
	maxBytes := s.cfg.MaxUploadMB << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+2<<20)
	if err := r.ParseMultipartForm(maxBytes + 1<<20); err != nil {
		return "", nil, fmt.Errorf("读取上传内容失败: %w", err)
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return "", nil, fmt.Errorf("缺少上传文件字段 file")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return "", nil, fmt.Errorf("读取上传文件失败: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return "", nil, fmt.Errorf("文件超过 %d MB 上限", s.cfg.MaxUploadMB)
	}
	if len(data) == 0 {
		return "", nil, fmt.Errorf("文件为空")
	}
	return header.Filename, data, nil
}

func (s *Server) handleImportPreview(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	fileName, data, err := s.uploadFileFromRequest(w, r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_upload", err.Error())
		return
	}
	sheets, err := importer.ParseFile(fileName, data)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "parse_error", err.Error())
		return
	}
	resp := map[string]any{
		"fileName": fileName,
		"sheets":   importer.Preview(sheets),
	}
	if s.imports != nil {
		if staged, serr := s.imports.stageUpload(ws.ID, fileName, data); serr == nil {
			resp["uploadId"] = staged.ID
			resp["expiresAt"] = staged.ExpiresAt.Format(time.RFC3339)
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

type importResponse struct {
	Asset   model.Asset        `json:"asset"`
	Version model.AssetVersion `json:"version"`
}

type importExecRequest struct {
	ws          model.Workspace
	actor       string
	uploadID    string
	fileName    string
	data        []byte
	sheetName   string
	tableName   string
	mode        string
	description string
	columnsJSON string
	runID       string
	onStage     func(stage string, canCancel bool)
	onRun       func(runID string)
}

type importExecResult struct {
	asset      model.Asset
	version    model.AssetVersion
	rowCount   int64
	sizeBytes  int64
	snapshotID int64
	status     int
	code       string
	errMsg     string
}

func (s *Server) handleImport(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	// Parse multipart form even when only uploadId/fields are submitted.
	maxBytes := s.cfg.MaxUploadMB << 20
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes+2<<20)
	_ = r.ParseMultipartForm(maxBytes + 1<<20)

	uploadID := strings.TrimSpace(r.FormValue("uploadId"))
	var fileName string
	var data []byte
	if uploadID != "" {
		var err error
		fileName, data, err = s.imports.readUpload(ws.ID, uploadID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusGone, "upload_expired", "暂存文件已过期，请重新选择文件上传")
				return
			}
			writeError(w, http.StatusBadRequest, "bad_upload", err.Error())
			return
		}
	} else {
		file, header, err := r.FormFile("file")
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_upload", "缺少上传文件字段 file 或 uploadId")
			return
		}
		defer file.Close()
		data, err = io.ReadAll(io.LimitReader(file, maxBytes+1))
		if err != nil {
			writeError(w, http.StatusBadRequest, "bad_upload", fmt.Sprintf("读取上传文件失败: %v", err))
			return
		}
		if int64(len(data)) > maxBytes {
			writeError(w, http.StatusBadRequest, "bad_upload", fmt.Sprintf("文件超过 %d MB 上限", s.cfg.MaxUploadMB))
			return
		}
		if len(data) == 0 {
			writeError(w, http.StatusBadRequest, "bad_upload", "文件为空")
			return
		}
		fileName = header.Filename
	}

	sheetName := strings.TrimSpace(r.FormValue("sheet"))
	tableName := strings.TrimSpace(r.FormValue("table"))
	mode := strings.ToLower(strings.TrimSpace(r.FormValue("mode")))
	if mode == "" {
		mode = "new"
	}
	description := strings.TrimSpace(r.FormValue("description"))
	columnsJSON := r.FormValue("columns")
	isAsync := r.FormValue("async") == "1" || strings.EqualFold(r.FormValue("async"), "true") || r.URL.Query().Get("async") == "1"

	if !importer.ValidIdent(tableName) {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "表名需以字母或下划线开头，仅包含字母、数字、下划线")
		return
	}
	if mode != "new" && mode != "append" && mode != "replace" {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "写入方式必须是 new、append 或 replace")
		return
	}
	actor := principalFrom(r).Actor

	if isAsync {
		jobID := store.NewID("impjob")
		ctx, cancel := context.WithCancel(context.Background())
		job := &ImportJob{
			ID:          jobID,
			WorkspaceID: ws.ID,
			UploadID:    uploadID,
			FileName:    fileName,
			Sheet:       sheetName,
			Table:       tableName,
			Mode:        mode,
			Status:      "queued",
			Stage:       "queued",
			CreatedAt:   model.NowISO(),
			CanCancel:   true,
			cancel:      cancel,
		}
		s.imports.putJob(job)
		s.hub.Publish(ws.ID, "import_job", *job)

		go s.runAsyncImportJob(ctx, jobID, importExecRequest{
			ws:          ws,
			actor:       actor,
			uploadID:    uploadID,
			fileName:    fileName,
			data:        data,
			sheetName:   sheetName,
			tableName:   tableName,
			mode:        mode,
			description: description,
			columnsJSON: columnsJSON,
			onStage: func(stage string, canCancel bool) {
				s.updateImportJob(ws.ID, jobID, func(j *ImportJob) {
					j.Status = "running"
					j.Stage = stage
					j.CanCancel = canCancel
					if j.StartedAt == "" {
						j.StartedAt = model.NowISO()
					}
				})
			},
			onRun: func(runID string) {
				s.updateImportJob(ws.ID, jobID, func(j *ImportJob) {
					j.RunID = runID
				})
			},
		})
		writeJSON(w, http.StatusAccepted, *job)
		return
	}

	res := s.executeImport(r.Context(), importExecRequest{
		ws:          ws,
		actor:       actor,
		uploadID:    uploadID,
		fileName:    fileName,
		data:        data,
		sheetName:   sheetName,
		tableName:   tableName,
		mode:        mode,
		description: description,
		columnsJSON: columnsJSON,
	})
	if res.errMsg != "" {
		writeError(w, res.status, res.code, res.errMsg)
		return
	}
	writeJSON(w, http.StatusCreated, importResponse{Asset: res.asset, Version: res.version})
}

func (s *Server) runAsyncImportJob(ctx context.Context, jobID string, req importExecRequest) {
	defer func() {
		s.imports.updateJob(req.ws.ID, jobID, func(j *ImportJob) {
			j.cancel = nil
		})
	}()

	res := s.executeImport(ctx, req)
	if ctx.Err() != nil {
		s.updateImportJob(req.ws.ID, jobID, func(j *ImportJob) {
			j.Status = "canceled"
			j.Stage = "canceled"
			j.CanCancel = false
			if j.FinishedAt == "" {
				j.FinishedAt = model.NowISO()
			}
		})
		return
	}
	if res.errMsg != "" {
		s.updateImportJob(req.ws.ID, jobID, func(j *ImportJob) {
			j.Status = "failed"
			j.Stage = "failed"
			j.Error = res.errMsg
			j.CanCancel = false
			j.FinishedAt = model.NowISO()
		})
		return
	}
	s.updateImportJob(req.ws.ID, jobID, func(j *ImportJob) {
		j.Status = "completed"
		j.Stage = "completed"
		j.AssetID = res.asset.ID
		j.Version = res.version.Version
		j.RowCount = res.rowCount
		j.SizeBytes = res.sizeBytes
		j.SnapshotID = res.snapshotID
		j.CanCancel = false
		j.FinishedAt = model.NowISO()
	})
}

func (s *Server) executeImport(ctx context.Context, req importExecRequest) importExecResult {
	ws := req.ws
	tableName := req.tableName
	fileName := req.fileName
	mode := req.mode
	description := req.description
	stage := func(name string, canCancel bool) {
		if req.onStage != nil {
			req.onStage(name, canCancel)
		}
	}

	// Acquire single-writer import slot while honoring cancellation while queued.
	select {
	case s.importSem <- struct{}{}:
		defer func() { <-s.importSem }()
	case <-ctx.Done():
		return importExecResult{status: http.StatusRequestTimeout, code: "canceled", errMsg: "任务已取消"}
	}

	stage("parsing", true)
	sheets, err := importer.ParseFile(fileName, req.data)
	if err != nil {
		return importExecResult{status: http.StatusUnprocessableEntity, code: "parse_error", errMsg: err.Error()}
	}
	if ctx.Err() != nil {
		return importExecResult{status: http.StatusRequestTimeout, code: "canceled", errMsg: "任务已取消"}
	}
	sheet, err := importer.FindSheet(sheets, req.sheetName)
	if err != nil {
		return importExecResult{status: http.StatusUnprocessableEntity, code: "validation_error", errMsg: err.Error()}
	}
	if len(sheet.Rows) == 0 {
		return importExecResult{status: http.StatusUnprocessableEntity, code: "validation_error", errMsg: "工作表没有数据行"}
	}

	stage("validating", true)
	columns, err := importer.ColumnsFromJSON(req.columnsJSON)
	if err != nil {
		return importExecResult{status: http.StatusBadRequest, code: "bad_columns", errMsg: err.Error()}
	}
	if columns == nil {
		columns = make([]model.Column, len(sheet.Header))
		for i, h := range sheet.Header {
			columns[i] = importer.InferColumn(h, sheet.Rows, i)
		}
	}
	if err := importer.ValidateColumns(sheet.Header, columns, sheet.Rows); err != nil {
		return importExecResult{status: http.StatusUnprocessableEntity, code: "validation_error", errMsg: err.Error()}
	}
	rows, err := importer.ConvertRows(sheet.Rows, columns)
	if err != nil {
		return importExecResult{status: http.StatusUnprocessableEntity, code: "conversion_error", errMsg: err.Error()}
	}
	if ctx.Err() != nil {
		return importExecResult{status: http.StatusRequestTimeout, code: "canceled", errMsg: "任务已取消"}
	}

	start := time.Now()
	startedAt := model.NowISO()
	run, _ := s.store.CreateRun(ctx, model.Run{
		WorkspaceID: ws.ID, TargetType: "import", TargetID: tableName, TargetName: tableName, Trigger: "manual",
		BizDate: time.Now().UTC().Format("2006-01-02"), Status: "running", StartedAt: startedAt,
	})
	if run.ID != "" && req.onRun != nil {
		req.onRun(run.ID)
	}
	finishRun := func(status string, rowsRead, rowsWritten int64, errMsg, logExcerpt string) {
		if run.ID == "" {
			return
		}
		run.Status, run.RowsRead, run.RowsWritten, run.Error = status, rowsRead, rowsWritten, errMsg
		run.DurationMs = time.Since(start).Milliseconds()
		run.LogExcerpt = logExcerpt
		_ = s.store.FinishRun(context.Background(), run)
		if status == "failed" {
			s.audit(ws.ID, "admin", "error", req.actor, "import_failed", tableName, time.Since(start).Milliseconds(), errMsg)
		}
	}

	existing, findErr := s.store.FindAssetByName(ctx, ws.ID, "main", tableName)
	exists := findErr == nil
	if findErr != nil && !errors.Is(findErr, store.ErrNotFound) {
		finishRun("failed", 0, 0, findErr.Error(), "lookup asset failed")
		return importExecResult{status: http.StatusInternalServerError, code: "internal_error", errMsg: findErr.Error()}
	}
	if mode == "new" && exists {
		msg := "表名已占用，请更换表名或选择 append/replace"
		finishRun("failed", int64(len(rows)), 0, msg, msg)
		return importExecResult{status: http.StatusConflict, code: "conflict", errMsg: msg}
	}
	if mode != "new" && !exists {
		msg := "目标表不存在，无法追加或覆盖"
		finishRun("failed", int64(len(rows)), 0, msg, msg)
		return importExecResult{status: http.StatusNotFound, code: "asset_not_found", errMsg: msg}
	}
	if exists && existing.Origin != "file" {
		msg := "仅可对文件导入表执行追加或覆盖"
		finishRun("failed", int64(len(rows)), 0, msg, msg)
		return importExecResult{status: http.StatusConflict, code: "conflict", errMsg: msg}
	}
	if mode == "append" && exists {
		if len(existing.Columns) != len(columns) {
			msg := "追加时字段数量需要与已有表一致"
			finishRun("failed", int64(len(rows)), 0, msg, msg)
			return importExecResult{status: http.StatusUnprocessableEntity, code: "schema_mismatch", errMsg: msg}
		}
		for i := range columns {
			a := existing.Columns[i]
			b := columns[i]
			if a.Name != b.Name || strings.ToUpper(a.Type) != strings.ToUpper(b.Type) {
				msg := fmt.Sprintf("追加时字段 %s(%s) 与已有字段 %s(%s) 不一致", b.Name, b.Type, a.Name, a.Type)
				finishRun("failed", int64(len(rows)), 0, msg, msg)
				return importExecResult{status: http.StatusUnprocessableEntity, code: "schema_mismatch", errMsg: msg}
			}
		}
		columns = existing.Columns
	}

	assetID := ""
	versionNum := 1
	if exists {
		assetID = existing.ID
		versionNum = existing.CurrentVersion + 1
	} else {
		assetID = store.NewID("asset")
	}
	versionDir := filepath.Join(s.cfg.DataDir, "workspaces", ws.ID, "assets", assetID, fmt.Sprintf("v%d", versionNum))
	targetPath := filepath.Join(versionDir, "data.parquet")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		finishRun("failed", 0, 0, err.Error(), "create version dir failed")
		return importExecResult{status: http.StatusInternalServerError, code: "storage_error", errMsg: err.Error()}
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(versionDir)
		}
	}()

	var sizeBytes int64
	var totalRows int64
	var version model.AssetVersion
	var savedAsset model.Asset
	useLake := ws.DuckLakeEnabled && s.duckLake != nil && s.duckLakeAvailable()
	if useLake && mode == "append" && exists {
		if oldVer, oerr := s.store.GetAssetVersion(ctx, existing.CurrentVersionID); oerr == nil && oldVer.DuckLake == nil {
			msg := "该历史资产未接入 DuckLake，请使用 replace（覆盖）导入迁入统一存储"
			finishRun("failed", int64(len(rows)), 0, msg, msg)
			return importExecResult{status: http.StatusConflict, code: "legacy_asset", errMsg: msg}
		}
	}

	stage("staging", true)
	stagePath := filepath.Join(versionDir, "incoming.parquet")
	sizeBytes, err = s.engine.WriteParquet(ctx, stagePath, tableName, columns, rows)
	if err != nil {
		if ctx.Err() != nil {
			finishRun("canceled", int64(len(rows)), 0, "任务已取消", "canceled while staging")
			return importExecResult{status: http.StatusRequestTimeout, code: "canceled", errMsg: "任务已取消"}
		}
		finishRun("failed", 0, 0, err.Error(), "write staging parquet failed")
		return importExecResult{status: http.StatusInternalServerError, code: "storage_error", errMsg: "写入暂存 Parquet 失败: " + err.Error()}
	}
	if ctx.Err() != nil {
		finishRun("canceled", int64(len(rows)), 0, "任务已取消", "canceled before publish")
		return importExecResult{status: http.StatusRequestTimeout, code: "canceled", errMsg: "任务已取消"}
	}
	if mode == "append" {
		totalRows = existing.RowCount + int64(len(rows))
	} else {
		totalRows = int64(len(rows))
	}
	assetDesc := description
	if assetDesc == "" {
		if exists {
			assetDesc = existing.Description
		} else {
			assetDesc = fmt.Sprintf("文件 %s 导入（工作表 %s）", fileName, sheet.Name)
		}
	}
	folder := "ODS / 贴源层"
	if exists && existing.Folder != "" {
		folder = existing.Folder
	}
	// Publish directly into the unified workspace DuckLake catalog when runtime is available.
	if useLake {
		// Once snapshot publication begins, disallow mid-flight cancel to keep catalog consistent.
		stage("publishing", false)
		rawBytes, _ := os.ReadFile(stagePath)
		sum := sha256.Sum256(rawBytes)
		candidateHash := hex.EncodeToString(sum[:])
		runKey := store.NewID("imp")
		versionID := store.NewID("ver")
		expectedParent := ""
		if exists {
			expectedParent = existing.CurrentVersionID
		}
		entryKey := fmt.Sprintf("import:%s:%s", assetID, runKey)
		payloadSum := sha256.Sum256([]byte(strings.Join([]string{entryKey, "import", "main", tableName, assetID, versionID, candidateHash, mode}, "|")))
		now := model.NowISO()
		entry := model.DuckLakePublicationEntry{
			EntryKey: entryKey, Kind: "import", Schema: "main", Table: tableName,
			AssetID: assetID, AssetVersionID: versionID, AssetVersionNumber: versionNum,
			AssetName: tableName, Origin: "file", Description: assetDesc, Folder: folder,
			IsNewAsset: !exists, ExpectedParentVersion: expectedParent,
			CandidateFiles: []string{stagePath}, CandidateHash: candidateHash,
			PayloadHash: hex.EncodeToString(payloadSum[:]), RowCount: totalRows, SizeBytes: sizeBytes,
			RunKey: runKey, RawRowCount: int64(len(rows)), PublishedAt: now, Columns: columns,
		}
		pub := model.DuckLakePublication{
			ID: store.NewID("pub"), WorkspaceID: ws.ID, CatalogID: s.duckLake.CatalogID(ws),
			Kind: "import", OwnerID: assetID, RunKey: runKey, TargetAssetID: assetID,
			Schema: "main", Table: tableName, CandidateHash: candidateHash,
			ExpectedParentVersionID: expectedParent, RawRowCount: int64(len(rows)),
			Mode: mode, Description: assetDesc, Folder: folder,
			Entries: []model.DuckLakePublicationEntry{entry}, Status: "pending",
		}
		if _, err := s.store.CreatePublication(ctx, pub); err != nil {
			finishRun("failed", int64(len(rows)), 0, err.Error(), "create import publication failed")
			return importExecResult{status: http.StatusInternalServerError, code: "storage_error", errMsg: err.Error()}
		}
		confirmed, err := s.duckLake.PublishImportPublication(context.Background(), ws, pub)
		if err != nil {
			finishRun("failed", int64(len(rows)), 0, err.Error(), "ducklake import publish failed")
			return importExecResult{status: http.StatusUnprocessableEntity, code: "ducklake_publish_error", errMsg: err.Error()}
		}
		version, _ = s.store.GetAssetVersion(context.Background(), versionID)
		savedAsset, _ = s.store.GetAsset(context.Background(), ws.ID, assetID)
		// Keep cleanup=true so the temporary staging Parquet is deleted after commit.
		logExcerpt := fmt.Sprintf("[INFO] import file=%s sheet=%s table=%s mode=%s rows=%d version=v%d\n[INFO] ducklake snapshot=%d catalog=%s\n[INFO] committed and published current pointer",
			fileName, sheet.Name, tableName, mode, len(rows), version.Version, confirmed.SnapshotID, confirmed.CatalogID)
		finishRun("success", int64(len(rows)), int64(len(rows)), "", logExcerpt)
		s.audit(ws.ID, "admin", "info", req.actor, "import_file", tableName, time.Since(start).Milliseconds(),
			fmt.Sprintf("导入 %d 行到 DuckLake 表 %s（%s，v%d，snap #%d）", len(rows), tableName, mode, version.Version, confirmed.SnapshotID))
		s.hub.Publish(ws.ID, "import", map[string]any{"assetId": savedAsset.ID, "name": savedAsset.Name, "version": version.Version, "rows": len(rows), "snapshotId": confirmed.SnapshotID})
		if req.uploadID != "" {
			s.imports.consumeUpload(ws.ID, req.uploadID)
		}
		return importExecResult{
			asset: savedAsset, version: version, rowCount: int64(len(rows)),
			sizeBytes: sizeBytes, snapshotID: confirmed.SnapshotID, status: http.StatusCreated,
		}
	}

	stage("publishing", false)
	if mode == "append" {
		oldVer, err := s.store.GetAssetVersion(ctx, existing.CurrentVersionID)
		if err != nil {
			finishRun("failed", 0, 0, err.Error(), "read current version failed")
			return importExecResult{status: http.StatusInternalServerError, code: "storage_error", errMsg: err.Error()}
		}
		sizeBytes, err = s.engine.CombineParquet(ctx, oldVer.StoragePath, stagePath, targetPath)
		_ = os.Remove(stagePath)
		if err != nil {
			finishRun("failed", 0, 0, err.Error(), "merge parquet failed")
			return importExecResult{status: http.StatusInternalServerError, code: "storage_error", errMsg: "合并 Parquet 失败: " + err.Error()}
		}
		version = model.AssetVersion{WorkspaceID: ws.ID, Version: versionNum, StoragePath: targetPath, RowCount: totalRows, SizeBytes: sizeBytes, Columns: columns}
	} else {
		if err := os.Rename(stagePath, targetPath); err != nil {
			finishRun("failed", 0, 0, err.Error(), "move parquet failed")
			return importExecResult{status: http.StatusInternalServerError, code: "storage_error", errMsg: err.Error()}
		}
		version = model.AssetVersion{WorkspaceID: ws.ID, Version: versionNum, StoragePath: targetPath, RowCount: totalRows, SizeBytes: sizeBytes, Columns: columns}
	}
	_, sample, err := s.engine.ReadSample(ctx, targetPath, 100)
	if err != nil {
		finishRun("failed", 0, 0, err.Error(), "read sample failed")
		return importExecResult{status: http.StatusInternalServerError, code: "storage_error", errMsg: "读取样本失败: " + err.Error()}
	}
	version.SampleRows = sample

	if mode == "new" {
		savedAsset, err = s.store.CreateAssetWithVersion(ctx, model.Asset{
			ID: assetID, WorkspaceID: ws.ID, Name: tableName, Schema: "main", ConnectionID: model.LocalConnectionID,
			StorageEngine: "duckdb", Dialect: "duckdb", Origin: "file", Description: assetDesc, Folder: folder,
		}, version)
		if err != nil {
			msg := err.Error()
			if errors.Is(err, store.ErrConflict) {
				msg = "表名已占用"
				finishRun("failed", int64(len(rows)), 0, msg, msg)
				return importExecResult{status: http.StatusConflict, code: "conflict", errMsg: msg}
			}
			finishRun("failed", int64(len(rows)), 0, msg, msg)
			return importExecResult{status: http.StatusInternalServerError, code: "storage_error", errMsg: msg}
		}
	} else {
		var descPtr, folderPtr *string
		if description != "" && description != existing.Description {
			descPtr = &description
		}
		savedVersion, err := s.store.AddAssetVersion(ctx, assetID, version, descPtr, folderPtr)
		if err != nil {
			finishRun("failed", int64(len(rows)), 0, err.Error(), "commit asset version failed")
			return importExecResult{status: http.StatusInternalServerError, code: "storage_error", errMsg: err.Error()}
		}
		version = savedVersion
		savedAsset, err = s.store.GetAsset(ctx, ws.ID, assetID)
		if err != nil {
			finishRun("failed", int64(len(rows)), int64(len(rows)), err.Error(), "reload asset failed")
			return importExecResult{status: http.StatusInternalServerError, code: "internal_error", errMsg: err.Error()}
		}
	}
	version.StoragePath = targetPath
	cleanup = false
	logExcerpt := fmt.Sprintf("[INFO] import file=%s sheet=%s table=%s mode=%s rows=%d version=v%d\n[INFO] parquet=%s size=%d bytes\n[INFO] committed and published current pointer",
		fileName, sheet.Name, tableName, mode, len(rows), version.Version, targetPath, sizeBytes)
	finishRun("success", int64(len(rows)), int64(len(rows)), "", logExcerpt)
	s.audit(ws.ID, "admin", "info", req.actor, "import_file", tableName, time.Since(start).Milliseconds(),
		fmt.Sprintf("导入 %d 行到 %s（%s，v%d）", len(rows), tableName, mode, version.Version))
	s.hub.Publish(ws.ID, "import", map[string]any{"assetId": savedAsset.ID, "name": savedAsset.Name, "version": version.Version, "rows": len(rows)})
	if req.uploadID != "" {
		s.imports.consumeUpload(ws.ID, req.uploadID)
	}
	return importExecResult{
		asset: savedAsset, version: version, rowCount: int64(len(rows)),
		sizeBytes: sizeBytes, status: http.StatusCreated,
	}
}

func (s *Server) duckLakeAvailable() bool {
	extDir := strings.TrimSpace(os.Getenv("ADS_DUCKDB_EXTENSION_DIR"))
	if extDir == "" {
		return false
	}
	_, err := os.Stat(extDir)
	return err == nil
}

// ---------- asset handlers ----------

func (s *Server) handleListAssets(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	assets, err := s.store.ListAssets(r.Context(), ws.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"assets": assets})
}

func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	asset, err := s.store.GetAsset(r.Context(), ws.ID, chi.URLParam(r, "assetId"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "资产不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	// Enrich with lightweight provenance (Scenario 08: source task, versions, executions, direct lineage).
	rawBytes, _ := json.Marshal(asset)
	resp := map[string]any{}
	_ = json.Unmarshal(rawBytes, &resp)
	execs, _ := s.store.ListDagsterExecutions(r.Context(), ws.ID, "", "", "", asset.ID, 30)
	resp["recentExecutions"] = execs
	curPeriod := s.store.GetAssetCurrentLogicalPeriod(r.Context(), ws.ID, asset.ID)
	resp["currentLogicalPeriod"] = curPeriod
	// D1: Distinguish clearly between:
	// - currentVersionId / lastSuccessVersionId (formal current asset pointer — never demoted by historical runs!)
	// - latestCompletedExecution (most recently finished run, even if historical)
	resp["lastSuccessVersionId"] = asset.CurrentVersionID
	if len(execs) > 0 {
		resp["lastExecution"] = execs[0]
		if latest, ok, err := s.store.SuccessfulAssetExecution(r.Context(), ws.ID, asset.ID, ""); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		} else if ok {
			resp["latestCompletedExecution"] = latest
		}
		if asset.CurrentVersionID != "" {
			if current, ok, err := s.store.SuccessfulAssetExecution(r.Context(), ws.ID, asset.ID, asset.CurrentVersionID); err != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
				return
			} else if ok {
				resp["lastSuccessAt"] = current.FinishedAt
				resp["lastSuccessRowCount"] = current.RowCount
				resp["lastDagsterRunId"] = current.DagsterRunID
				resp["lastReleaseId"] = current.ReleaseID
			}
		}
	}
	tasks, _ := s.store.ListScheduledTasks(r.Context(), ws.ID)
	var sourceTaskID string
	for _, t := range tasks {
		if (asset.SourceJobID != "" && t.Kind == "sync" && t.RefID == asset.SourceJobID) ||
			(asset.ModelID != "" && t.Kind == "model" && t.RefID == asset.ModelID) {
			sourceTaskID = t.ID
			resp["sourceTask"] = map[string]any{
				"taskId": t.ID, "name": t.Name, "kind": t.Kind, "refId": t.RefID,
				"outputId": t.OutputID, "outputName": t.OutputName, "enabled": t.Enabled,
				"publishedRevision": t.PublishedRevision,
			}
			break
		}
	}
	upstreams := []map[string]any{}
	downstreams := []map[string]any{}
	if sourceTaskID != "" {
		for _, t := range tasks {
			if t.ID == sourceTaskID {
				for _, d := range t.Dependencies {
					if d.Ignored {
						continue
					}
					upstreams = append(upstreams, map[string]any{
						"taskId": d.UpstreamTaskID, "outputName": d.UpstreamOutputName,
						"assetId": d.UpstreamAssetID, "depType": d.DepType, "source": d.Source,
					})
				}
			} else {
				for _, d := range t.Dependencies {
					if !d.Ignored && d.UpstreamTaskID == sourceTaskID {
						downstreams = append(downstreams, map[string]any{
							"taskId": t.ID, "name": t.Name, "outputName": t.OutputName,
							"depType": d.DepType, "source": d.Source,
						})
						break
					}
				}
			}
		}
	}
	resp["directUpstreams"] = upstreams
	resp["directDownstreams"] = downstreams
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handlePatchAsset(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	asset, err := s.store.GetAsset(r.Context(), ws.ID, chi.URLParam(r, "assetId"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "资产不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	var req struct {
		Description *string `json:"description"`
		Folder      *string `json:"folder"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求 JSON 非法: "+err.Error())
		return
	}
	desc, folder := asset.Description, asset.Folder
	if req.Description != nil {
		desc = *req.Description
	}
	if req.Folder != nil {
		folder = *req.Folder
	}
	if err := s.store.UpdateAssetMeta(r.Context(), ws.ID, asset.ID, desc, folder); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	asset.Description, asset.Folder = desc, folder
	writeJSON(w, http.StatusOK, asset)
}

func (s *Server) handleListAssetVersions(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	assetID := chi.URLParam(r, "assetId")
	versions, err := s.store.ListAssetVersions(r.Context(), ws.ID, assetID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	for i := range versions {
		versions[i].StoragePath = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}
