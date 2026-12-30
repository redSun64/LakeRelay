package tools

import (
	"fmt"
	"strings"

	"github.com/redSun64/LakeRelay/internal/model"
)

const (
	exactTenantVariantCondLimit = 8
	maxTenantVariantConds       = 256
)

type condNode struct {
	idx    int
	parent int  // -1 for top-level
	inElse bool // true when nested inside parent's {{else}} branch
	c      *cond
}

func sameCondRHS(a, b *value) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case "string":
		return a.s == b.s
	case "number":
		return a.n == b.n
	case "bool":
		return a.b == b.b
	default:
		return false
	}
}

func renderTenantVariant(t *Template, flags []bool) (string, error) {
	var b strings.Builder
	var parents []bool
	active, idx := true, 0
	for _, p := range t.Parts {
		switch p.kind {
		case partCond:
			parents = append(parents, active)
			active = active && flags[idx]
			idx++
		case partElse, partEnd:
			if len(parents) == 0 {
				return "", fmt.Errorf("条件块不完整")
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
	return b.String(), nil
}

func markReached(t *Template, flags []bool, reachedTrue, reachedFalse []bool) {
	var parents []bool
	active, idx := true, 0
	for _, p := range t.Parts {
		switch p.kind {
		case partCond:
			if active {
				if flags[idx] {
					reachedTrue[idx] = true
				} else {
					reachedFalse[idx] = true
				}
			}
			parents = append(parents, active)
			active = active && flags[idx]
			idx++
		case partElse:
			parent := parents[len(parents)-1]
			active = parent && !active
		case partEnd:
			active = parents[len(parents)-1]
			parents = parents[:len(parents)-1]
		}
	}
}

func buildCondTree(t *Template) ([]condNode, error) {
	type frame struct {
		idx    int
		inElse bool
	}
	var stack []frame
	var nodes []condNode
	for _, p := range t.Parts {
		switch p.kind {
		case partCond:
			parent, inElse := -1, false
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				parent, inElse = top.idx, top.inElse
			}
			idx := len(nodes)
			nodes = append(nodes, condNode{idx: idx, parent: parent, inElse: inElse, c: p.c})
			stack = append(stack, frame{idx: idx, inElse: false})
		case partElse:
			if len(stack) == 0 {
				return nil, fmt.Errorf("条件块不完整")
			}
			stack[len(stack)-1].inElse = true
		case partEnd:
			if len(stack) == 0 {
				return nil, fmt.Errorf("条件块不完整")
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) > 0 {
		return nil, fmt.Errorf("条件块不完整")
	}
	return nodes, nil
}

func setAncestors(nodes []condNode, idx int, flags, locked []bool) {
	for cur := nodes[idx]; cur.parent >= 0; cur = nodes[cur.parent] {
		flags[cur.parent] = !cur.inElse
		locked[cur.parent] = true
	}
}

func enforceEqConsistency(nodes []condNode, flags, locked []bool) {
	// Collect active equality assertions first, then keep unlocked conditions consistent.
	type eqChoice struct {
		name string
		rhs  *value
	}
	var activeEq []eqChoice
	for _, n := range nodes {
		if n.c != nil && n.c.op == "eq" && flags[n.idx] && n.c.rhs != nil {
			activeEq = append(activeEq, eqChoice{name: n.c.name, rhs: n.c.rhs})
		}
	}
	for _, ch := range activeEq {
		for _, n := range nodes {
			if locked[n.idx] || n.c == nil || n.c.name != ch.name || n.c.rhs == nil {
				continue
			}
			switch n.c.op {
			case "eq":
				if sameCondRHS(n.c.rhs, ch.rhs) {
					flags[n.idx] = true
				} else {
					flags[n.idx] = false
				}
			case "ne":
				if sameCondRHS(n.c.rhs, ch.rhs) {
					flags[n.idx] = false
				}
			}
		}
	}
}

func setAllNonConflictingTrue(nodes []condNode, flags, locked []bool) {
	chosen := map[string]*value{}
	for _, n := range nodes {
		if n.c != nil && n.c.op == "eq" && flags[n.idx] && n.c.rhs != nil {
			chosen[n.c.name] = n.c.rhs
		}
	}
	for _, n := range nodes {
		if locked[n.idx] {
			continue
		}
		if n.c != nil && n.c.op == "eq" && n.c.rhs != nil {
			if cur, ok := chosen[n.c.name]; ok {
				flags[n.idx] = sameCondRHS(cur, n.c.rhs)
			} else {
				chosen[n.c.name] = n.c.rhs
				flags[n.idx] = true
			}
			continue
		}
		if n.c != nil && n.c.op == "ne" && n.c.rhs != nil {
			if cur, ok := chosen[n.c.name]; ok && sameCondRHS(cur, n.c.rhs) {
				flags[n.idx] = false
				continue
			}
		}
		flags[n.idx] = true
	}
}

// TenantVariants returns SQL variants for static tenant-isolation checks without
// using sample parameter values. For up to 8 conditional blocks it exhaustively
// enumerates all combinations; for larger templates it constructs a bounded,
// eq-consistent branch-covering set so every then/else branch is verified
// without exponential blowup.
func TenantVariants(sql string, params []model.ToolParam) ([]string, error) {
	t, err := ParseSQL(sql, params)
	if err != nil {
		return nil, err
	}
	nodes, err := buildCondTree(t)
	if err != nil {
		return nil, err
	}
	count := len(nodes)
	if count > maxTenantVariantConds {
		return nil, fmt.Errorf("租户检查最多支持 %d 个条件块，请拆分查询", maxTenantVariantConds)
	}

	variants := []string{}
	seen := map[string]bool{}
	add := func(flags []bool, reachedTrue, reachedFalse []bool) error {
		q, err := renderTenantVariant(t, flags)
		if err != nil {
			return err
		}
		if reachedTrue != nil && reachedFalse != nil {
			markReached(t, flags, reachedTrue, reachedFalse)
		}
		if !seen[q] {
			variants = append(variants, q)
			seen[q] = true
		}
		return nil
	}

	if count <= exactTenantVariantCondLimit {
		flags := make([]bool, count)
		for mask := 0; mask < 1<<count; mask++ {
			for i := 0; i < count; i++ {
				flags[i] = mask&(1<<i) != 0
			}
			if err := add(flags, nil, nil); err != nil {
				return nil, err
			}
		}
		return variants, nil
	}

	reachedTrue := make([]bool, count)
	reachedFalse := make([]bool, count)

	// 1. Baseline: all false (covers default/else paths and bare queries).
	flags := make([]bool, count)
	if err := add(flags, reachedTrue, reachedFalse); err != nil {
		return nil, err
	}

	// 2. All non-conflicting conditions enabled (covers combined optional clauses).
	flags = make([]bool, count)
	locked := make([]bool, count)
	setAllNonConflictingTrue(nodes, flags, locked)
	if err := add(flags, reachedTrue, reachedFalse); err != nil {
		return nil, err
	}

	// 3. Cover every individual conditional's true branch in isolation (with required ancestors).
	for i := 0; i < count; i++ {
		flags = make([]bool, count)
		locked = make([]bool, count)
		flags[i] = true
		locked[i] = true
		setAncestors(nodes, i, flags, locked)
		enforceEqConsistency(nodes, flags, locked)
		if err := add(flags, reachedTrue, reachedFalse); err != nil {
			return nil, err
		}
	}

	// 4. For any conditional whose false/else branch was not reached while reachable, verify it.
	for i := 0; i < count; i++ {
		if reachedFalse[i] {
			continue
		}
		flags = make([]bool, count)
		locked = make([]bool, count)
		flags[i] = false
		locked[i] = true
		setAncestors(nodes, i, flags, locked)
		enforceEqConsistency(nodes, flags, locked)
		if err := add(flags, reachedTrue, reachedFalse); err != nil {
			return nil, err
		}
	}

	// 5. For each reachable eq-branch, also check with all its non-conflicting optional clauses enabled.
	seenEq := map[string]bool{}
	for _, n := range nodes {
		if n.c == nil || n.c.op != "eq" || n.c.rhs == nil {
			continue
		}
		key := fmt.Sprintf("%s=%s:%v:%g:%v", n.c.name, n.c.rhs.kind, n.c.rhs.s, n.c.rhs.n, n.c.rhs.b)
		if seenEq[key] {
			continue
		}
		seenEq[key] = true
		flags = make([]bool, count)
		locked = make([]bool, count)
		flags[n.idx] = true
		locked[n.idx] = true
		setAncestors(nodes, n.idx, flags, locked)
		setAllNonConflictingTrue(nodes, flags, locked)
		if err := add(flags, reachedTrue, reachedFalse); err != nil {
			return nil, err
		}
	}

	return variants, nil
}
