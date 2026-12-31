package api

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

var cssVarPattern = regexp.MustCompile(`(--[a-z0-9-]+)\s*:\s*([^;}]+)`)

func parseCSSVars(block string) map[string]string {
	out := map[string]string{}
	for _, m := range cssVarPattern.FindAllStringSubmatch(block, -1) {
		out[m[1]] = strings.Join(strings.Fields(m[2]), " ")
	}
	return out
}

func styleBlock(style, selector string, after int) (string, int) {
	idx := strings.Index(style[after:], selector)
	if idx < 0 {
		return "", -1
	}
	open := strings.Index(style[after+idx+len(selector):], "{")
	if open < 0 {
		return "", -1
	}
	start := after + idx + len(selector) + open + 1
	end := strings.Index(style[start:], "}")
	if end < 0 {
		return "", -1
	}
	return style[start : start+end], start + end
}

func TestMCPAppStylesMatchWebTokens(t *testing.T) {
	raw, err := os.ReadFile("../../web/src/index.css")
	if err != nil {
		t.Fatalf("read web/src/index.css: %v", err)
	}
	webCSS := string(raw)
	webLightBlock, next := styleBlock(webCSS, ":root", 0)
	if webLightBlock == "" {
		t.Fatal("missing :root block in web/src/index.css")
	}
	webDarkBlock, _ := styleBlock(webCSS, ".dark", next)
	if webDarkBlock == "" {
		t.Fatal("missing .dark block in web/src/index.css")
	}

	appLightBlock, appNext := styleBlock(mcpAppStyles, ":root", 0)
	if appLightBlock == "" {
		t.Fatal("missing :root block in mcpAppStyles")
	}
	appDarkBlock, _ := styleBlock(mcpAppStyles, ":root", appNext)
	if appDarkBlock == "" {
		t.Fatal("missing dark :root block in mcpAppStyles")
	}

	webLight, webDark := parseCSSVars(webLightBlock), parseCSSVars(webDarkBlock)
	appLight, appDark := parseCSSVars(appLightBlock), parseCSSVars(appDarkBlock)
	tokens := []string{
		"--background", "--foreground", "--card", "--card-foreground",
		"--popover", "--popover-foreground", "--primary", "--primary-foreground",
		"--muted", "--muted-foreground", "--accent", "--accent-foreground",
		"--destructive", "--border", "--input", "--ring", "--radius",
	}
	for _, key := range tokens {
		if webLight[key] != appLight[key] {
			t.Errorf("light token %s mismatch: web=%q app=%q", key, webLight[key], appLight[key])
		}
		if webDark[key] != appDark[key] {
			t.Errorf("dark token %s mismatch: web=%q app=%q", key, webDark[key], appDark[key])
		}
	}
}
