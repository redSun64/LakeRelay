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

const mcpAppStyles = `:root{color-scheme:light dark;--bg:#ffffff;--fg:#0f172a;--fg-muted:#64748b;--border:#e2e8f0;--surface:#f8fafc;--track:#f1f5f9;--row-hover:#f8fafc;--active-bg:#ffffff;--active-shadow:0 1px 2px rgba(15,23,42,.08)}
@media (prefers-color-scheme:dark){:root{--bg:#0f172a;--fg:#f1f5f9;--fg-muted:#94a3b8;--border:#334155;--surface:#1e293b;--track:#1e293b;--row-hover:#1e293b;--active-bg:#334155;--active-shadow:0 1px 2px rgba(0,0,0,.35)}}
*{box-sizing:border-box}
html,body{height:100%;margin:0;background:var(--bg);color:var(--fg);font:14px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","MiSans","Microsoft YaHei",system-ui,sans-serif;-webkit-font-smoothing:antialiased}
.app{display:flex;flex-direction:column;height:100%;padding:16px 20px 18px;gap:14px}
.head{display:flex;align-items:flex-start;justify-content:space-between;gap:12px;flex-wrap:wrap}
.title-wrap{min-width:0;flex:1}
h3{margin:0;font-size:15px;font-weight:600;line-height:1.4;letter-spacing:-.01em;color:var(--fg)}
.meta{margin-top:2px;font-size:12px;color:var(--fg-muted);font-variant-numeric:tabular-nums}
.seg{display:inline-flex;align-items:center;padding:3px;border-radius:9px;background:var(--track);border:1px solid var(--border);gap:2px;flex-shrink:0}
.seg[hidden]{display:none}
.seg button{appearance:none;border:0;background:transparent;color:var(--fg-muted);font:inherit;font-size:12px;font-weight:500;line-height:1;padding:6px 12px;border-radius:6px;cursor:pointer;transition:background-color .15s ease,color .15s ease,box-shadow .15s ease}
.seg button:hover{color:var(--fg)}
.seg button:focus-visible{outline:2px solid #3b6cf5;outline-offset:1px}
.seg button[aria-pressed="true"]{background:var(--active-bg);color:var(--fg);box-shadow:var(--active-shadow)}
#plot{flex:1;min-height:300px;width:100%;overflow:auto;border:1px solid var(--border);border-radius:12px;background:var(--bg);padding:12px 12px 8px}
#plot.is-table{padding:0}
#plot.is-empty{display:grid;place-items:center;color:var(--fg-muted);font-size:13px;padding:24px;text-align:center}
.kpi{display:grid;place-content:center;text-align:center;height:100%;min-height:240px;gap:10px}
.kpi-label{font-size:13px;color:var(--fg-muted)}
.kpi-value{font-size:40px;font-weight:600;letter-spacing:-.02em;font-variant-numeric:tabular-nums;color:var(--fg)}
table{border-collapse:separate;border-spacing:0;width:100%;font-size:13px;font-variant-numeric:tabular-nums}
thead th{position:sticky;top:0;z-index:1;padding:10px 14px;background:var(--surface);color:var(--fg-muted);font-size:12px;font-weight:600;text-align:left;border-bottom:1px solid var(--border);white-space:nowrap}
tbody td{padding:9px 14px;border-bottom:1px solid var(--border);color:var(--fg);text-align:left;white-space:nowrap}
tbody tr:last-child td{border-bottom:0}
tbody tr:hover td{background:var(--row-hover)}
th.num,td.num{text-align:right}`

func (s *Server) attachChart(server *mcp.Server, tool *mcp.Tool, c model.Chart, releaseID string) {
	const mime = "text/html;profile=mcp-app"
	uri := "ui://lakerelay/" + releaseID + "/" + c.ID + ".html"
	tool.Meta = mcp.Meta{"ui": map[string]any{"resourceUri": uri}}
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
		title := html.EscapeString(c.Name)
		page := `<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + title + `</title><style>` + mcpAppStyles + `</style></head><body><main class="app"><header class="head"><div class="title-wrap"><h3></h3><div class="meta" id="meta" hidden></div></div><div class="seg" id="view-switch" role="group" aria-label="视图切换" hidden><button type="button" data-mode="chart" aria-pressed="true">图表</button><button type="button" data-mode="table" aria-pressed="false">数据</button></div></header><div id="plot" class="is-empty">等待工具返回数据…</div></main><script type="application/json" id="config">` + string(cfg) + `</script><script>` + strings.ReplaceAll(string(js), "</script", `<\/script`) + `</script></body></html>`
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: mime, Text: page, Meta: mcp.Meta{"ui": map[string]any{"prefersBorder": true}, "openai/widgetDescription": chartDescription(c)}}}}, nil
	})
}
