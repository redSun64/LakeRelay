package api

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/redSun64/LakeRelay/internal/direct"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
)

var endpointSlugRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

type endpointPayload struct {
	TenantMapping    model.TenantMapping `json:"tenantMapping"`
	ID               string              `json:"id"`
	Slug             string              `json:"slug"`
	Name             string              `json:"name"`
	Description      string              `json:"description"`
	AuthMode         string              `json:"authMode"`
	ToolIDs          []string            `json:"toolIds"`
	PrebuiltToolKeys []string            `json:"prebuiltToolKeys"`
	ChartExport      bool                `json:"chartExport"`
	AppIDs           []string            `json:"appIds"`
}

func (s *Server) handleListEndpoints(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	list, err := s.store.ListEndpoints(r.Context(), ws.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	for i := range list {
		s.populateEndpointSecretMeta(&list[i])
	}
	writeJSON(w, http.StatusOK, map[string]any{"endpoints": list})
}

func (s *Server) handleGetEndpoint(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	ep, err := s.store.GetEndpoint(r.Context(), ws.ID, chi.URLParam(r, "endpointId"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "端点不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	s.populateEndpointSecretMeta(&ep)
	writeJSON(w, http.StatusOK, ep)
}

func (s *Server) validateEndpointTools(r *http.Request, wsID string, toolIDs []string) error {
	seen := map[string]bool{}
	for _, id := range toolIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, err := s.store.GetTool(r.Context(), wsID, id); err != nil {
			return errors.New("端点引用的工具不存在: " + id)
		}
	}
	return nil
}

func (s *Server) handleCreateEndpoint(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	var p endpointPayload
	if err := decodeJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求 JSON 非法: "+err.Error())
		return
	}
	p.Slug = strings.ToLower(strings.TrimSpace(p.Slug))
	if !endpointSlugRE.MatchString(p.Slug) {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "端点标识仅支持小写字母、数字、下划线和短横线")
		return
	}
	if p.ID != "" && !safeIDRE.MatchString(p.ID) {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "端点 ID 非法")
		return
	}
	if p.Name == "" {
		p.Name = p.Slug
	}
	if s.identity != nil || p.AuthMode != "none" {
		p.AuthMode = "token"
	}
	if _, err := s.prebuiltGroups(r.Context(), ws.ID, p.AuthMode, p.PrebuiltToolKeys); err != nil {
		writeError(w, 422, "validation_error", err.Error())
		return
	}
	if err := s.checkApps(r, ws.ID, model.Endpoint{ToolIDs: p.ToolIDs, AppIDs: p.AppIDs}); err != nil {
		writeError(w, 422, "validation_error", err.Error())
		return
	}
	if err := s.validateEndpointTools(r, ws.ID, p.ToolIDs); err != nil {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", err.Error())
		return
	}
	mapping, err := p.TenantMapping.Normalize(p.AuthMode)
	if err != nil {
		writeError(w, 422, "validation_error", err.Error())
		return
	}
	ep, err := s.store.CreateEndpoint(r.Context(), model.Endpoint{
		PrebuiltToolKeys: p.PrebuiltToolKeys, TenantMapping: mapping, ChartExport: p.ChartExport, ID: p.ID, WorkspaceID: ws.ID, Slug: p.Slug, Name: p.Name, Description: p.Description, AuthMode: p.AuthMode, ToolIDs: p.ToolIDs, AppIDs: p.AppIDs,
	})
	if errors.Is(err, store.ErrConflict) {
		writeError(w, http.StatusConflict, "conflict", "端点标识已存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	s.populateEndpointSecretMeta(&ep)
	s.audit(ws.ID, "admin", "info", principalFrom(r).Actor, "create_endpoint", ep.Slug, 0, "新建 MCP 端点 "+ep.Name)
	writeJSON(w, http.StatusCreated, ep)
}

func (s *Server) handleUpdateEndpoint(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	endpointID := chi.URLParam(r, "endpointId")
	ep, err := s.store.GetEndpoint(r.Context(), ws.ID, endpointID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "端点不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	var req struct {
		Name                *string              `json:"name"`
		Description         *string              `json:"description"`
		AuthMode            *string              `json:"authMode"`
		ToolIDs             *[]string            `json:"toolIds"`
		PrebuiltToolKeys    *[]string            `json:"prebuiltToolKeys"`
		TenantMapping       *model.TenantMapping `json:"tenantMapping"`
		IdentitySecret      *string              `json:"identitySecret"`
		ClearIdentitySecret *bool                `json:"clearIdentitySecret"`
		ChartExport         *bool                `json:"chartExport"`
		AppIDs              *[]string            `json:"appIds"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "请求 JSON 非法: "+err.Error())
		return
	}
	clearSecret := req.ClearIdentitySecret != nil && *req.ClearIdentitySecret
	setSecret := req.IdentitySecret != nil && strings.TrimSpace(*req.IdentitySecret) != ""
	if (clearSecret || setSecret) && !s.requireManage(w, r) {
		return
	}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			writeError(w, http.StatusUnprocessableEntity, "validation_error", "端点名称不能为空")
			return
		}
		ep.Name = strings.TrimSpace(*req.Name)
	}
	if req.Description != nil {
		ep.Description = *req.Description
	}
	if req.AuthMode != nil {
		if s.identity != nil && *req.AuthMode != "token" {
			denied(w)
			return
		}
		if *req.AuthMode != "token" && *req.AuthMode != "none" {
			writeError(w, http.StatusUnprocessableEntity, "validation_error", "鉴权方式仅支持 token 或 none")
			return
		}
		ep.AuthMode = *req.AuthMode
	}
	if req.ToolIDs != nil {
		if err := s.validateEndpointTools(r, ws.ID, *req.ToolIDs); err != nil {
			writeError(w, http.StatusUnprocessableEntity, "validation_error", err.Error())
			return
		}
		ep.ToolIDs = *req.ToolIDs
	}
	if req.PrebuiltToolKeys != nil {
		ep.PrebuiltToolKeys = *req.PrebuiltToolKeys
	}
	if _, err := s.prebuiltGroups(r.Context(), ws.ID, ep.AuthMode, ep.PrebuiltToolKeys); err != nil {
		writeError(w, 422, "validation_error", err.Error())
		return
	}
	if req.TenantMapping != nil {
		ep.TenantMapping = *req.TenantMapping
	}
	mapping, mapErr := ep.TenantMapping.Normalize(ep.AuthMode)
	if mapErr != nil {
		writeError(w, 422, "validation_error", mapErr.Error())
		return
	}
	ep.TenantMapping = mapping
	var newSecretEnc string
	if setSecret {
		trimmed := strings.TrimSpace(*req.IdentitySecret)
		if len(trimmed) < 32 {
			writeError(w, http.StatusUnprocessableEntity, "validation_error", "签名密钥长度至少需要 32 字节")
			return
		}
		enc, encErr := direct.EncryptPassword(trimmed, s.cfg.DataDir)
		if encErr != nil {
			writeError(w, http.StatusInternalServerError, "secret_error", "加密保存签名密钥失败: "+encErr.Error())
			return
		}
		newSecretEnc = enc
	}
	if req.ChartExport != nil {
		ep.ChartExport = *req.ChartExport
	}
	if req.AppIDs != nil {
		ep.AppIDs = *req.AppIDs
	}
	if err := s.checkApps(r, ws.ID, ep); err != nil {
		writeError(w, 422, "validation_error", err.Error())
		return
	}

	updated, err := s.store.UpdateEndpoint(r.Context(), ep)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if setSecret {
		updated, err = s.store.SetEndpointIdentitySecret(r.Context(), ws.ID, ep.ID, newSecretEnc)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		s.audit(ws.ID, "admin", "info", principalFrom(r).Actor, "set_endpoint_identity_secret", ep.Slug, 0, "手动更新端点签名密钥")
	} else if clearSecret {
		updated, err = s.store.SetEndpointIdentitySecret(r.Context(), ws.ID, ep.ID, "")
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		s.audit(ws.ID, "admin", "warn", principalFrom(r).Actor, "clear_endpoint_identity_secret", ep.Slug, 0, "清除端点签名密钥")
	}
	s.populateEndpointSecretMeta(&updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleGenerateIdentitySecret(w http.ResponseWriter, r *http.Request) {
	if !s.requireManage(w, r) {
		return
	}
	ws := workspaceFrom(r)
	ep, err := s.store.GetEndpoint(r.Context(), ws.ID, chi.URLParam(r, "endpointId"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "端点不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "生成随机密钥失败")
		return
	}
	secret := base64.RawURLEncoding.EncodeToString(buf)
	enc, err := direct.EncryptPassword(secret, s.cfg.DataDir)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "secret_error", "加密保存签名密钥失败: "+err.Error())
		return
	}
	updated, err := s.store.SetEndpointIdentitySecret(r.Context(), ws.ID, ep.ID, enc)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	s.populateEndpointSecretMeta(&updated)
	s.audit(ws.ID, "admin", "info", principalFrom(r).Actor, "rotate_endpoint_identity_secret", ep.Slug, 0, "生成/轮换端点签名密钥")
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":   secret,
		"endpoint": updated,
		"note":     "签名密钥仅返回一次，请立即复制到调用方（MCP 客户端）配置中",
	})
}

func (s *Server) handleDeleteEndpoint(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	ep, err := s.store.GetEndpoint(r.Context(), ws.ID, chi.URLParam(r, "endpointId"))
	if err == nil {
		_ = s.store.DeleteEndpoint(r.Context(), ws.ID, ep.ID)
		s.audit(ws.ID, "admin", "warn", principalFrom(r).Actor, "delete_endpoint", ep.Slug, 0, "删除 MCP 端点 "+ep.Name)
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "端点不存在")
		return
	}
	writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
}

func (s *Server) handleIssueEndpointToken(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	ep, err := s.store.GetEndpoint(r.Context(), ws.ID, chi.URLParam(r, "endpointId"))
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "端点不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	var req struct {
		Label string `json:"label"`
	}
	_ = decodeJSON(r, &req)
	if strings.TrimSpace(req.Label) == "" {
		req.Label = "default-client"
	}
	token := randomToken("ads_live_", 24)
	prefix := token[:17] + "…"
	rec, err := s.store.CreateEndpointToken(r.Context(), model.EndpointToken{EndpointID: ep.ID, WorkspaceID: ws.ID, Label: req.Label, Prefix: prefix}, hashToken(token))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	s.audit(ws.ID, "mcp", "info", principalFrom(r).Actor, "issue_endpoint_token", ep.Slug, 0, "签发端点令牌 "+rec.Prefix)
	writeJSON(w, http.StatusCreated, map[string]any{"token": token, "endpointToken": rec, "note": "令牌仅返回一次，请妥善保存"})
}

func (s *Server) handleRevokeEndpointToken(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	endpointID := chi.URLParam(r, "endpointId")
	tokenID := chi.URLParam(r, "tokenId")
	if err := s.store.RevokeEndpointToken(r.Context(), ws.ID, endpointID, tokenID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "令牌不存在或已吊销")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	s.audit(ws.ID, "mcp", "warn", principalFrom(r).Actor, "revoke_endpoint_token", endpointID, 0, "吊销端点令牌 "+tokenID)
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
}

func (s *Server) handleListReleases(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	list, err := s.store.ListReleases(r.Context(), ws.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"releases": list})
}

func (s *Server) handleCreateRelease(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	var req struct {
		Summary string `json:"summary"`
	}
	_ = decodeJSON(r, &req)
	if strings.TrimSpace(req.Summary) == "" {
		req.Summary = "手动发布更新"
	}
	endpoints, err := s.store.ListEndpoints(r.Context(), ws.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if len(endpoints) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "请先创建 MCP 端点并授权工具")
		return
	}
	totalTools := 0
	seenTools := map[string]bool{}
	for _, ep := range endpoints {
		totalTools += len(ep.ToolIDs) + len(ep.PrebuiltToolKeys)
		for _, toolID := range ep.ToolIDs {
			if seenTools[toolID] {
				continue
			}
			seenTools[toolID] = true
			t, err := s.store.GetTool(r.Context(), ws.ID, toolID)
			if err != nil {
				writeError(w, http.StatusUnprocessableEntity, "validation_error", "端点 "+ep.Slug+" 引用的工具不存在: "+toolID)
				return
			}
			if err := s.validateTool(r.Context(), ws.ID, t); err != nil {
				writeError(w, http.StatusUnprocessableEntity, "validation_error", "工具 "+t.Name+" 无法发布: "+err.Error())
				return
			}
		}
	}
	if totalTools == 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "至少需要在一个端点中授权一个工具后才能发布")
		return
	}
	check, err := s.checkTenantEndpoints(r.Context(), ws.ID, endpoints)
	if err != nil {
		writeError(w, 422, "validation_error", err.Error())
		return
	}
	rel, err := s.store.CreateRelease(r.Context(), store.ReleaseInput{TenantCheck: check, WorkspaceID: ws.ID, Summary: req.Summary, Author: principalFrom(r).Actor})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	s.audit(ws.ID, "admin", "info", principalFrom(r).Actor, "publish_release", rel.Version, 0, req.Summary)
	s.hub.Publish(ws.ID, "release", map[string]any{"version": rel.Version, "id": rel.ID})
	writeJSON(w, http.StatusCreated, rel)
}

func (s *Server) handleRollbackRelease(w http.ResponseWriter, r *http.Request) {
	ws := workspaceFrom(r)
	releaseID := chi.URLParam(r, "releaseId")
	rel, snap, err := s.store.GetReleaseSnapshot(r.Context(), ws.ID, releaseID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", "发布版本不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	rolled, err := s.store.RollbackRelease(r.Context(), ws.ID, releaseID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	s.audit(ws.ID, "admin", "warn", principalFrom(r).Actor, "rollback_release", rel.Version, 0, "切换端点运行时到历史版本 "+rel.Version)
	s.hub.Publish(ws.ID, "release", map[string]any{"rollback": true, "version": rel.Version, "id": rel.ID})
	_ = snap
	writeJSON(w, http.StatusOK, map[string]any{"release": rolled, "version": rel.Version, "isCurrent": true})
}
