package api

import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/redSun64/agent-data-studio/internal/model"
	"testing"
	"testing/fstest"
)

func TestChartDescription(t *testing.T) {
	c := model.Chart{Name: "分组统计", Kind: "bar", X: "dim_value", Y: []string{"cnt"}}
	if got := chartDescription(c); got != "分组统计，柱状图，维度 dim_value，指标 cnt" {
		t.Fatal(got)
	}
	cl := model.Chart{Name: "分组统计", Kind: "row", X: "dim_value", Y: []string{"cnt"}, Unit: "项", FieldLabels: map[string]string{"dim_value": "分类", "cnt": "数量"}}
	if got := chartDescription(cl); got != "分组统计，条形图，维度 分类，指标 数量，单位 项" {
		t.Fatal(got)
	}
	if got := chartDescription(model.Chart{Name: "清单", Kind: "table"}); got != "清单，数据表" {
		t.Fatal(got)
	}
}
func TestChartDescriptionResource(t *testing.T) {
	ctx := context.Background()
	host := &Server{webFS: fstest.MapFS{"mcp-app.js": &fstest.MapFile{Data: []byte("// test")}}}
	server := mcp.NewServer(&mcp.Implementation{Name: "studio", Version: "1"}, nil)
	host.attachChart(server, &mcp.Tool{}, model.Chart{ID: "a", Name: "统计", Kind: "bar", X: "类型", Y: []string{"数量"}}, "r")
	a, b := mcp.NewInMemoryTransports()
	ss, err := server.Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "host", Version: "1"}, nil)
	cs, err := client.Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	res, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "ui://agent-data-studio/r/a.html"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Contents) != 1 || res.Contents[0].Meta["openai/widgetDescription"] != "统计，柱状图，维度 类型，指标 数量" {
		t.Fatal("missing chart description")
	}
}
