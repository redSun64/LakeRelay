package api

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/redSun64/LakeRelay/internal/model"
)

const mcpAppStyles = `:root{color-scheme:light dark;--bg:#ffffff;--fg:#0f172a;--fg-muted:#64748b;--border:rgba(15,23,42,.08);--surface:#f8fafc;--track:rgba(15,23,42,.045);--row-hover:rgba(15,23,42,.028);--active-bg:#ffffff;--active-shadow:0 1px 2px rgba(15,23,42,.08);--accent:#2563eb;--notice-bg:rgba(37,99,235,.06);--notice-fg:#1d4ed8}
@media (prefers-color-scheme:dark){:root{--bg:#0f172a;--fg:#f1f5f9;--fg-muted:#94a3b8;--border:rgba(148,163,184,.16);--surface:#1e293b;--track:rgba(148,163,184,.12);--row-hover:rgba(148,163,184,.07);--active-bg:#334155;--active-shadow:0 1px 2px rgba(0,0,0,.35);--accent:#60a5fa;--notice-bg:rgba(96,165,250,.12);--notice-fg:#93c5fd}}
*{box-sizing:border-box}
html,body{margin:0;background:var(--bg);color:var(--fg);font:13.5px/1.5 "Geist Variable","MiSans VF","MiSans","PingFang SC","HarmonyOS Sans SC","Microsoft YaHei",-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;-webkit-font-smoothing:antialiased;-moz-osx-font-smoothing:grayscale;font-feature-settings:"cv02","cv03","cv04","cv11"}
.app{display:flex;flex-direction:column;padding:14px 16px 12px;gap:10px}
.head{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.title-wrap{min-width:0;flex:1;display:flex;align-items:baseline;gap:8px;flex-wrap:wrap}
h3{margin:0;font-size:14.5px;font-weight:600;line-height:1.4;letter-spacing:-.015em;color:var(--fg)}
.meta{font-size:12px;color:var(--fg-muted);font-variant-numeric:tabular-nums}
.badge{display:inline-flex;align-items:center;padding:2px 8px;border-radius:999px;background:var(--notice-bg);color:var(--notice-fg);font-size:11.5px;font-weight:500;line-height:1.4}
.badge[hidden]{display:none}
.seg{display:inline-flex;align-items:center;padding:2px;border-radius:8px;background:var(--track);gap:2px;flex-shrink:0}
.seg[hidden]{display:none}
.seg button{appearance:none;border:0;background:transparent;color:var(--fg-muted);font:inherit;font-size:12px;font-weight:500;line-height:1;padding:5px 11px;border-radius:6px;cursor:pointer;transition:background-color .15s ease,color .15s ease,box-shadow .15s ease}
.seg button:hover{color:var(--fg)}
.seg button:focus-visible{outline:2px solid var(--accent);outline-offset:1px}
.seg button[aria-pressed="true"]{background:var(--active-bg);color:var(--fg);box-shadow:var(--active-shadow)}
.toolbar{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap}
.toolbar[hidden]{display:none}
.kind-list{display:flex;align-items:center;gap:4px;flex-wrap:wrap}
.kind-list button{appearance:none;border:1px solid var(--border);background:transparent;color:var(--fg-muted);font:inherit;font-size:11.5px;font-weight:500;line-height:1;padding:4px 9px;border-radius:999px;cursor:pointer;transition:background-color .15s ease,color .15s ease,border-color .15s ease}
.kind-list button:hover{color:var(--fg);border-color:var(--fg-muted)}
.kind-list button:focus-visible{outline:2px solid var(--accent);outline-offset:1px}
.kind-list button[aria-pressed="true"]{background:var(--notice-bg);color:var(--notice-fg);border-color:transparent}
.metric-sel{appearance:auto;border:1px solid var(--border);background:var(--active-bg);color:var(--fg);font:inherit;font-size:11.5px;border-radius:6px;padding:3px 6px;max-width:160px}
.metric-sel[hidden]{display:none}
#plot{width:100%;height:290px;overflow:auto;background:transparent}
#plot.is-gauge{height:230px}
#plot.is-kpi{height:auto;min-height:112px}
#plot.is-table{height:auto;max-height:360px;border-top:1px solid var(--border);margin:0 -16px 0;width:calc(100% + 32px)}
#plot.is-empty{height:auto;min-height:108px;display:grid;place-items:center;color:var(--fg-muted);font-size:13px;padding:20px;text-align:center}
.pager{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap;margin:0 -16px -12px;padding:8px 16px;border-top:1px solid var(--border);background:var(--surface);font-size:12px;color:var(--fg-muted);font-variant-numeric:tabular-nums}
.pager[hidden]{display:none}
.pager-left,.pager-right{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.pager button{appearance:none;border:1px solid var(--border);background:var(--active-bg);color:var(--fg);font:inherit;font-size:12px;font-weight:500;line-height:1;padding:5px 10px;border-radius:6px;cursor:pointer;transition:border-color .15s ease,background-color .15s ease}
.pager button:hover:not(:disabled){border-color:var(--accent);color:var(--accent)}
.pager button:disabled{opacity:.42;cursor:not-allowed}
.pager select{appearance:auto;border:1px solid var(--border);background:var(--active-bg);color:var(--fg);font:inherit;font-size:12px;border-radius:6px;padding:3px 6px}
.pager-err{color:#dc2626;font-size:11.5px}
.kpi{display:flex;flex-direction:column;gap:12px;padding:6px 0 4px}
.kpi-main{display:flex;align-items:baseline;gap:8px;flex-wrap:wrap}
.kpi-label{font-size:12.5px;color:var(--fg-muted);font-weight:500}
.kpi-value{font-size:36px;font-weight:600;line-height:1.1;letter-spacing:-.025em;font-variant-numeric:tabular-nums;color:var(--fg)}
.kpi-unit{font-size:14px;font-weight:500;color:var(--fg-muted)}
.kpi-sub{display:grid;grid-template-columns:repeat(auto-fit,minmax(108px,1fr));gap:10px 16px;padding-top:10px;border-top:1px solid var(--border)}
.kpi-item{display:flex;flex-direction:column;gap:2px;min-width:0}
.kpi-item-label{font-size:11.5px;color:var(--fg-muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.kpi-item-value{font-size:15px;font-weight:600;font-variant-numeric:tabular-nums;color:var(--fg)}
table{border-collapse:separate;border-spacing:0;width:100%;font-size:12.5px;font-variant-numeric:tabular-nums}
thead th{position:sticky;top:0;z-index:1;padding:8px 14px;background:var(--surface);color:var(--fg-muted);font-size:11.5px;font-weight:600;letter-spacing:.01em;text-align:left;border-bottom:1px solid var(--border);white-space:nowrap}
tbody td{padding:7.5px 14px;border-bottom:1px solid var(--border);color:var(--fg);text-align:left;white-space:nowrap;max-width:300px;overflow:hidden;text-overflow:ellipsis}
tbody tr:last-child td{border-bottom:0}
tbody tr:hover td{background:var(--row-hover)}
th.num,td.num{text-align:right}
td.is-null{color:var(--fg-muted)}`

