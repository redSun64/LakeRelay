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

const mcpAppStyles = `:root{color-scheme:light dark;--background:oklch(1 0 0);--foreground:oklch(0.145 0 0);--card:oklch(1 0 0);--card-foreground:oklch(0.145 0 0);--popover:oklch(1 0 0);--popover-foreground:oklch(0.145 0 0);--primary:oklch(0.205 0 0);--primary-foreground:oklch(0.985 0 0);--muted:oklch(0.97 0 0);--muted-foreground:#64748b;--accent:oklch(0.97 0 0);--accent-foreground:oklch(0.205 0 0);--border:oklch(0.922 0 0);--input:oklch(0.922 0 0);--ring:oklch(0.708 0 0);--destructive:oklch(0.577 0.245 27.325);--radius:0.625rem;--radius-md:calc(var(--radius) - 2px);--radius-sm:calc(var(--radius) - 4px);--row-hover:color-mix(in oklab,var(--foreground) 3%,transparent);--active-shadow:0 1px 2px rgba(15,23,42,.08);--chart-split:rgba(15,23,42,.08);--chevron:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='%2364748b' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E")}
@media (prefers-color-scheme:dark){:root{--background:oklch(0.145 0 0);--foreground:oklch(0.985 0 0);--card:oklch(0.19 0 0);--card-foreground:oklch(0.985 0 0);--popover:oklch(0.205 0 0);--popover-foreground:oklch(0.985 0 0);--primary:oklch(0.922 0 0);--primary-foreground:oklch(0.205 0 0);--muted:oklch(0.245 0 0);--muted-foreground:#94a3b8;--accent:oklch(0.265 0 0);--accent-foreground:oklch(0.985 0 0);--border:oklch(1 0 0 / 10%);--input:oklch(1 0 0 / 15%);--ring:oklch(0.556 0 0);--destructive:oklch(0.704 0.191 22.216);--row-hover:rgba(148,163,184,.07);--active-shadow:0 1px 2px rgba(0,0,0,.35);--chart-split:rgba(148,163,184,.15);--chevron:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 24 24' fill='none' stroke='%2394a3b8' stroke-width='2' stroke-linecap='round' stroke-linejoin='round'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E")}}
*{box-sizing:border-box}
html,body{margin:0;background:var(--background);color:var(--foreground);font:13px/1.5 "Geist Variable","MiSans VF","MiSans","PingFang SC","HarmonyOS Sans SC","Microsoft YaHei",-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;-webkit-font-smoothing:antialiased;-moz-osx-font-smoothing:grayscale;font-feature-settings:"cv02","cv03","cv04","cv11"}
.app{display:flex;flex-direction:column;padding:14px 16px 12px;gap:10px}
.head{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap}
.title-wrap{min-width:0;flex:1;display:flex;align-items:baseline;gap:8px;flex-wrap:wrap}
h3{margin:0;font-size:14px;font-weight:600;line-height:1.4;letter-spacing:-.01em;color:var(--foreground)}
.meta{font-size:12px;color:var(--muted-foreground);font-variant-numeric:tabular-nums}
.badge{display:inline-flex;align-items:center;padding:1px 8px;border-radius:var(--radius-sm);border:1px solid var(--border);background:var(--muted);color:var(--muted-foreground);font-size:11.5px;font-weight:500;line-height:1.5}
.badge[hidden]{display:none}
.seg{display:inline-flex;align-items:center;padding:3px;border-radius:var(--radius);background:var(--muted);gap:2px;flex-shrink:0}
.seg[hidden]{display:none}
.seg button{appearance:none;border:1px solid transparent;background:transparent;color:var(--muted-foreground);font:inherit;font-size:12px;font-weight:500;line-height:1;height:26px;padding:0 12px;border-radius:min(var(--radius-md),6px);cursor:pointer;outline:none;transition:background-color .15s ease,color .15s ease,box-shadow .15s ease,border-color .15s ease}
.seg button:hover{color:var(--foreground)}
.seg button:focus-visible{border-color:var(--ring);box-shadow:0 0 0 3px color-mix(in oklab,var(--ring) 50%,transparent)}
.seg button[aria-pressed="true"]{background:var(--background);color:var(--foreground);box-shadow:var(--active-shadow)}
.toolbar{display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap}
.toolbar[hidden]{display:none}
.kind-list{display:flex;align-items:center;gap:6px;flex-wrap:wrap}
.kind-list button{appearance:none;border:1px solid var(--border);background:var(--background);color:var(--foreground);font:inherit;font-size:12px;font-weight:500;line-height:1;height:28px;padding:0 10px;border-radius:min(var(--radius-md),6px);cursor:pointer;outline:none;transition:background-color .15s ease,color .15s ease,border-color .15s ease,box-shadow .15s ease}
.kind-list button:hover{background:var(--muted)}
.kind-list button:focus-visible{border-color:var(--ring);box-shadow:0 0 0 3px color-mix(in oklab,var(--ring) 50%,transparent)}
.kind-list button[aria-pressed="true"]{background:var(--primary);color:var(--primary-foreground);border-color:transparent}
select.metric-sel,select.pager-size{appearance:none;-webkit-appearance:none;height:32px;max-width:160px;border:1px solid var(--input);background-color:var(--background);background-image:var(--chevron);background-repeat:no-repeat;background-position:right 8px center;background-size:14px;color:var(--foreground);font:inherit;font-size:13px;line-height:1;border-radius:min(var(--radius-md),7px);padding:0 28px 0 10px;cursor:pointer;outline:none;transition:border-color .15s ease,background-color .15s ease,box-shadow .15s ease}
select.metric-sel:hover,select.pager-size:hover{background-color:var(--muted)}
select.metric-sel:focus-visible,select.pager-size:focus-visible{border-color:var(--ring);box-shadow:0 0 0 3px color-mix(in oklab,var(--ring) 50%,transparent)}
select.metric-sel[hidden]{display:none}
#plot{width:100%;height:290px;overflow:auto;background:transparent}
#plot.is-gauge{height:230px}
#plot.is-kpi{height:auto;min-height:112px}
#plot.is-table{height:auto;max-height:360px;border-top:1px solid var(--border);margin:0 -16px 0;width:calc(100% + 32px)}
#plot.is-empty{height:auto;min-height:108px;display:grid;place-items:center;color:var(--muted-foreground);font-size:13px;padding:20px;text-align:center}
.pager{display:flex;align-items:center;justify-content:space-between;gap:10px;flex-wrap:wrap;margin:0 -16px -12px;padding:8px 16px;border-top:1px solid var(--border);background:var(--muted);font-size:12px;color:var(--muted-foreground);font-variant-numeric:tabular-nums}
.pager[hidden]{display:none}
.pager-left,.pager-right{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.pager button{appearance:none;border:1px solid var(--border);background:var(--background);color:var(--foreground);font:inherit;font-size:12px;font-weight:500;line-height:1;height:32px;padding:0 12px;border-radius:min(var(--radius-md),7px);cursor:pointer;outline:none;transition:border-color .15s ease,background-color .15s ease,box-shadow .15s ease}
.pager button:hover:not(:disabled){background:var(--accent)}
.pager button:focus-visible{border-color:var(--ring);box-shadow:0 0 0 3px color-mix(in oklab,var(--ring) 50%,transparent)}
.pager button:disabled{opacity:.5;cursor:not-allowed}
select.pager-size{height:28px;font-size:12px;padding:0 26px 0 8px;max-width:120px}
.pager-err{color:var(--destructive);font-size:11.5px}
.kpi{display:flex;flex-direction:column;gap:12px;padding:6px 0 4px}
.kpi-main{display:flex;align-items:baseline;gap:8px;flex-wrap:wrap}
.kpi-label{font-size:12.5px;color:var(--muted-foreground);font-weight:500}
.kpi-value{font-size:36px;font-weight:600;line-height:1.1;letter-spacing:-.025em;font-variant-numeric:tabular-nums;color:var(--foreground)}
.kpi-unit{font-size:14px;font-weight:500;color:var(--muted-foreground)}
.kpi-sub{display:grid;grid-template-columns:repeat(auto-fit,minmax(108px,1fr));gap:10px 16px;padding-top:10px;border-top:1px solid var(--border)}
.kpi-item{display:flex;flex-direction:column;gap:2px;min-width:0}
.kpi-item-label{font-size:11.5px;color:var(--muted-foreground);white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.kpi-item-value{font-size:15px;font-weight:600;font-variant-numeric:tabular-nums;color:var(--foreground)}
table{border-collapse:separate;border-spacing:0;width:100%;font-size:12.5px;font-variant-numeric:tabular-nums}
thead th{position:sticky;top:0;z-index:1;padding:8px 14px;background:var(--muted);color:var(--muted-foreground);font-size:12px;font-weight:500;letter-spacing:.01em;text-align:left;border-bottom:1px solid var(--border);white-space:nowrap}
tbody td{padding:7.5px 14px;border-bottom:1px solid var(--border);color:var(--foreground);text-align:left;white-space:nowrap;max-width:300px;overflow:hidden;text-overflow:ellipsis}
tbody tr:last-child td{border-bottom:0}
tbody tr:hover td{background:var(--row-hover)}
th.num,td.num{text-align:right}
td.is-null{color:var(--muted-foreground)}`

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
