package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/redSun64/LakeRelay/internal/direct"
	"github.com/redSun64/LakeRelay/internal/model"
	"github.com/redSun64/LakeRelay/internal/store"
)

type mcpReqCtx struct {
	ws           model.Workspace
	release      model.Release
	endpoint     model.ReleaseEndpoint
	actor        string
	tenant       string
	toolVersions []model.ToolVersion
	prebuilt     prebuiltGroups
}

type mcpReqCtxKey struct{}

func (s *Server) initMCPHandler() {
	s.mcpHTTP = mcp.NewStreamableHTTPHandler(s.mcpServerForRequest, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
	s.controlMCPHTTP = mcp.NewStreamableHTTPHandler(s.controlServerForRequest, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	wsParam := chi.URLParam(r, "wsSlug")
	slug := chi.URLParam(r, "slug")
	ws, err := s.store.GetWorkspace(r.Context(), wsParam)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "workspace_not_found", "工作空间不存在")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	rel, snap, err := s.store.GetCurrentRelease(r.Context(), ws.ID)
	if errors.Is(err, store.ErrNotFound) {
		writeError(w, http.StatusNotFound, "release_not_found", "端点尚未发布任何版本")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	var target *model.ReleaseEndpoint
	for i := range snap.Endpoints {
		if snap.Endpoints[i].Slug == slug {
			target = &snap.Endpoints[i]
			break
		}
	}
	if target == nil {
		writeError(w, http.StatusNotFound, "endpoint_not_published", "该端点尚未包含在当前发布版本中")
		return
	}
	actor := "mcp-anonymous"
	var liveEp model.Endpoint
	hasLiveEp := false
	if s.identity != nil || target.AuthMode != "none" {
		token := bearerToken(r)
		if token == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "缺少端点访问令牌")
			return
		}
		ep, tok, err := s.store.FindActiveEndpointToken(r.Context(), hashToken(token))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "端点令牌无效或已吊销")
			return
		}
		if ep.ID != target.ID || ep.WorkspaceID != ws.ID {
			writeError(w, http.StatusForbidden, "forbidden", "令牌不属于该端点")
			return
		}
		liveEp = ep
		hasLiveEp = true
		s.store.TouchEndpointToken(r.Context(), tok.ID)
		actor = "endpoint-token:" + tok.Prefix
	}
	if !hasLiveEp {
		ep, err := s.store.GetEndpointConfig(r.Context(), ws.ID, target.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "读取端点配置失败")
			return
		}
		liveEp = ep
	}
	groups, err := s.prebuiltGroups(r.Context(), ws.ID, target.AuthMode, target.PrebuiltToolKeys)
	if err != nil {
		writeError(w, 409, "prebuilt_invalid", err.Error())
		return
	}
	for _, group := range groups {
		for _, conn := range group {
			if target.PrebuiltBindings[conn.ID] != prebuiltBinding(conn) {
				writeError(w, 409, "prebuilt_changed", "预置工具绑定的数据源已变化，请重新发布")
				return
			}
		}
	}
	toolVersions := make([]model.ToolVersion, 0, len(snap.ToolVersions))
	for _, toolID := range target.ToolIDs {
		versionID := snap.ToolVersions[toolID]
		if versionID == "" {
			continue
		}
		tv, err := s.store.GetToolVersion(r.Context(), versionID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "release_corrupt", "发布快照引用的工具版本缺失: "+toolID)
			return
		}
		toolVersions = append(toolVersions, tv)
	}
	tenantKey := ""
	if m, merr := target.TenantMapping.Normalize(target.AuthMode); merr == nil && m.Mode != "fixed" {
		key, _, kerr := s.resolveIdentitySecret(liveEp)
		if kerr != nil {
			slog.Error("failed to resolve endpoint identity secret", "workspace", ws.ID, "endpoint", target.Slug, "error", kerr)
			writeError(w, http.StatusInternalServerError, "secret_error", "读取端点签名密钥失败")
			return
		}
		tenantKey = key
	}
	ctx := context.WithValue(r.Context(), mcpReqCtxKey{}, &mcpReqCtx{prebuilt: groups, ws: ws, release: rel, endpoint: *target, actor: actor, tenant: verifiedTenantWithKey(r, *target, tenantKey), toolVersions: toolVersions})
	s.mcpHTTP.ServeHTTP(w, r.WithContext(ctx))
}

