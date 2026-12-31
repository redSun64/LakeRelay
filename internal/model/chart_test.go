package model

import (
	"encoding/json"
	"testing"
)

func TestChartMarshalJSONNormalizesNilY(t *testing.T) {
	b, err := json.Marshal(Chart{Kind: "table", Name: "动态查询结果"})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	y, ok := decoded["y"].([]any)
	if !ok || len(y) != 0 {
		t.Fatalf("expected y to serialize as empty array, got %s", b)
	}
}