type chartPagingMeta struct {
	Mode        string `json:"mode"`
	CursorParam string `json:"cursorParam,omitempty"`
	CursorField string `json:"cursorField,omitempty"`
}

type chartRuntimeMeta struct {
	ToolName string          `json:"toolName,omitempty"`
	Paging   chartPagingMeta `json:"paging"`
}

func buildChartRuntimeMeta(c model.Chart, tv model.ToolVersion) chartRuntimeMeta {
	meta := chartRuntimeMeta{
		ToolName: tv.Name,
		Paging:   chartPagingMeta{Mode: "local"},
	}
	if tv.Name == "" || c.Paging == nil || !c.Paging.Enabled {
		return meta
	}
	field := strings.TrimSpace(c.Paging.CursorField)
	if field == "" {
		return meta
	}
	meta.Paging = chartPagingMeta{
		Mode:        "cursor",
		CursorParam: "cursor",
		CursorField: field,
	}
	return meta
}

func (s *Server) attachChart(server *mcp.Server, tool *mcp.Tool, c model.Chart, releaseID string) {
	s.attachChartForTool(server, tool, c, releaseID, model.ToolVersion{})
}

func (s *Server) attachChartForTool(server *mcp.Server, tool *mcp.Tool, c model.Chart, releaseID string, tv model.ToolVersion) {
	const mime = "text/html;profile=mcp-app"
	uri := "ui://lakerelay/" + releaseID + "/" + c.ID + ".html"
	tool.Meta = mcp.Meta{"ui": map[string]any{"resourceUri": uri}}
	rtMeta := buildChartRuntimeMeta(c, tv)
	server.AddResource(&mcp.Resource{URI: uri, Name: c.Name, Title: c.Name, Description: chartDescription(c), MIMEType: mime}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		if req.Params.URI != uri {
			return nil, mcp.ResourceNotFoundError(req.Params.URI)
		}
		files := s.staticFS()
		if files == nil {
			return nil, fmt.Errorf("MCP App requires the web bundle")
		}
		js, err := fs.ReadFile(files, "mcp-app.js")
		if err != nil {
			return nil, err
		}
		// Marshal escapes HTML delimiters. Neither SQL nor sample rows are embedded.
		cfg, err := json.Marshal(c)
		if err != nil {
			return nil, err
		}
		rtJSON, err := json.Marshal(rtMeta)
		if err != nil {
			return nil, err
		}
		title := html.EscapeString(c.Name)
		page := `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + title + `</title><style>` + mcpAppStyles + `</style></head><body><main class="app"><header class="head"><div class="title-wrap"><h3></h3><span class="meta" id="meta" hidden></span><span class="badge" id="notice" hidden></span></div><div class="seg" id="view-switch" role="group" aria-label="View switch" hidden><button type="button" data-mode="chart" aria-pressed="true">Chart</button><button type="button" data-mode="table" aria-pressed="false">Table</button></div></header><div class="toolbar" id="kind-bar" hidden><div class="kind-list" id="kind-switch" role="group" aria-label="Chart type"></div><select class="metric-sel" id="metric-select" aria-label="Metric" hidden></select></div><div id="plot" class="is-empty">Waiting for tool result…</div><footer class="pager" id="pager" hidden></footer></main><script type="application/json" id="config">` + string(cfg) + `</script><script type="application/json" id="runtime">` + string(rtJSON) + `</script><script>` + strings.ReplaceAll(string(js), "</script", `<\/script`) + `</script></body></html>`
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: mime, Text: page, Meta: mcp.Meta{"ui": map[string]any{"prefersBorder": true}, "openai/widgetDescription": chartDescription(c)}}}}, nil
	})
}