func inputSchemaForParams(params []model.ToolParam) json.RawMessage {
	props := map[string]any{}
	required := []string{}
	for _, p := range params {
		prop := map[string]any{"description": p.Description}
		switch p.Type {
		case "number":
			prop["type"] = "number"
		case "boolean":
			prop["type"] = "boolean"
		case "date":
			prop["type"] = "string"
			prop["format"] = "date"
		default:
			prop["type"] = "string"
		}
		if p.DefaultValue != "" {
			switch p.Type {
			case "number":
				if n, err := strconv.ParseFloat(p.DefaultValue, 64); err == nil {
					prop["default"] = n
				}
			case "boolean":
				if b, err := strconv.ParseBool(strings.ToLower(p.DefaultValue)); err == nil {
					prop["default"] = b
				} else if p.DefaultValue == "1" {
					prop["default"] = true
				} else if p.DefaultValue == "0" {
					prop["default"] = false
				}
			default:
				prop["default"] = p.DefaultValue
			}
		}
		props[p.Name] = prop
		if p.Required {
			required = append(required, p.Name)
		}
	}
	schema := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		schema["required"] = required
	}
	b, _ := json.Marshal(schema)
	return b
}

func (s *Server) mcpServerForRequest(r *http.Request) *mcp.Server {
	mc, _ := r.Context().Value(mcpReqCtxKey{}).(*mcpReqCtx)
	if mc == nil {
		return nil
	}
	var serverOpts *mcp.ServerOptions
	if instructions := buildMCPInstructions(mc); instructions != "" {
		serverOpts = &mcp.ServerOptions{Instructions: instructions}
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "LakeRelay", Version: s.cfg.Version}, serverOpts)
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			res, err := next(ctx, method, req)
			if err == nil && method == "tools/list" {
				if list, ok := res.(*mcp.ListToolsResult); ok {
					pinGeneratorToolFirst(list)
				}
			}
			return res, err
		}
	})
	s.addPrebuilt(server, mc)
	sources := chartSources(mc)
	s.addGenerator(server, mc, sources)
	for i := range mc.toolVersions {
		tv := mc.toolVersions[i]
		tool := &mcp.Tool{Name: tv.Name, Title: displayName(tv), Description: tv.Description, InputSchema: inputSchemaForParams(tv.Params)}
		if _, ok := sources[tv.Name]; ok {
			tool.Description += " 可用 generate_chart 传入本工具名和原参数重查出图，x、y 使用返回列名。"
		}
		if tv.Kind == "sql" {
			openWorld := false
			tool.Annotations = &mcp.ToolAnnotations{ReadOnlyHint: true, IdempotentHint: true, OpenWorldHint: &openWorld}
		}
		if chart, ok := mc.endpoint.Apps[tv.ToolID]; ok {
			s.attachChartForTool(server, tool, chart, mc.release.ID, tv)
		}
		server.AddTool(tool, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return s.callMCPTool(ctx, mc, tv, req)
		})
	}
	return server
}

// pinGeneratorToolFirst moves the chart generator to the front of tools/list
// while keeping the relative order of all other tools unchanged.
func pinGeneratorToolFirst(list *mcp.ListToolsResult) {
	if list == nil || len(list.Tools) < 2 {
		return
	}
	idx := -1
	for i, tool := range list.Tools {
		if tool != nil && tool.Name == generator {
			idx = i
			break
		}
	}
	if idx <= 0 {
		return
	}
	picked := list.Tools[idx]
	copy(list.Tools[1:idx+1], list.Tools[:idx])
	list.Tools[0] = picked
}

