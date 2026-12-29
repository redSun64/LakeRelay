package model

import (
	"fmt"
	"regexp"
	"strings"
)

type TenantMapping struct {
	Mode            string `json:"mode"`
	TenantHeader    string `json:"tenantHeader,omitempty"`
	SignatureHeader string `json:"signatureHeader,omitempty"`
	FixedTenant     string `json:"fixedTenant,omitempty"`
}

var identityHeader = regexp.MustCompile("^[A-Za-z][A-Za-z0-9-]{0,126}$")

func (m TenantMapping) Normalize(auth string) (TenantMapping, error) {
	if m == (TenantMapping{}) {
		return TenantMapping{Mode: "header", TenantHeader: "X-Tenant-Id", SignatureHeader: "X-Identity-Assertion"}, nil
	}
	switch m.Mode {
	case "fixed":
		m.FixedTenant = strings.TrimSpace(m.FixedTenant)
		if auth != "token" || m.FixedTenant == "" || len(m.FixedTenant) > 256 || strings.ContainsAny(m.FixedTenant, "\r\n\x00") {
			return TenantMapping{}, fmt.Errorf("固定租户需要端点令牌及有效的租户 ID")
		}
		return TenantMapping{Mode: "fixed", FixedTenant: m.FixedTenant}, nil
	case "header":
		m.TenantHeader = strings.TrimSpace(m.TenantHeader)
		m.SignatureHeader = strings.TrimSpace(m.SignatureHeader)
		for _, h := range []string{m.TenantHeader, m.SignatureHeader} {
			if !identityHeader.MatchString(h) {
				return TenantMapping{}, fmt.Errorf("请填写有效的租户和签名请求头名称")
			}
			switch strings.ToLower(h) {
			case "authorization", "proxy-authorization", "cookie", "host", "content-length", "connection", "transfer-encoding", "content-type", "accept", "mcp-session-id":
				return TenantMapping{}, fmt.Errorf("不能使用保留请求头 %s", h)
			}
		}
		if strings.EqualFold(m.TenantHeader, m.SignatureHeader) {
			return TenantMapping{}, fmt.Errorf("租户和签名请求头不能相同")
		}
		m.FixedTenant = ""
		return m, nil
	default:
		return TenantMapping{}, fmt.Errorf("未知租户映射方式")
	}
}
