package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestToolVersionAllowsDynamicChart(t *testing.T) {
	cases := []struct {
		name string
		kind string
		cfg  string
		want bool
	}{
		{name: "sql empty outputConfig keeps legacy behavior", kind: "sql", cfg: "", want: true},
		{name: "sql null outputConfig keeps legacy behavior", kind: "sql", cfg: "null", want: true},
		{name: "sql missing dynamicChart keeps legacy behavior", kind: "sql", cfg: `{"maxRows":50}`, want: true},
		{name: "sql null dynamicChart keeps legacy behavior", kind: "sql", cfg: `{"dynamicChart":null}`, want: true},
		{name: "sql explicit true", kind: "sql", cfg: `{"dynamicChart":true}`, want: true},
		{name: "sql explicit false", kind: "sql", cfg: `{"dynamicChart":false}`, want: false},
		{name: "non-sql empty denied", kind: "http", cfg: "", want: false},
		{name: "non-sql explicit true denied", kind: "http", cfg: `{"dynamicChart":true}`, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := toolVersionAllowsDynamicChart(tc.kind, json.RawMessage(tc.cfg)); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestEnsureToolOutputConfigDynamicChart(t *testing.T) {
	got, err := ensureToolOutputConfigDynamicChart(json.RawMessage(`{"maxRows":30,"includeQuery":true}`), false)
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	if !strings.Contains(s, `"dynamicChart":false`) || !strings.Contains(s, `"maxRows":30`) || !strings.Contains(s, `"includeQuery":true`) {
		t.Fatalf("unexpected normalized outputConfig: %s", s)
	}

	got, err = ensureToolOutputConfigDynamicChart(json.RawMessage(`{"maxRows":30,"dynamicChart":true}`), false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), `"dynamicChart":true`) {
		t.Fatalf("expected explicit true preserved, got %s", got)
	}

	if _, err := ensureToolOutputConfigDynamicChart(json.RawMessage(`{"dynamicChart":"yes"}`), false); err == nil {
		t.Fatal("expected error for non-boolean dynamicChart")
	}
	if _, err := ensureToolOutputConfigDynamicChart(json.RawMessage(`[]`), false); err == nil {
		t.Fatal("expected error for non-object outputConfig")
	}
	got, err = ensureToolOutputConfigDynamicChart(nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"dynamicChart":false}` {
		t.Fatalf("expected nil outputConfig to default false, got %s", got)
	}
}

func TestMergeToolOutputConfigDynamicChart(t *testing.T) {
	cases := []struct {
		name     string
		existing string
		next     string
		wantSub  []string
		wantNot  []string
	}{
		{
			name:     "omitted next preserves full existing false",
			existing: `{"maxRows":20,"dynamicChart":false}`,
			next:     "",
			wantSub:  []string{`"maxRows":20`, `"dynamicChart":false`},
		},
		{
			name:     "null next preserves full existing true",
			existing: `{"maxRows":20,"dynamicChart":true}`,
			next:     "null",
			wantSub:  []string{`"maxRows":20`, `"dynamicChart":true`},
		},
		{
			name:     "missing dynamicChart preserves explicit false",
			existing: `{"maxRows":20,"dynamicChart":false}`,
			next:     `{"maxRows":35}`,
			wantSub:  []string{`"maxRows":35`, `"dynamicChart":false`},
		},
		{
			name:     "null dynamicChart preserves explicit true",
			existing: `{"maxRows":20,"dynamicChart":true}`,
			next:     `{"maxRows":35,"dynamicChart":null}`,
			wantSub:  []string{`"maxRows":35`, `"dynamicChart":true`},
		},
		{
			name:     "explicit true overrides existing false",
			existing: `{"maxRows":20,"dynamicChart":false}`,
			next:     `{"maxRows":35,"dynamicChart":true}`,
			wantSub:  []string{`"maxRows":35`, `"dynamicChart":true`},
		},
		{
			name:     "explicit false overrides existing true",
			existing: `{"maxRows":20,"dynamicChart":true}`,
			next:     `{"maxRows":35,"dynamicChart":false}`,
			wantSub:  []string{`"maxRows":35`, `"dynamicChart":false`},
		},
		{
			name:     "legacy existing without dynamicChart stays unset",
			existing: `{"maxRows":20}`,
			next:     `{"maxRows":35}`,
			wantSub:  []string{`"maxRows":35`},
			wantNot:  []string{`dynamicChart`},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := mergeToolOutputConfigDynamicChart(json.RawMessage(tc.existing), json.RawMessage(tc.next))
			if err != nil {
				t.Fatal(err)
			}
			s := string(got)
			for _, sub := range tc.wantSub {
				if !strings.Contains(s, sub) {
					t.Fatalf("got %s, want substring %q", s, sub)
				}
			}
			for _, not := range tc.wantNot {
				if strings.Contains(s, not) {
					t.Fatalf("got %s, did not want substring %q", s, not)
				}
			}
		})
	}
}

func TestToolFromPayloadPreservesOutputConfigWhenOmitted(t *testing.T) {
	existing := toolFromPayload(toolPayload{
		Name:         "t1",
		OutputConfig: json.RawMessage(`{"maxRows":12,"dynamicChart":false}`),
	}, "ws-1", nil)

	updatedOmitted := toolFromPayload(toolPayload{Name: "t1"}, "ws-1", &existing)
	if string(updatedOmitted.OutputConfig) != `{"maxRows":12,"dynamicChart":false}` {
		t.Fatalf("expected omitted outputConfig preserved, got %s", updatedOmitted.OutputConfig)
	}

	updatedNull := toolFromPayload(toolPayload{Name: "t1", OutputConfig: json.RawMessage("null")}, "ws-1", &existing)
	if string(updatedNull.OutputConfig) != `{"maxRows":12,"dynamicChart":false}` {
		t.Fatalf("expected null outputConfig preserved, got %s", updatedNull.OutputConfig)
	}
}