func (s *Server) callMCPTool(ctx context.Context, mc *mcpReqCtx, tv model.ToolVersion, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	input := map[string]any{}
	if req != nil && req.Params != nil && len(req.Params.Arguments) > 0 && string(bytes.TrimSpace(req.Params.Arguments)) != "null" {
		dec := json.NewDecoder(bytes.NewReader(req.Params.Arguments))
		dec.UseNumber()
		if err := dec.Decode(&input); err != nil {
			return toolError("调用参数应为 JSON 对象: " + err.Error()), nil
		}
	}
	if _, ok := input["chart"]; ok && !hasToolParam(tv.Params, "chart") {
		return toolError("查询不接受 chart 覆盖，请检查端点出图能力"), nil
	}
	return s.runQuery(ctx, mc, tv, input, nil)
}

func (s *Server) runQuery(ctx context.Context, mc *mcpReqCtx, tv model.ToolVersion, input map[string]any, reqChart *chartOverride) (*mcp.CallToolResult, error) {
	var baseChart *model.Chart
	if c, ok := mc.endpoint.Apps[tv.ToolID]; ok {
		baseChart = &c
	}
	start := time.Now()
	pins := make([]model.AssetPin, 0, len(tv.Assets))
	for _, a := range tv.Assets {
		pins = append(pins, model.AssetPin{AssetID: a.AssetID, Name: a.Name, Schema: a.Schema, Version: a.Version, VersionID: a.VersionID, Path: a.Path, Files: a.Files, Columns: a.Columns, DuckLake: a.DuckLake})
	}
	cfg := toolPayload{
		DatabaseGrants: tv.DatabaseGrants, ID: tv.ToolID, Name: tv.Name, Description: tv.Description, SourceMode: tv.SourceMode, ConnectionID: tv.ConnectionID,
		Dialect: tv.Dialect, Kind: tv.Kind, Content: tv.Content, Params: tv.Params, OutputConfig: tv.OutputConfig,
	}
	res, err := s.executeToolConfig(direct.WithMCPTenant(ctx, mc.tenant), mc.ws.ID, pins, cfg, input)
	dur := time.Since(start).Milliseconds()
	if mc.tenant != "" && cfg.SourceMode == "direct" {
		s.audit(mc.ws.ID, "mcp", "info", mc.actor, "mcp_tenant", tv.Name, dur, fmt.Sprintf("已验证租户 %q", mc.tenant))
	}
	if err != nil {
		s.recordToolRun(ctx, mc.ws.ID, mc.actor, tv.ToolID, tv.Name, "failed", 0, dur, err.Error())
		s.audit(mc.ws.ID, "mcp", "error", mc.actor, "mcp_tool_call_failed", tv.Name, dur, "端点 "+mc.endpoint.Slug+" 调用失败: "+err.Error())
		return toolError(err.Error()), nil
	}
	var effectiveChart *model.Chart
	if baseChart != nil || reqChart != nil {
		resolved, cerr := resolveEffectiveChart(baseChart, reqChart, res.Columns, tv.Name)
		if cerr != nil {
			s.recordToolRun(ctx, mc.ws.ID, mc.actor, tv.ToolID, tv.Name, "failed", len(res.Rows), dur, cerr.Error())
			s.audit(mc.ws.ID, "mcp", "error", mc.actor, "mcp_tool_chart_error", tv.Name, dur, cerr.Error())
			return toolError(cerr.Error()), nil
		}
		effectiveChart = &resolved
	}
	s.store.IncrementToolCall(ctx, tv.ToolID, float64(dur))
	s.store.IncrementEndpointCall(ctx, mc.endpoint.ID, float64(dur))
	s.recordToolRun(ctx, mc.ws.ID, mc.actor, tv.ToolID, tv.Name, "success", len(res.Rows), dur, "")
	s.audit(mc.ws.ID, "mcp", "info", mc.actor, "mcp_tool_call", tv.Name, dur,
		fmt.Sprintf("端点 %s (v%s) 调用工具 %s，返回 %d 行", mc.endpoint.Slug, mc.release.Version, tv.Name, len(res.Rows)))
	out := map[string]any{
		"tool": tv.Name, "columns": res.Columns, "rows": res.Rows, "rowCount": res.RowCount,
		"truncated": res.Truncated, "durationMs": dur, "version": mc.release.Version,
	}
	var meta mcp.Meta
	if effectiveChart != nil {
		out["chart"] = *effectiveChart
		if mc.endpoint.ChartExport && res.Database != "" {
			// Intentionally export the pre-isolation business SQL (without injecting a single
			// tenant's ID into a reusable chart definition). Downstream callers re-executing
			// this SQL MUST apply their own tenant filtering.
			export := map[string]any{"database": res.Database, "sql": res.RenderedSQL}
			if opt := buildChartExportOption(*effectiveChart, res.Rows); opt != nil {
				export["option"] = opt
			}
			kinds, options := buildChartExportOptions(*effectiveChart, res.Rows)
			if len(kinds) > 0 {
				export["kinds"] = kinds
			}
			if len(options) > 0 {
				export["options"] = options
			}
			meta = mcp.Meta{"chartExport": export}
		}
	}
	b, _ := json.Marshal(out)
	var structured any
	_ = json.Unmarshal(b, &structured)
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: string(b)}},
		StructuredContent: structured, Meta: meta,
	}, nil
}

