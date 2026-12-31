package model

import "encoding/json"

type ChartPaging struct {
	Enabled     bool   `json:"enabled"`
	CursorField string `json:"cursorField,omitempty"`
}

type Chart struct {
	ID          string            `json:"id"`
	ToolID      string            `json:"toolId"`
	Name        string            `json:"name"`
	Kind        string            `json:"kind"`
	X           string            `json:"x"`
	Y           []string          `json:"y"`
	Unit        string            `json:"unit"`
	Smooth      bool              `json:"smooth"`
	Labels      bool              `json:"labels"`
	FieldLabels map[string]string `json:"fieldLabels,omitempty"`
	Paging      *ChartPaging      `json:"paging,omitempty"`
	Revision    int               `json:"revision"`
	UpdatedAt   string            `json:"updatedAt"`
}

// MarshalJSON 保证 y 始终输出为数组，避免历史空值序列化为 null。
func (c Chart) MarshalJSON() ([]byte, error) {
	type plain Chart
	if c.Y == nil {
		c.Y = []string{}
	}
	return json.Marshal(plain(c))
}
