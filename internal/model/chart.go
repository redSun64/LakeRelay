package model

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
	Revision    int               `json:"revision"`
	UpdatedAt   string            `json:"updatedAt"`
}
