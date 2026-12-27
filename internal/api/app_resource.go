package api

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/redSun64/LakeRelay/internal/model"
	"io/fs"
	"strings"
)

func (s *Server) attachChart(server *mcp.Server, tool *mcp.Tool, c model.Chart, releaseID string) {
	const mime = "text/html;profile=mcp-app"
	uri := "ui://lakerelay/" + releaseID + "/" + c.ID + ".html"
	tool.Meta = mcp.Meta{"ui": map[string]any{"resourceUri": uri}}
	server.AddResource(&mcp.Resource{URI: uri, Name: c.Name, MIMEType: mime}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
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
		html := `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><style>body{margin:0;font:14px system-ui;color-scheme:light dark;color:CanvasText}h3{margin:8px}#plot{height:300px;overflow:auto}table{border-collapse:collapse;width:100%}td,th{padding:7px;border-bottom:1px solid #8884;text-align:left;white-space:nowrap}button{font:inherit;margin:6px}</style></head><body><h3></h3><div id="plot">等待工具返回数据…</div><button hidden>查看数据</button><script type="application/json" id="config">` + string(cfg) + `</script><script>` + strings.ReplaceAll(string(js), "</script", `<\/script`) + `</script></body></html>`
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: mime, Text: html, Meta: mcp.Meta{"ui": map[string]any{"prefersBorder": true}}}}}, nil
	})
}
