package tools

import (
	"fmt"
	"github.com/redSun64/agent-data-studio/internal/model"
	"strings"
)

// TenantVariants enumerates conditional SQL fragments without using sample values.
func TenantVariants(sql string, params []model.ToolParam) ([]string, error) {
	t, err := ParseSQL(sql, params)
	if err != nil {
		return nil, err
	}
	count := 0
	for _, p := range t.Parts {
		if p.kind == partCond {
			count++
		}
	}
	if count > 8 {
		return nil, fmt.Errorf("租户检查最多支持 8 个条件块，请拆分查询")
	}
	variants := []string{}
	seen := map[string]bool{}
	for mask := 0; mask < 1<<count; mask++ {
		var b strings.Builder
		var parents []bool
		active, bit := true, 1
		for _, p := range t.Parts {
			switch p.kind {
			case partCond:
				parents = append(parents, active)
				active = active && mask&bit != 0
				bit <<= 1
			case partElse, partEnd:
				if len(parents) == 0 {
					return nil, fmt.Errorf("条件块不完整")
				}
				parent := parents[len(parents)-1]
				if p.kind == partElse {
					active = parent && !active
				} else {
					active = parent
					parents = parents[:len(parents)-1]
				}
			case partText:
				if active {
					b.WriteString(p.text)
				}
			case partBind:
				if active {
					b.WriteByte('?')
				}
			}
		}
		q := b.String()
		if !seen[q] {
			variants = append(variants, q)
			seen[q] = true
		}
	}
	return variants, nil
}