func toolError(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: msg}},
	}
}

func verifiedTenantWithKey(r *http.Request, ep model.ReleaseEndpoint, key string) string {
	m, err := ep.TenantMapping.Normalize(ep.AuthMode)
	if err != nil {
		return ""
	}
	if m.Mode == "fixed" {
		return m.FixedTenant
	}
	return verifyMappedTenantWithKey(r, time.Now().Unix(), m, key)
}

func verifyTenantAt(r *http.Request, now int64) string {
	m, _ := (model.TenantMapping{}).Normalize("token")
	return verifyMappedTenant(r, now, m)
}

func verifyMappedTenant(r *http.Request, now int64, m model.TenantMapping) string {
	return verifyMappedTenantWithKey(r, now, m, os.Getenv("ADS_MCP_IDENTITY_SECRET"))
}

// Signature header format: "<unix-seconds>.<userId>.<hmac-sha256-hex>".
// Note: parts[1] is the authenticated userId, NOT a single-use nonce, so concurrent
// calls from the same user legitimately reuse it within the timestamp window.
// Replay protection relies on HTTPS transport plus the [-90s, +10s] clock window;
// strict single-use replay rejection requires adding a random nonce to the protocol.
func verifyMappedTenantWithKey(r *http.Request, now int64, m model.TenantMapping, key string) string {
	if len(r.Header.Values(m.TenantHeader)) != 1 || len(r.Header.Values(m.SignatureHeader)) != 1 {
		return ""
	}
	tenant := r.Header.Get(m.TenantHeader)
	parts := strings.Split(r.Header.Get(m.SignatureHeader), ".")
	if len(key) < 32 || len(parts) != 3 || tenant == "" || parts[1] == "" {
		return ""
	}
	ts, err := strconv.ParseInt(parts[0], 10, 64)

	if err != nil || ts < now-90 || ts > now+10 {
		return ""
	}
	sig, err := hex.DecodeString(parts[2])
	if err != nil {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(key))
	fmt.Fprintf(mac, "%s\n%s\n%s\n%s", parts[0], parts[1], tenant, r.URL.EscapedPath())
	if !hmac.Equal(mac.Sum(nil), sig) {
		return ""
	}
	return tenant
}
